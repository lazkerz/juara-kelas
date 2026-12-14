package competition

import "testing"

func TestGuruAccess(t *testing.T) {
	const mine, other = int64(7), int64(8)
	for _, c := range []struct {
		name, kind, status string
		all                bool
		ids                []int64
		school             int64
		own, participates  bool
	}{
		{"challenge sekolah sendiri (draf)", "challenge", "draft", false, []int64{mine}, mine, true, false},
		{"challenge sekolah lain", "challenge", "active", false, []int64{other}, mine, false, false},
		{"challenge tanpa sekolah", "challenge", "draft", false, nil, mine, false, false},
		{"challenge rusak: dua sekolah", "challenge", "active", false, []int64{mine, other}, mine, false, false},
		{"kompetisi draf tidak terlihat", "kompetisi", "draft", true, []int64{mine}, mine, false, false},
		{"kompetisi sekolah terdaftar", "kompetisi", "active", false, []int64{other, mine}, mine, false, true},
		{"kompetisi satu sekolah tetap bukan milik guru", "kompetisi", "finished", false, []int64{mine}, mine, false, true},
		{"kompetisi sekolah tidak terdaftar", "kompetisi", "active", false, []int64{other}, mine, false, false},
		{"kompetisi semua sekolah sejenjang", "kompetisi", "active", true, nil, mine, false, true},
		{"akun tanpa sekolah", "kompetisi", "active", true, nil, 0, false, false},
	} {
		own, part := guruAccess(c.kind, c.status, "SMA", c.all, c.ids, c.school, "SMA")
		if own != c.own || part != c.participates {
			t.Errorf("%s: own=%v participates=%v", c.name, own, part)
		}
	}
	if _, part := guruAccess("kompetisi", "active", "SMP", true, nil, mine, "SMA"); part {
		t.Error("semua sekolah jenjang lain tidak boleh terlihat")
	}
}
