package competition

import "testing"

func TestJadwalMsg(t *testing.T) {
	for today, want := range map[string]string{
		"2026-11-24": "Belum waktunya: kompetisi dibuka tanggal 25-11-2026 (WIB).",
		"2026-11-25": "", // hari pertama ikut
		"2026-11-30": "", // hari terakhir ikut
		"2026-12-01": "Kompetisi sudah berakhir pada 30-11-2026 (WIB).",
	} {
		if got := jadwalMsg(today, "2026-11-25", "2026-11-30"); got != want {
			t.Errorf("%s: %q, harus %q", today, got, want)
		}
	}
}
