// Semua gambar unggahan disimpan sebagai WebP. Safari/iPhone tidak bisa membuat WebP dari kanvas (toBlob diam-diam
// memberi PNG), jadi di sana dipakai encoder WASM yang baru diunduh saat diperlukan.
export async function kanvasKeWebp(c: HTMLCanvasElement, mutu: number): Promise<Blob> {
  const b = await new Promise<Blob | null>((r) => c.toBlob(r, 'image/webp', mutu))
  if (b?.type === 'image/webp') return b
  const { default: encode } = await import('@jsquash/webp/encode')
  const piksel = c.getContext('2d')!.getImageData(0, 0, c.width, c.height)
  return new Blob([await encode(piksel, { quality: Math.round(mutu * 100) })], { type: 'image/webp' })
}

export const MAKS_ASAL = 5 << 20 // berkas yang dipilih Admin
const MAKS_HASIL = 1 << 20 // batas server dan CHECK di DB

// kompresGambar: format apa pun yang bisa dibuka browser -> WebP di bawah batas server.
export async function kompresGambar(file: File): Promise<File> {
  if (file.size > MAKS_ASAL) throw new Error('Gambar maksimal 5 MB')
  if (file.type === 'image/webp' && file.size <= MAKS_HASIL) return file
  const url = URL.createObjectURL(file)
  try {
    const img = new Image() // <img>: membuka SVG juga dan mengikuti arah foto HP (EXIF)
    img.src = url
    await img.decode().catch(() => {})
    const { naturalWidth: w, naturalHeight: h } = img
    if (!w || !h) throw new Error('Format gambar ini tidak bisa dibuka di perangkat ini. Pakai JPG atau PNG.')
    for (const [sisi, mutu] of [[1920, 0.85], [1920, 0.7], [1440, 0.7], [1080, 0.6]] as const) {
      const skala = Math.min(1, sisi / Math.max(w, h))
      const c = document.createElement('canvas')
      c.width = Math.max(Math.round(w * skala), 1)
      c.height = Math.max(Math.round(h * skala), 1)
      c.getContext('2d')!.drawImage(img, 0, 0, c.width, c.height)
      const blob = await kanvasKeWebp(c, mutu)
      if (blob.size <= MAKS_HASIL) return new File([blob], 'gambar.webp', { type: 'image/webp' })
    }
    throw new Error('Gambar masih terlalu besar sesudah dikompres. Pakai gambar lain.')
  } finally {
    URL.revokeObjectURL(url)
  }
}
