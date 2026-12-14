package competition

import "testing"

func TestAdminScoreOK(t *testing.T) {
	def := [3]int{800, 1000, 4}
	baru := [3]int{} // kompetisi baru
	khusus := [3]int{500, 5000, 10}
	for _, c := range []struct {
		nama        string
		v, cur, def [3]int
		want        bool
	}{
		{"standar", def, baru, def, true},
		{"standar dibatasi 1000", [3]int{800, 1000, 4}, baru, [3]int{800, 2000, 4}, true},
		{"poin sama", [3]int{10, 15, 4}, baru, def, true},
		{"poin sama batas atas", [3]int{100, 150, 4}, baru, def, true},
		{"poin sama di bawah batas", [3]int{9, 14, 4}, baru, def, false},
		{"poin sama di atas batas", [3]int{101, 152, 4}, baru, def, false},
		{"poin sama bonus bukan 50%", [3]int{10, 20, 4}, baru, def, false},
		{"poin sama lama 1000 tidak ditawarkan lagi", [3]int{1000, 1000, 4}, baru, def, false},
		{"edit kompetisi lama 1000 tanpa mengubah skor", [3]int{1000, 1000, 4}, [3]int{1000, 1000, 4}, def, true},
		{"edit tanpa mengubah skor kustom admin", khusus, khusus, def, true},
		{"poin sama atas kompetisi kustom", [3]int{10, 15, 10}, khusus, def, true},
		{"kembali ke standar", def, khusus, def, true},
		{"poin dasar kustom", [3]int{500, 1000, 4}, baru, def, false},
		{"poin maksimal kustom", [3]int{800, 10000, 4}, baru, def, false},
		{"tingkat kustom", [3]int{800, 1000, 99}, baru, def, false},
		{"poin sama tingkat kustom", [3]int{10, 15, 99}, baru, def, false},
	} {
		if got := adminScoreOK(c.v, c.cur, c.def); got != c.want {
			t.Errorf("%s: dapat %v, harus %v", c.nama, got, c.want)
		}
	}
}
