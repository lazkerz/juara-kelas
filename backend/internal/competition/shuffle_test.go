package competition

import (
	"reflect"
	"testing"
)

func sampleBank() []BankQuestion {
	var qs []BankQuestion
	for i := int64(1); i <= 12; i++ {
		q := BankQuestion{ID: i, Text: "S", Options: []ExamOption{{ID: i*10 + 1, Text: "a"}, {ID: i*10 + 2, Text: "b"}, {ID: i*10 + 3, Text: "c"}, {ID: i*10 + 4, Text: "d"}}}
		if i == 2 || i == 9 { // satu bacaan, tidak berurutan
			q.PassageID = 7
		}
		qs = append(qs, q)
	}
	return qs
}

func TestBuildExam(t *testing.T) {
	bank := sampleBank()
	a, b := BuildExam(42, bank, true, true), BuildExam(42, bank, true, true)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("seed sama harus menghasilkan urutan sama")
	}
	if reflect.DeepEqual(a, BuildExam(43, bank, true, true)) {
		t.Fatal("seed beda seharusnya menghasilkan urutan beda")
	}
	if len(a) != 12 {
		t.Fatalf("jumlah soal %d", len(a))
	}
	pos := map[int64]int{}
	for i, q := range a {
		pos[q.ID] = i
		if q.Seq != i+1 {
			t.Errorf("seq %d di posisi %d", q.Seq, i)
		}
		ids := map[int64]bool{}
		for j, o := range q.Options {
			if o.Label != string(rune('A'+j)) {
				t.Errorf("huruf pilihan harus ulang A-D: %v", q.Options)
			}
			ids[o.ID] = true
		}
		if len(ids) != 4 || !ids[q.ID*10+1] || !ids[q.ID*10+4] {
			t.Errorf("pilihan soal %d berubah isinya: %v", q.ID, q.Options)
		}
	}
	if d := pos[2] - pos[9]; d != 1 && d != -1 {
		t.Errorf("soal sebacaan harus bersebelahan, posisi %d dan %d", pos[2], pos[9])
	}
	fixed := BuildExam(5, bank, false, false)
	if fixed[0].ID != 1 || fixed[0].Options[0].ID != 11 {
		t.Error("tanpa acak urutan harus tetap")
	}
}

func TestPickQuestions(t *testing.T) {
	bank := sampleBank() // soal 2 dan 9 satu bacaan
	a, ok := PickQuestions(5, bank, 6)
	if !ok {
		t.Fatal("kuota 6 dapat dipenuhi")
	}
	if b, _ := PickQuestions(5, bank, 6); !reflect.DeepEqual(a, b) {
		t.Fatal("seed sama harus memilih soal sama")
	}
	if len(a) != 6 {
		t.Fatalf("jumlah soal %d, harusnya 6", len(a))
	}
	has := map[int64]bool{}
	for _, q := range a {
		has[q.ID] = true
	}
	if has[2] != has[9] {
		t.Fatal("soal sebacaan harus ikut bersama")
	}
	if all, ok := PickQuestions(5, bank, 0); !ok || len(all) != 12 {
		t.Fatal("n<=0 = semua soal")
	}
	if _, ok := PickQuestions(5, bank, 99); ok {
		t.Fatal("kuota lebih besar dari kolam harus ditolak, bukan diam-diam dikurangi")
	}
	diff := false
	for s := int64(1); s < 20; s++ {
		if c, _ := PickQuestions(s, bank, 6); !reflect.DeepEqual(c, a) {
			diff = true
		}
	}
	if !diff {
		t.Fatal("seed berbeda seharusnya memilih soal berbeda")
	}
}

// Kuota tepat pada soal berwacana: kelompok 3, 3, 2 dengan kuota 4 tidak mungkin (pemilihan lama mengembalikan 3 diam-diam); kuota 5/6/8 mungkin.
func TestPickQuestionsKelompok(t *testing.T) {
	var bank []BankQuestion
	id := int64(1)
	for p, n := range []int{3, 3, 2} {
		for i := 0; i < n; i++ {
			bank = append(bank, BankQuestion{ID: id, PassageID: int64(p + 1)})
			id++
		}
	}
	if _, ok := PickQuestions(1, bank, 4); ok {
		t.Error("kuota 4 tidak dapat dipenuhi dengan kelompok 3,3,2")
	}
	for _, n := range []int{2, 3, 5, 6, 8} {
		for s := int64(1); s <= 30; s++ {
			got, ok := PickQuestions(s, bank, n)
			if !ok || len(got) != n {
				t.Fatalf("kuota %d seed %d: ok=%v jumlah=%d", n, s, ok, len(got))
			}
		}
	}
}
