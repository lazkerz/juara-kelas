import { expect, test, type Page } from '@playwright/test'

// Gambar per pemilik + hak per peran di tampilan HP: admin Branch (gambar branch, tambah siswa, hapus sekolah), admin pusat (pilih branch), admin Cluster (hanya melihat).
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''
// PNG 1x1 yang sah
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')
const berkas = { name: 'g.png', mimeType: 'image/png', buffer: PNG }

async function login(page: Page, u: string, p: string) {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(u)
  await page.getByLabel('Kata sandi').fill(p)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await expect(page).toHaveURL(/\/admin(\/dashboard)?\/?$/)
}
async function logout(page: Page) {
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Keluar' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Keluar' }).click()
  await expect(page).toHaveURL(/\/admin\/login/)
}
const tanpaGeserSamping = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('gambar per branch, hak admin Branch/Cluster/pusat di tampilan HP', async ({ page }) => {
  // siapkan akun lewat API sebagai superdev (admin Branch dan admin Cluster di branch pertama yang punya cluster)
  const api = page.request
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  type Node = { id: number; name: string; children: Node[] }
  const tree: Node[] = await (await api.get('/api/admin/wilayah')).json()
  const branches = tree.flatMap((a) => a.children.flatMap((r) => r.children))
  const branch = branches.find((b) => b.children.length > 0)!
  const cluster = branch.children[0]
  const akun = async (username: string, role: string, extra: object) =>
    expect((await api.post('/api/admin/users', { data: { username, name: username, role, password: pass, ...extra } })).status()).toBe(201)
  await akun('e2e-ab', 'admin_branch', { branch_id: branch.id })
  await akun('e2e-ac', 'admin_cluster', { cluster_id: cluster.id })
  await api.post('/api/admin/logout')

  // ---- admin Branch: gambar Dashboard dan Beranda branch-nya, tambah siswa, hapus sekolah ----
  await login(page, 'e2e-ab', pass)
  await expect(page.getByRole('heading', { name: 'Gambar Beranda siswa' })).toBeVisible()
  await expect(page.getByText('Berlaku untuk siswa di branch Anda.')).toBeVisible() // tanpa pilihan branch
  await expect(page.getByLabel('Berlaku untuk')).toHaveCount(0)
  await page.getByLabel(/Unggah gambar Dashboard/).setInputFiles(berkas)
  await expect(page.getByText('Gambar disimpan')).toBeVisible()
  await expect(page.getByRole('img', { name: 'Gambar Dashboard' }).first()).toBeVisible()
  await page.getByLabel('Unggah Header').setInputFiles(berkas)
  await expect(page.getByText('Gambar disimpan').last()).toBeVisible()
  await expect(page.getByRole('img', { name: 'Gambar Header' })).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/20-dashboard-admin-branch.png', fullPage: true })
  await page.goto('/admin/siswa')
  await expect(page.getByRole('button', { name: 'Tambah siswa' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Password sementara massal' })).toHaveCount(0) // tetap superdev
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.goto('/admin/sekolah')
  await page.getByRole('button', { name: /^Lihat detail/ }).first().click()
  await expect(page.getByRole('button', { name: 'Hapus sekolah' })).toBeVisible() // admin Branch boleh hapus sekolah di wilayahnya
  await page.getByRole('button', { name: 'Tutup', exact: true }).click()
  await logout(page)

  // ---- admin Cluster: hanya melihat gambar branch induknya ----
  await login(page, 'e2e-ac', pass)
  await expect(page.getByRole('img', { name: 'Gambar Dashboard' }).first()).toBeVisible()
  await expect(page.getByLabel(/Unggah gambar Dashboard/)).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Gambar Beranda siswa' })).toHaveCount(0)
  await page.goto('/admin/siswa')
  await expect(page.getByRole('button', { name: 'Tambah siswa' })).toHaveCount(0)
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/21-dashboard-admin-cluster.png', fullPage: true })
  await logout(page)

  // ---- admin pusat: memilih branch untuk membantu, gambar Dashboard sendiri terpisah ----
  await login(page, 'admin1', pass)
  await expect(page.getByLabel('Berlaku untuk')).toBeVisible()
  await page.getByLabel('Berlaku untuk').selectOption({ index: 1 })
  await expect(page.getByText('Dashboard branch', { exact: false }).first()).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/22-dashboard-admin-pusat.png', fullPage: true })
  await page.getByLabel(/Unggah gambar Dashboard/).setInputFiles(berkas) // milik admin sendiri, tidak mengubah branch
  await expect(page.getByText('Gambar disimpan').last()).toBeVisible()
  await page.getByRole('button', { name: 'Hapus' }).first().click()
  await page.getByRole('dialog').getByRole('button', { name: 'Hapus' }).click()
  await logout(page)

  // bersih: akun uji dan gambar branch (DB scratch, tetap dirapikan)
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const users: { id: number; username: string }[] = await (await api.get('/api/admin/users')).json()
  for (const u of users.filter((x) => x.username.startsWith('e2e-'))) await api.delete(`/api/admin/users/${u.id}`)
  await api.delete(`/api/admin/branch/${branch.id}/gambar/header`)
  await api.delete(`/api/admin/branch/${branch.id}/gambar/dashboard`)
})
