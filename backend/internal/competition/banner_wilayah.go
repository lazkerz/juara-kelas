package competition

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Gambar per pemilik (migrasi 00042).
//   - Dashboard: admin pusat memakai slot global "admin", superdev "superdev" (masing-masing hanya diubah pemiliknya); admin Branch memakai gambar
//     "dashboard" branch-nya, yang juga dilihat admin Cluster dan guru di bawahnya. Branch tanpa gambar = tanpa gambar.
//   - Beranda siswa: gambar pusat (header + 3 promo, m_home_banners) ditimpa gambar branch sekolah siswa bila branch itu punya.
//   - Gambar branch boleh diubah admin Branch itu sendiri, admin pusat, dan superdev (membantu branch mana pun).
//
// Branch akun selalu ditentukan server dari akun (h.branch), tidak pernah dari isian browser.
var branchSlots = map[string]bool{"dashboard": true, "header": true, "promo1": true, "promo2": true, "promo3": true}

const berandaSlots = `('header','promo1','promo2','promo3')`

// berkas menulis gambar hasil query, atau galat yang sesuai.
func berkas(w http.ResponseWriter, err error, mime string, data []byte) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=86400") // alamat memakai ?v= dari versi, jadi gambar baru langsung terambil
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// branch: branch akun (lihat school.Lineage).
func (h *handler) branch(r *http.Request) (int64, error) {
	b, _, err := h.lineage(r)
	return b, err
}

// dashSumber: tempat gambar Dashboard akun ini: slot global (admin pusat, superdev), atau branch (admin Branch; Cluster dan guru hanya melihat).
func (h *handler) dashSumber(r *http.Request) (global string, branch int64, err error) {
	switch h.adminRole(r) {
	case "admin":
		return "admin", 0, nil
	case "superdev":
		return "superdev", 0, nil
	}
	branch, err = h.branch(r)
	return
}

// GET /api/admin/dashboard/gambar: versi gambar Dashboard akun ini (0 = belum ada).
func (h *handler) dashGambarInfo(w http.ResponseWriter, r *http.Request) {
	global, branch, err := h.dashSumber(r)
	var v int64
	if err == nil {
		err = h.db.QueryRow(r.Context(), `SELECT (extract(epoch FROM updated_at) * 1000)::bigint FROM (
			SELECT updated_at FROM m_home_banners WHERE slot = $1 UNION ALL SELECT updated_at FROM m_branch_banners WHERE id_branch = $2 AND slot = 'dashboard') x`, global, branch).Scan(&v)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"v": v})
}

// GET /api/admin/dashboard/gambar/berkas
func (h *handler) dashGambarBerkas(w http.ResponseWriter, r *http.Request) {
	global, branch, err := h.dashSumber(r)
	var mime string
	var data []byte
	if err == nil {
		err = h.db.QueryRow(r.Context(), `SELECT mime, data FROM (
			SELECT mime, data FROM m_home_banners WHERE slot = $1 UNION ALL SELECT mime, data FROM m_branch_banners WHERE id_branch = $2 AND slot = 'dashboard') x`, global, branch).Scan(&mime, &data)
	}
	berkas(w, err, mime, data)
}

// PUT /api/admin/dashboard/gambar: mengganti gambar Dashboard milik akun sendiri (admin, superdev, admin Branch; rute dijaga peran).
func (h *handler) putDashGambar(w http.ResponseWriter, r *http.Request) {
	global, branch, err := h.dashSumber(r)
	if dbErr(w, err, "") {
		return
	}
	if global == "" && branch <= 0 {
		writeErr(w, http.StatusForbidden, "tidak punya akses")
		return
	}
	mime, data, ok := bacaGambar(w, r)
	if !ok {
		return
	}
	if global != "" {
		_, err = h.db.Exec(r.Context(), `INSERT INTO m_home_banners (slot, mime, data) VALUES ($1,$2,$3)
			ON CONFLICT (slot) DO UPDATE SET mime=EXCLUDED.mime, data=EXCLUDED.data, updated_at=now()`, global, mime, data)
	} else {
		err = h.simpanBranch(r, branch, "dashboard", mime, data)
	}
	if dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/admin/dashboard/gambar
func (h *handler) deleteDashGambar(w http.ResponseWriter, r *http.Request) {
	global, branch, err := h.dashSumber(r)
	if dbErr(w, err, "") {
		return
	}
	switch {
	case global != "":
		_, err = h.db.Exec(r.Context(), `DELETE FROM m_home_banners WHERE slot=$1`, global)
	case branch > 0:
		_, err = h.db.Exec(r.Context(), `DELETE FROM m_branch_banners WHERE id_branch=$1 AND slot='dashboard'`, branch)
	default:
		writeErr(w, http.StatusForbidden, "tidak punya akses")
		return
	}
	if dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) simpanBranch(r *http.Request, branch int64, slot, mime string, data []byte) error {
	_, err := h.db.Exec(r.Context(), `INSERT INTO m_branch_banners (id_branch, slot, mime, data) VALUES ($1,$2,$3,$4)
		ON CONFLICT (id_branch, slot) DO UPDATE SET mime=EXCLUDED.mime, data=EXCLUDED.data, updated_at=now()`, branch, slot, mime, data)
	return err
}

// branchTarget: branch dari alamat; admin Branch hanya branch-nya sendiri, admin pusat dan superdev branch mana pun.
func (h *handler) branchTarget(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return 0, false
	}
	if h.adminRole(r) == "admin_branch" {
		own, err := h.branch(r)
		if dbErr(w, err, "") {
			return 0, false
		}
		if own != id {
			writeErr(w, http.StatusForbidden, "Anda hanya bisa mengubah gambar branch Anda sendiri")
			return 0, false
		}
	}
	return id, true
}

// branchSlot: id branch dan slot dari alamat, keduanya sudah diperiksa.
func (h *handler) branchSlot(w http.ResponseWriter, r *http.Request) (id int64, slot string, ok bool) {
	if id, ok = h.branchTarget(w, r); !ok {
		return 0, "", false
	}
	if slot = r.PathValue("slot"); !branchSlots[slot] {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return 0, "", false
	}
	return id, slot, true
}

// GET /api/admin/branch/{id}/gambar: slot yang terisi -> versi.
func (h *handler) branchGambarList(w http.ResponseWriter, r *http.Request) {
	id, ok := h.branchTarget(w, r)
	if !ok {
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT slot, (extract(epoch FROM updated_at) * 1000)::bigint FROM m_branch_banners WHERE id_branch=$1`, id)
	if dbErr(w, err, "") {
		return
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var slot string
		var v int64
		if err := rows.Scan(&slot, &v); dbErr(w, err, "") {
			return
		}
		out[slot] = v
	}
	if dbErr(w, rows.Err(), "") {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/admin/branch/{id}/gambar/{slot}
func (h *handler) branchGambarBerkas(w http.ResponseWriter, r *http.Request) {
	id, slot, ok := h.branchSlot(w, r)
	if !ok {
		return
	}
	var mime string
	var data []byte
	err := h.db.QueryRow(r.Context(), `SELECT mime, data FROM m_branch_banners WHERE id_branch=$1 AND slot=$2`, id, slot).Scan(&mime, &data)
	berkas(w, err, mime, data)
}

// PUT /api/admin/branch/{id}/gambar/{slot}
func (h *handler) putBranchGambar(w http.ResponseWriter, r *http.Request) {
	id, slot, ok := h.branchSlot(w, r)
	if !ok {
		return
	}
	mime, data, ok := bacaGambar(w, r)
	if !ok {
		return
	}
	err := h.simpanBranch(r, id, slot, mime, data)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23503" { // branch tidak ada
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/admin/branch/{id}/gambar/{slot}
func (h *handler) deleteBranchGambar(w http.ResponseWriter, r *http.Request) {
	id, slot, ok := h.branchSlot(w, r)
	if !ok {
		return
	}
	if _, err := h.db.Exec(r.Context(), `DELETE FROM m_branch_banners WHERE id_branch=$1 AND slot=$2`, id, slot); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// siswaBranch: branch sekolah siswa (0 bila tidak diketahui; siswa tanpa branch memakai gambar pusat).
func (h *handler) siswaBranch(r *http.Request, siswa int64) (int64, error) {
	sekolah, err := h.schoolOf(r.Context(), siswa)
	if err != nil || sekolah == 0 {
		return 0, err
	}
	return h.schoolBranch(r.Context(), sekolah)
}

// GET /api/beranda/banner: versi tiap slot Beranda yang berlaku bagi siswa ini (gambar branch sekolahnya, selain itu gambar pusat).
func (h *handler) berandaBanners(w http.ResponseWriter, r *http.Request, siswa int64, _ string) {
	branch, err := h.siswaBranch(r, siswa)
	if dbErr(w, err, "") {
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT DISTINCT ON (slot) slot, ms FROM (
		SELECT slot, (extract(epoch FROM updated_at) * 1000)::bigint AS ms, 0 AS src FROM m_branch_banners WHERE id_branch = $1 AND slot IN `+berandaSlots+`
		UNION ALL SELECT slot, (extract(epoch FROM updated_at) * 1000)::bigint, 1 FROM m_home_banners WHERE slot IN `+berandaSlots+`) x ORDER BY slot, src`, branch)
	if dbErr(w, err, "") {
		return
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var slot string
		var v int64
		if err := rows.Scan(&slot, &v); dbErr(w, err, "") {
			return
		}
		out[slot] = v
	}
	if dbErr(w, rows.Err(), "") {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/beranda/banner/{slot}
func (h *handler) berandaBannerImage(w http.ResponseWriter, r *http.Request, siswa int64, _ string) {
	slot := r.PathValue("slot")
	if !branchSlots[slot] || slot == "dashboard" {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	branch, err := h.siswaBranch(r, siswa)
	if dbErr(w, err, "") {
		return
	}
	var mime string
	var data []byte
	err = h.db.QueryRow(r.Context(), `SELECT mime, data FROM (
		SELECT mime, data, 0 AS src FROM m_branch_banners WHERE id_branch = $1 AND slot = $2
		UNION ALL SELECT mime, data, 1 FROM m_home_banners WHERE slot = $2) x ORDER BY src LIMIT 1`, branch, slot).Scan(&mime, &data)
	berkas(w, err, mime, data)
}
