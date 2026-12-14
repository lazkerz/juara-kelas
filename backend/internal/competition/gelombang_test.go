package competition

import (
	"strings"
	"testing"
	"time"
)

func TestTigaGelombang(t *testing.T) {
	hari := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		menit int
		harap string
	}{
		{15, "09:00-10:00 11:00-12:00 13:00-14:00"},
		{60, "09:00-10:00 11:00-12:00 13:00-14:00"},
		{61, "09:00-10:00 12:00-13:00 15:00-16:00"},
		{300, "09:00-10:00 15:00-16:00 21:00-22:00"},
	} {
		d := time.Duration(c.menit) * time.Minute
		got, msg := tigaGelombang(hari, d)
		if msg != "" {
			t.Fatalf("%d menit: %s", c.menit, msg)
		}
		var teks []string
		for _, s := range got {
			teks = append(teks, s.Open.Format("15:04")+"-"+s.Close.Format("15:04"))
		}
		if s := strings.Join(teks, " "); s != c.harap {
			t.Errorf("%d menit: %s, harap %s", c.menit, s, c.harap)
		}
		if m := cekSesi(got, false, d, hari, hari); m != "" {
			t.Errorf("%d menit: hasil otomatis tidak lolos aturan: %s", c.menit, m)
		}
	}
	if _, msg := tigaGelombang(hari, 8*time.Hour); msg == "" {
		t.Error("durasi 8 jam seharusnya ditolak")
	}
}

func TestKeadaanGelombang(t *testing.T) {
	hari := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	list, _ := tigaGelombang(hari, 15*time.Minute)
	list[0], list[2] = list[2], list[0] // urutan isian tidak boleh berpengaruh
	for _, c := range []struct {
		jam   string
		boleh bool
		harap string
	}{
		{"08:59", false, "Sesi 1: Dibuka"},
		{"09:00", true, "Sesi 1: Bisa dimulai"},
		{"10:00", false, "Sesi 2: Dibuka"},
		{"13:59", true, "Sesi 3: Bisa dimulai"},
		{"14:00", false, "Semua sesi sudah ditutup"},
	} {
		x, _ := time.Parse("15:04", c.jam)
		boleh, ket := keadaanGelombang(hari.Add(time.Duration(x.Hour())*time.Hour+time.Duration(x.Minute())*time.Minute), list)
		if boleh != c.boleh || !strings.HasPrefix(ket, c.harap) {
			t.Errorf("%s: (%v, %q), harap (%v, %q...)", c.jam, boleh, ket, c.boleh, c.harap)
		}
	}
}
