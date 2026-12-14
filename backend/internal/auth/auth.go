// Package auth: login admin (password ter-hash) dan sesi di Redis.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	cookieName  = "jk_admin"
	sessionTTL  = 8 * time.Hour
	maxFailures = 5
	failWindow  = 15 * time.Minute
)

// hash dummy: verifikasi tetap dijalankan bila username tidak ada (menyamarkan waktu respons).
var dummyHash, _ = HashPassword("dummy-password")

type Service struct {
	db            *pgxpool.Pool
	rdb           *redis.Client
	activeLevel   ActiveLevel
	OTP           OTPProvider // nil = Daftar mandiri dimatikan
	OTPMode       string      // "" | stub | otpid
	WebhookSecret string      // kosong = webhook OTP dimatikan
}

// ActiveLevel: jenjang siswa yang masih aktif, "" bila nonaktif atau tidak ada (data siswa milik modul school).
type ActiveLevel func(ctx context.Context, id int64) (string, error)

func New(db *pgxpool.Pool, rdb *redis.Client, activeLevel ActiveLevel) *Service {
	return &Service{db: db, rdb: rdb, activeLevel: activeLevel}
}

type admin struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	SchoolID   *int64 `json:"school_id"`            // hanya terisi untuk guru
	BranchID   *int64 `json:"branch_id"`            // hanya admin_branch
	ClusterID  *int64 `json:"cluster_id"`           // hanya admin_cluster
	MustChange bool   `json:"must_change_password"` // guru: wajib ganti password dulu
}

type ctxKey struct{}

func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/admin/login", s.login)
	mux.HandleFunc("POST /api/admin/logout", s.logout)
	mux.Handle("GET /api/admin/me", s.requireLogin(http.HandlerFunc(s.me)))
	s.accountRoutes(mux)
	s.studentRoutes(mux)
}

// RequireAdmin: rute panel umum. Daftar izin: guru dan peran tak dikenal ditolak 403, jadi rute untuk guru harus dibuka satu per satu.
func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return s.RequireRoles("admin", "superdev")(next)
}

// requireLogin menolak (401) request tanpa sesi akun panel yang valid, TANPA memeriksa peran.
func (s *Service) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := s.session(r)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "belum login")
			return
		}
		// hanya cek profil dan ganti password yang terbuka sampai password diganti
		if a.MustChange && r.URL.Path != "/api/admin/me" && r.URL.Path != "/api/admin/me/password" {
			writeErr(w, http.StatusForbidden, "Ganti kata sandi dulu")
			return
		}
		platform.SetAuditActor(r.Context(), a.ID, a.Role, a.Username)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	})
}

func (s *Service) session(r *http.Request) (admin, error) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return admin{}, err
	}
	v, err := s.rdb.Get(r.Context(), sessKey(c.Value)).Result()
	if err != nil {
		return admin{}, err
	}
	id, _, ok := strings.Cut(v, ":")
	n, err := strconv.ParseInt(id, 10, 64)
	if !ok || err != nil {
		return admin{}, errors.New("sesi rusak")
	}
	// Peran/status/hapus harus langsung berlaku, jadi data akun dibaca ulang dari DB (1 query terindeks per request).
	a := admin{ID: n}
	var active bool
	if err := s.db.QueryRow(r.Context(), `SELECT username, name, role, id_school, id_branch, id_cluster, is_active, must_change_password FROM m_admins WHERE id_admin=$1`, n).Scan(&a.Username, &a.Name, &a.Role, &a.SchoolID, &a.BranchID, &a.ClusterID, &active, &a.MustChange); err != nil || !active {
		return admin{}, errors.New("akun tidak aktif")
	}
	return a, nil
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Username == "" || in.Password == "" {
		writeErr(w, http.StatusBadRequest, "username dan password wajib")
		return
	}
	user := strings.ToLower(strings.TrimSpace(in.Username))
	ip := clientIP(r)
	// Percobaan dihitung di depan (aman dari serbuan paralel) dan dikembalikan bila berhasil; Redis mati = ditolak.
	// shortcut: penyerang dengan 4+ IP masih bisa mengunci satu akun 1 jam; 2FA/captcha bila itu terjadi.
	limits := []quota{
		{"adminlogin:ni:" + user + ":" + ip, maxFailures, failWindow},
		{"adminlogin:u:" + user, 20, time.Hour},
		{"adminlogin:ip:" + ip, 30, failWindow},
	}
	if !s.allow(w, r, "terlalu banyak percobaan, coba lagi nanti", limits...) {
		return
	}

	var a admin
	hash := dummyHash
	var active bool
	err := s.db.QueryRow(r.Context(), `SELECT id_admin, username, name, role, id_school, id_branch, id_cluster, is_active, password_hash, must_change_password FROM m_admins WHERE username=$1`, user).Scan(&a.ID, &a.Username, &a.Name, &a.Role, &a.SchoolID, &a.BranchID, &a.ClusterID, &active, &hash, &a.MustChange)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.refund(r.Context(), limits...)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if err == nil {
		// jejak audit: hanya akun yang memang ada; isian asing tidak disimpan (bisa saja password yang salah ketik di kolom nama)
		platform.SetAuditActor(r.Context(), a.ID, a.Role, a.Username)
	}
	if !verifyPassword(in.Password, hash) || err != nil || !active {
		writeErr(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	s.rdb.Del(r.Context(), limits[0].key)
	s.refund(r.Context(), limits[1:]...)

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	lama := s.rdb.SMembers(r.Context(), userSessKey(a.ID)).Val() // dicatat SEBELUM sesi baru ada: login serentak tidak saling mencabut
	if err := s.rdb.Set(r.Context(), sessKey(token), strconv.FormatInt(a.ID, 10)+":"+a.Username, sessionTTL).Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	s.rdb.SAdd(r.Context(), userSessKey(a.ID), sessKey(token)) // daftar sesi per akun, untuk dicabut saat password diganti
	s.rdb.Expire(r.Context(), userSessKey(a.ID), sessionTTL)
	s.cabut(r.Context(), userSessKey(a.ID), lama)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)})
	writeJSON(w, http.StatusOK, a)
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	if a, err := s.session(r); err == nil {
		platform.SetAuditActor(r.Context(), a.ID, a.Role, a.Username)
	}
	if c, err := r.Cookie(cookieName); err == nil {
		s.rdb.Del(r.Context(), sessKey(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, r.Context().Value(ctxKey{}).(admin))
}

// cabut: satu akun satu sesi. Sesi `lama` (daftar sebelum login ini) dicabut, jadi login baru menggantikan yang lama (perangkat lama kena 401).
func (s *Service) cabut(ctx context.Context, set string, lama []string) {
	for _, m := range lama {
		if err := s.rdb.Del(ctx, m).Err(); err != nil {
			slog.Error("cabut sesi lama gagal", "err", err)
			return
		}
		s.rdb.SRem(ctx, set, m)
	}
}

func userSessKey(id int64) string { return "adminsessof:" + strconv.FormatInt(id, 10) }

func sessKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return "adminsess:" + hex.EncodeToString(h[:])
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
