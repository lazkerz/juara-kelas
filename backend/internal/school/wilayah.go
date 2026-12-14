// Package school: master wilayah (Area > Region > Branch > Cluster > City), sekolah, siswa.
// Region disimpan di m_territories dan kunci API-nya tetap "territories" (nama lama sebelum ada Area).
package school

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Urutan = kedalaman. Nama tabel/kolom di sini konstan (bukan input user), aman dirangkai ke SQL.
var levels = []struct{ name, table, id, parent string }{
	{"areas", "m_areas", "id_area", ""},
	{"territories", "m_territories", "id_territory", "id_area"},
	{"branches", "m_branches", "id_branch", "id_territory"},
	{"clusters", "m_clusters", "id_cluster", "id_branch"},
	{"cities", "m_cities", "id_city", "id_cluster"},
}

type node struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Children []*node `json:"children"`
}

// Guards: penjaga peran dari modul auth.
type Guards struct {
	Staff       func(http.Handler) http.Handler // admin pusat ke atas
	Region      func(http.Handler) http.Handler // + admin Branch/Cluster; HANYA untuk rute yang membatasi diri dengan Scope
	RegionPanel func(http.Handler) http.Handler // + guru; HANYA untuk rute yang membatasi diri dengan Scope
	Dev         func(http.Handler) http.Handler // superdev: mengubah wilayah
	Students    func(http.Handler) http.Handler // superdev, admin pusat, admin Branch: menambah siswa (cakupan diperiksa di handler)
	// Activated: dari id siswa, yang sudah mengaktifkan akun sendiri (WhatsApp terverifikasi). Milik modul auth; nil = tidak ada yang dilewati.
	Activated func(ctx context.Context, ids []int64) (map[int64]bool, error)
	// SetPasswords: pasang password sementara hasil impor (id siswa -> password). Milik modul auth.
	SetPasswords func(r *http.Request, pw map[int64]string) error
}

// Routes memasang endpoint panel. scope = cakupan akun yang login (auth.SchoolScope).
func Routes(mux *http.ServeMux, db *pgxpool.Pool, g Guards, scope func(*http.Request) Scope) {
	h := &handler{db: db, scope: scope, activated: g.Activated, setPasswords: g.SetPasswords}
	dev := g.Dev
	mux.Handle("GET /api/admin/wilayah", g.Region(http.HandlerFunc(h.tree))) // admin wilayah hanya melihat jalurnya; dipakai form Sekolah
	mux.Handle("POST /api/admin/wilayah/{level}", dev(http.HandlerFunc(h.create)))
	mux.Handle("PATCH /api/admin/wilayah/{level}/{id}", dev(http.HandlerFunc(h.rename)))
	mux.Handle("DELETE /api/admin/wilayah/{level}/{id}", dev(http.HandlerFunc(h.remove)))
	h.sekolahRoutes(mux, g)
}

type handler struct {
	db           *pgxpool.Pool
	scope        func(*http.Request) Scope // nil pada rute siswa
	activated    func(ctx context.Context, ids []int64) (map[int64]bool, error)
	setPasswords func(r *http.Request, pw map[int64]string) error
}

func (h *handler) tree(w http.ResponseWriter, r *http.Request) {
	roots := []*node{}
	var prev map[int64]*node
	for i, l := range levels {
		cols := l.id + ", name"
		if l.parent != "" {
			cols += ", " + l.parent
		}
		rows, err := h.db.Query(r.Context(), "SELECT "+cols+" FROM "+l.table+" ORDER BY name")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		cur := map[int64]*node{}
		for rows.Next() {
			n := &node{Children: []*node{}}
			var pid int64
			args := []any{&n.ID, &n.Name}
			if i > 0 {
				args = append(args, &pid)
			}
			if rows.Scan(args...) != nil {
				rows.Close()
				writeErr(w, http.StatusInternalServerError, "gagal")
				return
			}
			cur[n.ID] = n
			if i == 0 {
				roots = append(roots, n)
			} else if p := prev[pid]; p != nil {
				p.Children = append(p.Children, n)
			}
		}
		rows.Close()
		prev = cur
	}
	if s := h.scope(r); !s.All {
		roots = pruneTree(roots, 0, s)
	}
	writeJSON(w, http.StatusOK, roots)
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	i, ok := levelIndex(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "level tidak dikenal")
		return
	}
	var in struct {
		Name     string `json:"name"`
		ParentID int64  `json:"parent_id"`
	}
	name, ok := decode(w, r, &in, &in.Name)
	if !ok {
		return
	}
	l := levels[i]
	var id int64
	var err error
	if l.parent == "" {
		err = h.db.QueryRow(r.Context(), "INSERT INTO "+l.table+" (name) VALUES ($1) RETURNING "+l.id, name).Scan(&id)
	} else {
		err = h.db.QueryRow(r.Context(), "INSERT INTO "+l.table+" ("+l.parent+", name) VALUES ($1, $2) RETURNING "+l.id, in.ParentID, name).Scan(&id)
	}
	if failed(w, err) {
		return
	}
	platform.AuditNote(r.Context(), fmt.Sprintf("%s=%d", l.name, id))
	writeJSON(w, http.StatusCreated, node{ID: id, Name: name, Children: []*node{}})
}

func (h *handler) rename(w http.ResponseWriter, r *http.Request) {
	i, ok := levelIndex(r)
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !ok || idErr != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	var in struct{ Name string }
	name, ok := decode(w, r, &in, &in.Name)
	if !ok {
		return
	}
	l := levels[i]
	tag, err := h.db.Exec(r.Context(), "UPDATE "+l.table+" SET name=$1 WHERE "+l.id+"=$2", name, id)
	if failed(w, err) {
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) remove(w http.ResponseWriter, r *http.Request) {
	i, ok := levelIndex(r)
	id, idErr := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !ok || idErr != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	l := levels[i]
	tag, err := h.db.Exec(r.Context(), "DELETE FROM "+l.table+" WHERE "+l.id+"=$1", id)
	if failed(w, err) {
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func levelIndex(r *http.Request) (int, bool) {
	for i, l := range levels {
		if l.name == r.PathValue("level") {
			return i, true
		}
	}
	return 0, false
}

// decode membaca JSON body (maks 16 KB) dan mengembalikan nama yang sudah dipangkas, 1-100 karakter.
func decode(w http.ResponseWriter, r *http.Request, in any, nameField *string) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if json.NewDecoder(r.Body).Decode(in) != nil {
		writeErr(w, http.StatusBadRequest, "body tidak valid")
		return "", false
	}
	name := strings.TrimSpace(*nameField)
	if n := len([]rune(name)); n < 1 || n > 100 {
		writeErr(w, http.StatusBadRequest, "nama wajib, 1-100 karakter")
		return "", false
	}
	return name, true
}

// failed menerjemahkan error DB ke respons; true bila err != nil.
func failed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe) && pe.Code == "23505":
		writeErr(w, http.StatusConflict, "nama sudah dipakai")
	case errors.As(err, &pe) && pe.Code == "23503":
		// induk tidak ada (tambah anak) atau induk masih punya anak (hapus).
		writeErr(w, http.StatusConflict, "induk tidak ada atau masih punya data di bawahnya")
	default:
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
