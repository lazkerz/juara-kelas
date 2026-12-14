package competition

import "testing"

// Rumus lama Batch 1-3 (800 + 200*sisa/batas), dipertahankan di sini hanya sebagai pembanding: linear-v1 dengan 800/1000 harus identik.
func rumusLama(limit, left int) int {
	if limit <= 0 {
		return 800
	}
	return 800 + 200*min(max(left, 0), limit)/limit
}

func TestLinearV1(t *testing.T) {
	for _, c := range []struct {
		name                          string
		base, mx, limit, elapsed, want int
	}{
		{"seimbang: langsung dijawab", 800, 1000, 30000, 0, 1000},
		{"seimbang: setengah waktu", 800, 1000, 30000, 15000, 900},
		{"seimbang: habis", 800, 1000, 30000, 30000, 800},
		{"seimbang: lewat batas (grace) tidak menambah", 800, 1000, 30000, 45000, 800},
		{"seimbang: elapsed negatif dinormalkan", 800, 1000, 30000, -5, 1000},
		{"seimbang: 5 dtk dari 30", 800, 1000, 30000, 5000, 966},
		{"kahoot classic: tengah", 500, 1000, 30000, 15000, 750},
		{"kahoot classic: 5 dtk dari 30", 500, 1000, 30000, 5000, 916},
		{"kustom 600/1000: 5 dtk dari 30", 600, 1000, 30000, 5000, 933},
		{"M = B: tanpa bonus", 700, 700, 30000, 0, 700},
		{"batas nol -> poin dasar", 800, 1000, 0, 5, 800},
		{"batas negatif -> poin dasar", 800, 1000, -1, 5, 800},
		{"M besar, durasi 300 menit tanpa overflow", 100, 1000000, 300 * 60 * 1000, 1, 100 + int(int64(1000000-100)*(300*60*1000-1)/(300*60*1000))},
	} {
		if got := linearV1(c.base, c.mx, c.limit, c.elapsed); got != c.want {
			t.Errorf("%s: linearV1(%d,%d,%d,%d)=%d, mau %d", c.name, c.base, c.mx, c.limit, c.elapsed, got, c.want)
		}
	}
}

// linear-v1 dengan 800/1000 harus identik angka demi angka dengan rumus Batch 1-3 (migrasi 00016 tidak boleh mengubah arti skor).
func TestLinearV1SamaDenganRumusLama(t *testing.T) {
	for _, limit := range []int{1000, 7000, 30000, 45000, 135000, 18000000} {
		for _, elapsed := range []int{-10, 0, 1, 999, limit / 3, limit / 2, limit - 1, limit, limit + 15000} {
			if got, want := linearV1(800, 1000, limit, elapsed), rumusLama(limit, limit-elapsed); got != want {
				t.Fatalf("limit=%d elapsed=%d: linearV1=%d, rumus lama=%d", limit, elapsed, got, want)
			}
		}
	}
}

// Registri: 'legacy' dan nama tak dikenal tidak punya implementasi, jadi tidak pernah bisa menilai.
func TestRegistriRumus(t *testing.T) {
	if formulas["linear-v1"] == nil {
		t.Error("linear-v1 harus terdaftar")
	}
	for _, n := range []string{"legacy", "linear-v2", ""} {
		if formulas[n] != nil {
			t.Errorf("%q tidak boleh punya implementasi", n)
		}
	}
}

func TestTimeLimit(t *testing.T) {
	// 10 menit, bobot easy2/medium3/hard4: 2 soal easy + 2 medium + 1 hard = 14 bobot
	w := []int{2, 2, 3, 3, 4}
	sum := 0
	for _, x := range w {
		sum += x
	}
	total := 0
	for _, x := range w {
		total += timeLimit(600, x, sum)
	}
	if d := total - 600; d < -len(w) || d > len(w) { // pembulatan per soal: selisih maks setengah dtk per soal
		t.Errorf("jumlah jatah %d jauh dari 600", total)
	}
	if got := timeLimit(600, 4, sum); got <= timeLimit(600, 2, sum) {
		t.Error("bobot lebih besar harus dapat waktu lebih lama")
	}
	if timeLimit(600, 1, 0) != 60 {
		t.Error("tanpa bobot -> 60 dtk")
	}
	if timeLimit(1, 1, 100) != 1 {
		t.Error("minimal 1 dtk")
	}
}

func TestTieredV1(t *testing.T) {
	// Tabel permintaan: base 5, max 10, 6 tingkat, batas 60 dtk.
	for _, c := range []struct{ ms, want int }{
		{0, 10}, {10000, 10}, {10001, 9}, {20000, 9}, {20001, 8}, {30000, 8}, {30001, 7}, {40000, 7},
		{40001, 6}, {50000, 6}, {50001, 5}, {59000, 5}, {59999, 5}, {60000, 0}, {75000, 0}, {-5, 10},
	} {
		if got := tieredV1(5, 10, 6, 60000, c.ms); got != c.want {
			t.Errorf("tabel elapsed=%d: poin=%d, mau %d", c.ms, got, c.want)
		}
	}
	for _, c := range []struct {
		name                            string
		base, mx, tiers, limit, elapsed, want int
	}{
		{"1 tingkat: selalu max", 5, 10, 1, 60000, 59999, 10},
		{"tingkat 0 dianggap 1", 5, 10, 0, 60000, 100, 10},
		{"base = max", 7, 7, 6, 60000, 59999, 7},
		{"2 tingkat: awal max", 5, 10, 2, 60000, 30000, 10},
		{"2 tingkat: akhir base", 5, 10, 2, 60000, 30001, 5},
		{"tak habis dibagi (B5 M10 n4): tingkat 1", 5, 10, 4, 60000, 15001, 8},
		{"tak habis dibagi: tingkat 2", 5, 10, 4, 60000, 30001, 6},
		{"tak habis dibagi: tingkat terakhir = base", 5, 10, 4, 60000, 59999, 5},
		{"batas 45 dtk: tingkat 7,5 dtk", 5, 10, 6, 45000, 7501, 9},
		{"batas 1 dtk, elapsed 0", 5, 10, 6, 1000, 0, 10},
		{"batas nol -> 0", 5, 10, 6, 0, 0, 0},
		{"skala besar tanpa overflow", 100, 1000000, 100, 300 * 60 * 1000, 300*60*1000 - 1, 100},
	} {
		if got := tieredV1(c.base, c.mx, c.tiers, c.limit, c.elapsed); got != c.want {
			t.Errorf("%s: poin=%d, mau %d", c.name, got, c.want)
		}
	}
	// Sifat: tak menaik terhadap waktu, dalam [base, max] sebelum batas, 0 sesudahnya.
	for _, n := range []int{2, 3, 6, 7, 20, 201} {
		prev := 1 << 30
		for e := 0; e < 60000; e += 37 {
			p := tieredV1(5, 10, n, 60000, e)
			if p > prev || p < 5 || p > 10 {
				t.Fatalf("n=%d elapsed=%d: poin=%d (sebelumnya %d)", n, e, p, prev)
			}
			prev = p
		}
	}
}

// Registri: linear-v1 lewat registri sama dengan linearV1 (parameter tingkat diabaikan); tiered-v1 terdaftar.
func TestRegistriLinearTidakBerubah(t *testing.T) {
	for _, c := range []struct{ base, mx, limit, elapsed int }{{800, 1000, 30000, 0}, {800, 1000, 30000, 15000}, {500, 1000, 30000, 5000}, {800, 1000, 30000, 45000}, {700, 700, 30000, 0}} {
		for _, tiers := range []int{0, 6, 100} {
			if got, want := formulas["linear-v1"](c.base, c.mx, tiers, c.limit, c.elapsed), linearV1(c.base, c.mx, c.limit, c.elapsed); got != want {
				t.Errorf("linear-v1 %+v tiers=%d: %d, mau %d", c, tiers, got, want)
			}
		}
	}
	if formulas["tiered-v1"] == nil || formulas["legacy"] != nil {
		t.Error("registri harus berisi tiered-v1 dan tanpa legacy")
	}
}

func TestLimitsOfDetikPerKesulitan(t *testing.T) {
	diff := map[int64]string{1: "easy", 2: "medium", 3: "hard"}
	got := limitsOf(60, map[string]int{"easy": 2, "medium": 3, "hard": 4}, map[string]int{"easy": 20, "medium": 30, "hard": 45}, diff, []int64{1, 2, 3})
	if got[1] != 20000 || got[2] != 30000 || got[3] != 45000 {
		t.Fatalf("detik langsung salah: %v", got)
	}
	old := limitsOf(60, map[string]int{"easy": 2, "medium": 3, "hard": 4}, map[string]int{}, diff, []int64{1, 2, 3}) // tanpa detik = rumus lama
	if old[1]+old[2]+old[3] != 3600000 {
		t.Fatalf("rumus lama berubah: %v", old)
	}
}
