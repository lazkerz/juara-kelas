package auth

// Login siswa: NISN + password, sesi di cookie HttpOnly (token acak, hanya hash-nya di Redis).

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

const (
	studentCookie = "jk_siswa"
	studentTTL    = 7 * 24 * time.Hour // rauf 2026-12-08: seminggu sejak login (bukan sejak terakhir dipakai)
	// MsgGantiPassword + status 428: siswa masih memakai password sementara dan hanya boleh menggantinya.
	msgGantiPassword = "Buat password baru dulu"
	// status 412: password sudah milik sendiri tetapi nomor WhatsApp belum terverifikasi (wa_verified_at kosong, apa pun isi nomornya).
	msgVerifikasiNomor = "Verifikasi nomor WhatsApp dulu"
	msgLoginGagal      = "NISN atau password salah"
	msgSibuk         = "server sedang sibuk, coba lagi"
	msgAntre         = "Banyak siswa sedang masuk. Tunggu sebentar, halaman akan mencoba lagi."
)

var nisnRe = regexp.MustCompile(`^\d{10}$`)

type studentKey struct{}

// hashSlot membatasi hash password yang berjalan bersamaan supaya lonjakan login tidak menghabiskan seluruh CPU.
var hashSlot = make(chan struct{}, hashSlotCount())

// hashSlotCount: HASH_SLOTS bila diisi (untuk uji beban tanpa build ulang); bawaan GOMAXPROCS-1 (Go ≥1.25 sadar kuota cgroup), sisakan satu core untuk API/Redis/DB.
func hashSlotCount() int {
	if n, err := strconv.Atoi(os.Getenv("HASH_SLOTS")); err == nil && n > 0 {
		return n
	}
	return max(1, runtime.GOMAXPROCS(0)-1)
}

func hashStudent(pw string) (string, error) {
	hashSlot <- struct{}{}
	defer func() { <-hashSlot }()
	return HashPassword(pw)
}

func verifyStudent(pw, enc string) bool {
	hashSlot <- struct{}{}
	defer func() { <-hashSlot }()
	return verifyPassword(pw, enc)
}

// hashAntre: jumlah login yang sedang menunggu giliran hash.
var hashAntre atomic.Int64

// hashAntreMaks: batas antrean ≈ 20 detik kerja. Lebih dari itu ditolak cepat (503 + Retry-After) daripada menunggu sampai klien time-out.
// shortcut: satu hash dianggap ±100 ms per slot; ukur ulang bila iterasi PBKDF2 atau CPU server berubah.
var hashAntreMaks = int64(cap(hashSlot)) * 200

// hashPenuh: antrean sudah melewati batas; kedua = saran detik menunggu (2..20).
func hashPenuh() (bool, int) {
	n := hashAntre.Load()
	if n < hashAntreMaks {
		return false, 0
	}
	return true, int(min(20, max(2, n/(int64(cap(hashSlot))*10))))
}

// rehashStudent mengganti hash lama (PBKDF2 atau parameter Argon2id lama) dengan yang sekarang, di latar belakang dan hanya bila antrean hash
// tidak sedang menumpuk; bila dilewati, akan dicoba lagi pada login berikutnya. Galat tidak menggagalkan login.
func (s *Service) rehashStudent(id int64, pw, lama string) {
	if hashAntre.Load() >= int64(cap(hashSlot)) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		baru, err := hashStudent(pw)
		if err == nil {
			_, err = s.db.Exec(ctx, `UPDATE m_student_credentials SET password_hash=$1, updated_at=now() WHERE id_student=$2 AND password_hash=$3`, baru, id, lama)
		}
		if err != nil {
			slog.Error("rehash password siswa gagal", "siswa", id, "err", err)
		}
	}()
}

// verifyStudentWait seperti verifyStudent, tetapi berhenti menunggu bila klien sudah pergi (batal = true): hash untuk
// permintaan yang sudah time-out hanya membuang CPU dan memperpanjang antrean orang lain.
func verifyStudentWait(ctx context.Context, pw, enc string) (ok, batal bool) {
	hashAntre.Add(1)
	select {
	case hashSlot <- struct{}{}:
		hashAntre.Add(-1)
	case <-ctx.Done():
		hashAntre.Add(-1)
		return false, true
	}
	defer func() { <-hashSlot }()
	return verifyPassword(pw, enc), false
}

// studentPasswordProblem: "" bila password boleh dipakai.
func studentPasswordProblem(pw, nisn, phone string) string {
	switch {
	case len([]rune(pw)) < 8 || len(pw) > 72:
		return "Password minimal 8 karakter (maks 72)"
	case pw == nisn || pw == phone || samePhone(pw, phone):
		return "Password tidak boleh sama dengan NISN atau nomor WhatsApp"
	}
	return ""
}

// samePhone: password yang sebenarnya nomor itu sendiri dalam format lain.
func samePhone(pw, phone string) bool {
	p, _ := school.NormalizePhone(pw)
	return p != "" && p == phone
}

func (s *Service) studentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/siswa/masuk", s.studentLogin)
	mux.HandleFunc("POST /api/siswa/logout", s.studentLogout)
	mux.Handle("POST /api/siswa/password", s.studentSession(http.HandlerFunc(s.changeTempPassword)))
	s.registerRoutes(mux)
	s.tempPasswordRoutes(mux)
}

// studentSession menolak (401) request tanpa sesi siswa. Status siswa dicek ulang tiap request: yang sudah tidak aktif
// sesinya dihapus; galat database atau Redis dijawab 503 (bukan 401) agar antrean jawaban kuis mengulang, bukan membuang.
func (s *Service) studentSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(studentCookie)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "belum login")
			return
		}
		v, err := s.rdb.Get(r.Context(), studentSessKey(c.Value)).Result()
		if err != nil && !errors.Is(err, redis.Nil) { // Redis bermasalah bukan "belum login": 503 agar antrean jawaban mengulang, bukan membuang
			slog.Error("baca sesi siswa gagal", "err", err)
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		id, _, ok := strings.Cut(v, ":")
		n, perr := strconv.ParseInt(id, 10, 64)
		if err != nil || !ok || perr != nil {
			writeErr(w, http.StatusUnauthorized, "belum login")
			return
		}
		level, err := s.activeLevel(r.Context(), n)
		if err != nil {
			slog.Error("cek status siswa gagal", "err", err)
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		if level == "" {
			s.rdb.Del(r.Context(), studentSessKey(c.Value))
			writeErr(w, http.StatusUnauthorized, "belum login")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), studentKey{}, [2]any{n, level})))
	})
}

// requirePassword = sesi siswa yang password-nya sudah milik sendiri (bukan password sementara). Dipakai langsung hanya oleh
// rute verifikasi nomor, yang harus bisa dicapai siswa yang belum punya nomor.
func (s *Service) requirePassword(next http.Handler) http.Handler {
	return s.gate(next, false)
}

// RequireStudent = requirePassword + nomor WhatsApp sudah terverifikasi OTP (belum = 412, walau nomornya sudah tercatat).
func (s *Service) RequireStudent(next http.Handler) http.Handler {
	return s.gate(next, true)
}

func (s *Service) gate(next http.Handler, needPhone bool) http.Handler {
	return s.studentSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := Student(r)
		var temp, noPhone bool
		// shortcut: membaca m_students langsung (satu query, jalur panas); ganti ke fungsi modul school bila perlu tanpa menambah query
		err := s.db.QueryRow(r.Context(), `SELECT c.temp_expires_at IS NOT NULL, c.wa_verified_at IS NULL
			FROM m_students st LEFT JOIN m_student_credentials c USING (id_student) WHERE st.id_student=$1`, id).Scan(&temp, &noPhone)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("cek password siswa gagal", "err", err)
			writeErr(w, http.StatusServiceUnavailable, msgSibuk)
			return
		}
		if temp {
			writeErr(w, http.StatusPreconditionRequired, msgGantiPassword)
			return
		}
		if needPhone && noPhone {
			writeErr(w, http.StatusPreconditionFailed, msgVerifikasiNomor)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// Student mengembalikan id dan jenjang siswa dari sesi (hanya valid di belakang RequireStudent).
func Student(r *http.Request) (int64, string) {
	v, _ := r.Context().Value(studentKey{}).([2]any)
	id, _ := v[0].(int64)
	level, _ := v[1].(string)
	return id, level
}

func (s *Service) studentLogin(w http.ResponseWriter, r *http.Request) {
	var in struct{ NISN, Password string }
	if !readStudentJSON(w, r, &in) {
		return
	}
	if !nisnRe.MatchString(in.NISN) || in.Password == "" || len(in.Password) > 72 {
		writeErr(w, http.StatusBadRequest, "Isi NISN (10 angka) dan password")
		return
	}
	// antrean hash penuh: tolak sebelum percobaan apa pun dihitung, jadi siswa tidak terkena batas "terlalu banyak percobaan"
	if penuh, tunggu := hashPenuh(); penuh {
		w.Header().Set("Retry-After", strconv.Itoa(tunggu))
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": msgAntre, "retry_after": tunggu})
		return
	}
	ip := clientIP(r)
	// Percobaan per NISN dihitung di depan (aman dari serbuan paralel) dan dikembalikan bila berhasil. Kuota per IP hanya menghitung
	// yang GAGAL (ipFail), bukan login yang sedang antre: IP sekolah/CGNAT dipakai banyak siswa sah sekaligus.
	limits := []quota{
		{"siswafail:ni:" + in.NISN + ":" + ip, 5, 15 * time.Minute},
		{"siswafail:n:" + in.NISN, 20, time.Hour},
	}
	ipFail := quota{"siswafail:ip:" + ip, 100, 15 * time.Minute}
	wait, err := s.failIPBlocked(r.Context(), ipFail)
	if err != nil {
		slog.Error("pembatas permintaan gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if wait > 0 {
		tooMany(w, wait, "Terlalu banyak percobaan. Coba lagi nanti.")
		return
	}
	if !s.allow(w, r, "Terlalu banyak percobaan. Coba lagi nanti.", limits...) {
		return
	}

	st, err := school.FindByNISN(r.Context(), s.db, in.NISN)
	var hash string
	var tempUntil *time.Time
	var unverified bool
	if err == nil && st != nil {
		err = s.db.QueryRow(r.Context(), `SELECT password_hash, temp_expires_at, wa_verified_at IS NULL FROM m_student_credentials WHERE id_student=$1`, st.ID).Scan(&hash, &tempUntil, &unverified)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
	}
	if err != nil {
		slog.Error("login siswa gagal dibaca", "err", err)
		s.refund(r.Context(), limits...)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	pw := in.Password
	if tempUntil != nil {
		pw = cleanTemp(pw)
	}
	found := hash != ""
	if !found {
		hash = dummyHash // waktu respons disamakan; pesan sengaja sama agar NISN tidak bisa ditebak keberadaannya
	}
	ok, batal := verifyStudentWait(r.Context(), pw, hash)
	if batal { // klien sudah pergi sebelum dapat giliran: bukan salah password, jadi percobaannya dikembalikan
		s.refund(context.WithoutCancel(r.Context()), limits...)
		return
	}
	if !ok || !found {
		s.failIPHit(context.WithoutCancel(r.Context()), ipFail)
		writeErr(w, http.StatusUnauthorized, msgLoginGagal)
		return
	}
	bg := context.WithoutCancel(r.Context()) // klien yang time-out saat hash berjalan tidak boleh membocorkan hitungan 15 menit
	s.rdb.Del(bg, limits[0].key)
	s.refund(bg, limits[1:]...)
	if tempUntil == nil && needsRehash(hash) {
		s.rehashStudent(st.ID, pw, hash)
	}
	if tempUntil != nil && time.Now().After(*tempUntil) {
		writeErr(w, http.StatusUnauthorized, "Password sementara sudah kedaluwarsa. Minta yang baru ke guru atau admin sekolah.")
		return
	}
	if !s.startStudentSession(w, r, st.ID, st.EducationLevel) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"education_level": st.EducationLevel, "must_change": tempUntil != nil, "must_verify_phone": unverified})
}

func (s *Service) startStudentSession(w http.ResponseWriter, r *http.Request, id int64, level string) bool {
	token, err := randomToken()
	lama := s.rdb.SMembers(r.Context(), studentSessSet(id)).Val() // dicatat SEBELUM sesi baru ada: login serentak tidak saling mencabut
	if err == nil {
		err = s.rdb.Set(r.Context(), studentSessKey(token), strconv.FormatInt(id, 10)+":"+level, studentTTL).Err()
	}
	if err == nil {
		// daftar sesi per siswa, untuk dicabut saat password dibuat ulang
		err = s.rdb.SAdd(r.Context(), studentSessSet(id), studentSessKey(token)).Err()
	}
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return false
	}
	s.rdb.Expire(r.Context(), studentSessSet(id), studentTTL)
	s.cabut(r.Context(), studentSessSet(id), lama)
	setCookie(w, r, studentCookie, token, studentTTL)
	return true
}

// revokeStudent mencabut semua sesi satu siswa, kecuali sesi dengan kunci `keep`; ganti nomor yang menggantung ikut batal.
func (s *Service) revokeStudent(ctx context.Context, id int64, keep string) error {
	if err := s.rdb.Del(ctx, phoneChangeKey(id)).Err(); err != nil {
		return err
	}
	k := studentSessSet(id)
	ms, err := s.rdb.SMembers(ctx, k).Result()
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m != keep {
			if err := s.rdb.Del(ctx, m).Err(); err != nil {
				return err
			}
			s.rdb.SRem(ctx, k, m)
		}
	}
	return nil
}

// changeTempPassword: hanya untuk siswa yang masih memakai password sementara.
func (s *Service) changeTempPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !readStudentJSON(w, r, &in) {
		return
	}
	id, _ := Student(r)
	st, err := school.GetStudent(r.Context(), s.db, id)
	if err != nil || st == nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	if msg := studentPasswordProblem(in.Password, st.NISN, st.TelkomselNumber); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	var old string
	err = s.db.QueryRow(r.Context(), `SELECT password_hash FROM m_student_credentials WHERE id_student=$1 AND temp_expires_at IS NOT NULL`, id).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusConflict, "Password sudah diganti")
		return
	}
	if err == nil && verifyStudent(cleanTemp(in.Password), old) {
		writeErr(w, http.StatusBadRequest, "Password baru harus berbeda dari password sementara")
		return
	}
	var hash string
	if err == nil {
		hash, err = hashStudent(in.Password)
	}
	if err == nil {
		// syarat password_hash lama: bila guru baru saja membuat password sementara lagi, ganti ini dibatalkan
		_, err = s.db.Exec(r.Context(), `UPDATE m_student_credentials SET password_hash=$1, temp_expires_at=NULL, updated_at=now()
			WHERE id_student=$2 AND password_hash=$3`, hash, id, old)
	}
	if err != nil {
		slog.Error("ganti password siswa gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	keep := ""
	if c, err := r.Cookie(studentCookie); err == nil {
		keep = studentSessKey(c.Value)
	}
	if err := s.revokeStudent(r.Context(), id, keep); err != nil {
		slog.Error("cabut sesi siswa gagal", "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) studentLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(studentCookie); err == nil {
		s.rdb.Del(r.Context(), studentSessKey(c.Value))
	}
	setCookie(w, r, studentCookie, "", -time.Second)
	s.otpCancel(w, r) // sisa transaksi Daftar tidak boleh bisa memasukkan lagi (komputer bersama); sekaligus menjawab 204
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: int(ttl.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)})
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw), err
}

func hashKey(prefix, token string) string {
	h := sha256.Sum256([]byte(token))
	return prefix + hex.EncodeToString(h[:])
}

func studentSessKey(token string) string { return hashKey("siswasess:", token) }

func studentSessSet(id int64) string { return "siswasessof:" + strconv.FormatInt(id, 10) }

// readStudentJSON hanya menerima JSON: form lintas situs tidak bisa mengirim tipe ini tanpa izin CORS.
func readStudentJSON(w http.ResponseWriter, r *http.Request, in any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "kirim sebagai JSON")
		return false
	}
	return readJSON(w, r, in)
}
