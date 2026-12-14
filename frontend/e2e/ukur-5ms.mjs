// Anggaran "kerja JS per ketukan < 5 ms" (docs/desain-ui.md). Metode sama dengan e2e/admin-dashboard.spec.ts: click() sampai render Vue
// selesai (microtask); tidak termasuk layout/paint. Semua /api ditiru (tanpa backend/DB), memakai build produksi.
// Pakai: npm run ukur:5ms        (CPU normal dan diperlambat 4x; UKUR_CPU=1 atau 4 untuk salah satu)
// Keluar 1 bila ada median >= 5 ms atau halaman melempar galat. Layar baru: tambahkan endpoint tiruan dan blok ukurnya.
import { fileURLToPath } from 'node:url'
import { chromium, devices } from '@playwright/test'
import { build, preview } from 'vite'

process.chdir(fileURLToPath(new URL('..', import.meta.url))) // folder frontend; root build ditentukan vite.config.ts

const BATAS_MS = 5
const CPU = (process.env.UKUR_CPU ?? '1,4').split(',').map(Number)
let masalah = 0

const soal = Array.from({ length: 30 }, (_, i) => ({ id: i + 1, subject: 'Matematika', difficulty: 'medium', text: `Soal dummy ${i + 1}: berapa hasil dari ${i + 3} dikali ${i + 4}?`, limit_ms: 600000, options: ['A', 'B', 'C', 'D'].map((l, j) => ({ id: i * 10 + j + 1, label: l, text: `Pilihan ${l}` })) }))
const mapel = ['Matematika', 'Fisika', 'Kimia', 'Biologi', 'Bahasa Indonesia', 'Bahasa Inggris', 'Sejarah', 'Geografi', 'Ekonomi', 'Sosiologi'].map((name, i) => ({ id: i + 1, name, education_level: 'SMA' }))
const skor = { formulas: ['linear-v1', 'tiered-v1'], presets: [{ id: 1, name: 'Seimbang', points_base: 800, points_max: 1000, speed_tiers: 5, is_default: true, is_archived: false }], settings: { active_formula: 'linear-v1', min_points_base: 100, max_points_max: 10000 }, limits: { min_sec_per_question: 10, min_speed_tiers: 2, max_speed_tiers: 100 } }

function jawab(url, req, jumlahSekolah) {
  const p = url.pathname.slice(4)
  if (p === '/kuis') return [{ code: 'UJI', name: 'Kompetisi uji' }]
  if (p === '/siswa/me') return { name: 'Siswa Dummy' }
  if (p === '/kuis/UJI/mapel') return [{ id_subject: 1, subject: 'Matematika', total_question: 30, status: 'belum', score_total: 0 }]
  if (p === '/kuis/UJI/soal') return { attempt_id: 1, duration_minutes: 300, points_base: 800, points_max: 1000, attempt_remaining_ms: 18000000, current: 0, remaining_ms: 600000, questions: soal, locked: [] }
  if (p === '/kuis/UJI/jawab') { const b = req.postDataJSON(); return { soal: b.soal, pilihan: b.pilihan ?? 0, benar: true, poin: 900, terkunci: true } }
  if (p === '/admin/users') return Array.from({ length: 30 }, (_, i) => ({ id: i + 2, username: `guru${i}`, name: `Guru Dummy ${i}`, role: 'guru', school_id: (i % jumlahSekolah) + 1, is_active: true }))
  if (p === '/admin/siswa') return { items: Array.from({ length: 20 }, (_, i) => ({ id: i + 1, nisn: `99000000${String(i).padStart(2, '0')}`, name: `Murid Dummy ${i}`, gender: 'L', education_level: 'SMA', class: 'X-1', school_id: 1, school_name: 'SMA Dummy 1', status: 'active' })), total: 240 }
  if (p === '/admin/me') return { id: 1, username: 'dummy', name: 'Admin Dummy', role: 'superadmin' }
  if (p === '/admin/kompetisi') return []
  if (p === '/admin/mapel') return mapel
  if (p === '/admin/skor') return skor
  if (p === '/admin/skor/pratinjau') return { rows: [{ from_ms: 0, to_ms: 6000, points: 1000 }] }
  if (p === '/admin/sekolah' && url.searchParams.has('page')) return { items: Array.from({ length: 20 }, (_, i) => ({ id: i + 1, npsn: `9000${String(i).padStart(4, '0')}`, name: `SD Dummy ${i + 1}`, education_level: 'SD', address: '', ownership: 'Negeri', city_id: 1, city_name: 'Kota Dummy', pics: [{ id: i + 1, name: 'PIC Dummy', email: '', phone: '0800000000', document_role: '' }] })), total: jumlahSekolah, page: 1, size: 20 }
  if (p === '/admin/wilayah') return []
  if (p === '/admin/sekolah') return Array.from({ length: jumlahSekolah }, (_, i) => ({ id: i + 1, name: `SMA Dummy ${i + 1}`, education_level: 'SMA' }))
  throw new Error('endpoint belum ditiru: ' + p)
}

async function halaman(browser, throttle, jumlahSekolah) {
  const ctx = await browser.newContext({ ...devices['Pixel 5'] })
  const page = await ctx.newPage()
  page.on('pageerror', (e) => { masalah++; console.log('GALAT HALAMAN', e.message) })
  await page.route('**/api/**', (r) => r.fulfill({ json: jawab(new URL(r.request().url()), r.request(), jumlahSekolah) }))
  const cdp = await ctx.newCDPSession(page)
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: throttle })
  return page
}
// ketuk elemen ke-n yang cocok; kembalikan ms sampai render Vue selesai
const ketuk = (loc) => loc.evaluate(async (el) => {
  const t0 = performance.now()
  el.click()
  await new Promise((r) => queueMicrotask(r))
  return performance.now() - t0
})
const ketik = (loc, v) => loc.evaluate(async (el, v) => {
  const t0 = performance.now()
  el.value = v
  el.dispatchEvent(new Event('input', { bubbles: true }))
  await new Promise((r) => queueMicrotask(r))
  return performance.now() - t0
}, v)
async function ukur(label, n, aksi, page) {
  await aksi(0) // pemanasan
  const t = []
  for (let i = 1; i <= n; i++) { await page.waitForTimeout(150); t.push(await aksi(i)) }
  t.sort((a, b) => a - b)
  const median = t[Math.floor(t.length / 2)], max = t.at(-1)
  if (median >= BATAS_MS) masalah++
  console.log(`  ${label.padEnd(34)} median ${median.toFixed(2).padStart(6)}  maks ${max.toFixed(2).padStart(6)}  ${median < BATAS_MS ? 'lolos' : `MELEWATI ${BATAS_MS} ms`}`)
}

await build({ logLevel: 'error' })
const server = await preview({ preview: { port: 0 }, logLevel: 'error' })
const BASE = server.resolvedUrls.local[0].replace(/\/$/, '')
const browser = await chromium.launch()
try {
for (const throttle of CPU) {
  console.log(`\n== CPU diperlambat ${throttle}x ==`)
  let page = await halaman(browser, throttle, 12)
  await page.goto(BASE + '/user/kuis')
  await page.getByRole('button', { name: /Matematika/ }).click()
  await page.getByRole('button', { name: 'Saya mengerti' }).click()
  await page.getByRole('radio').first().waitFor()
  console.log('Kuis siswa (30 soal)')
  await ukur('pilih jawaban', 9, (i) => ketuk(page.getByRole('radio').nth(i % 4)), page)
  const next = page.getByRole('button', { name: 'Berikutnya' })
  await ukur('tombol Berikutnya', 9, () => ketuk(next), page)
  await page.context().close()

  for (const ns of [12, 510]) {
    page = await halaman(browser, throttle, ns)
    await page.goto(BASE + '/admin/soal')
    const buka = page.getByRole('button', { name: /^Buat kompetisi/ })
    await buka.waitFor()
    console.log(`Form kompetisi (${ns} sekolah)`)
    await ukur('buka form', 5, async () => {
      const ms = await ketuk(buka)
      await page.getByRole('heading', { name: 'Sekolah peserta' }).waitFor()
      await page.waitForTimeout(200)
      await page.mouse.click(5, 5) // tutup lewat latar
      await page.getByRole('dialog', { name: 'Pengaturan kompetisi' }).waitFor({ state: 'detached' })
      return ms
    }, page)
    await buka.click()
    await page.getByRole('checkbox', { name: 'SMA Dummy 1', exact: true }).waitFor()
    const dlg = page.getByRole('dialog', { name: 'Pengaturan kompetisi' })
    await ukur('centang sekolah', 9, (i) => ketuk(dlg.getByRole('checkbox', { name: `SMA Dummy ${(i % 5) + 1}`, exact: true })), page)
    await ukur('pilih/lepas chip mapel', 9, () => ketuk(dlg.getByRole('button', { name: /Fisika$/ })), page)
    const cari = dlg.getByRole('searchbox', { name: 'Cari sekolah' })
    await ukur('ketik di cari sekolah', 9, (i) => ketik(cari, i % 2 ? 'Dummy 1' : ''), page)
    await ketik(cari, '')
    await ukur('Pilih semua / Kosongkan', 9, (i) => ketuk(dlg.getByRole('button', { name: i % 2 ? 'Kosongkan' : /^Pilih semua/ })), page)
    await ukur('buka/tutup Pengaturan lanjutan', 9, () => ketuk(dlg.getByRole('checkbox', { name: /Poin standar/ })), page)
    await ukur('centang Semua sekolah', 9, () => ketuk(dlg.getByRole('checkbox', { name: /^Semua sekolah/ })), page)
    await page.context().close()

    page = await halaman(browser, throttle, ns)
    await page.goto(BASE + '/admin/pengguna')
    const tambah = page.getByRole('button', { name: 'Tambah pengguna' })
    await page.getByText('Guru Dummy 1', { exact: true }).waitFor()
    console.log(`Pengguna (30 akun, ${ns} sekolah)`)
    const form = page.getByRole('dialog', { name: 'Form pengguna' })
    await ukur('buka form (peran guru)', 9, async () => {
      const ms = await ketuk(tambah)
      await form.waitFor()
      await form.getByRole('button', { name: 'Batal' }).click()
      await form.waitFor({ state: 'detached' })
      return ms
    }, page)
    await tambah.click()
    const peran = form.getByLabel('Peran')
    await ukur('ganti peran guru/admin', 9, (i) => peran.evaluate(async (el, i) => {
      const t0 = performance.now()
      el.selectedIndex = i % 2
      el.dispatchEvent(new Event('change', { bubbles: true }))
      await new Promise((r) => queueMicrotask(r))
      return performance.now() - t0
    }, i), page)
    await ukur('ketik nama', 9, (i) => ketik(form.getByLabel('Nama tampilan'), 'Guru '.repeat(i + 1)), page)
    await page.context().close()

    page = await halaman(browser, throttle, ns)
    await page.goto(BASE + '/admin/siswa')
    await page.getByText('Murid Dummy 1', { exact: true }).waitFor()
    console.log(`Siswa (20 baris, ${ns} sekolah)`)
    const tambahSiswa = page.getByRole('button', { name: 'Tambah siswa' })
    const fs = page.getByRole('dialog', { name: 'Form siswa' })
    await ukur('buka form tambah', 9, async () => {
      const ms = await ketuk(tambahSiswa)
      await fs.waitFor()
      await fs.getByRole('button', { name: 'Batal' }).click()
      await fs.waitFor({ state: 'detached' })
      return ms
    }, page)
    const dImpor = page.getByRole('dialog', { name: 'Impor siswa' })
    await ukur('buka impor', 9, async () => {
      const ms = await ketuk(page.getByRole('button', { name: 'Impor dari CSV' }))
      await dImpor.waitFor()
      await dImpor.getByRole('button', { name: 'Batal' }).click()
      await dImpor.waitFor({ state: 'detached' })
      return ms
    }, page)
    await tambahSiswa.click()
    await ukur('ketik nama siswa', 9, (i) => ketik(fs.getByLabel('Nama'), 'Murid '.repeat(i + 1)), page)
    await page.context().close()

    page = await halaman(browser, throttle, ns)
    await page.goto(BASE + '/admin/sekolah')
    const baris = page.getByRole('button', { name: 'Lihat detail SD Dummy 1', exact: true })
    await baris.waitFor()
    console.log(`Sekolah (20 baris, ${ns} sekolah)`)
    const dt = page.getByRole('dialog', { name: 'Detail sekolah' })
    await ukur('buka detail', 9, async () => {
      const ms = await ketuk(baris)
      await dt.waitFor()
      await dt.getByRole('button', { name: 'Tutup' }).click()
      await dt.waitFor({ state: 'detached' })
      return ms
    }, page)
    const fsk = page.getByRole('dialog', { name: 'Form sekolah' })
    const tambahSekolah = page.getByRole('button', { name: 'Tambah sekolah' })
    await ukur('buka form tambah sekolah', 9, async () => {
      const ms = await ketuk(tambahSekolah)
      await fsk.waitFor()
      await fsk.getByRole('button', { name: 'Batal' }).click()
      await fsk.waitFor({ state: 'detached' })
      return ms
    }, page)
    await page.context().close()
  }
}
} finally {
  await browser.close()
  await server.close()
}
console.log(masalah ? `\n${masalah} pengukuran/galat perlu diperbaiki` : '\nsemua lolos')
process.exitCode = masalah ? 1 : 0
