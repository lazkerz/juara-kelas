package competition

import (
	"reflect"
	"testing"
)

func TestApplyLayout(t *testing.T) {
	bank := sampleBank()
	built := BuildExam(42, bank, true, true)
	lay := LayoutOf(built)

	got, err := ApplyLayout(bank, lay)
	if err != nil || !reflect.DeepEqual(got, built) {
		t.Fatalf("layout tersimpan harus menghasilkan ujian yang sama persis: err=%v", err)
	}

	// bank diacak urutannya / disusun ulang: hasil tetap sama (tidak bergantung urutan baris DB)
	rev := append([]BankQuestion(nil), bank...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	if got, err := ApplyLayout(rev, lay); err != nil || !reflect.DeepEqual(got, built) {
		t.Fatalf("urutan bank berbeda tidak boleh mengubah ujian: err=%v", err)
	}

	// identitas opsi: id opsi sama, hanya posisi/huruf yang berbeda
	for _, q := range got {
		seen := map[int64]bool{}
		for i, o := range q.Options {
			if o.ID/10 != q.ID || seen[o.ID] || o.Label != string(rune('A'+i)) {
				t.Fatalf("soal %d: opsi %+v tidak valid", q.ID, o)
			}
			seen[o.ID] = true
		}
	}
}

func TestApplyLayoutTidakKonsisten(t *testing.T) {
	bank := sampleBank()
	lay := LayoutOf(BuildExam(42, bank, true, true))

	bankBaru := append(append([]BankQuestion(nil), bank...), BankQuestion{ID: 99, Options: []ExamOption{{ID: 991}}})
	if _, err := ApplyLayout(bankBaru, lay); err == nil {
		t.Error("soal baru di luar layout harus error, bukan diacak ulang")
	}

	bankOpsi := sampleBank()
	bankOpsi[0].Options[0].ID = 777 // opsi diganti
	if _, err := ApplyLayout(bankOpsi, lay); err == nil {
		t.Error("opsi yang tidak cocok harus error")
	}

	dobel := LayoutOf(BuildExam(42, bank, true, true))
	l := dobel[1]
	l.Options[1] = l.Options[0] // satu opsi dua kali
	dobel[1] = l
	if _, err := ApplyLayout(bank, dobel); err == nil {
		t.Error("opsi ganda harus error")
	}

	rusak := LayoutOf(BuildExam(42, bank, true, true))
	l = rusak[3]
	l.Seq = 50 // seq tidak berurutan
	rusak[3] = l
	if _, err := ApplyLayout(bank, rusak); err == nil {
		t.Error("seq tidak berurutan harus error")
	}
}

func TestLayoutBedaPerSeed(t *testing.T) {
	bank := sampleBank()
	if reflect.DeepEqual(LayoutOf(BuildExam(1, bank, true, true)), LayoutOf(BuildExam(2, bank, true, true))) {
		t.Error("dua percobaan (seed beda) seharusnya mendapat layout berbeda")
	}
}
