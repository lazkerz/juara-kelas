package competition

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Sesi per mapel: kapan mapel boleh MULAI dikerjakan. Semua waktu adalah jam dinding WIB (kolom timestamp tanpa zona).
// Menurut jam, close = batas mulai: yang sudah mulai mendapat durasi penuh walau lewat close. Menurut hari, close = hari terakhir
// 23.59 dan batas mulai = close dikurangi durasi, supaya semua percobaan selesai sebelum hari berganti.

const (
	fmtJam  = "2006-01-02T15:04" // format <input type="datetime-local">
	fmtHari = time.DateOnly
	nowWIB  = `(now() AT TIME ZONE 'Asia/Jakarta')`
)

type sesi struct {
	SubjectID   int64
	Name        string
	Open, Close time.Time // nol = belum diatur
}

func batasMulai(close time.Time, byDay bool, durasi time.Duration) time.Time {
	if byDay {
		return close.Add(-durasi)
	}
	return close
}

func waktuSiswa(t time.Time) string { return t.Format("02-01-2006 15.04") + " WIB" }

// cekSesi: "" bila jadwal sah: tidak diatur sama sekali, ATAU semua mapel punya sesi di dalam tanggal acara dan sesi berikutnya
// baru dibuka sesudah semua percobaan sesi sebelumnya pasti selesai (batas mulai + durasi).
func cekSesi(list []sesi, byDay bool, durasi time.Duration, mulai, selesai time.Time) string {
	if !slices.ContainsFunc(list, func(s sesi) bool { return !s.Open.IsZero() }) {
		return ""
	}
	for _, s := range list {
		switch {
		case s.Open.IsZero():
			return "Mapel " + s.Name + " belum punya jadwal sesi. Isi semua mapel, atau kosongkan semuanya."
		case !batasMulai(s.Close, byDay, durasi).After(s.Open):
			return "Sesi " + s.Name + ": waktu selesai harus sesudah waktu buka."
		case s.Open.Before(mulai) || !s.Close.Before(selesai.AddDate(0, 0, 1)):
			return fmt.Sprintf("Sesi %s di luar tanggal acara (%s s/d %s).", s.Name, mulai.Format("02-01-2006"), selesai.Format("02-01-2006"))
		}
	}
	urut := slices.Clone(list)
	slices.SortStableFunc(urut, func(a, b sesi) int { return a.Open.Compare(b.Open) })
	for i := 1; i < len(urut); i++ {
		sebelum := urut[i-1]
		paling := batasMulai(sebelum.Close, byDay, durasi).Add(durasi)
		if urut[i].Open.Before(paling) {
			if byDay {
				return fmt.Sprintf("Sesi %s dan %s tumpang tindih: satu hari hanya untuk satu mapel.", sebelum.Name, urut[i].Name)
			}
			return fmt.Sprintf("Sesi %s tumpang tindih dengan %s: paling cepat dibuka %s (batas mulai %s ditambah durasi %d menit).",
				urut[i].Name, sebelum.Name, waktuSiswa(paling), sebelum.Name, int(durasi.Minutes()))
		}
	}
	return ""
}

// keadaanSesi: bolehkah percobaan BARU dimulai sekarang, dan keterangan untuk siswa.
func keadaanSesi(sekarang, open, batas time.Time) (bool, string) {
	switch {
	case sekarang.Before(open):
		return false, "Dibuka " + waktuSiswa(open)
	case !sekarang.Before(batas):
		return false, "Sudah ditutup " + waktuSiswa(batas)
	}
	return true, "Bisa dimulai sampai " + waktuSiswa(batas)
}

type querier interface {
	queryer
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type jadwalSesi struct {
	List           []sesi
	Gelombang      []sesi // hanya Campuran; kosong = tanpa sesi
	ByDay, Mix     bool
	Durasi         time.Duration
	Mulai, Selesai time.Time
	Status         string
}

func (j jadwalSesi) cek() string {
	if j.Mix { // Campuran: satu kuis untuk semua mapel, jadwal per mapel tidak dipakai; yang berlaku 3 gelombang
		return cekSesi(j.Gelombang, false, j.Durasi, j.Mulai, j.Selesai)
	}
	return cekSesi(j.List, j.ByDay, j.Durasi, j.Mulai, j.Selesai)
}

func loadJadwalSesi(ctx context.Context, q querier, comp int64) (j jadwalSesi, err error) {
	var menit int
	if err = q.QueryRow(ctx, `SELECT session_by_day, mix, duration_minutes, start_date::timestamp, end_date::timestamp, status FROM m_competitions WHERE id_competition=$1`, comp).
		Scan(&j.ByDay, &j.Mix, &menit, &j.Mulai, &j.Selesai, &j.Status); err != nil {
		return
	}
	j.Durasi = time.Duration(menit) * time.Minute
	if j.Mix {
		if j.Gelombang, err = loadGelombang(ctx, q, comp); err != nil {
			return
		}
	}
	rows, err := q.Query(ctx, `SELECT cs.id_subject, s.name, cs.session_open, cs.session_close FROM m_competition_subjects cs JOIN m_subjects s USING (id_subject)
		WHERE cs.id_competition=$1 ORDER BY s.name`, comp)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s sesi
		var open, close *time.Time
		if err = rows.Scan(&s.SubjectID, &s.Name, &open, &close); err != nil {
			return
		}
		if open != nil && close != nil {
			s.Open, s.Close = *open, *close
		}
		j.List = append(j.List, s)
	}
	return j, rows.Err()
}

type sesiIn struct {
	ByDay    bool `json:"by_day"`
	Auto     bool `json:"auto"` // Campuran saja: isi 3 gelombang otomatis pada tanggal mulai
	Sessions []struct {
		SubjectID int64  `json:"subject_id"`
		Open      string `json:"open"`
		Close     string `json:"close"`
	} `json:"sessions"` // kosong = tanpa sesi (mengikuti tanggal acara)
}

// isiSesi memasang isian ke daftar mapel; "" bila formatnya sah dan setiap isian cocok dengan satu mapel acara.
func isiSesi(list []sesi, in sesiIn) string {
	for _, x := range in.Sessions {
		i := slices.IndexFunc(list, func(s sesi) bool { return s.SubjectID == x.SubjectID })
		if i < 0 || !list[i].Open.IsZero() {
			return "Daftar sesi tidak sesuai mapel acara"
		}
		layout := fmtJam
		if in.ByDay {
			layout = fmtHari
		}
		open, e1 := time.Parse(layout, x.Open)
		close, e2 := time.Parse(layout, x.Close)
		if e1 != nil || e2 != nil {
			return "Isi waktu buka dan selesai sesi " + list[i].Name
		}
		if in.ByDay {
			close = close.Add(23*time.Hour + 59*time.Minute)
		}
		if !close.After(open) {
			return "Sesi " + list[i].Name + ": waktu selesai harus sesudah waktu buka."
		}
		list[i].Open, list[i].Close = open, close
	}
	return ""
}

// setSessions: PUT /api/admin/kompetisi/{id}/sesi. Menyimpan seluruh jadwal sekaligus supaya aturan tumpang tindih selalu diperiksa utuh.
func (h *handler) setSessions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	var in sesiIn
	if !ok || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil {
		writeErr(w, http.StatusBadRequest, "data tidak valid")
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	// dikunci supaya Publish tidak bisa menyelip di antara pemeriksaan dan penyimpanan
	if _, err = tx.Exec(ctx, `SELECT 1 FROM m_competitions WHERE id_competition=$1 FOR UPDATE`, id); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	j, err := loadJadwalSesi(ctx, tx, id)
	switch {
	case err == pgx.ErrNoRows:
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	case j.Status != "draft":
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	case in.Auto && !j.Mix:
		writeErr(w, http.StatusBadRequest, "Isi otomatis hanya untuk kompetisi Campuran")
		return
	case j.Mix:
		h.simpanGelombang(w, r, tx, id, j, in)
		return
	}
	j.ByDay = in.ByDay
	for i := range j.List {
		j.List[i].Open, j.List[i].Close = time.Time{}, time.Time{}
	}
	msg := isiSesi(j.List, in)
	if msg == "" {
		msg = j.cek()
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE m_competitions SET session_by_day=$2 WHERE id_competition=$1`, id, in.ByDay && len(in.Sessions) > 0)
	for i := 0; err == nil && i < len(j.List); i++ {
		s := j.List[i]
		var open, close *time.Time
		if !s.Open.IsZero() {
			open, close = &s.Open, &s.Close
		}
		_, err = tx.Exec(ctx, `UPDATE m_competition_subjects SET session_open=$3, session_close=$4 WHERE id_competition=$1 AND id_subject=$2`, id, s.SubjectID, open, close)
	}
	if err != nil || tx.Commit(ctx) != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// simpanGelombang: PUT sesi untuk Campuran. Isinya otomatis, 3 baris (subject_id = nomor sesi), atau kosong (tanpa sesi).
func (h *handler) simpanGelombang(w http.ResponseWriter, r *http.Request, tx pgx.Tx, id int64, j jadwalSesi, in sesiIn) {
	ctx := r.Context()
	var list []sesi
	msg := ""
	switch {
	case in.Auto:
		list, msg = tigaGelombang(j.Mulai, j.Durasi)
	case len(in.Sessions) == jumlahGelombang && !in.ByDay:
		list = gelombangKosong()
		msg = isiSesi(list, in)
	case len(in.Sessions) > 0:
		msg = "Sesi Campuran harus 3, diatur menurut jam"
	}
	if msg == "" {
		j.Gelombang = list
		msg = j.cek()
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	_, err := tx.Exec(ctx, `DELETE FROM m_mix_sessions WHERE id_competition=$1`, id)
	for i := 0; err == nil && i < len(list); i++ {
		_, err = tx.Exec(ctx, `INSERT INTO m_mix_sessions (id_competition, session_no, session_open, session_close) VALUES ($1,$2,$3,$4)`, id, list[i].SubjectID, list[i].Open, list[i].Close)
	}
	if err != nil || tx.Commit(ctx) != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// isiWaktu mengisi Bisa dan Ket tiap mapel: sisa waktu yang sedang dikerjakan, atau jadwal untuk yang belum dimulai.
func (h *handler) isiWaktu(ctx context.Context, comp, siswa int64, out []mapelItem) error {
	j, err := loadJadwalSesi(ctx, h.db, comp)
	if err != nil {
		return err
	}
	var sekarang time.Time
	var today string
	if err := h.db.QueryRow(ctx, `SELECT `+nowWIB+`, to_char(`+hariIniWIB+`,'YYYY-MM-DD')`).Scan(&sekarang, &today); err != nil {
		return err
	}
	sisa := map[int64]int{} // menit, dibulatkan ke atas
	rows, err := h.db.Query(ctx, `SELECT id_subject, ceil(extract(epoch FROM clock_start + make_interval(mins => duration_minutes) - now()) / 60)::int
		FROM t_attempts WHERE id_competition=$1 AND id_student=$2 AND status='in_progress' AND clock_start IS NOT NULL AND duration_minutes IS NOT NULL`, comp, siswa)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m int
		if err := rows.Scan(&id, &m); err != nil {
			return err
		}
		sisa[id] = m
	}
	if err := rows.Err(); err != nil {
		return err
	}
	acara := jadwalMsg(today, j.Mulai.Format(fmtHari), j.Selesai.Format(fmtHari))
	for i := range out {
		it := &out[i]
		switch it.Status {
		case "finished":
		case "in_progress": // yang sudah dimulai selalu boleh dibuka lagi; server yang menutup bila waktunya habis
			it.Bisa = true
			if m, ok := sisa[it.IDSubject]; ok && m > 0 {
				it.Ket = fmt.Sprintf("Sisa waktu %d menit", m)
			} else if ok {
				it.Ket = "Waktu habis"
			}
		default:
			it.Bisa, it.Ket = acara == "", acara
			if acara == "" && len(j.Gelombang) > 0 {
				it.Bisa, it.Ket = keadaanGelombang(sekarang, j.Gelombang)
			}
			if k := slices.IndexFunc(j.List, func(s sesi) bool { return s.SubjectID == it.IDSubject }); acara == "" && !j.Mix && k >= 0 && !j.List[k].Open.IsZero() {
				it.Bisa, it.Ket = keadaanSesi(sekarang, j.List[k].Open, batasMulai(j.List[k].Close, j.ByDay, j.Durasi))
			}
		}
	}
	return nil
}

// sesiMsg: kosong bila percobaan baru boleh dimulai menurut sesi mapel ini (atau mapel tidak punya sesi).
func (h *handler) sesiMsg(ctx context.Context, comp, subject int64) (string, error) {
	j, err := loadJadwalSesi(ctx, h.db, comp)
	if err != nil {
		return "", err
	}
	if len(j.Gelombang) > 0 {
		var kini time.Time
		if err := h.db.QueryRow(ctx, `SELECT `+nowWIB).Scan(&kini); err != nil {
			return "", err
		}
		if boleh, ket := keadaanGelombang(kini, j.Gelombang); !boleh {
			return ket + ".", nil
		}
		return "", nil
	}
	var byDay bool
	var menit int
	var open, close, sekarang time.Time
	err = h.db.QueryRow(ctx, `SELECT c.session_by_day, c.duration_minutes, cs.session_open, cs.session_close, `+nowWIB+`
		FROM m_competition_subjects cs JOIN m_competitions c USING (id_competition)
		WHERE cs.id_competition=$1 AND cs.id_subject=$2 AND cs.session_open IS NOT NULL AND NOT c.mix`, comp, subject).Scan(&byDay, &menit, &open, &close, &sekarang)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if boleh, ket := keadaanSesi(sekarang, open, batasMulai(close, byDay, time.Duration(menit)*time.Minute)); !boleh {
		return "Sesi mapel ini: " + ket + ".", nil
	}
	return "", nil
}
