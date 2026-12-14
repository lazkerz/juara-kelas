// Cek pemetaan gambar ke nomor soal. Jalankan: node --experimental-strip-types e2e/uji-letak-gambar.mjs
import assert from 'node:assert/strict'
import { letakGambar } from '../src/utils/letakGambar.ts'

const g = (y0, y1, x0 = 100, x1 = 300) => ({ x0, y0, x1, y1 })
const hal = (baris, gambar = []) => ({ lebar: 595, tinggi: 842, baris: baris.map(([y, teks]) => ({ y, teks })), gambar })

const hasil = letakGambar([
  // petunjuk bernomor, gambar hiasan di atasnya, lalu soal 1 yang asli
  hal([[800, 'Petunjuk'], [780, '1. Bacalah.'], [760, '2. Pilih.'], [700, '1. Perhatikan gambar!'], [500, 'A. satu'], [300, '2. Dua?'], [100, 'A. x']],
    [g(810, 840), g(560, 660), g(600, 690, 320, 400), g(200, 202), g(150, 165, 100, 124), g(0, 842, 0, 595)]),
  // judul bacaan sesudah soal berpilihan: gambarnya bukan milik soal 2
  hal([[800, 'Cermatilah teks berikut!'], [500, '3. Tiga?'], [300, 'No Pernyataan Benar Salah']], [g(600, 700), g(350, 450)]),
  hal([[800, '4. Empat?'], [400, 'Kunci Jawaban'], [380, '5. B']], [g(600, 700), g(100, 300)]),
])
assert.deepEqual([...hasil.keys()], [1, 3, 4])
assert.deepEqual(hasil.get(1), { halaman: 1, kotak: g(560, 690, 100, 400) }) // dua gambar satu soal digabung; kecil/pipih/sehalaman dibuang
assert.deepEqual(hasil.get(3), { halaman: 2, kotak: g(350, 450) })
assert.deepEqual(hasil.get(4), { halaman: 3, kotak: g(600, 700) }) // sesudah "Kunci Jawaban" diabaikan
console.log('letak gambar: lulus')
