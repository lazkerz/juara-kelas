package competition

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestKunciKetik(t *testing.T) {
	for in, want := range map[string]string{
		"1.B 2.C 3.A":                           "1. B|2. C|3. A",
		"1B2C3A":                                "1. B|2. C|3. A",
		"KUNCI JAWABAN:\n1) b, 2 = c;\n10 - D.": "1. B|2. C|10. D",
		"1.B 1.B":                               "1. B|1. B",
	} {
		got, err := KunciKetik(in)
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%q: dapat %v %v, harus %s", in, got, err, want)
		}
	}
	// ditolak seluruhnya, bukan ditebak sebagian
	for _, in := range []string{"", "BCAD", "1-5 BBCAD", "1.B 2.E", "1.B dua C", "1.Bagus", "1.B 1.C"} {
		if got, err := KunciKetik(in); err == nil {
			t.Errorf("%q harus ditolak, dapat %v", in, got)
		}
	}
}

func TestGabungKunci(t *testing.T) {
	soal := []string{"1. Satu?", "a. x", "b. y", "c. z", "d. w", "2. Dua?", "a. x", "b. y", "c. z", "d. w"}
	lines, err := GabungKunci(soal, []string{"Kunci paket A", "1. C"})
	if err != nil {
		t.Fatal(err)
	}
	p := ParseQuestions(lines)
	if len(p.Questions) != 2 || p.Questions[0].Correct != "C" || p.Questions[1].Correct != "" {
		t.Fatalf("hasil salah: %+v", p.Questions)
	}
	if len(p.Warnings) != 1 || p.Warnings[0] != "Soal tanpa kunci: nomor 2." {
		t.Errorf("peringatan: %v", p.Warnings)
	}
	// kunci terpisah menang atas kunci bawaan berkas soal
	lines, _ = GabungKunci(append(soal, "KUNCI JAWABAN", "1. A 2. A"), []string{"2. D"})
	if p = ParseQuestions(lines); p.Questions[0].Correct != "A" || p.Questions[1].Correct != "D" {
		t.Errorf("timpa kunci: %+v", p.Questions)
	}
	if _, err := GabungKunci(soal, []string{"No Jawaban", "1 Budi"}); err == nil {
		t.Error("berkas kunci tanpa pola 1. B harus ditolak")
	}
}

// Format kunci TKA: "19. A, B" = PG kompleks; Benar/Salah per pernyataan tidak boleh tersimpan sebagian.
func TestKunciMajemuk(t *testing.T) {
	var soal []string
	for n := 1; n <= 6; n++ {
		soal = append(soal, fmt.Sprintf("%d. Soal %d?", n, n), "a. w", "b. x", "c. y", "d. z")
	}
	// kunci bawaan nomor 3 ikut batal bila sumber terpisah menyebutnya Benar/Salah
	lines, err := GabungKunci(append(soal, "KUNCI JAWABAN", "3. D"), []string{"NO. JAWABAN", "1. B", "2. D, A", "3. B, S, S, B", "4. S, B, B, S", "5. A, B, C, D", "6. C", "Nomor 1 - 18=dikali 2= 18x2=36"})
	if err != nil {
		t.Fatal(err)
	}
	p := ParseQuestions(lines)
	var dapat []string
	for _, q := range p.Questions {
		dapat = append(dapat, q.Correct+":"+q.Type)
	}
	if got := strings.Join(dapat, "|"); got != "B:single|AD:multi|:single|:single|:single|C:single" {
		t.Errorf("kunci: %s", got)
	}
	if len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], "Kunci nomor 3, 4, 5 ") {
		t.Errorf("peringatan: %v", p.Warnings)
	}
	// beberapa kunci tunggal dalam satu baris tetap terbaca; ketikan boleh PG kompleks
	ketik, err := KunciKetik("1. B, 2. A, C; 3. D 4.A,5.B 6.C")
	if err != nil {
		t.Fatal(err)
	}
	lines, _ = GabungKunci(soal, ketik)
	if p = ParseQuestions(lines); len(p.Warnings) != 0 || p.Questions[1].Correct != "AC" || p.Questions[3].Correct != "A" {
		t.Errorf("ketikan: %+v %v", p.Questions, p.Warnings)
	}
}

// Susunan berkas soal TKA: nomor "2 .", judul bacaan "Cermatilah ...!", judul bagian, kotak centang.
func TestParseFormatTKA(t *testing.T) {
	opsi := []string{"A. w", "B. x", "C. y", "D. z"}
	lines := []string{"Pilihlah salah satu jawaban yang paling benar!", "Pilihan Ganda Sederhana", "Cermatilah teks berikut!", "Isi bacaan satu.", "Perhatikan kutipan berikut!", "Kutipan.", "1. Apa?"}
	lines = append(append(lines, opsi...), "2 . Mengapa?")
	lines = append(append(lines, opsi...), "Bacalah Teks 2 berikut, lalu bandingkan dengan teks di atas!", "Isi bacaan dua.", "3. Beda?")
	lines = append(append(lines, opsi...), "Pilihan Ganda Kompleks MCMA", "Cermatilah kutipan puisi berikut!", "Larik satu,", "larik dua.", "4. Pilih dua!", "\u2610 A. w", "\u2610 B . x", "\u2610 C. y", "\u2610 D. z")
	p := ParseQuestions(lines)
	if len(p.Questions) != 4 || len(p.Passages) != 3 {
		t.Fatalf("soal %d bacaan %d: %+v", len(p.Questions), len(p.Passages), p)
	}
	for i, want := range []int{1, 1, 2, 3} {
		if q := p.Questions[i]; q.Passage != want || len(q.Options) != 4 || q.Options[3].Text != "z" {
			t.Errorf("soal %d: bacaan %d, pilihan %+v", i+1, q.Passage, q.Options)
		}
	}
	if p.Questions[3].Type != "multi" || p.Questions[0].Type != "single" {
		t.Errorf("tipe: %s %s", p.Questions[0].Type, p.Questions[3].Type)
	}
	if b := p.Passages[1].Body; !strings.Contains(b, "Isi bacaan satu.") || !strings.Contains(b, "Isi bacaan dua.") {
		t.Errorf("bacaan pembanding: %q", b)
	}
	if b := p.Passages[2].Body; b != "Larik satu,\nlarik dua." {
		t.Errorf("puisi: %q", b)
	}
}

// Ganti paragraf dan jarak antarbait ditandai; lipatan baris biasa tidak.
func TestPageLinesGantiBaris(t *testing.T) {
	line := func(y, x float64, s string, w float64) run { return run{s: s, x: x, y: y, w: w, fs: 10} }
	runs := []run{
		line(100, 40, "Judul", 100),
		line(88, 80, "Paragraf", 320), // menjorok, sampai tepi kanan
		line(76, 40, "lipatan", 360),
		line(64, 40, "habis.", 90),
		line(52, 40, "Baris", 100),
		line(20, 40, "Bait", 100),
	}
	got := strings.Join(pageLines(runs), "|")
	if want := "Judul|\tParagraf|lipatan|habis.|\tBaris|\t\tBait"; got != want {
		t.Errorf("dapat %q, harus %q", got, want)
	}
	p := ParseQuestions([]string{"Cermatilah teks berikut!", "Judul", "\tSatu", "sambung.", "\t\tBait.", "1. Apa?"})
	if b := p.Passages[0].Body; b != "Judul\nSatu sambung.\n\nBait." {
		t.Errorf("bacaan: %q", b)
	}
}

// Huruf berlebar 0 menumpuk di satu posisi: urutan aliran harus bertahan.
func TestPageLinesZeroWidth(t *testing.T) {
	var runs []run
	for i, c := range "3. Apa …" {
		runs = append(runs, run{s: string(c), x: 72 - float64(i%3)*0.4, y: 100, fs: 12})
	}
	if got := pageLines(runs); len(got) != 1 || got[0] != "3. Apa …" {
		t.Errorf("teracak: %q", got)
	}
}

// "\n" semu di tengah angka/kata tidak boleh menjadi spasi.
func TestPageLinesBarisSemu(t *testing.T) {
	runs := []run{{s: "2", x: 10, y: 100, w: 5.5, fs: 11}, {s: "\n", x: 15.5, y: 100, fs: 11}, {s: "0", x: 15.7, y: 100, w: 5.5, fs: 11}, {s: "1", x: 21.2, y: 100, w: 5.5, fs: 11}, {s: "\n", x: 26.7, y: 100, fs: 11}}
	if got := pageLines(runs); len(got) != 1 || got[0] != "201" {
		t.Errorf("dapat %q", got)
	}
}

// Petunjuk bernomor bukan soal; kunci berbentuk tabel; jawaban boleh ditandai langsung pada pilihan.
func TestKunciTabelDanTanda(t *testing.T) {
	soal := []string{"Petunjuk", "1. Bacalah.", "2. Pilih satu.", "Soal", "1. Satu?", "A. w", "B. x", "C. y", "D. z",
		"2. Dua?", "☐ A. w", "☐ B. x", "☐ C. y", "☐ D. z", "3. Tiga?", "A. w", "B. x", "C. y", "D. z"}
	p := ParseQuestions(append(slices.Clone(soal), "Kunci Jawaban", "\t\tNo Kunci Jawaban", "\t1 B", "2 A, C,", "3 1-Benar; 2-Salah", "Nilai akhir = (jumlah skor : 30) x 100."))
	if len(p.Questions) != 3 || p.Questions[0].Text != "Satu?" || p.Questions[0].Correct != "B" || p.Questions[1].Correct != "AC" || p.Questions[2].Correct != "" {
		t.Fatalf("tabel: %+v %v", p.Questions, p.Warnings)
	}
	if len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], "Kunci nomor 3 ") {
		t.Errorf("peringatan: %v", p.Warnings)
	}
	tandai := slices.Clone(soal)
	tandai[6], tandai[10], tandai[12], tandai[17] = "*B. x", "☑ A. w", "☒ C. y", "✓ C. y"
	p = ParseQuestions(tandai)
	var got []string
	for _, q := range p.Questions {
		got = append(got, q.Correct+":"+q.Type)
	}
	if strings.Join(got, "|") != "B:single|AC:multi|C:single" || len(p.Warnings) != 0 {
		t.Errorf("tanda: %v %v", got, p.Warnings)
	}
	if p = ParseQuestions(append(tandai, "KUNCI JAWABAN", "1. D")); p.Questions[0].Correct != "D" || p.Questions[2].Correct != "C" {
		t.Errorf("kunci bawah harus menang: %+v", p.Questions)
	}
	if _, err := GabungKunci(soal, []string{"No Kunci", "\t1 B"}); err != nil {
		t.Errorf("berkas kunci tabel: %v", err)
	}
}

// Tabel Benar/Salah: teks sel di atas dan di bawah nomor ikut barisnya; kunci per pernyataan dipasang bila jumlahnya cocok.
func TestTabelBenarSalah(t *testing.T) {
	row := func(y, x float64, s string) run { return run{s: s, x: x, y: y, w: 200, fs: 10} }
	got := pageLines([]run{
		row(300, 80, "1. Tentukan!"),
		row(280, 112, "No Pernyataan Benar Salah"),
		row(262, 145, "Atas satu"), row(256, 118, "1 ☐ ☐"), row(250, 145, "bawah satu."),
		row(230, 118, "2 Dua. ☐ ☐"),
		row(200, 80, "2. Lanjut?"),
	})
	var bersih []string
	for _, s := range got {
		bersih = append(bersih, strings.TrimLeft(s, "\t"))
	}
	if want := "1. Tentukan!|\x1eAtas satu bawah satu.|\x1eDua.|2. Lanjut?"; strings.Join(bersih, "|") != want {
		t.Fatalf("tabel: %q", bersih)
	}
	soal := []string{"1. Nilai satu!", "\x1eP.", "\x1eQ.", "2. Nilai dua!", "\x1eP.", "\x1eQ.", "3. Nilai tiga!", "\x1eP.", "\x1eQ."}
	p := ParseQuestions(append(slices.Clone(soal), "KUNCI JAWABAN", "1 1-Salah; 2-Salah", "2. B, S", "3. B, S, S"))
	var hasil []string
	for _, q := range p.Questions {
		hasil = append(hasil, fmt.Sprintf("%s:%s:%d:%s", q.Type, q.Correct, len(q.Options), strings.Join(q.Flags, ",")))
	}
	if want := "statements::2:|statements:A:2:|statements::2:tanpa_kunci"; strings.Join(hasil, "|") != want {
		t.Errorf("kunci: %v", hasil)
	}
	if len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], "Kunci nomor 3 ") {
		t.Errorf("peringatan: %v", p.Warnings)
	}
	ketik, err := KunciKetik("1. S,S 2. B,B")
	if err != nil {
		t.Fatal(err)
	}
	lines, _ := GabungKunci(soal, ketik)
	if p = ParseQuestions(lines); p.Questions[0].Correct != "" || len(p.Questions[0].Flags) != 0 || p.Questions[1].Correct != "AB" {
		t.Errorf("ketikan: %+v", p.Questions)
	}
	if _, err := KunciKetik("1. S"); err == nil {
		t.Error("satu S harus ditolak")
	}
}
