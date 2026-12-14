package competition

import (
	"reflect"
	"slices"
	"testing"
)

func TestParseQuestions(t *testing.T) {
	lines := []string{
		"LATIHAN SOAL BAHASA INDONESIA",
		"Tingkat SMA · 20 Soal Pilihan Ganda",
		"Petunjuk: Bacalah setiap teks dengan cermat (a, b,",
		"c, atau d).", // lanjutan petunjuk: diabaikan
		"Teks 1 (untuk soal nomor 1–2 dan 4)",
		"Plastik sulit terurai.",
		"Kurangi pemakaian plastik.",
		"1. Gagasan utama teks adalah ....",
		"a. Plastik sulit terurai.",
		"b. Sampah plastik harus diatasi",
		"bersama.", // lanjutan pilihan
		"c. Tas belanja mudah.",
		"d. Biota laut punah.",
		"Bahasa Indonesia · Latihan Soal SMA · Halaman 1", // footer: dibuang
		"2. Kata akibatnya menyatakan hubungan ....",
		"a. Pertentangan", "b. Sebab-akibat", "c. Perbandingan", "d. Waktu",
		"3. Soal tanpa pilihan lengkap ....",
		"a. Satu", "b. Dua",
		"Puisi (untuk soal nomor 4)",
		"Senja memeluk bukit,",
		"burung pulang.",
		"4. Suasana puisi adalah ....",
		"a. Hangat", "b. Sedih", "c. Marah", "d. Tegang",
		"KUNCI JAWABAN — Bahasa Indonesia",
		"1. B 2. B 3. C 4. A",
		"Pembahasan Singkat",
		"1. Gagasan utama ada di kalimat",
		"terakhir.",
		"2. Akibat = sebab-akibat.",
	}
	p := ParseQuestions(lines)
	if p.Subject != "BAHASA INDONESIA" {
		t.Fatalf("mapel = %q", p.Subject)
	}
	if len(p.Questions) != 4 || len(p.Passages) != 2 {
		t.Fatalf("soal=%d bacaan=%d", len(p.Questions), len(p.Passages))
	}
	if got := p.Passages[0].Nos; !reflect.DeepEqual(got, []int{1, 2, 4}) {
		t.Errorf("nomor bacaan 1 = %v", got)
	}
	if p.Passages[1].Body != "Senja memeluk bukit,\nburung pulang." {
		t.Errorf("puisi harus menjaga baris: %q", p.Passages[1].Body)
	}
	// bacaan 2 (Puisi, soal 4) menimpa bacaan 1 untuk soal 4
	for i, want := range []int{1, 1, 0, 2} {
		if p.Questions[i].Passage != want {
			t.Errorf("soal %d bacaan = %d, mau %d", i+1, p.Questions[i].Passage, want)
		}
	}
	q1 := p.Questions[0]
	if q1.Options[1].Text != "Sampah plastik harus diatasi bersama." || q1.Correct != "B" {
		t.Errorf("soal 1 salah baca: %+v", q1)
	}
	if q1.Explanation != "Gagasan utama ada di kalimat terakhir." {
		t.Errorf("pembahasan: %q", q1.Explanation)
	}
	if HardFlags(q1.Flags) != 0 {
		t.Errorf("soal 1 seharusnya bersih: %v", q1.Flags)
	}
	if f := p.Questions[2].Flags; !reflect.DeepEqual(f, []string{FlagFewOptions, FlagBadKey}) {
		t.Errorf("soal 3 flags = %v", f) // punya kunci C tapi hanya 2 pilihan -> kurang + kunci tak cocok
	}
}

func TestParseQuestionsNoKey(t *testing.T) {
	p := ParseQuestions([]string{"1. Soal?", "a. A", "b. B", "c. C", "d. D"})
	if len(p.Warnings) == 0 || !contains(p.Questions[0].Flags, FlagNoKey) {
		t.Errorf("harus memperingatkan tanpa kunci: %+v", p)
	}
	if len(ParseQuestions([]string{"teks biasa"}).Warnings) == 0 {
		t.Error("PDF tanpa soal harus memberi peringatan")
	}
}

func TestPageLinesScripts(t *testing.T) {
	runs := []run{
		{s: "x", x: 0, y: 100, w: 5, fs: 10},
		{s: "2", x: 5, y: 105, w: 4, fs: 8}, // pangkat
		{s: " ", x: 9, y: 100, w: 3, fs: 10},
		{s: "x", x: 12, y: 100, w: 5, fs: 10},
		{s: "1", x: 17, y: 97.5, w: 4, fs: 8}, // indeks
		{s: "Halaman 1", x: 0, y: 20, w: 40, fs: 8},
	}
	got := pageLines(runs)
	if len(got) != 2 || got[0] != "x^2 x_1" || got[1] != "\t\tHalaman 1" {
		t.Errorf("pageLines = %q", got)
	}
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// Soal yang menyebut gambar/grafik/tabel diberi penanda perlu_gambar (hard), soal biasa tidak.
func TestParseFlagsImage(t *testing.T) {
	p := ParseQuestions([]string{
		"1. Perhatikan gambar berikut ....", "a. A", "b. B", "c. C", "d. D",
		"2. Ibu kota Indonesia adalah ....", "a. A", "b. B", "c. C", "d. D",
		"KUNCI JAWABAN", "1. A 2. B",
	})
	if len(p.Questions) != 2 || !slices.Contains(p.Questions[0].Flags, FlagImage) || slices.Contains(p.Questions[1].Flags, FlagImage) {
		t.Fatalf("flags: %+v", p.Questions)
	}
}
