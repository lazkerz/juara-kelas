package school

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var npsnRe = regexp.MustCompile(`^\d{8}$`)

type pic struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	DocumentRole string `json:"document_role"`
}

type school struct {
	ID             int64  `json:"id"`
	NPSN           string `json:"npsn"`
	Name           string `json:"name"`
	EducationLevel string `json:"education_level"`
	Address        string `json:"address"`
	Ownership      string `json:"ownership"` // "" | Negeri | Swasta
	CityID         int64  `json:"city_id"`
	CityName       string `json:"city_name"`
	PICs           []pic  `json:"pics"`
}

func (h *handler) sekolahRoutes(mux *http.ServeMux, g Guards) {
	staff, region, panel, students := g.Staff, g.Region, g.RegionPanel, g.Students
	mux.Handle("GET /api/admin/sekolah", panel(http.HandlerFunc(h.schoolList))) // guru: hanya sekolahnya, tanpa PIC
	mux.Handle("POST /api/admin/sekolah", region(http.HandlerFunc(h.schoolSave)))
	// impor data sekolah dari CSV: hanya admin pusat dan superdev (rauf 2026-12-01)
	mux.Handle("POST /api/admin/sekolah/impor", staff(http.HandlerFunc(h.schoolImport)))
	mux.Handle("GET /api/admin/sekolah/template", staff(http.HandlerFunc(h.schoolTemplate)))
	mux.Handle("PATCH /api/admin/sekolah/{id}", region(http.HandlerFunc(h.schoolSave)))
	mux.Handle("DELETE /api/admin/sekolah/{id}", region(http.HandlerFunc(h.schoolDelete))) // admin wilayah: hanya sekolah di wilayahnya
	mux.Handle("POST /api/admin/sekolah/{id}/pic", region(http.HandlerFunc(h.picSave)))
	mux.Handle("PATCH /api/admin/pic/{id}", region(http.HandlerFunc(h.picSave)))
	mux.Handle("DELETE /api/admin/pic/{id}", region(http.HandlerFunc(h.picDelete)))
	mux.Handle("GET /api/admin/siswa", panel(http.HandlerFunc(h.studentList)))
	mux.Handle("GET /api/admin/siswa/ekspor", panel(http.HandlerFunc(h.studentExport))) // cakupan dicek di handler
	// Tambah siswa (satuan dan impor): superdev, admin pusat, admin Branch di wilayahnya (rauf 2026-12-01), guru di sekolahnya (rauf 2026-12-03); daftar mandiri siswa tidak terpengaruh.
	mux.Handle("POST /api/admin/siswa", students(http.HandlerFunc(h.studentSave)))
	mux.Handle("PATCH /api/admin/siswa/{id}", panel(http.HandlerFunc(h.studentSave)))
	mux.Handle("POST /api/admin/siswa/{id}/nomor", panel(http.HandlerFunc(h.studentPhone)))
	mux.Handle("POST /api/admin/siswa/impor", students(http.HandlerFunc(h.studentImport)))
}

// maxSchools: batas daftar ringkas untuk pilihan di form.
// shortcut: seluruh daftar dikirim sekaligus; ganti dengan pencarian di server bila sekolah mencapai ribuan.
const maxSchools = 5000

// schoolList punya dua bentuk. Tanpa ?page: daftar ringkas SEMUA sekolah (untuk pilihan di form), tanpa PIC.
// Dengan ?page: {items,total,page,size} untuk tabel Master Sekolah, PIC ikut dimuat (tidak untuk guru).
// Saringan: q (nama atau awalan NPSN), level, ownership, size (maks 50).
func (h *handler) schoolList(w http.ResponseWriter, r *http.Request) {
	scope := h.scope(r)
	v := r.URL.Query()
	paged := v.Has("page")
	page, _ := strconv.Atoi(v.Get("page"))
	size, _ := strconv.Atoi(v.Get("size"))
	page = max(page, 1)
	if size < 1 || size > 50 {
		size = 20
	}
	limit, offset := maxSchools, 0
	if paged {
		limit, offset = size, (page-1)*size
	}
	where := `WHERE ($1 = '' OR s.name ILIKE '%'||$1||'%' OR s.npsn LIKE $1||'%')
		AND ($2 = '' OR s.education_level = $2) AND ($3 = '' OR s.ownership = $3) AND ` + filter("s.id_school", 4)
	args := append([]any{strings.TrimSpace(v.Get("q")), v.Get("level"), v.Get("ownership")}, scope.args()...)
	rows, err := h.db.Query(r.Context(), `SELECT s.id_school, s.npsn, s.name, s.education_level, s.address, s.ownership, s.id_city, c.name
		FROM m_schools s JOIN m_cities c USING (id_city) `+where+` ORDER BY s.name, s.id_school LIMIT $8 OFFSET $9`, append(args, limit, offset)...)
	if err != nil {
		dbErr(w, err, "")
		return
	}
	out, byID, ids := []*school{}, map[int64]*school{}, []int64{}
	for rows.Next() {
		s := &school{PICs: []pic{}}
		if err := rows.Scan(&s.ID, &s.NPSN, &s.Name, &s.EducationLevel, &s.Address, &s.Ownership, &s.CityID, &s.CityName); err != nil {
			rows.Close()
			dbErr(w, err, "")
			return
		}
		out, byID[s.ID], ids = append(out, s), s, append(ids, s.ID)
	}
	rows.Close()
	if !paged {
		writeJSON(w, http.StatusOK, out)
		return
	}
	var total int
	if err := h.db.QueryRow(r.Context(), `SELECT count(*) FROM m_schools s `+where, args...).Scan(&total); err != nil {
		dbErr(w, err, "")
		return
	}
	if scope.All || scope.Regional() { // guru tidak melihat PIC
		prows, err := h.db.Query(r.Context(), `SELECT id_school, id_pic, name, email, phone, document_role FROM m_school_pics WHERE id_school = ANY($1) ORDER BY id_pic`, ids)
		if err != nil {
			dbErr(w, err, "")
			return
		}
		defer prows.Close()
		for prows.Next() {
			var sid int64
			var p pic
			if err := prows.Scan(&sid, &p.ID, &p.Name, &p.Email, &p.Phone, &p.DocumentRole); err != nil {
				dbErr(w, err, "")
				return
			}
			byID[sid].PICs = append(byID[sid].PICs, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": total, "page": page, "size": size})
}

func (h *handler) schoolSave(w http.ResponseWriter, r *http.Request) {
	var in school
	if !readJSON(w, r, &in) {
		return
	}
	in.NPSN, in.Name, in.Address = strings.TrimSpace(in.NPSN), strings.TrimSpace(in.Name), strings.TrimSpace(in.Address)
	switch {
	case !npsnRe.MatchString(in.NPSN):
		writeErr(w, http.StatusBadRequest, "NPSN harus 8 angka")
	case in.Name == "" || len([]rune(in.Name)) > 150:
		writeErr(w, http.StatusBadRequest, "Isi nama sekolah (maks 150 karakter)")
	case !map[string]bool{"SD": true, "SMP": true, "SMA": true, "SMK": true}[in.EducationLevel]:
		writeErr(w, http.StatusBadRequest, "Pilih jenjang SD, SMP, SMA, atau SMK")
	case in.CityID == 0:
		writeErr(w, http.StatusBadRequest, "Pilih kota")
	case in.Ownership != "" && in.Ownership != "Negeri" && in.Ownership != "Swasta":
		writeErr(w, http.StatusBadRequest, "Status sekolah harus Negeri atau Swasta")
	case len([]rune(in.Address)) > 300:
		writeErr(w, http.StatusBadRequest, "Alamat maks 300 karakter")
	default:
		var err error
		scope := h.scope(r)
		if !scope.All && !h.schoolWritable(w, r, scope, r.PathValue("id"), in.CityID) {
			return
		}
		if id := r.PathValue("id"); id == "" {
			err = h.db.QueryRow(r.Context(), `INSERT INTO m_schools (npsn, name, education_level, id_city, address, ownership) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id_school`,
				in.NPSN, in.Name, in.EducationLevel, in.CityID, in.Address, in.Ownership).Scan(&in.ID)
		} else {
			in.ID, _ = strconv.ParseInt(id, 10, 64)
			var tag pgconn.CommandTag
			tag, err = h.db.Exec(r.Context(), `UPDATE m_schools SET npsn=$1, name=$2, education_level=$3, id_city=$4, address=$5, ownership=$7 WHERE id_school=$6
				AND ($8::bool OR id_city=$4) AND `+filter("id_school", 8),
				append([]any{in.NPSN, in.Name, in.EducationLevel, in.CityID, in.Address, in.ID, in.Ownership}, scope.args()...)...)
			if err == nil && tag.RowsAffected() == 0 {
				writeErr(w, http.StatusNotFound, "tidak ditemukan")
				return
			}
		}
		if dbErr(w, err, "NPSN sudah dipakai sekolah lain") {
			return
		}
		platform.AuditNote(r.Context(), fmt.Sprintf("sekolah=%d", in.ID))
		writeJSON(w, http.StatusOK, map[string]int64{"id": in.ID})
	}
}

// schoolWritable: aturan admin wilayah untuk sekolah. Buat baru: kotanya harus di wilayahnya. Ubah: sekolahnya di
// wilayahnya (selain itu 404) dan kotanya tidak boleh berganti (memindahkan hanya admin pusat). false = sudah dijawab.
func (h *handler) schoolWritable(w http.ResponseWriter, r *http.Request, s Scope, idPath string, cityID int64) bool {
	if idPath == "" {
		ok, err := cityAllowed(r.Context(), h.db, s, cityID)
		if dbErr(w, err, "") {
			return false
		}
		if !ok {
			writeErr(w, http.StatusForbidden, "Pilih kota di wilayah Anda")
		}
		return ok
	}
	id, _ := strconv.ParseInt(idPath, 10, 64)
	var current int64
	err := h.db.QueryRow(r.Context(), `SELECT s.id_city FROM m_schools s WHERE s.id_school=$1 AND `+filter("s.id_school", 2),
		append([]any{id}, s.args()...)...).Scan(&current)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
	case err != nil:
		dbErr(w, err, "")
	case current != cityID:
		writeErr(w, http.StatusForbidden, "Memindahkan sekolah ke kota lain hanya bisa dilakukan admin pusat")
	default:
		return true
	}
	return false
}

// outside: true (dan sudah dijawab) bila sekolah di luar cakupan atau tidak ada.
func (h *handler) outside(w http.ResponseWriter, r *http.Request, schoolID int64) bool {
	ok, err := Allowed(r.Context(), h.db, h.scope(r), schoolID)
	if dbErr(w, err, "") {
		return true
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
	}
	return !ok
}

func (h *handler) schoolDelete(w http.ResponseWriter, r *http.Request) {
	h.deleteByID(w, r, "DELETE FROM m_schools WHERE id_school=$1 AND "+filter("id_school", 2), h.scope(r).args()...)
}

func (h *handler) picDelete(w http.ResponseWriter, r *http.Request) {
	h.deleteByID(w, r, "DELETE FROM m_school_pics WHERE id_pic=$1 AND "+filter("id_school", 2), h.scope(r).args()...)
}

func (h *handler) deleteByID(w http.ResponseWriter, r *http.Request, sql string, extra ...any) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	tag, err := h.db.Exec(r.Context(), sql, append([]any{id}, extra...)...)
	if dbErr(w, err, "") {
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// picSave: POST /sekolah/{id}/pic (tambah) atau PATCH /pic/{id} (ubah).
func (h *handler) picSave(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	var in pic
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Email, in.Phone, in.DocumentRole = strings.TrimSpace(in.Name), strings.TrimSpace(in.Email), strings.TrimSpace(in.Phone), strings.TrimSpace(in.DocumentRole)
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 100:
		writeErr(w, http.StatusBadRequest, "Isi nama PIC (maks 100 karakter)")
	case in.Phone == "" || len(in.Phone) > 20:
		writeErr(w, http.StatusBadRequest, "Isi nomor telepon (maks 20 karakter)")
	case in.Email != "" && (len(in.Email) > 100 || !strings.Contains(in.Email, "@")):
		writeErr(w, http.StatusBadRequest, "Email tidak valid")
	case len([]rune(in.DocumentRole)) > 100:
		writeErr(w, http.StatusBadRequest, "Peran dokumen maks 100 karakter")
	default:
		if r.Method == http.MethodPost {
			if h.outside(w, r, id) {
				return
			}
			err = h.db.QueryRow(r.Context(), `INSERT INTO m_school_pics (id_school, name, email, phone, document_role) VALUES ($1,$2,$3,$4,$5) RETURNING id_pic`, id, in.Name, in.Email, in.Phone, in.DocumentRole).Scan(&in.ID)
			if dbErr(w, err, "") {
				return
			}
			platform.AuditNote(r.Context(), fmt.Sprintf("pic=%d", in.ID))
			writeJSON(w, http.StatusCreated, map[string]int64{"id": in.ID})
			return
		}
		tag, err := h.db.Exec(r.Context(), `UPDATE m_school_pics SET name=$1, email=$2, phone=$3, document_role=$4 WHERE id_pic=$5 AND `+filter("id_school", 6),
			append([]any{in.Name, in.Email, in.Phone, in.DocumentRole, id}, h.scope(r).args()...)...)
		if dbErr(w, err, "") {
			return
		}
		if tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, in any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if json.NewDecoder(r.Body).Decode(in) != nil {
		writeErr(w, http.StatusBadRequest, "body tidak valid")
		return false
	}
	return true
}

// dbErr: 23505 = NPSN ganda, 23503 = kota/sekolah induk tidak ada.
func dbErr(w http.ResponseWriter, err error, dupMsg string) bool {
	if err == nil {
		return false
	}
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe) && pe.Code == "23505":
		writeErr(w, http.StatusConflict, dupMsg)
	case errors.As(err, &pe) && pe.Code == "23503":
		writeErr(w, http.StatusConflict, "kota/sekolah tidak ada atau masih dipakai data lain")
	default:
		slog.Error("simpan data sekolah/siswa gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
	return true
}
