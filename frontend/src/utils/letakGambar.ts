// Menentukan gambar sisipan PDF milik soal nomor berapa (logika murni, dites oleh e2e/uji-letak-gambar.mjs).
// Koordinat memakai ruang PDF: y membesar ke ATAS.

export interface Kotak {
  x0: number
  y0: number
  x1: number
  y1: number
}
export interface Halaman {
  lebar: number
  tinggi: number
  baris: { y: number; teks: string }[]
  gambar: Kotak[]
}

const MIN_LEBAR = 40 // pt: lebih kecil dari ini dianggap hiasan, butir, atau arsiran sel
const MIN_TINGGI = 25

const NOMOR = /^(\d{1,3})\s?[.)](?:\s|$)/
const PILIHAN_A = /^[☐☑☒■*✓]?\s*[Aa]\s?[.)](?:\s|$)/
const TABEL = /^No\.?\s+Pernyataan\b/i
const JUDUL_BACAAN = /^(?:Cermatilah|Bacalah|Perhatikan)\b.*!$/i
const KUNCI = /^Kunci Jawaban/i

// letakGambar: nomor soal -> halaman (mulai 1) dan kotak gabungan gambarnya. Gambar milik soal terakhir yang dimulai di atasnya.
// Gambar sebelum soal pertama, di bawah judul bacaan berikutnya, atau sesudah bagian kunci tidak diberikan ke soal mana pun.
export function letakGambar(halaman: Halaman[]): Map<number, { halaman: number; kotak: Kotak }> {
  const hasil = new Map<number, { halaman: number; kotak: Kotak }>()
  let terakhir = 0 // nomor soal tertinggi yang sudah ditemukan
  let milik = 0 // soal pemilik gambar berikutnya; 0 = tidak ada
  let adaPilihan = false // sudah ada soal berpilihan: daftar bernomor sebelumnya bukan petunjuk lagi
  let soalBerisi = false // soal aktif sudah punya pilihan/tabel
  let selesai = false
  halaman.forEach((h, i) => {
    // urutan baca: dari atas ke bawah; gambar diurutkan menurut titik tengahnya
    const urut = [
      ...h.baris.map((b) => ({ y: b.y, teks: b.teks.trim(), gambar: undefined as Kotak | undefined })),
      ...h.gambar.map((g) => ({ y: (g.y0 + g.y1) / 2, teks: '', gambar: g })),
    ].sort((a, b) => b.y - a.y)
    for (const u of urut) {
      if (selesai) return
      const g = u.gambar
      if (g) {
        const w = g.x1 - g.x0
        const t = g.y1 - g.y0
        // hampir sehalaman penuh = latar atau hasil pindai, bukan gambar soal
        if (!milik || w < MIN_LEBAR || t < MIN_TINGGI || w * t > 0.85 * h.lebar * h.tinggi) continue
        const ada = hasil.get(milik)
        if (!ada) hasil.set(milik, { halaman: i + 1, kotak: { ...g } })
        else if (ada.halaman === i + 1) {
          ada.kotak = { x0: Math.min(ada.kotak.x0, g.x0), y0: Math.min(ada.kotak.y0, g.y0), x1: Math.max(ada.kotak.x1, g.x1), y1: Math.max(ada.kotak.y1, g.y1) }
        }
        continue
      }
      if (KUNCI.test(u.teks)) {
        selesai = true
        continue
      }
      const n = Number(NOMOR.exec(u.teks)?.[1] ?? 0)
      if (n === 1 && terakhir > 0 && !adaPilihan) {
        // nomor 1 muncul lagi sebelum ada pilihan: daftar tadi petunjuk pengerjaan
        hasil.clear()
        terakhir = 0
      }
      if (n && n === terakhir + 1) {
        terakhir = milik = n
        soalBerisi = false
      } else if (PILIHAN_A.test(u.teks) || TABEL.test(u.teks)) {
        soalBerisi = true
        if (PILIHAN_A.test(u.teks)) adaPilihan = true
      } else if (soalBerisi && JUDUL_BACAAN.test(u.teks)) {
        milik = 0
      }
    }
  })
  return hasil
}
