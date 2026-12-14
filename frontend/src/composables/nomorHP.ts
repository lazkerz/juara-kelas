// Aturan nomor di layar (Daftar dan ganti nomor). Server tetap yang memutuskan: backend/internal/school/daftar.go.

// Sama dengan daftar di server. by.U = 0851.
const AWALAN = ['0811', '0812', '0813', '0821', '0822', '0823', '0851', '0852', '0853']

// Format apa pun (+62, spasi, tanda hubung, titik, karakter tak terlihat) diterima, seperti canonicalPhone di server.
const bersih = (n: string) => n.replace(/[\s\p{P}\p{Cf}+]/gu, '')

// bagian sesudah 0 / 62, mis. "81234567890"; undefined bila bukan nomor HP
export const nomorHP = (n: string) => bersih(n).match(/^(?:0062|62)?0?(8\d{7,12})$/)?.[1]

export const lokal = (n: string) => n.replace(/^(\+?62)/, '0')

// peringatan muncul begitu 4 angka awal sudah cukup untuk dinilai, tanpa menunggu nomor lengkap ("" = belum ada masalah)
export function salahNomorHP(n: string): string {
  const s = bersih(n)
  if (!s || '62'.startsWith(s) || '0062'.startsWith(s)) return '' // kode negara belum selesai diketik
  if (/\D/.test(s)) return 'Nomor hanya boleh berisi angka.'
  const awal = s.replace(/^(?:0062|62)/, '').replace(/^0*/, '')
  if (awal && !awal.startsWith('8')) return /^(0|62|006)/.test(s) ? 'Ini bukan nomor HP.' : 'Awali dengan 08 atau +62.'
  const empat = '0' + awal.slice(0, 3)
  if (awal.length >= 3 && !AWALAN.includes(empat)) return `Ini bukan nomor Telkomsel atau by.U (awalan ${empat}).`
  if (awal.length > 13) return 'Nomor terlalu panjang.'
  return ''
}
