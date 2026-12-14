package competition

import "time"

// Aturan waktu attempt (Batch 3). Nilai toleransi/grace BUKAN konstanta: dibaca dari snapshot attempt (t_attempts.network_pool_ms,
// grace_question_ms, grace_attempt_ms) yang berasal dari pengaturan global Admin saat attempt dimulai. Dua grace berbeda, KEDUANYA
// tidak pernah menambah bonus kecepatan:
//   - grace soal: server baru mengunci otomatis (tidak dijawab) soal yang melewati batasnya + grace ini saat attempt dibuka ulang;
//   - grace attempt: kunci/kirim yang tiba setelah deadline attempt + grace ini ditolak (hanya soal diterima atau ditolak).
//
// Bonus selalu dihitung dari waktu efektif (elapsedEfektif) terhadap batas soal, jadi waktu di atas batas = bonus 0.

func ms(d time.Duration) int { return int(d.Milliseconds()) }

// clampSpent membatasi klaim waktu klien ke 0..batas soal + grace (nilai di luar itu tidak masuk akal).
func clampSpent(spent, limitMS, graceMS int) int { return min(max(spent, 0), limitMS+graceMS) }

// elapsedEfektif: waktu yang dipakai menghitung bonus satu soal. Klien melaporkan spent (diukur di klien dari tampilnya soal,
// jadi lambatnya jaringan tidak memotong waktu siswa). Server membandingkan jam sendiri secara KUMULATIF:
// U = (waktu terima - clock_start) - jumlah klaim (termasuk soal ini). aPrev = koreksi yang sudah dibebankan di soal sebelumnya
// (= jumlah elapsed - spent baris terkunci). A_n = max(A_(n-1), U-pool); delta = A_n - A_(n-1) >= 0: tanpa refund, tanpa beban ulang.
// shortcut: klien curang bisa melaporkan waktu terlalu kecil sampai total sebesar pool per attempt; verifikasi lebih ketat di Batch 5.
func elapsedEfektif(clock time.Time, sumPrev, aPrev int, now time.Time, spent, poolMS int) int {
	u := ms(now.Sub(clock)) - (sumPrev + spent)
	return spent + max(0, u-poolMS-aPrev)
}
