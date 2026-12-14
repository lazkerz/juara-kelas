package auth

// Password sementara dibuat guru/admin (lupa password, atau akun buatan admin/CSV). Ditampilkan sekali, tidak disimpan polos.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

const (
	tempTTL     = 7 * 24 * time.Hour
	bulkTempTTL = 14 * 24 * time.Hour
	bulkMax     = 100
	// 32 karakter tanpa pasangan yang mirip (0/O, 1/I); L aman karena selalu ditampilkan huruf besar.
	tempAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

func newTempPassword() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i, v := range b {
		b[i] = tempAlphabet[int(v)%len(tempAlphabet)] // 256 habis dibagi 32: tidak bias
	}
	return string(b), nil
}

// cleanTemp: password sementara boleh diketik huruf kecil, dengan atau tanpa tanda hubung/spasi.
func cleanTemp(pw string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(pw))
}

func showTemp(pw string) string { return pw[:4] + "-" + pw[4:] }

func (s *Service) tempPasswordRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/admin/siswa/{id}/password-sementara", s.RequireRegionPanel(http.HandlerFunc(s.tempPassword)))
	// massal hanya superdev (rauf 2026-11-27): sekali jalan bisa menguasai akun satu sekolah
	mux.Handle("POST /api/admin/siswa/password-sementara-massal", s.RequireRoles("superdev")(http.HandlerFunc(s.tempPasswordBulk)))
}

type issued struct {
	ID       int64  `json:"-"`
	Name     string `json:"name"`
	NISN     string `json:"nisn"`
	Password string `json:"password"`
	hash     string
}

// issue menyimpan password sementara untuk banyak siswa sekaligus (semua jadi atau batal), mencatat pembuatnya, dan
// mencabut sesi lama. keepOwn = jangan pernah menimpa password buatan siswa (dipakai proses massal).
func (s *Service) issue(ctx context.Context, admin int64, list []issued, ttl time.Duration, keepOwn bool) ([]issued, time.Time, error) {
	var wg sync.WaitGroup
	errs := make([]error, len(list))
	for i := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var pw string
			var err error
			if list[i].Password != "" { // diisi guru lewat impor
				pw = cleanTemp(list[i].Password)
			} else if pw, err = newTempPassword(); err == nil {
				list[i].Password = showTemp(pw)
			}
			if err == nil {
				list[i].hash, err = hashStudent(pw)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	until := time.Now().Add(ttl)
	if err := errors.Join(errs...); err != nil {
		return nil, until, err
	}
	done := []issued{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, x := range list {
			tag, err := tx.Exec(ctx, `INSERT INTO m_student_credentials (id_student, password_hash, temp_expires_at) VALUES ($1,$2,$3)
				ON CONFLICT (id_student) DO UPDATE SET password_hash=$2, temp_expires_at=$3, updated_at=now()
				WHERE NOT $4 OR m_student_credentials.temp_expires_at IS NOT NULL`, x.ID, x.hash, until, keepOwn)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO t_password_resets (id_student, id_admin) VALUES ($1,$2)`, x.ID, admin); err != nil {
				return err
			}
			done = append(done, x)
		}
		return nil
	})
	if err != nil {
		return nil, until, err
	}
	for _, x := range done {
		// password lama sudah tidak berlaku walau pencabutan gagal; sesi lamanya tertahan oleh kewajiban ganti password
		if err := s.revokeStudent(ctx, x.ID, ""); err != nil {
			slog.Error("cabut sesi siswa gagal", "err", err)
		}
	}
	return done, until, nil
}

func (s *Service) tempPassword(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	st, err := school.GetStudent(r.Context(), s.db, id)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	// siswa di luar cakupan dijawab sama dengan yang tidak ada
	inside := false
	if st != nil {
		if inside, err = school.Allowed(r.Context(), s.db, SchoolScope(r), st.SchoolID); err != nil {
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
	}
	if !inside {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if st.Status != "active" {
		writeErr(w, http.StatusConflict, "Aktifkan siswa dulu sebelum membuat password")
		return
	}
	done, until, err := s.issue(r.Context(), current(r).ID, []issued{{ID: id, Name: st.Name, NISN: st.NISN}}, tempTTL, false)
	if err != nil || len(done) != 1 {
		slog.Error("buat password sementara gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"password": done[0].Password, "expires_at": until})
}

// tempPasswordBulk: {school_id, redo, since, run}. Tanpa run hanya menghitung. Sasaran bawaan: siswa aktif yang belum punya
// password; redo menambah yang masih memakai password sementara yang dibuat sebelum `since` (supaya batch berikutnya maju).
func (s *Service) tempPasswordBulk(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SchoolID int64     `json:"school_id"`
		Redo     bool      `json:"redo"`
		Since    time.Time `json:"since"`
		Run      bool      `json:"run"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.SchoolID == 0 {
		writeErr(w, http.StatusBadRequest, "Pilih sekolah")
		return
	}
	ctx := r.Context()
	now := time.Now()
	if in.Since.IsZero() || in.Since.After(now) {
		in.Since = now
	}
	if in.Run {
		lock := "tempbulk:" + strconv.FormatInt(in.SchoolID, 10)
		got, err := s.rdb.SetNX(ctx, lock, 1, 5*time.Minute).Result()
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		if !got {
			writeErr(w, http.StatusConflict, "Password sekolah ini sedang dibuat. Tunggu sampai selesai.")
			return
		}
		defer s.rdb.Del(context.WithoutCancel(ctx), lock)
	}
	roster, err := school.ActiveInSchool(ctx, s.db, in.SchoolID)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	ids := make([]int64, len(roster))
	for i, st := range roster {
		ids[i] = st.ID
	}
	type cred struct {
		temp    bool
		updated time.Time
	}
	creds := map[int64]cred{}
	rows, err := s.db.Query(ctx, `SELECT id_student, temp_expires_at IS NOT NULL, updated_at FROM m_student_credentials WHERE id_student = ANY($1)`, ids)
	if err == nil {
		var id int64
		var c cred
		_, err = pgx.ForEachRow(rows, []any{&id, &c.temp, &c.updated}, func() error {
			creds[id] = c
			return nil
		})
	}
	if err != nil {
		slog.Error("baca password siswa gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	targets, redoable := []issued{}, 0
	for _, st := range roster {
		c, has := creds[st.ID]
		old := has && c.temp && c.updated.Before(in.Since)
		if has && c.temp {
			redoable++
		}
		if !has || in.Redo && old {
			targets = append(targets, issued{ID: st.ID, Name: st.Name, NISN: st.NISN})
		}
	}
	if !in.Run {
		writeJSON(w, http.StatusOK, map[string]any{"total": len(targets), "unchanged_temp": redoable, "since": in.Since})
		return
	}
	// yang belum punya password didahulukan; urutan nama tetap terjaga di dalam tiap kelompok
	slices.SortStableFunc(targets, func(a, b issued) int {
		_, ha := creds[a.ID]
		_, hb := creds[b.ID]
		switch {
		case ha == hb:
			return 0
		case hb:
			return -1
		}
		return 1
	})
	total := len(targets)
	platform.AuditNote(ctx, fmt.Sprintf("massal sekolah=%d jumlah=%d", in.SchoolID, min(total, bulkMax)))
	// tidak ikut batal bila koneksi putus di tengah penyimpanan
	done, until, err := s.issue(context.WithoutCancel(ctx), current(r).ID, targets[:min(total, bulkMax)], bulkTempTTL, true)
	if err != nil {
		slog.Error("password sementara massal gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"items": done, "remaining": total - min(total, bulkMax), "expires_at": until, "since": in.Since})
}

// SetImportPasswords: password sementara yang diketik guru di berkas impor (id siswa -> password).
// Perlakuannya sama dengan password sementara biasa (wajib diganti saat pertama masuk, huruf besar/kecil dan tanda hubung diabaikan), tetapi tidak kedaluwarsa.
func (s *Service) SetImportPasswords(r *http.Request, pw map[int64]string) error {
	list := make([]issued, 0, len(pw))
	for id, p := range pw {
		list = append(list, issued{ID: id, Password: p})
	}
	_, _, err := s.issue(r.Context(), current(r).ID, list, 100*365*24*time.Hour, true)
	return err
}

// Activated: dari id siswa, yang sudah mengaktifkan akun sendiri (WhatsApp terverifikasi). Dipakai impor siswa untuk melewati mereka.
func (s *Service) Activated(ctx context.Context, ids []int64) (map[int64]bool, error) {
	rows, err := s.db.Query(ctx, `SELECT id_student FROM m_student_credentials WHERE id_student = ANY($1) AND wa_verified_at IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	var id int64
	_, err = pgx.ForEachRow(rows, []any{&id}, func() error { out[id] = true; return nil })
	return out, err
}
