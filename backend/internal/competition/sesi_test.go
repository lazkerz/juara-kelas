package competition

import (
	"strings"
	"testing"
	"time"
)

func TestCekSesi(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.Parse(fmtJam, s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	mulai, selesai := at("2026-11-25T00:00"), at("2026-11-27T00:00")
	s := func(nama, open, close string) sesi { return sesi{Name: nama, Open: at(open), Close: at(close)} }
	const d = 30 * time.Minute
	a := s("A", "2026-11-25T08:00", "2026-11-25T10:00")
	hariA := s("A", "2026-11-25T00:00", "2026-11-25T23:59")
	for _, c := range []struct {
		nama  string
		list  []sesi
		byDay bool
		harap string // "" = sah; selain itu potongan pesan
	}{
		{"tanpa sesi", []sesi{{Name: "A"}, {Name: "B"}}, false, ""},
		{"sebagian kosong", []sesi{a, {Name: "B"}}, false, "belum punya jadwal"},
		{"tepat sesudah durasi", []sesi{a, s("B", "2026-11-25T10:30", "2026-11-25T11:00")}, false, ""},
		{"kurang satu menit, urutan terbalik", []sesi{s("B", "2026-11-25T10:29", "2026-11-25T11:00"), a}, false, "25-11-2026 10.30"},
		{"sebelum tanggal acara", []sesi{s("A", "2026-11-24T23:00", "2026-11-25T01:00")}, false, "di luar tanggal"},
		{"batas mulai sesudah tanggal acara", []sesi{s("A", "2026-11-27T23:00", "2026-11-28T00:00")}, false, "di luar tanggal"},
		{"hari berurutan", []sesi{hariA, s("B", "2026-11-26T00:00", "2026-11-26T23:59")}, true, ""},
		{"dua mapel di hari yang sama", []sesi{hariA, s("B", "2026-11-25T00:00", "2026-11-25T23:59")}, true, "satu hari hanya untuk satu mapel"},
	} {
		got := cekSesi(c.list, c.byDay, d, mulai, selesai)
		if (c.harap == "") != (got == "") || !strings.Contains(got, c.harap) {
			t.Errorf("%s: %q", c.nama, got)
		}
	}
	batas := batasMulai(hariA.Close, true, d)
	for waktu, harap := range map[string]bool{"2026-11-24T23:59": false, "2026-11-25T00:00": true, "2026-11-25T23:28": true, "2026-11-25T23:29": false} {
		if boleh, _ := keadaanSesi(at(waktu), hariA.Open, batas); boleh != harap {
			t.Errorf("keadaanSesi %s = %v", waktu, boleh)
		}
	}
}
