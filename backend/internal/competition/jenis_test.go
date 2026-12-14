package competition

import (
	"strings"
	"testing"
)

func TestValidateQuestionPerJenis(t *testing.T) {
	opsi := func(texts ...string) (o []DraftOption) {
		for i, s := range texts {
			o = append(o, DraftOption{Label: string(rune('A' + i)), Text: s})
		}
		return
	}
	empat, bs := opsi("a", "b", "c", "d"), opsi("Benar", "Salah")
	for _, c := range []struct {
		jenis, kunci string
		opsi         []DraftOption
		sah          bool
	}{
		{"", "C", empat, true}, // klien lama tanpa jenis = PG biasa
		{"single", "AB", empat, false},
		{"multi", "AC", empat, true},
		{"multi", "ABD", empat, true},
		{"multi", "A", empat, false},
		{"multi", "ABCD", empat, false},
		{"multi", "AA", empat, false},
		{"multi", "CA", empat, false},
		{"multi", "AE", empat, false},
		{"truefalse", "B", bs, true},
		{"truefalse", "C", bs, false},
		{"truefalse", "A", empat, false},
		{"truefalse", "A", opsi("Ya", "Tidak"), false},
		{"esai", "A", empat, false},
		{"statements", "AC", empat, true},
		{"statements", "", opsi("p", "q"), true}, // semua pernyataan Salah
		{"statements", "", opsi("p"), false},
		{"statements", "", opsi("p", "q", "r", "s", "t"), false},
		{"statements", "C", opsi("p", "q"), false},
		{"statements", "BA", empat, false},
	} {
		in := &qIn{Type: c.jenis, Text: "S", Difficulty: "easy", Point: 1, Options: c.opsi, Correct: c.kunci}
		if msg := validateQuestion(in); (msg == "") != c.sah {
			t.Errorf("jenis %q kunci %q: pesan %q, harusnya sah=%v", c.jenis, c.kunci, msg, c.sah)
		}
	}
}

func TestBenarSalahTidakDiacak(t *testing.T) {
	bank := []BankQuestion{{ID: 1, Type: "truefalse", Text: "S", Options: []ExamOption{{ID: 11, Text: "Benar"}, {ID: 12, Text: "Salah"}}}}
	for seed := range int64(20) {
		q := BuildExam(seed, bank, true, true)[0]
		if q.Type != "truefalse" || !strings.HasPrefix(q.Options[0].Text, "Benar") {
			t.Fatalf("seed %d: %+v", seed, q)
		}
	}
}

func TestSameLockMulti(t *testing.T) {
	a := &attemptState{Locks: []lockRow{{Soal: 7, PilihanBanyak: []int64{71, 73}, Benar: true, Poin: 900}}}
	if out, ok := a.sameLock(kunciIn{Soal: 7, PilihanBanyak: []int64{73, 71}}); !ok || out.Poin != 900 {
		t.Fatal("kirim ulang dengan urutan beda harus idempoten")
	}
	for _, beda := range [][]int64{nil, {71}, {71, 72}, {71, 73, 74}} {
		if _, ok := a.sameLock(kunciIn{Soal: 7, PilihanBanyak: beda}); ok {
			t.Fatalf("pilihan %v tidak boleh dianggap sama", beda)
		}
	}
}

func TestNilaiPernyataan(t *testing.T) {
	ids, kunci := []int64{11, 12, 13}, []bool{true, false, false}
	for _, c := range []struct {
		jawab     []int64
		benar, ok bool
	}{
		{[]int64{-13, -12, 11}, true, true},
		{[]int64{-11, -12, -13}, false, true},
		{[]int64{11, -12}, false, true}, // baru sebagian: sah disimpan, belum benar
		{[]int64{11, -11}, false, false},
		{[]int64{11, 11}, false, false},
		{[]int64{99}, false, false},
		{[]int64{0}, false, false},
	} {
		if benar, ok := nilaiPernyataan(ids, kunci, c.jawab); benar != c.benar || ok != c.ok {
			t.Errorf("%v: dapat %v %v", c.jawab, benar, ok)
		}
	}
	if benar, _ := nilaiPernyataan(ids, []bool{false, false, false}, []int64{-11, -12, -13}); !benar {
		t.Error("kunci semua Salah harus bisa benar")
	}
}
