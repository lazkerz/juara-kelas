import { expect, test, type Page } from '@playwright/test'

// Alur admin Branch di tampilan HP: membuat admin Cluster, menambah siswa, membuat mapel wilayah di form kompetisi, mengunggah gambar (batas 1 MB),
// lalu Beranda siswa di branch itu menampilkan gambar branch.
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''
const SANDI = 'Sandi-Uji-12345'
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')
// berkas bertanda WebP (RIFF....WEBP) sebesar tepat n byte: cukup untuk pemeriksaan tipe dan ukuran di server
const webp = (n: number) => {
  const b = Buffer.alloc(n)
  b.write('RIFF', 0)
  b.writeUInt32LE(n - 8, 4)
  b.write('WEBPVP8 ', 8)
  return { name: 'g.webp', mimeType: 'image/webp', buffer: b }
}

async function login(page: Page, u: string, p: string) {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(u)
  await page.getByLabel('Kata sandi').fill(p)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await expect(page).toHaveURL(/\/admin(\/dashboard)?\/?$/)
}
const tanpaGeserSamping = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('admin Branch: admin Cluster, siswa, mapel wilayah, gambar 1 MB, dan Beranda siswa', async ({ page }) => {
  test.setTimeout(120_000)
  const api = page.request
  const t = Date.now() % 100000

  // ---- siapkan (superdev, lewat API): branch yang punya siswa seed, akun admin Branch ----
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  type Node = { id: number; name: string; children: Node[] }
  const tree: Node[] = await (await api.get('/api/admin/wilayah')).json()
  const kotaKeBranch = new Map<number, Node>()
  for (const a of tree) for (const r of a.children) for (const b of r.children) for (const c of b.children) for (const k of c.children) kotaKeBranch.set(k.id, b)
  const sekolah: { id: number; city_id: number }[] = await (await api.get('/api/admin/sekolah')).json()
  const sekolahKe = new Map(sekolah.map((s) => [s.id, s]))
  const siswaSeed: { id: number; nisn: string; school_id: number }[] = (await (await api.get('/api/admin/siswa?size=50')).json()).items
  const murid = siswaSeed.find((s) => kotaKeBranch.has(sekolahKe.get(s.school_id)?.city_id ?? -1))!
  const branch = kotaKeBranch.get(sekolahKe.get(murid.school_id)!.city_id)!
  const ab = `e2e2-ab${t}`
  expect((await api.post('/api/admin/users', { data: { username: ab, name: ab, role: 'admin_branch', password: pass, branch_id: branch.id } })).status()).toBe(201)
  await api.post('/api/admin/logout')

  // ---- admin Branch: membuat admin Cluster lewat layar Pengguna ----
  await login(page, ab, pass)
  await page.goto('/admin/pengguna')
  await page.getByRole('button', { name: 'Tambah pengguna' }).click()
  await expect(page.getByLabel('Peran').locator('option')).toHaveText(['Guru', 'Admin Cluster'])
  await page.getByLabel('Nama pengguna').fill(`e2e2-ac${t}`)
  await page.getByLabel('Nama tampilan').fill('Admin Cluster E2E')
  await page.getByLabel('Peran').selectOption('admin_cluster')
  await page.getByLabel('Cluster', { exact: true }).selectOption({ index: 1 })
  await page.getByLabel(/Kata sandi awal/).fill(pass)
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('status').first()).toContainText('Pengguna ditambahkan')
  await expect(page.getByRole('listitem').filter({ hasText: `e2e2-ac${t}` })).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/23-admin-branch-pengguna.png' })

  // ---- menambah siswa di sekolah wilayahnya ----
  await page.goto('/admin/siswa')
  await page.getByRole('button', { name: 'Tambah siswa' }).click()
  const form = page.getByRole('dialog', { name: 'Form siswa' })
  const nisn = `95${String(t).padStart(5, '0')}${String(t % 1000).padStart(3, '0')}`
  await form.getByLabel('Nama', { exact: true }).fill(`Siswa E2E ${t}`)
  await form.getByLabel('NISN').fill(nisn)
  await form.getByLabel('Jenis kelamin').selectOption('L')
  await form.getByLabel('Sekolah', { exact: true }).selectOption({ index: 1 })
  await form.getByLabel('Nomor Telkomsel').fill(`0812${String(t).padStart(5, '0')}${String(t % 1000).padStart(3, '0')}`)
  await form.getByRole('button', { name: 'Simpan' }).click()
  await expect(form).toHaveCount(0)
  await page.getByRole('searchbox').first().fill(`Siswa E2E ${t}`).catch(() => {})
  expect(await tanpaGeserSamping(page)).toBe(true)

  // ---- mapel wilayah di form kompetisi: terbuat, bertanda branch ----
  await page.goto('/admin/soal')
  await page.getByRole('button', { name: 'Buat kompetisi' }).click()
  const lanjut = page.getByRole('button', { name: 'Lanjut', exact: true })
  await page.getByLabel('Nama kompetisi').fill(`Kompetisi E2E ${t}`)
  await page.getByLabel('Jenjang', { exact: true }).selectOption('SMA') // sekolah seed berjenjang SMA
  await lanjut.click() // peserta
  await expect(page.getByRole('heading', { name: 'Sekolah peserta' })).toBeVisible()
  await page.getByRole('checkbox').first().check()
  await lanjut.click() // mapel
  await page.getByRole('button', { name: /Mapel belum ada\? Buat baru/ }).click()
  await page.getByLabel('Nama mapel baru').fill(`E2E Mapel ${t}`)
  await page.getByRole('button', { name: 'Tambah', exact: true }).click()
  await expect(page.getByRole('group', { name: 'Pilih mapel' }).getByRole('button', { name: new RegExp(`E2E Mapel ${t} · branch`) })).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/24-mapel-wilayah.png' })
  await page.getByRole('button', { name: 'Tutup' }).click()

  // ---- gambar: WebP tepat 1 MB lolos tanpa dikompres, di atas 5 MB ditolak di klien; header branch dipakai Beranda siswa ----
  await page.goto('/admin')
  await page.getByLabel('Unggah Promo 1').setInputFiles(webp(1 << 20))
  await expect(page.getByText('Gambar disimpan').last()).toBeVisible()
  await page.getByLabel('Unggah Promo 2').setInputFiles(webp(6 << 20)) // klien menolak di atas 5 MB; batas server 1 MB diuji lewat API (uji_gambar_wilayah.py)
  await expect(page.getByText('Gambar maksimal 5 MB').last()).toBeVisible()
  await page.getByLabel('Unggah Header').setInputFiles({ name: 'h.png', mimeType: 'image/png', buffer: PNG })
  await expect(page.getByRole('img', { name: 'Gambar Header' })).toBeVisible()
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Keluar' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Keluar' }).click()

  // ---- siswa di branch itu: Beranda memakai gambar branch ----
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const sementara = await (await api.post(`/api/admin/siswa/${murid.id}/password-sementara`, { data: {} })).json()
  await api.post('/api/admin/logout')
  expect((await api.post('/api/siswa/masuk', { data: { nisn: murid.nisn, password: sementara.password } })).ok()).toBeTruthy()
  expect((await api.post('/api/siswa/password', { data: { password: SANDI } })).status()).toBe(204)
  // gerbang siswa menuntut nomor terverifikasi OTP: lewati dengan OTP tiruan (server e2e memakai stub, jeda 3 dtk)
  const hp = '0852' + String(Math.floor(Math.random() * 1e8)).padStart(8, '0')
  expect((await api.post('/api/siswa/nomor', { data: { phone: hp, password: SANDI } })).ok()).toBeTruthy()
  await expect.poll(async () => (await (await api.get('/api/siswa/nomor')).json()).status, { timeout: 20_000 }).toBe('verified')
  await page.goto('/user')
  const header = page.getByRole('img', { name: 'Header Juara Kelas' })
  await expect(header).toBeVisible()
  await expect(header).toHaveAttribute('src', /\/api\/beranda\/banner\/header\?v=\d+/)
  expect(await header.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0) // gambarnya benar-benar termuat
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/25-beranda-siswa-branch.png' })

  // ---- bersih ----
  await api.post('/api/siswa/keluar').catch(() => {})
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  for (const slot of ['header', 'promo1', 'promo2']) await api.delete(`/api/admin/branch/${branch.id}/gambar/${slot}`)
  const users: { id: number; username: string }[] = await (await api.get('/api/admin/users')).json()
  for (const u of users.filter((x) => x.username.startsWith('e2e2-'))) await api.delete(`/api/admin/users/${u.id}`)
})
