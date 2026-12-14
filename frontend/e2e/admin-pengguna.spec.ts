import { expect, test, type Page } from '@playwright/test'

const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

async function login(page: Page, u: string, p: string) {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(u)
  await page.getByLabel('Kata sandi').fill(p)
  await page.getByRole('button', { name: 'Masuk' }).click()
}
async function logout(page: Page) {
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Keluar' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Keluar' }).click()
  await expect(page).toHaveURL(/\/admin\/login/)
}

test('kelola pengguna (superdev) + akun admin biasa terbatas + ganti kata sandi', async ({ page }) => {
  const uname = `uji-${Date.now() % 1000000}`
  const pw1 = 'kata-sandi-uji-1'
  const pw2 = 'kata-sandi-uji-2'

  // superdev: Akun saya -> Kelola pengguna -> tambah + ubah
  await login(page, user, pass)
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Kelola akun' }).click()
  await expect(page.getByRole('heading', { name: 'Akun saya' })).toBeVisible()
  await page.getByRole('link', { name: /Kelola pengguna/ }).click()
  await expect(page.getByRole('heading', { name: 'Pengguna', exact: true })).toBeVisible()
  await expect(page.getByText('Superdev', { exact: true }).first()).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/10-pengguna.png' })

  await page.getByRole('button', { name: 'Tambah pengguna' }).click()
  await page.getByLabel('Nama pengguna').fill(uname)
  await page.getByLabel('Nama tampilan').fill('Penguji E2E')
  await page.getByLabel('Peran').selectOption('admin') // bawaan form: guru (wajib pilih sekolah)
  await page.getByLabel(/Kata sandi awal/).fill(pw1)
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('status').first()).toContainText('Pengguna ditambahkan')
  const card = page.getByRole('listitem').filter({ hasText: uname })
  await expect(card).toBeVisible()
  await card.getByRole('button', { name: 'Ubah', exact: true }).click()
  await page.getByLabel('Nama tampilan').fill('Penguji E2E B')
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByText('Penguji E2E B')).toBeVisible()
  await logout(page)

  // admin biasa: boleh kelola pengguna (guru dan admin wilayah), log aktivitas dialihkan (hanya superdev; skor kini hak admin), ganti kata sandi
  await login(page, uname, pw1)
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Kelola akun' }).click()
  await page.getByRole('link', { name: /Kelola pengguna/ }).click()
  await page.getByRole('button', { name: 'Tambah pengguna' }).click()
  await expect(page.getByLabel('Peran').locator('option')).toHaveText(['Guru', 'Admin Branch', 'Admin Cluster'])
  await page.getByRole('button', { name: 'Batal' }).click()
  await page.goto('/admin/log')
  await expect(page).not.toHaveURL(/log/)
  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Kelola akun' }).click()
  await page.getByLabel('Kata sandi saat ini').fill('salah-salah-1')
  await page.getByLabel('Kata sandi baru (min. 8 karakter)').fill(pw2)
  await page.getByLabel('Ulangi kata sandi baru').fill(pw2)
  await page.getByRole('button', { name: 'Simpan kata sandi' }).click()
  await expect(page.getByRole('alert')).toContainText('saat ini salah')
  await page.getByLabel('Kata sandi saat ini').fill(pw1)
  await page.getByRole('button', { name: 'Simpan kata sandi' }).click()
  await expect(page.getByRole('status').first()).toContainText('Kata sandi diubah')
  await logout(page)

  // kata sandi lama tidak berlaku, yang baru berlaku
  await login(page, uname, pw1)
  await expect(page.getByRole('alert')).toBeVisible()
  await login(page, uname, pw2)
  await expect(page.getByRole('heading', { name: /Selamat datang/ })).toBeVisible()
  await logout(page)

  // bersihkan: superdev menghapus akun uji
  await login(page, user, pass)
  await expect(page.getByRole('heading', { name: /Selamat datang/ })).toBeVisible() // tunggu login selesai sebelum pindah halaman
  await page.goto('/admin/pengguna')
  await page.getByRole('listitem').filter({ hasText: uname }).getByRole('button', { name: 'Hapus' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Hapus' }).click()
  await expect(page.getByRole('status').first()).toContainText('Pengguna dihapus')
  await expect(page.getByText(uname)).toHaveCount(0)
})
