package competition

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Access: yang dibutuhkan rute panel dari modul lain (disambungkan di cmd/server).
type Access struct {
	Staff        func(http.Handler) http.Handler // admin ke atas
	Super        func(http.Handler) http.Handler // admin pusat/superdev: preset dan pengaturan skor, gambar Beranda
	Panel        func(http.Handler) http.Handler // semua akun panel; HANYA rute yang membatasi akun non-pusat sendiri
	ID           func(*http.Request) int64       // id akun pelaku (jejak audit)
	Role         func(*http.Request) string
	School       func(*http.Request) int64 // sekolah akun guru
	SchoolLevel  func(context.Context, int64) (string, error)
	Region       func(http.Handler) http.Handler                        // pusat + admin Branch/Cluster; rute hanya-lihat tanpa kunci (lihat.go)
	Area         func(*http.Request) (map[int64]string, error)          // sekolah dalam cakupan akun -> jenjangnya
	GambarEditor func(http.Handler) http.Handler                        // admin pusat, superdev, admin Branch: mengubah gambar Dashboard/Beranda (branch dibatasi di handler)
	Lineage      func(*http.Request) (branch, cluster int64, err error) // branch dan cluster akun (Branch: (branch, 0); Cluster/guru: keduanya); 0 = pusat
}

const guruRole = "guru"

// guruAccess: satu-satunya aturan akses guru atas sebuah kompetisi.
// own = challenge milik sekolahnya (boleh dikelola penuh, termasuk soal dan kunci).
// participates = kompetisi yang sudah dibuka dan diikuti sekolahnya (hanya info umum dan hasil siswanya, TANPA soal/kunci).
func guruAccess(kind, status, compLevel string, allSchools bool, schoolIDs []int64, school int64, schoolLevel string) (own, participates bool) {
	if school <= 0 {
		return false, false
	}
	own = kind == "challenge" && len(schoolIDs) == 1 && schoolIDs[0] == school
	participates = kind == "kompetisi" && status != "draft" && (allSchools && compLevel == schoolLevel || slices.Contains(schoolIDs, school))
	return
}

// Central: peran pusat, akses penuh. Peran lain (termasuk yang tak dikenal) dibatasi areaAccess.
func Central(role string) bool { return role == "admin" || role == "superdev" }

// areaAccess: hak akun terbatas atas sebuah kompetisi; area = sekolah dalam cakupannya -> jenjang.
// own = dampaknya HANYA di cakupannya (boleh dikelola penuh, termasuk soal dan kunci). Admin Branch/Cluster: tidak "semua
// sekolah", ada sekolah peserta, dan SEMUA peserta di wilayahnya. Guru: aturan guruAccess.
func areaAccess(role string, school int64, area map[int64]string, kind, status, compLevel string, allSchools bool, schoolIDs []int64) (own, participates bool) {
	switch role {
	case guruRole:
		return guruAccess(kind, status, compLevel, allSchools, schoolIDs, school, area[school])
	case "admin_branch", "admin_cluster":
		own = !allSchools && len(schoolIDs) > 0
		for _, id := range schoolIDs {
			if _, ok := area[id]; !ok {
				own = false
			}
		}
		return own, !own && diikutiWilayah(status, compLevel, allSchools, schoolIDs, area)
	}
	return false, false
}

// AccessOf memuat satu kompetisi lalu menerapkan areaAccess. Kompetisi yang tidak ada = tanpa akses.
func AccessOf(ctx context.Context, db *pgxpool.Pool, comp int64, role string, school int64, area map[int64]string) (own, participates bool, err error) {
	var kind, status, level string
	var all bool
	var ids []int64
	err = db.QueryRow(ctx, `SELECT kind, status, education_level, all_schools,
		ARRAY(SELECT id_school FROM m_competition_schools cs WHERE cs.id_competition=c.id_competition) FROM m_competitions c WHERE id_competition=$1`, comp).
		Scan(&kind, &status, &level, &all, &ids)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	own, participates = areaAccess(role, school, area, kind, status, level, all, ids)
	return
}

// Cara menemukan kompetisi dari {id} di path; kosong = {id} sudah id kompetisi.
const (
	compFromPath     = ""
	compFromQuestion = `SELECT id_competition FROM m_questions WHERE id_question=$1`
	compFromBatch    = `SELECT id_competition FROM m_import_batches WHERE id_batch=$1`
)

// ownOnly: untuk akun terbatas, {id} di path harus berujung pada kompetisi miliknya (areaAccess own); selain itu 404 (keberadaan data tidak dibocorkan).
func (h *handler) ownOnly(lookup string, f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if role := h.adminRole(r); !Central(role) {
			id, ok := pathID(r)
			if ok && lookup != compFromPath {
				ok = h.db.QueryRow(r.Context(), lookup, id).Scan(&id) == nil
			}
			if ok {
				area, err := h.area(r)
				var own bool
				if err == nil {
					own, _, err = AccessOf(r.Context(), h.db, id, role, h.school(r), area)
				}
				if err != nil {
					slog.Error("periksa akses kompetisi gagal", "err", err)
					writeErr(w, http.StatusInternalServerError, "gagal")
					return
				}
				ok = own
			}
			if !ok {
				writeErr(w, http.StatusNotFound, "tidak ditemukan")
				return
			}
		}
		f(w, r)
	}
}
