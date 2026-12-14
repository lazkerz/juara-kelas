// Membaca gambar dari PDF di browser dengan pdf.js (PDF tidak dikirim ke server untuk ini). Berat: muat lewat import() saja.
import * as pdfjs from 'pdfjs-dist/legacy/build/pdf.mjs' // legacy: HP/browser lama
import workerUrl from 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'
import { letakGambar, type Halaman, type Kotak } from './letakGambar'
import { kanvasKeWebp } from './gambarWebp'

// ?v=2: server pernah mengirim worker dengan tipe salah dan browser menyimpannya 1 tahun; alamat baru memaksa unduh ulang
pdfjs.GlobalWorkerOptions.workerSrc = `${workerUrl}?v=2`
export { pdfjs }

export const LEBAR_RENDER = 1600 // piksel: cukup tajam untuk teks tabel
const TEPI = 1 // pt di sekeliling gambar; lebih lebar ikut memotong teks soal yang menempel

// potongKanvas: WebP mutu tinggi (teks tetap tajam); bila melebihi maxBytes, diperkecil bertahap. null = tetap terlalu besar.
export async function potongKanvas(src: HTMLCanvasElement, x: number, y: number, w: number, h: number, maxBytes: number): Promise<File | null> {
  for (const skala of [1, 0.75, 0.5, 0.35]) {
    const c = document.createElement('canvas')
    c.width = Math.max(Math.round(w * skala), 1)
    c.height = Math.max(Math.round(h * skala), 1)
    c.getContext('2d')!.drawImage(src, x, y, w, h, 0, 0, c.width, c.height)
    const blob = await kanvasKeWebp(c, 0.92)
    if (blob.size <= maxBytes) return new File([blob], 'potongan.webp', { type: 'image/webp' })
  }
  return null
}

type Dok = Awaited<ReturnType<typeof pdfjs.getDocument>['promise']>
type PdfPage = Awaited<ReturnType<Dok['getPage']>>

// bacaHalaman: baris teks dan posisi gambar sisipan. Bangun yang digambar dari garis (bukan gambar sisipan) tidak terdeteksi.
async function bacaHalaman(page: PdfPage): Promise<Halaman> {
  const [vx0 = 0, vy0 = 0, vx1 = 0, vy1 = 0] = page.view
  const potongan: { x: number; y: number; s: string }[] = []
  for (const it of (await page.getTextContent()).items) {
    if ('str' in it && it.str.trim()) potongan.push({ x: it.transform[4], y: it.transform[5], s: it.str })
  }
  potongan.sort((a, b) => b.y - a.y)
  const baris: Halaman['baris'] = []
  for (let i = 0; i < potongan.length; ) {
    let j = i
    while (j < potongan.length && potongan[i]!.y - potongan[j]!.y < 2) j++
    baris.push({ y: potongan[i]!.y, teks: potongan.slice(i, j).sort((a, b) => a.x - b.x).map((p) => p.s.trim()).join(' ') })
    i = j
  }

  // ikuti matriks transformasi; gambar mengisi persegi satuan pada matriks yang sedang berlaku
  const ops = await page.getOperatorList()
  const { OPS, Util } = pdfjs
  const jenisGambar: number[] = [OPS.paintImageXObject, OPS.paintInlineImageXObject, OPS.paintImageMaskXObject]
  let ctm = [1, 0, 0, 1, 0, 0]
  const tumpuk: number[][] = []
  const gambar: Kotak[] = []
  ops.fnArray.forEach((fn, i) => {
    const a = ops.argsArray[i]
    if (fn === OPS.save) tumpuk.push(ctm)
    else if (fn === OPS.restore || fn === OPS.paintFormXObjectEnd) ctm = tumpuk.pop() ?? ctm
    else if (fn === OPS.transform) ctm = Util.transform(ctm, a)
    else if (fn === OPS.paintFormXObjectBegin) {
      tumpuk.push(ctm)
      if (a?.[0]) ctm = Util.transform(ctm, a[0])
    } else if (jenisGambar.includes(fn)) {
      const [m0 = 0, m1 = 0, m2 = 0, m3 = 0, m4 = 0, m5 = 0] = ctm
      const xs = [m4, m0 + m4, m2 + m4, m0 + m2 + m4]
      const ys = [m5, m1 + m5, m3 + m5, m1 + m3 + m5]
      gambar.push({ x0: Math.min(...xs), y0: Math.min(...ys), x1: Math.max(...xs), y1: Math.max(...ys) })
    }
  })
  return { lebar: vx1 - vx0, tinggi: vy1 - vy0, baris, gambar }
}

// ambilGambarSoal memotong gambar tiap soal dari PDF dan menyerahkannya satu per satu ke pasang(nomor, berkas).
export async function ambilGambarSoal(berkas: File, maxBytes: number, pasang: (nomor: number, gambar: File | null) => Promise<void>) {
  const tugas = pdfjs.getDocument({ data: new Uint8Array(await berkas.arrayBuffer()) })
  try {
    const dok = await tugas.promise
    const halaman: Halaman[] = []
    for (let n = 1; n <= dok.numPages; n++) halaman.push(await bacaHalaman(await dok.getPage(n)))
    const kanvas = document.createElement('canvas')
    let digambar = 0 // halaman yang sedang ada di kanvas
    for (const [nomor, { halaman: n, kotak }] of [...letakGambar(halaman)].sort((a, b) => a[0] - b[0])) {
      const page = await dok.getPage(n)
      const viewport = page.getViewport({ scale: LEBAR_RENDER / page.getViewport({ scale: 1 }).width })
      if (digambar !== n) {
        kanvas.width = Math.floor(viewport.width)
        kanvas.height = Math.floor(viewport.height)
        await page.render({ canvas: kanvas, viewport }).promise
        digambar = n
      }
      const [ax = 0, ay = 0] = viewport.convertToViewportPoint(kotak.x0 - TEPI, kotak.y0 - TEPI)
      const [bx = 0, by = 0] = viewport.convertToViewportPoint(kotak.x1 + TEPI, kotak.y1 + TEPI)
      const x = Math.max(Math.min(ax, bx), 0)
      const y = Math.max(Math.min(ay, by), 0)
      await pasang(nomor, await potongKanvas(kanvas, x, y, Math.min(Math.max(ax, bx), kanvas.width) - x, Math.min(Math.max(ay, by), kanvas.height) - y, maxBytes))
    }
  } finally {
    await tugas.destroy()
  }
}
