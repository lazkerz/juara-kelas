package auth

// Ganti nomor WhatsApp oleh siswa yang sudah masuk. SOP-nya sama dengan Daftar: nomor Telkomsel/by.U, dan pesan harus
// dikirim dari nomor BARU itu. Nomor lama berlaku sampai nomor baru terverifikasi.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

const (
	msgNoGanti  = "Ganti nomor belum tersedia. Minta bantuan guru atau admin sekolahmu."
	gantiPerDay = 3 // transaksi berbayar per siswa per 24 jam
)

type phoneChange struct {
	Phone    string    `json:"phone"`
	TxID     string    `json:"tx"`
	Link     string    `json:"link"`
	ToNumber string    `json:"to_number"`
	Text     string    `json:"text"`
	Expires  time.Time `json:"expires"`
	Done     bool      `json:"done"`
}

// Disimpan per siswa (bukan cookie): hanya sesi siswa itu sendiri yang bisa membacanya.
func phoneChangeKey(id int64) string { return "otpnomor:" + strconv.FormatInt(id, 10) }

func (s *Service) phoneRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/siswa/nomor", s.requirePassword(http.HandlerFunc(s.phoneStatus)))
	mux.Handle("POST /api/siswa/nomor", s.requirePassword(http.HandlerFunc(s.phoneRequest)))
	mux.Handle("POST /api/siswa/nomor/batal", s.requirePassword(http.HandlerFunc(s.phoneCancel)))
}

func (s *Service) loadPhoneChange(ctx context.Context, id int64) (c phoneChange, ok bool, err error) {
	raw, err := s.rdb.Get(ctx, phoneChangeKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	return c, true, json.Unmarshal(raw, &c)
}

func (s *Service) savePhoneChange(ctx context.Context, id int64, c phoneChange, ttl time.Duration) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, phoneChangeKey(id), raw, ttl).Err()
}

func (c phoneChange) write(w http.ResponseWriter) {
	writeWaiting(w, c.Link, c.Phone, c.ToNumber, c.Text, c.Expires)
}

func (s *Service) phoneRequest(w http.ResponseWriter, r *http.Request) {
	if s.OTP == nil {
		writeErr(w, http.StatusServiceUnavailable, msgNoGanti)
		return
	}
	var in struct{ Phone, Password string }
	if !readStudentJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	id, _ := Student(r)
	sid := strconv.FormatInt(id, 10)
	// password diminta lagi: perangkat yang masih masuk (komputer bersama) tidak boleh cukup untuk mengganti nomor
	tries := quota{"gantinomor:sandi:" + sid, 5, 15 * time.Minute}
	if !s.allow(w, r, "Terlalu banyak percobaan password. Coba lagi nanti.", tries) {
		return
	}
	var hash string
	var unverified bool
	if err := s.db.QueryRow(ctx, `SELECT password_hash, wa_verified_at IS NULL FROM m_student_credentials WHERE id_student=$1`, id).Scan(&hash, &unverified); err != nil {
		slog.Error("baca password siswa gagal", "err", err)
		s.refund(ctx, tries)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if len(in.Password) > 72 || !verifyStudent(in.Password, hash) {
		writeErr(w, http.StatusBadRequest, "Password salah") // bukan 401: sesinya tetap sah
		return
	}
	s.rdb.Del(ctx, tries.key)

	if !s.allow(w, r, "Terlalu banyak percobaan. Coba lagi nanti.", quota{"gantinomor:cek:" + sid, 20, time.Hour}) {
		return
	}
	phone, err := school.CheckNewPhone(ctx, s.db, id, in.Phone, unverified)
	var bad school.InputError
	switch {
	case errors.As(err, &bad):
		writeErr(w, http.StatusBadRequest, bad.Error())
		return
	case errors.Is(err, school.ErrPhoneUsed):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		slog.Error("cek nomor baru gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	old, ok, err := s.loadPhoneChange(ctx, id)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if ok && !old.Done && old.Phone == phone && time.Now().Before(old.Expires) {
		old.write(w) // transaksi yang sama masih berlaku: tanpa biaya baru
		return
	}
	daily := quota{"gantinomor:hari:" + sid, gantiPerDay, 24 * time.Hour}
	if !s.allow(w, r, "Jatah ganti nomor hari ini habis. Coba besok atau hubungi guru.", daily) {
		return
	}
	st, err := school.GetStudent(ctx, s.db, id)
	if err != nil || st == nil {
		slog.Error("baca sekolah siswa gagal", "err", err)
		s.refund(ctx, daily)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	order, sent := s.createOrder(w, r, phone, st.SchoolID)
	if !sent {
		s.refund(ctx, daily)
		return
	}
	c := phoneChange{Phone: phone, TxID: order.TxID, Link: order.Link, ToNumber: order.ToNumber, Text: order.Text, Expires: time.Now().Add(otpTTL)}
	if err := s.savePhoneChange(ctx, id, c, otpTTL+otpGrace); err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	c.write(w)
}

func (s *Service) phoneStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, _ := Student(r)
	c, ok, err := s.loadPhoneChange(ctx, id)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if !ok {
		st, err := school.GetStudent(ctx, s.db, id) // nomor tercatat milik siswa ini sendiri: diisikan di layar verifikasi
		if err != nil || st == nil {
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "none", "phone": st.TelkomselNumber})
		return
	}
	if !c.Done {
		if s.OTP == nil {
			writeErr(w, http.StatusServiceUnavailable, msgNoGanti)
			return
		}
		if !s.isVerified(ctx, phoneChangeKey(id), c.TxID, c.Phone) {
			if time.Now().After(c.Expires) {
				writeJSON(w, http.StatusOK, map[string]string{"status": "expired"})
				return
			}
			c.write(w)
			return
		}
		// tidak ikut batal bila browser memutus koneksi di tengah jalan
		done := context.WithoutCancel(ctx)
		s.markVerified(done, c.TxID)
		err := school.ChangePhone(done, s.db, id, c.Phone, func(tx pgx.Tx) error {
			_, err := tx.Exec(done, `UPDATE m_student_credentials SET wa_verified_at=now() WHERE id_student=$1`, id)
			return err
		})
		if errors.Is(err, school.ErrPhoneUsed) {
			s.rdb.Del(done, phoneChangeKey(id))
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			slog.Error("ganti nomor siswa gagal", "err", err)
			s.rdb.Del(done, phoneChangeKey(id)+":cek")
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		// aman diulang atau dicek bersamaan: menulis nomor yang sama dua kali tidak mengubah apa pun
		c.Done = true
		if err := s.savePhoneChange(done, id, c, otpDoneTTL); err != nil {
			slog.Error("simpan status ganti nomor gagal", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified", "phone": c.Phone})
}

func (s *Service) phoneCancel(w http.ResponseWriter, r *http.Request) {
	id, _ := Student(r)
	if err := s.rdb.Del(r.Context(), phoneChangeKey(id)).Err(); err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
