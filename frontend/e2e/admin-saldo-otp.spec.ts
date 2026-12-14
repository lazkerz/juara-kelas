import { expect, test, type Page } from '@playwright/test'

// Saldo OTP per wilayah di tampilan HP: superdev mengisi dan menyalakan, admin Branch mengajukan dan membagi, admin Cluster melihat jatahnya, superdev menyetujui.
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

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
const panel = (page: Page) => page.locator('section', { has: page.getByRole('heading', { name: 'Saldo OTP wilayah' }) })

test('saldo OTP wilayah: isi, ajukan, bagi, setujui di tampilan HP', async ({ page }) => {
  const api = page.request
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  type Node = { id: number; name: string; children: Node[] }
  const tree: Node[] = await (await api.get('/api/admin/wilayah')).json()
  const branch = tree.flatMap((a) => a.children.flatMap((r) => r.children)).find((b) => b.children.length > 0)!
  const cluster = branch.children[0]
  const akun = async (username: string, role: string, extra: object) =>
    expect((await api.post('/api/admin/users', { data: { username, name: username, role, password: pass, ...extra } })).status()).toBe(201)
  await akun('e2e-sab', 'admin_branch', { branch_id: branch.id })
  await akun('e2e-sac', 'admin_cluster', { cluster_id: cluster.id })
  await api.post('/api/admin/logout')

  // ---- superdev: isi saldo branch, nyalakan dompet ----
  await login(page, user, pass)
  const p = panel(page)
  await expect(p.getByText('Dompet belum dinyalakan')).toBeVisible()
  await p.locator('li', { hasText: branch.name }).first().getByRole('button', { name: 'Isi saldo' }).click()
  await p.getByLabel('Nominal (rupiah)').fill('1200')
  await expect(p.getByText('≈ 10 pendaftar')).toBeVisible()
  await p.getByLabel(/Catatan/).fill('transfer uji')
  await p.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByText('Saldo dicatat')).toBeVisible()
  await expect(p.locator('li', { hasText: branch.name }).first().getByText('Rp1.200')).toBeVisible()
  await p.getByRole('button', { name: 'Nyalakan dompet' }).click()
  await expect(p.getByText('Dompet aktif')).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/30-saldo-pusat.png', fullPage: true })
  await logout(page)

  // ---- admin Branch: ajukan isi saldo, bagi ke cluster, usulan ----
  await login(page, 'e2e-sab', pass)
  const b = panel(page)
  await expect(b.getByText('Dompet branch (belum dibagi)')).toBeVisible()
  await expect(b.getByText('Rp1.200').first()).toBeVisible()
  await expect(b.getByText('Nyalakan dompet')).toHaveCount(0) // saklar hanya superdev
  await b.getByRole('button', { name: 'Ajukan isi saldo' }).click()
  await b.getByLabel('Nominal (rupiah)').fill('600')
  await b.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByText('Pengajuan terkirim')).toBeVisible()
  await expect(b.getByText('Menunggu')).toBeVisible()
  await b.locator('li', { hasText: cluster.name }).first().getByRole('button', { name: 'Bagi' }).click()
  await b.getByLabel('Nominal (rupiah)').fill('240')
  await b.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByText('Saldo dibagi')).toBeVisible()
  await expect(b.locator('li', { hasText: cluster.name }).first().getByText('Jatah Rp240')).toBeVisible()
  await b.getByRole('button', { name: 'Usulkan pembagian' }).click()
  await expect(b.getByText('Usulan (sebanding')).toBeVisible()
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/31-saldo-branch.png', fullPage: true })
  await logout(page)

  // ---- admin Cluster: hanya jatahnya ----
  await login(page, 'e2e-sac', pass)
  const c = panel(page)
  await expect(c.getByText(`Jatah ${cluster.name}`)).toBeVisible()
  await expect(c.getByText('Rp240').first()).toBeVisible()
  await expect(c.getByRole('button', { name: /Bagi|Isi saldo|Ajukan|Nyalakan/ })).toHaveCount(0)
  expect(await tanpaGeserSamping(page)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/32-saldo-cluster.png', fullPage: true })
  await logout(page)

  // ---- superdev menyetujui pengajuan: saldo bertambah ----
  await login(page, user, pass)
  await expect(p.getByText('mengajukan Rp600')).toBeVisible()
  await p.getByRole('button', { name: 'Setujui' }).click()
  await expect(page.getByText('Pengajuan disetujui, saldo masuk')).toBeVisible()
  await expect(p.locator('li', { hasText: branch.name }).first().getByText('Rp1.800')).toBeVisible()
  await p.getByRole('button', { name: 'Matikan dompet' }).click() // kembalikan keadaan awal
  await expect(p.getByText('Dompet belum dinyalakan')).toBeVisible()
})
