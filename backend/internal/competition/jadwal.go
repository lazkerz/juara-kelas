package competition

import "time"

// Tanggal kompetisi dinilai menurut WIB; tanggal mulai dan selesai sama-sama termasuk.
const hariIniWIB = `(now() AT TIME ZONE 'Asia/Jakarta')::date`

// jadwalMsg: kosong bila hari ini ada dalam jadwal; selain itu pesan untuk siswa. Tanggal berformat YYYY-MM-DD (urut secara teks).
func jadwalMsg(today, start, end string) string {
	tanggal := func(iso string) string {
		t, err := time.Parse(time.DateOnly, iso)
		if err != nil {
			return iso
		}
		return t.Format("02-01-2006")
	}
	switch {
	case today < start:
		return "Belum waktunya: kompetisi dibuka tanggal " + tanggal(start) + " (WIB)."
	case today > end:
		return "Kompetisi sudah berakhir pada " + tanggal(end) + " (WIB)."
	}
	return ""
}
