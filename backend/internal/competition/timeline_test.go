package competition

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

func at(sec float64) time.Time { return t0.Add(time.Duration(sec * float64(time.Second))) }

func TestElapsedEfektif(t *testing.T) {
	for _, c := range []struct {
		name         string
		sumPrev, aPr int
		now          time.Time
		spent, want  int
	}{
		{"klien jujur, jaringan normal (latensi 0,3 dtk)", 0, 0, at(10.3), 10000, 10000},
		{"jaringan putus 25 dtk (dalam pool 30 dtk)", 10000, 0, at(45), 10000, 10000},
		{"jaringan putus 40 dtk: hanya kelebihan 10 dtk dibebankan", 10000, 0, at(60), 10000, 20000},
		{"sudah dibebani 10 dtk, U masih 40: tidak dibebankan ulang", 10000, 10000, at(60), 10000, 10000},
		{"klien melaporkan 0 dtk padahal lewat 20 dtk (U=20 < pool)", 0, 0, at(20), 0, 0},
		{"klien melaporkan 0 dtk padahal lewat 50 dtk: dibebankan 20 dtk", 0, 0, at(50), 0, 20000},
		{"klaim lebih besar dari jam server (U negatif): dipakai apa adanya", 0, 0, at(5), 9000, 9000},
	} {
		if got := elapsedEfektif(t0, c.sumPrev, c.aPr, c.now, c.spent, 30000); got != c.want {
			t.Errorf("%s: elapsed=%d, mau %d", c.name, got, c.want)
		}
	}
}

// Contoh dokumen (T-05): U = 40, 35, 45 dtk (spent 10 dtk/soal) => delta 10, 0, 5.
func TestPoolNaikTurunNaik(t *testing.T) {
	sum, a := 0, 0
	for i, c := range []struct{ u, want int }{{40, 10000}, {35, 0}, {45, 5000}} {
		now := t0.Add(time.Duration(sum+10000+c.u*1000) * time.Millisecond)
		d := elapsedEfektif(t0, sum, a, now, 10000, 30000) - 10000
		if d != c.want {
			t.Errorf("soal %d: delta=%d ms, mau %d", i+1, d, c.want)
		}
		sum += 10000
		a += d
	}
}

// Klien curang melaporkan 0 dtk di tiap soal, server menerima kunci tiap 20 dtk: pool 30 dtk habis di soal ke-2, selanjutnya
// ia dibebankan waktu penuh (pencurian dibatasi sebesar pool per attempt, bukan per soal).
func TestPoolKumulatif(t *testing.T) {
	a, total := 0, 0
	for n := 0; n < 5; n++ {
		e := elapsedEfektif(t0, 0, a, at(float64(20*(n+1))), 0, 30000)
		a += e // spent = 0, jadi seluruh elapsed adalah koreksi
		total += e
	}
	if total != 70000 { // soal1: 0 (U=20), soal2: 10 (U=40), soal3-5: 20 tiap soal
		t.Errorf("total waktu dibebankan %d ms, mau 70000", total)
	}
}

func TestClampSpent(t *testing.T) {
	if clampSpent(-5, 30000, 15000) != 0 || clampSpent(10000, 30000, 15000) != 10000 || clampSpent(999999, 30000, 15000) != 30000+15000 {
		t.Error("clampSpent salah")
	}
}

// Grace tidak boleh menambah bonus: waktu efektif >= batas (termasuk saat masih dalam grace) = bonus 0.
func TestGraceTidakMenambahBonus(t *testing.T) {
	limit := 30000
	for _, elapsed := range []int{limit, limit + 1000, limit + 15000} {
		if b := linearV1(800, 1000, limit, elapsed); b != 800 {
			t.Errorf("elapsed %d: poin %d, mau 800 (poin dasar)", elapsed, b)
		}
	}
	if linearV1(800, 1000, limit, 0) != 1000 {
		t.Error("jawaban instan harus 1000")
	}
}

func TestSameLock(t *testing.T) {
	a := &attemptState{Locks: []lockRow{{Soal: 7, Pilihan: 71, Benar: true, Poin: 950}, {Soal: 8}}}
	p := int64(71)
	if out, ok := a.sameLock(kunciIn{Soal: 7, Pilihan: &p}); !ok || out.Poin != 950 || !out.Benar {
		t.Error("kunci sama harus idempoten dan mengembalikan hasil tersimpan")
	}
	q := int64(72)
	if _, ok := a.sameLock(kunciIn{Soal: 7, Pilihan: &q}); ok {
		t.Error("pilihan berbeda pada soal terkunci bukan pengulangan")
	}
	if _, ok := a.sameLock(kunciIn{Soal: 8}); !ok {
		t.Error("lewati yang diulang harus idempoten")
	}
	if _, ok := a.sameLock(kunciIn{Soal: 8, Pilihan: &p}); ok {
		t.Error("menjawab soal yang sudah terkunci sebagai tidak dijawab harus ditolak")
	}
}

// Mulai soal berikutnya = clock_start + waktu efektif soal sebelumnya, BUKAN waktu terima kunci: kunci yang terlambat 20 dtk
// karena jaringan tidak boleh menambah sisa waktu soal aktif setelah refresh.
func TestStartOfTidakMengikutiKeterlambatanJaringan(t *testing.T) {
	a := &attemptState{Clock: t0, Locks: []lockRow{
		{Soal: 1, At: at(30), SpentMS: 10000, ElapsedMS: 10000}, // dikunci di klien detik ke-10, tiba di server detik ke-30
	}}
	if got := a.startOf(1); !got.Equal(at(10)) {
		t.Errorf("mulai soal 2 = %v, mau detik ke-10", got.Sub(t0))
	}
	if !a.startOf(0).Equal(t0) {
		t.Error("soal 1 mulai di clock_start")
	}
}
