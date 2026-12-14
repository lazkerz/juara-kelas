import { expect, test, type Page } from '@playwright/test'

// Impor sekolah dari CSV di tampilan HP: tombol hanya untuk admin pusat dan superdev; berkas sah menambah sekolah, berkas bermasalah tidak menyimpan apa pun.
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''
type Node = { id: number; name: string; children: Node[] }
const JUDUL = 'npsn;nama_sekolah;jenjang;status;kota;alamat\n'
const csv = (isi: string) => ({ name: 'sekolah.csv', mimeType: 'text/csv', buffer: Buffer.from(isi, 'utf-8') })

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

test('impor sekolah dari CSV: hak, berkas sah, berkas bermasalah', async ({ page }) => {
  const api = page.request
  const t = Date.now() % 100000
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const tree: Node[] = await (await api.get('/api/admin/wilayah')).json()
  const branch = tree[0]!.children[0]!.children[0]!
  const kota = branch.children[0]!.children[0]!.name
  expect((await api.post('/api/admin/users', { data: { username: `e2e4-ab${t}`, name: 'ab', role: 'admin_branch', password: pass, branch_id: branch.id } })).status()).toBe(201)
  await api.post('/api/admin/logout')

  // admin Branch: tidak ada tombol impor
  await login(page, `e2e4-ab${t}`, pass)
  await page.goto('/admin/sekolah')
  await expect(page.getByRole('button', { name: 'Tambah sekolah' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Impor dari CSV' })).toHaveCount(0)
  await logout(page)

  // superdev: tombol ada; template tersedia
  await login(page, user, pass)
  await page.goto('/admin/sekolah')
  await page.getByRole('button', { name: 'Impor dari CSV' }).click()
  const dialog = page.getByRole('dialog', { name: 'Impor sekolah' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('link', { name: /Unduh template/ })).toHaveAttribute('href', '/api/admin/sekolah/template')
  const tpl = await api.get('/api/admin/sekolah/template')
  expect(tpl.ok() && (await tpl.text()).includes(kota)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/30-impor-sekolah.png' })

  // berkas bermasalah: semua kesalahan tampil, tidak ada yang disimpan
  await dialog.getByLabel('Berkas CSV').setInputFiles(csv(JUDUL + `98${String(t).padStart(5, '0')}1;Impor Bagus ${t};SD;Negeri;${kota};\n123;Rusak;TK;Mungkin;Kota Tidak Ada;\n`))
  await dialog.getByRole('button', { name: 'Impor', exact: true }).click()
  await expect(dialog.getByText('Belum ada yang disimpan')).toBeVisible()
  await expect(dialog.getByText(/NPSN harus 8 angka/)).toBeVisible()
  await expect(dialog.getByText(/tidak ada\. Tulis persis/)).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/31-impor-sekolah-galat.png' })

  // berkas sah: sekolah masuk dan tampil di daftar; unggah ulang dilewati
  const npsn = `9${String(t).padStart(5, '0')}77`
  const sah = csv(JUDUL + `${npsn};Impor E2E ${t};SMP;Swasta;${kota};Jl. Uji\n`)
  await dialog.getByLabel('Berkas CSV').setInputFiles(sah)
  await dialog.getByRole('button', { name: 'Impor', exact: true }).click()
  await expect(page.getByText('1 sekolah ditambahkan')).toBeVisible()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('listitem').filter({ hasText: `Impor E2E ${t}` }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Impor dari CSV' }).click()
  await page.getByRole('dialog', { name: 'Impor sekolah' }).getByLabel('Berkas CSV').setInputFiles(sah)
  await page.getByRole('dialog', { name: 'Impor sekolah' }).getByRole('button', { name: 'Impor', exact: true }).click()
  await expect(page.getByText('0 sekolah ditambahkan, 1 dilewati')).toBeVisible()
  await logout(page)

  // bersih
  expect((await api.post('/api/admin/login', { data: { username: user, password: pass } })).ok()).toBeTruthy()
  const sekolah: { id: number; name: string }[] = await (await api.get('/api/admin/sekolah')).json()
  for (const s of sekolah.filter((x) => x.name === `Impor E2E ${t}`)) await api.delete(`/api/admin/sekolah/${s.id}`)
  const users: { id: number; username: string }[] = await (await api.get('/api/admin/users')).json()
  for (const u of users.filter((x) => x.username.startsWith('e2e4-'))) await api.delete(`/api/admin/users/${u.id}`)
})
