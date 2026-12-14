package school

// Antarmuka data siswa untuk alur Daftar/Masuk (modul auth tidak membaca tabel siswa sendiri), plus pencarian sekolah publik.

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sama dengan daftar resmi di artikel telkomsel.com "ketahui perbedaan kode area" (dicek 2026-11-27).
// by.U hanya memakai 0851 (rauf 2026-11-27).
var telkomselPrefix = []string{"62811", "62812", "62813", "62821", "62822", "62823", "62851", "62852", "62853"}

// mobileRe: nomor HP sesudah pemisah dibuang, dengan atau tanpa 0 / 62 / 0062 (termasuk salah ketik "62 08..").
var mobileRe = regexp.MustCompile(`^(?:0062|62)?0?(8\d{7,12})$`)

// canonicalPhone menerima format apa pun (spasi, tanda hubung, titik, kurung, +62, karakter tak terlihat dari salin-tempel)
// dan mengembalikan 628... ; "" bila bukan nomor HP. Huruf tidak dibuang, jadi salah ketik tetap ditolak.
func canonicalPhone(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.Is(unicode.Cf, r) || r == '+' {
			return -1
		}
		return r
	}, s)
	if m := mobileRe.FindStringSubmatch(s); m != nil {
		return "62" + m[1]
	}
	return ""
}

// NormalizePhone: bentuk 628... bila nomor sah dan berawalan Telkomsel/by.U.
func NormalizePhone(s string) (string, bool) {
	p := canonicalPhone(s)
	ok := p != "" && slices.Contains(telkomselPrefix, p[:5])
	return p, ok
}

const MsgPhone = "Pakai nomor Telkomsel atau by.U, contoh 081234567890"

// Registration: isian Daftar mandiri. Kelas tidak ditanyakan (disimpan kosong).
type Registration struct {
	NISN     string `json:"nisn"`
	Name     string `json:"name"`
	Gender   string `json:"gender"`
	SchoolID int64  `json:"school_id"`
	Phone    string `json:"phone"`
}

var ErrRegistered = errors.New("NISN atau nomor sudah terdaftar. Coba Masuk, atau hubungi guru atau admin sekolah.")

// InputError: isian yang bisa diperbaiki pengguna; pesannya aman ditampilkan.
type InputError string

func (e InputError) Error() string { return string(e) }

// CheckRegistration merapikan isian dan memeriksanya, termasuk keunikan. Mengembalikan jenjang sekolah.
func CheckRegistration(ctx context.Context, db *pgxpool.Pool, in *Registration) (string, error) {
	in.NISN, in.Name = strings.TrimSpace(in.NISN), strings.TrimSpace(in.Name)
	phone, ok := NormalizePhone(in.Phone)
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 100:
		return "", InputError("Isi nama lengkap (maks 100 karakter)")
	case !nisnRe.MatchString(in.NISN):
		return "", InputError("NISN harus 10 angka")
	case in.Gender != "L" && in.Gender != "P":
		return "", InputError("Pilih jenis kelamin")
	case !ok:
		return "", InputError(MsgPhone)
	}
	in.Phone = phone
	level, err := Level(ctx, db, in.SchoolID)
	if err != nil {
		return "", err
	}
	if level == "" {
		return "", InputError("Pilih sekolah")
	}
	var used bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_students WHERE nisn=$1 OR telkomsel_number=$2)`, in.NISN, in.Phone).Scan(&used); err != nil {
		return "", err
	}
	if used {
		return "", ErrRegistered
	}
	return level, nil
}

// CreateStudent membuat siswa aktif; `also` berjalan di transaksi yang sama (kredensial milik modul auth), jadi keduanya jadi atau batal.
func CreateStudent(ctx context.Context, db *pgxpool.Pool, in Registration, level string, also func(pgx.Tx, int64) error) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO m_students (nisn, name, gender, education_level, class, id_school, telkomsel_number, status)
			VALUES ($1,$2,$3,$4,'',$5,$6,'active') RETURNING id_student`, in.NISN, in.Name, in.Gender, level, in.SchoolID, in.Phone).Scan(&id); err != nil {
			return err
		}
		return also(tx, id)
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return 0, ErrRegistered
	}
	return id, err
}

var ErrPhoneUsed = errors.New("Nomor itu tidak bisa dipakai. Pakai nomor lain, atau hubungi guru atau admin sekolah.")

// CheckNewPhone merapikan dan memeriksa nomor pengganti milik siswa `id`. ownOK: nomor yang sudah tercatat boleh dipakai
// (siswa belum terverifikasi dan membuktikan nomor tercatatnya lewat OTP).
func CheckNewPhone(ctx context.Context, db *pgxpool.Pool, id int64, raw string, ownOK bool) (string, error) {
	phone, ok := NormalizePhone(raw)
	if !ok {
		return "", InputError(MsgPhone)
	}
	var own, other bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_students WHERE id_student=$1 AND telkomsel_number=$2),
		EXISTS (SELECT 1 FROM m_students WHERE id_student<>$1 AND telkomsel_number=$2)`, id, phone).Scan(&own, &other); err != nil {
		return "", err
	}
	if own && !ownOK {
		return "", InputError("Itu nomormu yang sekarang. Isi nomor baru.")
	}
	if other {
		return "", ErrPhoneUsed
	}
	return phone, nil
}

// ChangePhone menyimpan nomor yang SUDAH terverifikasi; `also` berjalan di transaksi yang sama.
func ChangePhone(ctx context.Context, db *pgxpool.Pool, id int64, phone string, also func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE m_students SET telkomsel_number=$2 WHERE id_student=$1 AND status='active'`, id, phone)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("siswa tidak aktif atau tidak ada")
		}
		return also(tx)
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrPhoneUsed
	}
	return err
}

// FindByNISN: siswa AKTIF menurut NISN; nil bila tidak ada.
func FindByNISN(ctx context.Context, db *pgxpool.Pool, nisn string) (*Student, error) {
	var id int64
	err := db.QueryRow(ctx, `SELECT id_student FROM m_students WHERE nisn=$1 AND status='active'`, nisn).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return GetStudent(ctx, db, id)
}

// ActiveInSchool: siswa aktif satu sekolah (untuk password sementara massal), urut nama.
func ActiveInSchool(ctx context.Context, db *pgxpool.Pool, school int64) ([]Student, error) {
	rows, err := db.Query(ctx, `SELECT id_student, nisn, name FROM m_students WHERE id_school=$1 AND status='active' ORDER BY name, id_student`, school)
	if err != nil {
		return nil, err
	}
	var s Student
	out := []Student{}
	_, err = pgx.ForEachRow(rows, []any{&s.ID, &s.NISN, &s.Name}, func() error {
		out = append(out, s)
		return nil
	})
	return out, err
}

// SearchRoute: GET /api/sekolah/cari?q= (publik, untuk Daftar). Hanya data sekolah umum, tanpa PIC; maks 10 hasil.
func SearchRoute(mux *http.ServeMux, db *pgxpool.Pool, limit func(http.Handler) http.Handler) {
	mux.Handle("GET /api/sekolah/cari", limit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		type hit struct {
			ID    int64  `json:"id"`
			NPSN  string `json:"npsn"`
			Name  string `json:"name"`
			Level string `json:"education_level"`
			City  string `json:"city"`
		}
		out := []hit{}
		if len([]rune(q)) >= 3 && len(q) <= 100 {
			// % dan _ dari pengguna diperlakukan sebagai huruf biasa
			like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
			rows, err := db.Query(r.Context(), `SELECT s.id_school, s.npsn, s.name, s.education_level, c.name FROM m_schools s JOIN m_cities c USING (id_city)
				WHERE s.name ILIKE '%'||$1||'%' OR s.npsn LIKE $1||'%' ORDER BY s.name, s.id_school LIMIT 10`, like)
			if err != nil {
				dbErr(w, err, "")
				return
			}
			var h hit
			if _, err := pgx.ForEachRow(rows, []any{&h.ID, &h.NPSN, &h.Name, &h.Level, &h.City}, func() error {
				out = append(out, h)
				return nil
			}); err != nil {
				dbErr(w, err, "")
				return
			}
		}
		writeJSON(w, http.StatusOK, out)
	})))
}
