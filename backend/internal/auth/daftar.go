package auth

// Daftar mandiri: akun dibuat hanya setelah pesan WhatsApp terverifikasi. Selama menunggu, isian (password sudah di-hash)
// disimpan di Redis dan terikat ke cookie browser yang memulai; belum ada baris di database.

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

// OTPProvider: verifikasi lewat pesan WhatsApp dari `phone` (628...). Implementasi sungguhan (OTP.ID) WAJIB selalu mengisi
// nomor tujuan itu; tanpa tujuan, nomor mana pun bisa memverifikasi.
type OTPProvider interface {
	Request(ctx context.Context, phone string) (OTPOrder, error)
	Verified(ctx context.Context, txID string) (bool, error)
	Balance(ctx context.Context) (int, error)
}

// OTPOrder: satu transaksi verifikasi. Price dalam kredit penyedia (rupiah).
type OTPOrder struct {
	TxID, Link     string
	ToNumber, Text string // untuk kirim manual: nomor tujuan dan isi pesan persis ("" bila penyedia tidak memberi)
	Price          int
}

const stubText = "UJI LOKAL Juara Kelas, tidak perlu dikirim"

// stubOTP HANYA untuk lokal/uji: tidak mengirim apa pun dan menganggap terverifikasi sesudah jeda.
type stubOTP struct{ delay time.Duration }

func StubOTP(delay time.Duration) OTPProvider { return stubOTP{delay} }

func (p stubOTP) Request(context.Context, string) (OTPOrder, error) {
	t, err := randomToken()
	return OTPOrder{TxID: strconv.FormatInt(time.Now().UnixMilli(), 10) + "." + t,
		Link: "https://wa.me/?text=" + url.QueryEscape(stubText), ToNumber: "6280000000000", Text: stubText, Price: otpDefaultPrice}, err
}

func (p stubOTP) Balance(context.Context) (int, error) { return 100000, nil } // angka tiruan

func (p stubOTP) Verified(_ context.Context, txID string) (bool, error) {
	ms, _, _ := strings.Cut(txID, ".")
	n, err := strconv.ParseInt(ms, 10, 64)
	return err == nil && time.Since(time.UnixMilli(n)) >= p.delay, nil
}

const (
	otpCookie   = "jk_otp"
	deviceCoo   = "jk_dev"
	otpTTL      = 5 * time.Minute
	otpDoneTTL  = 10 * time.Minute // layar "berhasil" masih tampil bila halaman dimuat ulang
	otpGrace    = 10 * time.Minute // siswa yang mengirim tepat waktu tetapi telat kembali tetap dibuatkan akun
	otpCheckGap = 5 * time.Second
	otpMaxRPS   = 15 // batas OTP.ID 20/detik per API key untuk semua permintaan
	msgNoDaftar = "Daftar mandiri belum tersedia. Minta akun ke guru atau admin sekolahmu."
)

var wib = time.FixedZone("WIB", 7*3600)

type pending struct {
	Reg       school.Registration `json:"reg"`
	Level     string              `json:"level"`
	Hash      string              `json:"hash"`
	TxID      string              `json:"tx"`
	Link      string              `json:"link"`
	ToNumber  string              `json:"to_number"`
	Text      string              `json:"text"`
	Expires   time.Time           `json:"expires"`
	StudentID int64               `json:"student_id"` // terisi sesudah akun jadi
}

func (s *Service) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/siswa/daftar", func(w http.ResponseWriter, _ *http.Request) {
		// trial = verifikasi tiruan; dipakai scripts/forward.sh untuk menolak membuka tunnel publik
		writeJSON(w, http.StatusOK, map[string]bool{"available": s.OTP != nil, "trial": s.OTPMode == "stub"})
	})
	mux.HandleFunc("POST /api/siswa/daftar", s.register)
	mux.HandleFunc("GET /api/siswa/otp", s.otpStatus)
	mux.HandleFunc("POST /api/siswa/otp/batal", s.otpCancel)
	mux.HandleFunc("POST /api/otp/webhook", s.otpWebhook)
	s.otpAdminRoutes(mux)
	s.phoneRoutes(mux)
}

func (s *Service) loadPending(r *http.Request) (key string, p pending, ok bool, err error) {
	c, cerr := r.Cookie(otpCookie)
	if cerr != nil {
		return "", p, false, nil
	}
	key = hashKey("otppend:", c.Value)
	raw, err := s.rdb.Get(r.Context(), key).Bytes()
	if errors.Is(err, redis.Nil) {
		return key, p, false, nil
	}
	if err != nil {
		return key, p, false, err
	}
	return key, p, true, json.Unmarshal(raw, &p)
}

func (s *Service) savePending(ctx context.Context, key string, p pending, ttl time.Duration) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, key, raw, ttl).Err()
}

func writePending(w http.ResponseWriter, p pending) {
	writeWaiting(w, p.Link, p.Reg.Phone, p.ToNumber, p.Text, p.Expires)
}

// writeWaiting: data layar "menunggu pesan" (Daftar dan ganti nomor).
func writeWaiting(w http.ResponseWriter, link, phone, to, text string, expires time.Time) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "pending", "wa_link": link, "phone": phone, "to_number": to, "message": text,
		"expires_in": max(0, int(time.Until(expires).Seconds()))})
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) {
	if s.OTP == nil {
		writeErr(w, http.StatusServiceUnavailable, msgNoDaftar)
		return
	}
	var in struct {
		school.Registration
		Password string `json:"password"`
	}
	if !readStudentJSON(w, r, &in) {
		return
	}
	ip := clientIP(r)
	// membatasi tebakan NISN/nomor yang sudah terdaftar, sebelum ada biaya apa pun
	if !s.allow(w, r, "Terlalu banyak percobaan daftar. Coba lagi nanti.",
		quota{"daftarcek:10m:" + ip, 30, 10 * time.Minute}, quota{"daftarcek:1h:" + ip, 200, time.Hour}) {
		return
	}
	level, err := school.CheckRegistration(r.Context(), s.db, &in.Registration)
	var bad school.InputError
	switch {
	case errors.As(err, &bad):
		writeErr(w, http.StatusBadRequest, bad.Error())
		return
	case errors.Is(err, school.ErrRegistered):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		slog.Error("cek daftar siswa gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if msg := studentPasswordProblem(in.Password, in.NISN, in.Phone); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := hashStudent(in.Password)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}

	// Data sama dan transaksi masih berlaku: pakai lagi, tanpa transaksi (biaya) baru.
	key, old, ok, err := s.loadPending(r)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if ok && old.StudentID == 0 && old.Reg == in.Registration && time.Now().Before(old.Expires) {
		old.Hash = hash
		if err := s.savePending(r.Context(), key, old, time.Until(old.Expires)+otpGrace); err != nil {
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		writePending(w, old)
		return
	}

	order, sent := s.createOrder(w, r, in.Phone, in.SchoolID)
	if !sent {
		return
	}
	token, err := randomToken()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	p := pending{Reg: in.Registration, Level: level, Hash: hash, TxID: order.TxID, Link: order.Link, ToNumber: order.ToNumber, Text: order.Text, Expires: time.Now().Add(otpTTL)}
	if err := s.savePending(r.Context(), hashKey("otppend:", token), p, otpTTL+otpGrace); err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if key != "" {
		s.rdb.Del(r.Context(), key)
	}
	setCookie(w, r, otpCookie, token, otpTTL+otpGrace)
	writePending(w, p)
}

// createOrder: satu-satunya jalan membuat transaksi berbayar (Daftar dan ganti nomor): batas biaya bulanan, jeda dan
// jatah, lalu pencatatan. false = jawaban galat sudah ditulis.
func (s *Service) createOrder(w http.ResponseWriter, r *http.Request, phone string, schoolID int64) (OTPOrder, bool) {
	// batas biaya bulanan diperiksa sebelum jatah apa pun terpakai
	// shortcut: permintaan yang datang bersamaan bisa melewati batas sedikit (paling banyak sejumlah yang paralel)
	use, err := s.usage(r.Context())
	if err != nil {
		slog.Error("cek batas biaya OTP gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return OTPOrder{}, false
	}
	if use.full() {
		slog.Warn("batas biaya OTP bulanan tercapai", "terpakai", use.MonthSpend, "batas", use.MonthlyCap)
		writeErr(w, http.StatusServiceUnavailable, msgOTPTutup)
		return OTPOrder{}, false
	}
	device := ""
	if c, err := r.Cookie(deviceCoo); err == nil && len(c.Value) == 43 {
		device = c.Value
	} else if device, err = randomToken(); err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return OTPOrder{}, false
	}
	setCookie(w, r, deviceCoo, device, 365*24*time.Hour)
	// dompet wilayah sekolah menahan harga dulu (saklar mati = lewati); habis = tolak sebelum memanggil OTP.ID
	var wallet int64
	if s.walletOn(r.Context()) {
		var herr error
		if wallet, herr = s.hold(r.Context(), schoolID, use.lastPrice); herr != nil {
			if errors.Is(herr, errDompetHabis) {
				writeErr(w, http.StatusServiceUnavailable, msgDompetHabis)
			} else {
				slog.Error("tahan saldo dompet OTP gagal", "err", herr)
				writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			}
			return OTPOrder{}, false
		}
	}
	if !s.otpQuota(w, r, phone, hashKey("", device), clientIP(r)) {
		if wallet > 0 {
			s.release(context.WithoutCancel(r.Context()), wallet, use.lastPrice)
		}
		return OTPOrder{}, false
	}
	order, err := s.OTP.Request(r.Context(), phone)
	if err != nil {
		if wallet > 0 {
			s.release(context.WithoutCancel(r.Context()), wallet, use.lastPrice)
		}
		slog.Error("minta verifikasi WhatsApp gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, "Verifikasi WhatsApp sedang bermasalah. Coba lagi nanti.")
		return OTPOrder{}, false
	}
	s.rdb.Del(r.Context(), "otpsaldo")
	if err := s.recordOTP(context.WithoutCancel(r.Context()), order, wallet, use.lastPrice); err != nil {
		slog.Error("catat biaya OTP gagal", "err", err, "tx", order.TxID) // transaksi sudah dibuat; alur dilanjutkan
		if wallet > 0 {
			s.release(context.WithoutCancel(r.Context()), wallet, use.lastPrice) // tanpa baris catatan, sweeper tidak akan menemukan tahanan ini
		}
	}
	return order, true
}

// otpQuota: jeda antarpermintaan (60 dtk, 2 mnt, lalu 5 mnt) dan jatah per nomor, browser, IP, serta seluruh sistem.
// Hari berganti pukul 00.00 WIB.
func (s *Service) otpQuota(w http.ResponseWriter, r *http.Request, phone, device, ip string) bool {
	ctx := r.Context()
	day := time.Now().In(wib).Format("20060102")
	cools := []string{"otpcool:n:" + phone, "otpcool:d:" + device}
	for _, k := range cools {
		ttl, err := s.rdb.TTL(ctx, k).Result()
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return false
		}
		if ttl > 0 {
			tooMany(w, ttl, "Tunggu sebentar sebelum minta verifikasi lagi.")
			return false
		}
	}
	// kunci jeda dipasang dulu (SETNX) supaya klik ganda tidak membuat dua transaksi
	got, err := s.rdb.SetNX(ctx, cools[0], 1, time.Minute).Result()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return false
	}
	if !got {
		tooMany(w, time.Minute, "Tunggu sebentar sebelum minta verifikasi lagi.")
		return false
	}
	fail := func() bool { s.rdb.Del(ctx, cools[0]); return false }

	devKey := "otpdev:" + device + ":" + day
	known, err := s.rdb.SIsMember(ctx, devKey, phone).Result()
	count, cerr := s.rdb.SCard(ctx, devKey).Result()
	if err != nil || cerr != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return fail()
	}
	if !known && count >= 3 {
		tooMany(w, time.Hour, "Browser ini sudah dipakai untuk 3 nomor hari ini. Coba besok atau hubungi guru.")
		return fail()
	}
	const habis = "Jatah verifikasi habis. Coba lagi nanti atau hubungi guru."
	dayKey := "otpq:n:day:" + day + ":" + phone
	if !s.allow(w, r, habis,
		quota{"otpq:n:hour:" + phone, 3, time.Hour}, quota{dayKey, 3, 24 * time.Hour},
		quota{"otpq:ip:hour:" + ip, 60, time.Hour}, quota{"otpq:ip:day:" + day + ":" + ip, 300, 24 * time.Hour},
		quota{"otpq:all:" + day, otpDailyAll, 24 * time.Hour}) {
		return fail()
	}
	n, _ := s.rdb.Get(ctx, dayKey).Int()
	gap := time.Minute
	if n == 2 {
		gap = 2 * time.Minute
	} else if n > 2 {
		gap = 5 * time.Minute
	}
	for _, k := range cools {
		s.rdb.Set(ctx, k, 1, gap)
	}
	s.rdb.SAdd(ctx, devKey, phone)
	s.rdb.Expire(ctx, devKey, 24*time.Hour)
	return true
}

// otpStatus: status transaksi milik browser ini. Bila sudah terverifikasi, akun dibuat sekali; TIDAK memasang sesi
// (siswa masuk sendiri dengan password-nya).
func (s *Service) otpStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key, p, ok, err := s.loadPending(r)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]string{"status": "none"})
		return
	}
	if p.StudentID == 0 {
		if s.OTP == nil {
			writeErr(w, http.StatusServiceUnavailable, msgNoDaftar)
			return
		}
		if !s.isVerified(ctx, key, p.TxID, p.Reg.Phone) {
			// sudah lewat waktu pun tetap diperiksa dulu: pesannya mungkin terkirim tepat waktu
			if time.Now().After(p.Expires) {
				writeJSON(w, http.StatusOK, map[string]string{"status": "expired"})
				return
			}
			writePending(w, p)
			return
		}
		s.markVerified(ctx, p.TxID)
		if !s.finishRegistration(w, r, key, &p) {
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified", "nisn": p.Reg.NISN})
}

// isVerified: webhook (bila terpasang) sudah menandai, asal nomornya sama dengan yang diminta; selain itu tanya penyedia.
func (s *Service) isVerified(ctx context.Context, key, txID, phone string) bool {
	if hooked, _ := s.rdb.Get(ctx, "otpok:"+txID).Result(); hooked != "" && hooked == phone {
		return true
	}
	return s.askProvider(ctx, key, txID)
}

// askProvider: penyedia ditanya paling sering sekali per 5 detik per transaksi dan 15 per detik seluruhnya.
func (s *Service) askProvider(ctx context.Context, key, txID string) bool {
	first, err := s.rdb.SetNX(ctx, key+":cek", 1, otpCheckGap).Result()
	if err != nil || !first {
		return false
	}
	if wait, err := s.take(ctx, quota{"otprps:" + strconv.FormatInt(time.Now().Unix(), 10), otpMaxRPS, 2 * time.Second}); err != nil || wait > 0 {
		s.rdb.Del(ctx, key+":cek")
		return false
	}
	verified, err := s.OTP.Verified(ctx, txID)
	if err != nil {
		slog.Error("cek verifikasi WhatsApp gagal", "err", err)
	}
	return verified
}

func (s *Service) finishRegistration(w http.ResponseWriter, r *http.Request, key string, p *pending) bool {
	// selesaikan sekali saja walau dicek bersamaan; tidak ikut batal bila browser memutus koneksi di tengah jalan
	ctx := context.WithoutCancel(r.Context())
	got, err := s.rdb.SetNX(ctx, key+":jadi", 1, 30*time.Second).Result()
	if err != nil || !got {
		writePending(w, *p)
		return false
	}
	defer s.rdb.Del(ctx, key+":jadi")
	raw, err := s.rdb.Get(ctx, key).Bytes()
	if err != nil || json.Unmarshal(raw, p) != nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "none"})
		return false
	}
	if p.StudentID != 0 {
		return true
	}
	id, err := school.CreateStudent(ctx, s.db, p.Reg, p.Level, func(tx pgx.Tx, id int64) error {
		_, err := tx.Exec(ctx, `INSERT INTO m_student_credentials (id_student, password_hash, wa_verified_at) VALUES ($1,$2,now())`, id, p.Hash)
		return err
	})
	if errors.Is(err, school.ErrRegistered) {
		s.rdb.Del(ctx, key)
		writeErr(w, http.StatusConflict, err.Error())
		return false
	}
	if err != nil {
		slog.Error("buat akun siswa gagal", "err", err)
		s.rdb.Del(ctx, key+":cek")
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return false
	}
	p.StudentID, p.Hash = id, ""
	if err := s.savePending(ctx, key, *p, otpDoneTTL); err != nil {
		slog.Error("simpan status daftar gagal", "err", err) // akun sudah jadi; siswa tetap diberi sesi
	}
	return true
}

func (s *Service) otpCancel(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(otpCookie); err == nil {
		s.rdb.Del(r.Context(), hashKey("otppend:", c.Value))
	}
	setCookie(w, r, otpCookie, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
}
