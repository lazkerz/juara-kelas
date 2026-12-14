package competition

import "math"

// Rumus skor dipilih per attempt lewat t_attempts.scoring_formula (snapshot saat attempt dimulai). Nilai B dan M berasal dari
// konfigurasi Admin; di kode hanya ada implementasi rumus. Implementasi yang sudah dirilis tidak boleh diubah (versi baru = nama baru).
// 'legacy' sengaja tidak ada di registri: attempt lama tidak pernah dinilai ulang.
var formulas = map[string]func(base, maxPts, tiers, limitMS, elapsedMS int) int{
	"linear-v1": func(base, maxPts, _, limitMS, elapsedMS int) int { return linearV1(base, maxPts, limitMS, elapsedMS) },
	"tiered-v1": tieredV1,
}

// Poin Standar: poin dasar menurut kesulitan; poin maksimal = dasar + bonus kecepatan 50% (dibulatkan ke atas).
var difficultyBase = map[string]int{"easy": 10, "medium": 15, "hard": 20, "very_hard": 25}

func difficultyPoints(diff string) (base, maxPts int) {
	base = difficultyBase[diff]
	return base, base + (base+1)/2
}

// linearV1: poin jawaban benar = B + floor((M-B) * sisa / batas); sisa dinormalkan ke 0..batas; batas <= 0 -> B. Salah = 0 (dipanggil pemanggil).
func linearV1(base, maxPts, limitMS, elapsedMS int) int {
	if limitMS <= 0 {
		return base
	}
	left := int64(min(max(limitMS-elapsedMS, 0), limitMS))
	return base + int(int64(maxPts-base)*left/int64(limitMS))
}

// timeLimit: jatah detik satu soal = durasi total * bobot soal / jumlah bobot semua soal (min 1 dtk; sumW<=0 -> 60 dtk).
func timeLimit(totalSec, weight, sumW int) int {
	if sumW <= 0 {
		return 60
	}
	return max(1, int(math.Round(float64(totalSec*weight)/float64(sumW))))
}

// tieredV1: poin per tingkat kecepatan; `tiers` dibaca dari snapshot attempt (t_attempts.speed_tiers).
// Salah/tidak dijawab = 0 (pemanggil). elapsed >= batas = 0 (terlambat). Selain itu tingkat t = ceil(elapsed*n/batas)-1 (min 0, akhir tingkat inklusif),
// poin = B + floor((M-B)*(n-1-t)/(n-1)); n <= 1 -> M. Tidak pernah melebihi M.
func tieredV1(base, maxPts, tiers, limitMS, elapsedMS int) int {
	if elapsedMS >= limitMS {
		return 0
	}
	if tiers <= 1 {
		return maxPts
	}
	e := int64(max(elapsedMS, 0))
	t := max(0, int((e*int64(tiers)+int64(limitMS)-1)/int64(limitMS))-1)
	return min(maxPts, base+int(int64(maxPts-base)*int64(tiers-1-t)/int64(tiers-1)))
}
