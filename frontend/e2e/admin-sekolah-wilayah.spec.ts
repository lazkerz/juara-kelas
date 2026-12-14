import { expect, test, type Page } from '@playwright/test'

// Form sekolah: wilayah dipilih bertingkat dari atas (Area > Region > Branch > Cluster > Kota). Tingkat yang hanya punya satu pilihan terisi sendiri dan
// tampil sebagai keterangan; admin Branch langsung mulai dari Cluster, admin Cluster langsung dari Kota.
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''
type Node = { id: number; name: string; children: Node[] }
const TINGKAT = ['Area', 'Region', 'Branch', 'Cluster', 'Kota']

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
// kotak pilihan yang tampil, urut tingkat
const kotak = async (page: Page) => {
  const ada: string[] = []
  for (const t of TINGKAT) if (await page.getByLabel(t, { exact: true }).count()) ada.push(t)
  return ada
}

test('wilayah bertingkat di form sekolah menurut peran', async ({ page }) => {
  const api = page.request
  const t = Date.now() % 100000
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const tree: Node[] = await (await api.get('/api/admin/wilayah')).json()
  const regions = tree.flatMap((a) => a.children)
  const branches = regions.flatMap((r) => r.children)
  const branch = branches.find((b) => b.children.length > 0 && b.children.some((c) => c.children.length > 0))!
  const cluster = branch.children.find((c) => c.children.length > 0)!
  const akun = async (username: string, role: string, extra: object) =>
    expect((await api.post('/api/admin/users', { data: { username, name: username, role, password: pass, ...extra } })).status()).toBe(201)
  await akun(`e2e3-ab${t}`, 'admin_branch', { branch_id: branch.id })
  await akun(`e2e3-ac${t}`, 'admin_cluster', { cluster_id: cluster.id })
  await api.post('/api/admin/logout')

  const bukaForm = async () => {
    await page.goto('/admin/sekolah')
    await page.getByRole('button', { name: 'Tambah sekolah' }).click()
    await expect(page.getByLabel('NPSN (8 angka)')).toBeVisible()
  }

  // ---- pusat: dari paling atas; tingkat yang hanya satu pilihan tidak jadi kotak ----
  await login(page, user, pass)
  await bukaForm()
  expect((await kotak(page)).includes('Area')).toBe(tree.length > 1)
  expect((await kotak(page)).includes('Cluster')).toBe(false) // belum memilih branch
  // memilih turun: setiap pilihan membuka tingkat berikutnya
  for (const tingkat of TINGKAT) {
    const pilih = page.getByLabel(tingkat, { exact: true })
    if (await pilih.count()) await pilih.selectOption({ index: 1 })
  }
  expect(await kotak(page)).toContain('Kota')
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/26-wilayah-pusat.png' })
  await page.getByRole('button', { name: 'Batal' }).click()
  await logout(page)

  // ---- admin Branch: Area dan Region sudah terisi (keterangan), mulai dari Cluster ----
  await login(page, `e2e3-ab${t}`, pass)
  await bukaForm()
  const ab = await kotak(page)
  expect(ab).not.toContain('Area')
  expect(ab).not.toContain('Region')
  expect(ab).not.toContain('Branch')
  expect(ab.includes('Cluster')).toBe(branch.children.length > 1)
  await expect(page.getByText('Wilayah:')).toBeVisible()
  await expect(page.getByText('Wilayah:')).toContainText(branch.name)
  await page.screenshot({ path: 'e2e/shots/27-wilayah-admin-branch.png' })
  await page.getByRole('button', { name: 'Batal' }).click()
  await logout(page)

  // ---- admin Cluster: langsung memilih kota ----
  await login(page, `e2e3-ac${t}`, pass)
  await bukaForm()
  const ac = await kotak(page)
  expect(ac).toEqual(cluster.children.length > 1 ? ['Kota'] : [])
  await expect(page.getByText('Wilayah:')).toContainText(cluster.name)
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/28-wilayah-admin-cluster.png' })
  // sekolah disimpan di kota yang dipilih
  await page.getByLabel('NPSN (8 angka)').fill(`9${String(t).padStart(5, '0')}77`)
  await page.getByLabel('Nama sekolah').fill(`Sekolah Wilayah ${t}`)
  if (await page.getByLabel('Kota', { exact: true }).count()) await page.getByLabel('Kota', { exact: true }).selectOption({ index: 1 })
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('listitem').filter({ hasText: `Sekolah Wilayah ${t}` }).first()).toBeVisible()
  await logout(page)

  // ---- bersih ----
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const sekolah: { id: number; name: string }[] = await (await api.get('/api/admin/sekolah')).json()
  for (const s of sekolah.filter((x) => x.name === `Sekolah Wilayah ${t}`)) await api.delete(`/api/admin/sekolah/${s.id}`)
  const users: { id: number; username: string }[] = await (await api.get('/api/admin/users')).json()
  for (const u of users.filter((x) => x.username.startsWith('e2e3-'))) await api.delete(`/api/admin/users/${u.id}`)
})
