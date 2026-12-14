package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/lazkerz/juara-kelas/backend/internal/school"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9._-]{3,45}$`) // 45: akun admin sekolah memakai nama sekolah (rauf 2026-12-09)

// managed: peran akun yang boleh dibuat, dilihat, dan dikelola oleh tiap peran. Peran di luar daftar tidak mengelola siapa pun;
// hanya superdev yang melihat/membuat akun superdev. Akun sendiri diatur lewat /me.
var managed = map[string][]string{
	"superdev": {"superdev", "admin", "admin_branch", "admin_cluster", "guru"},
	"admin":    {"admin_branch", "admin_cluster", "guru"},
	// admin wilayah: guru (sekolahnya di wilayahnya) dan, untuk admin Branch, admin Cluster di branch-nya (diperiksa lagi lewat school.Scope)
	"admin_branch":  {"admin_cluster", "guru"},
	"admin_cluster": {"guru"},
}

func canManage(viewer, target string) bool { return slices.Contains(managed[viewer], target) }

const (
	msgPilihSekolah = "Pilih sekolah untuk akun guru"
	msgPilihBranch  = "Pilih branch untuk akun Admin Branch"
	msgPilihCluster = "Pilih cluster untuk akun Admin Cluster"
)

// scopeIDs: hanya id yang sesuai perannya yang disimpan; isian lain diabaikan.
func scopeIDs(role string, school, branch, cluster *int64) (*int64, *int64, *int64) {
	if role != "guru" {
		school = nil
	}
	if role != "admin_branch" {
		branch = nil
	}
	if role != "admin_cluster" {
		cluster = nil
	}
	return school, branch, cluster
}

// accountErr menjawab galat simpan akun: pelanggaran aturan DB jadi pesan yang bisa ditindaklanjuti, sisanya dicatat.
func accountErr(w http.ResponseWriter, err error) {
	var pe *pgconn.PgError
	errors.As(err, &pe)
	switch {
	case pe != nil && pe.Code == "23505":
		writeErr(w, http.StatusConflict, "Nama pengguna sudah dipakai")
	case pe != nil && pe.Code == "23503":
		writeErr(w, http.StatusBadRequest, "Sekolah atau wilayah tidak ditemukan. Muat ulang halaman lalu pilih lagi.")
	case pe != nil && pe.ConstraintName == "m_admins_guru_school_check":
		writeErr(w, http.StatusBadRequest, msgPilihSekolah)
	case pe != nil && pe.ConstraintName == "m_admins_branch_check":
		writeErr(w, http.StatusBadRequest, msgPilihBranch)
	case pe != nil && pe.ConstraintName == "m_admins_cluster_check":
		writeErr(w, http.StatusBadRequest, msgPilihCluster)
	default:
		slog.Error("simpan akun panel gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
}

func current(r *http.Request) admin { return r.Context().Value(ctxKey{}).(admin) }

func (s *Service) accountRoutes(mux *http.ServeMux) {
	mux.Handle("PATCH /api/admin/me", s.requireLogin(http.HandlerFunc(s.updateMe)))
	mux.Handle("POST /api/admin/me/password", s.requireLogin(http.HandlerFunc(s.changeMyPassword)))
	// admin pusat ke atas dan admin wilayah; akun mana yang boleh disentuh ditentukan canManage + cakupan di tiap handler.
	mux.Handle("GET /api/admin/users", s.RequireRegion(http.HandlerFunc(s.listUsers)))
	mux.Handle("POST /api/admin/users", s.RequireRegion(http.HandlerFunc(s.createUser)))
	mux.Handle("PATCH /api/admin/users/{id}", s.RequireRegion(http.HandlerFunc(s.updateUser)))
	mux.Handle("POST /api/admin/users/{id}/password", s.RequireRegion(http.HandlerFunc(s.resetPassword)))
	mux.Handle("DELETE /api/admin/users/{id}", s.RequireRegion(http.HandlerFunc(s.deleteUser)))
}

func readJSON(w http.ResponseWriter, r *http.Request, in any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if json.NewDecoder(r.Body).Decode(in) != nil {
		writeErr(w, http.StatusBadRequest, "body tidak valid")
		return false
	}
	return true
}

func validName(n string) bool { return len([]rune(n)) <= 100 }

func validPassword(p string) bool { return len(p) >= 8 && len(p) <= 128 }

// revoke mencabut semua sesi satu akun, kecuali sesi dengan kunci `keep`.
func (s *Service) revoke(ctx context.Context, id int64, keep string) {
	k := userSessKey(id)
	ms, _ := s.rdb.SMembers(ctx, k).Result()
	for _, m := range ms {
		if m != keep {
			s.rdb.Del(ctx, m)
			s.rdb.SRem(ctx, k, m)
		}
	}
}

func (s *Service) updateMe(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validName(in.Name) {
		writeErr(w, http.StatusBadRequest, "Nama maks 100 karakter")
		return
	}
	a := current(r)
	if _, err := s.db.Exec(r.Context(), `UPDATE m_admins SET name=$1 WHERE id_admin=$2`, in.Name, a.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	a.Name = in.Name
	writeJSON(w, http.StatusOK, a)
}

func (s *Service) changeMyPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	a := current(r)
	failKey := "adminfail:" + a.Username // hitungan salah password lama (terpisah dari pembatas login)
	if n, _ := s.rdb.Get(r.Context(), failKey).Int(); n >= maxFailures {
		writeErr(w, http.StatusTooManyRequests, "terlalu banyak percobaan, coba lagi nanti")
		return
	}
	var hash string
	if err := s.db.QueryRow(r.Context(), `SELECT password_hash FROM m_admins WHERE id_admin=$1`, a.ID).Scan(&hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if !verifyPassword(in.CurrentPassword, hash) {
		if s.rdb.Incr(r.Context(), failKey).Val() == 1 {
			s.rdb.Expire(r.Context(), failKey, failWindow)
		}
		writeErr(w, http.StatusBadRequest, "Kata sandi saat ini salah")
		return
	}
	if !validPassword(in.NewPassword) || in.NewPassword == in.CurrentPassword {
		writeErr(w, http.StatusBadRequest, "Kata sandi baru 8-128 karakter dan harus berbeda dari yang lama")
		return
	}
	newHash, err := HashPassword(in.NewPassword)
	if err == nil {
		_, err = s.db.Exec(r.Context(), `UPDATE m_admins SET password_hash=$1, must_change_password=false WHERE id_admin=$2`, newHash, a.ID)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	keep := ""
	if c, err := r.Cookie(cookieName); err == nil {
		keep = sessKey(c.Value)
	}
	s.revoke(r.Context(), a.ID, keep) // perangkat lain harus login ulang
	w.WriteHeader(http.StatusNoContent)
}

type userRow struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	SchoolID  *int64    `json:"school_id"`
	BranchID  *int64    `json:"branch_id"`
	ClusterID *int64    `json:"cluster_id"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// listUsers: akun yang boleh dikelola pelaku + dirinya sendiri.
func (s *Service) listUsers(w http.ResponseWriter, r *http.Request) {
	v := current(r)
	scope := SchoolScope(r)
	var schools, clusters []int64
	if !scope.All {
		var err error
		if schools, err = school.SchoolIDs(r.Context(), s.db, scope); err == nil {
			clusters, err = school.ClusterIDs(r.Context(), s.db, scope)
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
	}
	rows, err := s.db.Query(r.Context(), `SELECT id_admin, username, name, role, id_school, id_branch, id_cluster, is_active, created_at FROM m_admins
		WHERE (role = ANY($1) AND ($3::bool OR id_school = ANY($4) OR id_cluster = ANY($5))) OR id_admin = $2
		ORDER BY CASE role WHEN 'superdev' THEN 0 WHEN 'admin' THEN 1 WHEN 'admin_branch' THEN 2 WHEN 'admin_cluster' THEN 3 ELSE 4 END, username`, managed[v.Role], v.ID, scope.All, schools, clusters)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	out := []userRow{}
	for rows.Next() {
		var u userRow
		if rows.Scan(&u.ID, &u.Username, &u.Name, &u.Role, &u.SchoolID, &u.BranchID, &u.ClusterID, &u.IsActive, &u.CreatedAt) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out = append(out, u)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username, Name, Role, Password string
		SchoolID                       *int64 `json:"school_id"`
		BranchID                       *int64 `json:"branch_id"`
		ClusterID                      *int64 `json:"cluster_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.SchoolID, in.BranchID, in.ClusterID = scopeIDs(in.Role, in.SchoolID, in.BranchID, in.ClusterID)
	in.Username, in.Name = strings.ToLower(strings.TrimSpace(in.Username)), strings.TrimSpace(in.Name)
	switch {
	case !usernameRe.MatchString(in.Username):
		writeErr(w, http.StatusBadRequest, "Nama pengguna 3-45 karakter: huruf kecil, angka, titik, strip, garis bawah")
	case !validName(in.Name):
		writeErr(w, http.StatusBadRequest, "Nama maks 100 karakter")
	case !canManage(current(r).Role, in.Role):
		writeErr(w, http.StatusForbidden, "tidak boleh membuat peran ini")
	case in.Role == "guru" && in.SchoolID == nil:
		writeErr(w, http.StatusBadRequest, msgPilihSekolah)
	case in.Role == "admin_branch" && in.BranchID == nil:
		writeErr(w, http.StatusBadRequest, msgPilihBranch)
	case in.Role == "admin_cluster" && in.ClusterID == nil:
		writeErr(w, http.StatusBadRequest, msgPilihCluster)
	case !validPassword(in.Password):
		writeErr(w, http.StatusBadRequest, "Kata sandi 8-128 karakter")
	default:
		if in.SchoolID != nil && !s.schoolInScope(w, r, *in.SchoolID) || in.ClusterID != nil && !s.clusterInScope(w, r, *in.ClusterID) {
			return
		}
		hash, err := HashPassword(in.Password)
		var id int64
		if err == nil {
			err = s.db.QueryRow(r.Context(), `INSERT INTO m_admins (username, name, role, password_hash, id_school, id_branch, id_cluster, must_change_password) VALUES ($1,$2,$3,$4,$5,$6,$7,$3='guru') RETURNING id_admin`,
				in.Username, in.Name, in.Role, hash, in.SchoolID, in.BranchID, in.ClusterID).Scan(&id)
		}
		if err != nil {
			accountErr(w, err)
			return
		}
		platform.AuditNote(r.Context(), fmt.Sprintf("akun=%d peran=%s%s", id, in.Role, scopeNote(in.SchoolID, in.BranchID, in.ClusterID)))
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

// target memuat akun yang dikelola. Akun yang tak boleh dikelola dijawab 404 (tidak membocorkan keberadaannya);
// akun sendiri ditolak: pakai /me supaya tidak mengunci diri.
func (s *Service) target(w http.ResponseWriter, r *http.Request) (id int64, role string, ok bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return 0, "", false
	}
	v := current(r)
	if id == v.ID {
		writeErr(w, http.StatusBadRequest, "Akun sendiri diatur lewat halaman Akun saya")
		return 0, "", false
	}
	var schoolID, clusterID *int64
	err = s.db.QueryRow(r.Context(), `SELECT role, id_school, id_cluster FROM m_admins WHERE id_admin=$1`, id).Scan(&role, &schoolID, &clusterID)
	if scope := SchoolScope(r); err == nil && !scope.All {
		// admin wilayah: akun di luar wilayahnya dijawab sama dengan yang tidak ada
		inside := false
		if schoolID != nil {
			inside, err = school.Allowed(r.Context(), s.db, scope, *schoolID)
		} else if clusterID != nil {
			inside, err = school.ClusterAllowed(r.Context(), s.db, scope, *clusterID)
		}
		if err == nil && !inside {
			err = pgx.ErrNoRows
		}
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows) || err == nil && !canManage(v.Role, role):
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "gagal")
	default:
		return id, role, true
	}
	return 0, "", false
}

// schoolInScope: sekolah di isian akun harus dalam cakupan pelaku. Pusat tidak diperiksa di sini (DB menolak id yang tidak ada).
func (s *Service) schoolInScope(w http.ResponseWriter, r *http.Request, id int64) bool {
	scope := SchoolScope(r)
	if scope.All {
		return true
	}
	ok, err := school.Allowed(r.Context(), s.db, scope, id)
	switch {
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "gagal")
	case !ok:
		writeErr(w, http.StatusForbidden, "Pilih sekolah di wilayah Anda")
	}
	return ok && err == nil
}

// clusterInScope: cluster di isian akun harus dalam cakupan pelaku (admin Branch: cluster di branch-nya). Pusat tidak diperiksa di sini.
func (s *Service) clusterInScope(w http.ResponseWriter, r *http.Request, id int64) bool {
	ok, err := school.ClusterAllowed(r.Context(), s.db, SchoolScope(r), id)
	switch {
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "gagal")
	case !ok:
		writeErr(w, http.StatusForbidden, "Pilih cluster di wilayah Anda")
	}
	return ok && err == nil
}

// scopeNote: keterangan cakupan untuk jejak audit.
func scopeNote(school, branch, cluster *int64) (out string) {
	for _, x := range []struct {
		label string
		id    *int64
	}{{"sekolah", school}, {"branch", branch}, {"cluster", cluster}} {
		if x.id != nil {
			out += fmt.Sprintf(" %s=%d", x.label, *x.id)
		}
	}
	return out
}

// lastSuperdev: true bila `id` adalah satu-satunya superdev aktif (tidak boleh dihapus/diturunkan/dinonaktifkan).
func (s *Service) lastSuperdev(ctx context.Context, id int64, role string) bool {
	if role != "superdev" {
		return false
	}
	var n int
	s.db.QueryRow(ctx, `SELECT count(*) FROM m_admins WHERE role='superdev' AND is_active AND id_admin<>$1`, id).Scan(&n)
	return n == 0
}

func (s *Service) updateUser(w http.ResponseWriter, r *http.Request) {
	id, role, ok := s.target(w, r)
	if !ok {
		return
	}
	var in struct {
		Name      *string `json:"name"`
		Role      *string `json:"role"`
		IsActive  *bool   `json:"is_active"`
		SchoolID  *int64  `json:"school_id"`
		BranchID  *int64  `json:"branch_id"`
		ClusterID *int64  `json:"cluster_id"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		in.Name = &n
	}
	switch {
	case in.Name != nil && !validName(*in.Name):
		writeErr(w, http.StatusBadRequest, "Nama maks 100 karakter")
	case in.Role != nil && !canManage(current(r).Role, *in.Role):
		writeErr(w, http.StatusForbidden, "tidak boleh memberi peran ini")
	case s.lastSuperdev(r.Context(), id, role) && (in.IsActive != nil && !*in.IsActive || in.Role != nil && *in.Role != "superdev"):
		writeErr(w, http.StatusConflict, "Superdev terakhir tidak boleh diturunkan atau dinonaktifkan")
	default:
		if in.SchoolID != nil && !s.schoolInScope(w, r, *in.SchoolID) || in.ClusterID != nil && !s.clusterInScope(w, r, *in.ClusterID) {
			return
		}
		// sekolah/branch/cluster hanya melekat selama perannya cocok; berganti peran otomatis melepasnya.
		if _, err := s.db.Exec(r.Context(), `UPDATE m_admins SET name=COALESCE($2,name), role=COALESCE($3,role), is_active=COALESCE($4,is_active),
			id_school  = CASE WHEN COALESCE($3,role) = 'guru'          THEN COALESCE($5,id_school)  END,
			id_branch  = CASE WHEN COALESCE($3,role) = 'admin_branch'  THEN COALESCE($6,id_branch)  END,
			id_cluster = CASE WHEN COALESCE($3,role) = 'admin_cluster' THEN COALESCE($7,id_cluster) END
			WHERE id_admin=$1`, id, in.Name, in.Role, in.IsActive, in.SchoolID, in.BranchID, in.ClusterID); err != nil {
			accountErr(w, err)
			return
		}
		var ubah []string // hanya perubahan hak akses; nama tidak dicatat
		if in.Role != nil {
			ubah = append(ubah, "peran="+*in.Role)
		}
		if in.IsActive != nil {
			ubah = append(ubah, fmt.Sprintf("aktif=%t", *in.IsActive))
		}
		platform.AuditNote(r.Context(), strings.TrimSpace(strings.Join(ubah, " ")+scopeNote(in.SchoolID, in.BranchID, in.ClusterID)))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, _, ok := s.target(w, r)
	if !ok {
		return
	}
	var in struct {
		NewPassword string `json:"new_password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !validPassword(in.NewPassword) {
		writeErr(w, http.StatusBadRequest, "Kata sandi 8-128 karakter")
		return
	}
	hash, err := HashPassword(in.NewPassword)
	if err == nil {
		_, err = s.db.Exec(r.Context(), `UPDATE m_admins SET password_hash=$1, must_change_password=(role='guru') WHERE id_admin=$2`, hash, id)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	s.revoke(r.Context(), id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, role, ok := s.target(w, r)
	if !ok {
		return
	}
	if s.lastSuperdev(r.Context(), id, role) {
		writeErr(w, http.StatusConflict, "Superdev terakhir tidak boleh dihapus")
		return
	}
	if _, err := s.db.Exec(r.Context(), `DELETE FROM m_admins WHERE id_admin=$1`, id); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	s.revoke(r.Context(), id, "")
	w.WriteHeader(http.StatusNoContent)
}

// RequireRoles: hanya peran yang disebut eksplisit yang lolos (daftar izin, BUKAN perbandingan urutan hierarki seperti requireRole):
// peran baru di atas superdev tidak otomatis ikut, dan peran tak dikenal ditolak 403.
func (s *Service) RequireRoles(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return s.requireLogin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(roles, current(r).Role) {
				writeErr(w, http.StatusForbidden, "tidak punya akses")
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}

// AdminID: id akun admin yang sedang login (untuk jejak audit); hanya valid di belakang RequireAdmin/RequireRoles.
func AdminID(r *http.Request) int64 { return current(r).ID }

// AdminSchool: sekolah akun guru yang sedang login; 0 untuk peran lain.
func AdminSchool(r *http.Request) int64 {
	if id := current(r).SchoolID; id != nil {
		return *id
	}
	return 0
}

// SchoolScope: cakupan sekolah akun yang login. Peran tak dikenal, atau peran terikat tanpa id, mendapat cakupan kosong.
func SchoolScope(r *http.Request) school.Scope { return schoolScope(current(r)) }

func schoolScope(a admin) school.Scope {
	id := func(p *int64) int64 {
		if p == nil || *p < 0 {
			return 0
		}
		return *p
	}
	switch a.Role {
	case "admin", "superdev":
		return school.Scope{All: true}
	case "guru":
		return school.Scope{SchoolID: id(a.SchoolID)}
	case "admin_branch":
		return school.Scope{BranchID: id(a.BranchID)}
	case "admin_cluster":
		return school.Scope{ClusterID: id(a.ClusterID)}
	}
	return school.Scope{}
}

// RequireRegion: pusat + admin wilayah. HANYA untuk rute yang membatasi diri dengan SchoolScope.
func (s *Service) RequireRegion(next http.Handler) http.Handler {
	return s.RequireRoles("admin", "superdev", "admin_branch", "admin_cluster")(next)
}

// RequireRegionPanel: RequireRegion + guru. HANYA untuk rute yang membatasi diri dengan SchoolScope.
func (s *Service) RequireRegionPanel(next http.Handler) http.Handler {
	return s.RequireRoles("admin", "superdev", "admin_branch", "admin_cluster", "guru")(next)
}

// AdminRole: peran akun panel yang sedang login (admin|superdev|admin_branch|admin_cluster|guru); hanya valid di belakang RequireAdmin/RequireRoles.
func AdminRole(r *http.Request) string { return current(r).Role }
