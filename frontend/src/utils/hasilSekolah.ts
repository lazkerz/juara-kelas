// Hasil kompetisi di panel Admin: peringkat di dalam sekolah dan isi berkas CSV.
export interface Row { rank: number; subject_id: number; name: string; class: string; school_id: number; school: string; status: string; score: number; seconds: number }

// Peringkat sekolah = 1 + jumlah siswa sesekolah (mapel sama) yang peringkat keseluruhannya lebih baik; seri tetap seri.
// Server mengirim semua siswa satu sekolah atau tidak sama sekali, jadi hitungannya utuh juga untuk akun terbatas.
export function peringkatSekolah(rows: Row[]): Map<Row, number> {
  const urutan = new Map<string, number[]>()
  const kunci = (r: Row) => `${r.school_id}:${r.subject_id}`
  for (const r of rows) if (r.rank) (urutan.get(kunci(r)) ?? urutan.set(kunci(r), []).get(kunci(r))!).push(r.rank)
  for (const u of urutan.values()) u.sort((a, b) => a - b)
  return new Map(rows.map((r) => [r, r.rank ? urutan.get(kunci(r))!.indexOf(r.rank) + 1 : 0]))
}

// Sel yang diawali = + - @ dijalankan sebagai rumus oleh Excel (nama siswa diisi sendiri saat daftar): diberi tanda kutip.
const sel = (v: string | number) => {
  const s = String(v)
  return `"${(/^[=+\-@\t\r]/.test(s) ? "'" + s : s).replace(/"/g, '""')}"`
}

// Pemisah ";" dan BOM supaya langsung rapi di Excel berbahasa Indonesia (sama dengan templat impor siswa).
export function csvHasil(rows: Row[], mapel: Map<number, string>, diSekolah: Map<Row, number>): string {
  const baris = rows.map((r) => {
    const selesai = r.status === 'finished'
    return [mapel.get(r.subject_id) ?? '', r.school, diSekolah.get(r) || '', r.rank || '', r.name, r.class, selesai ? 'Selesai' : 'Mengerjakan', selesai ? r.score : '', selesai ? r.seconds : '']
  })
  const judul = ['mapel', 'sekolah', 'peringkat_sekolah', 'peringkat_keseluruhan', 'nama', 'kelas', 'status', 'skor', 'waktu_detik']
  return '﻿' + [judul, ...baris].map((b) => b.map(sel).join(';')).join('\r\n') + '\r\n'
}
