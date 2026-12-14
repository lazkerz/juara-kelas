package competition

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// Sesi Campuran: 3 gelombang waktu untuk satu paket soal (nurul 2026-11-26). Siswa boleh mulai di gelombang mana saja, sekali.
// Aturannya sama dengan sesi per mapel menurut jam: close = batas mulai, dan antar gelombang tidak boleh tumpang tindih (cekSesi).
const jumlahGelombang = 3

// gelombangKosong: SubjectID dipakai sebagai nomor gelombang supaya isiSesi dan cekSesi bisa dipakai apa adanya.
func gelombangKosong() []sesi {
	out := make([]sesi, jumlahGelombang)
	for i := range out {
		out[i] = sesi{SubjectID: int64(i + 1), Name: strconv.Itoa(i + 1)}
	}
	return out
}

// tigaGelombang: isian otomatis pada tanggal mulai acara. Mulai 09.00, batas mulai 1 jam, jarak minimal 2 jam;
// bila durasinya panjang, gelombang berikutnya digeser ke jam bulat sesudah percobaan sebelumnya pasti selesai.
func tigaGelombang(mulai time.Time, durasi time.Duration) ([]sesi, string) {
	out := gelombangKosong()
	open := mulai.Add(9 * time.Hour)
	for i := range out {
		out[i].Open, out[i].Close = open, open.Add(time.Hour)
		if !out[i].Close.Before(mulai.AddDate(0, 0, 1)) {
			return nil, "Durasi terlalu panjang untuk 3 sesi dalam satu hari. Isi jadwalnya sendiri di tanggal berbeda."
		}
		bebas := out[i].Close.Add(durasi).Add(time.Hour - time.Nanosecond).Truncate(time.Hour)
		if dua := open.Add(2 * time.Hour); dua.After(bebas) {
			bebas = dua
		}
		open = bebas
	}
	return out, ""
}

// keadaanGelombang: bolehkah percobaan BARU dimulai sekarang menurut salah satu gelombang, dan keterangan untuk siswa.
func keadaanGelombang(sekarang time.Time, list []sesi) (bool, string) {
	urut := slices.Clone(list)
	slices.SortFunc(urut, func(a, b sesi) int { return a.Open.Compare(b.Open) })
	for _, s := range urut {
		if sekarang.Before(s.Close) {
			boleh, ket := keadaanSesi(sekarang, s.Open, s.Close)
			return boleh, "Sesi " + s.Name + ": " + ket
		}
	}
	return false, "Semua sesi sudah ditutup"
}

// loadGelombang: kosong bila kompetisi tidak memakai sesi Campuran.
func loadGelombang(ctx context.Context, q querier, comp int64) ([]sesi, error) {
	rows, err := q.Query(ctx, `SELECT session_no, session_open, session_close FROM m_mix_sessions WHERE id_competition=$1 ORDER BY session_no`, comp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sesi
	for rows.Next() {
		var s sesi
		if err := rows.Scan(&s.SubjectID, &s.Open, &s.Close); err != nil {
			return nil, err
		}
		s.Name = strconv.FormatInt(s.SubjectID, 10)
		out = append(out, s)
	}
	return out, rows.Err()
}
