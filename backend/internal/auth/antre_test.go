package auth

import (
	"context"
	"testing"
)

// Antrean hash: klien yang sudah pergi tidak dihash, hitungan antrean kembali ke 0, dan antrean panjang ditolak dengan saran detik.
func TestAntreHash(t *testing.T) {
	enc, err := HashPassword("passwordku123")
	if err != nil {
		t.Fatal(err)
	}
	if ok, batal := verifyStudentWait(context.Background(), "passwordku123", enc); !ok || batal {
		t.Fatalf("login normal: ok=%v batal=%v", ok, batal)
	}
	if ok, _ := verifyStudentWait(context.Background(), "salah-salah", enc); ok {
		t.Fatal("password salah lolos")
	}

	for i := 0; i < cap(hashSlot); i++ { // semua slot dipegang: permintaan berikutnya harus menunggu
		hashSlot <- struct{}{}
	}
	defer func() {
		for len(hashSlot) > 0 {
			<-hashSlot
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, batal := verifyStudentWait(ctx, "passwordku123", enc); ok || !batal {
		t.Fatalf("klien yang pergi: ok=%v batal=%v (harus batal tanpa hash)", ok, batal)
	}
	if n := hashAntre.Load(); n != 0 {
		t.Fatalf("antrean tersisa %d", n)
	}

	if penuh, _ := hashPenuh(); penuh {
		t.Fatal("antrean kosong dianggap penuh")
	}
	hashAntre.Store(hashAntreMaks)
	penuh, tunggu := hashPenuh()
	hashAntre.Store(0)
	if !penuh || tunggu < 2 || tunggu > 20 {
		t.Fatalf("antrean di batas: penuh=%v tunggu=%d", penuh, tunggu)
	}
}

func TestHashSlotCount(t *testing.T) {
	t.Setenv("HASH_SLOTS", "7")
	if n := hashSlotCount(); n != 7 {
		t.Fatalf("HASH_SLOTS=7: dapat %d", n)
	}
	for _, v := range []string{"", "0", "-2", "abc"} {
		t.Setenv("HASH_SLOTS", v)
		if n := hashSlotCount(); n < 1 {
			t.Fatalf("HASH_SLOTS=%q: dapat %d, mau ≥1", v, n)
		}
	}
}
