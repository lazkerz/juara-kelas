// Teks soal -> HTML aman. Notasi sederhana: x^2 atau 2^{n+1} (pangkat), x_1 atau a_{ij} (indeks); baris baru dipertahankan.
// Karakter HTML di-escape lebih dulu, jadi hasilnya aman dipakai di v-html.
const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

export function rich(text: string): string {
  return esc(text)
    .replace(/\^\{([^}]*)\}|\^([A-Za-z0-9])/g, (_, a, b) => `<sup>${a ?? b}</sup>`)
    .replace(/(\S)_\{([^}]*)\}|(\S)_([A-Za-z0-9])/g, (_, p1, a, p2, b) => `${p1 ?? p2}<sub>${a ?? b}</sub>`)
    .replace(/\n/g, '<br>')
}
