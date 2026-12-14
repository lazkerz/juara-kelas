import { expect, test } from '@playwright/test'

// ADMIN_USERNAME / ADMIN_PASSWORD diisi scripts/e2e.sh (akun acak di DB scratch).
const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

test('login admin, tambah/ubah/hapus Area di tampilan HP', async ({ page }) => {
  await page.goto('/admin')
  await expect(page).toHaveURL(/\/admin\/login/)
  await page.screenshot({ path: 'e2e/shots/1-login.png' })

  await page.getByLabel('Nama pengguna').fill(user)
  await page.getByLabel('Kata sandi').fill(pass)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await expect(page.getByRole('heading', { name: /Selamat datang/ })).toBeVisible()
  await page.getByRole('link', { name: 'Wilayah', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Master Wilayah' })).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/2-wilayah.png' })

  // tidak ada gulir ke samping di lebar HP
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  const nama = `Uji E2E ${Date.now()}`
  await page.getByRole('button', { name: 'Tambah Area' }).click()
  await page.getByLabel('Nama Area baru').fill(nama)
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('button', { name: new RegExp(nama) })).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/3-tambah.png' })

  const row = page.getByRole('listitem').filter({ hasText: nama })
  await row.getByRole('button', { name: 'Ubah' }).click()
  await page.getByLabel('Ubah nama Area').fill(nama + ' B')
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('button', { name: new RegExp(nama + ' B') })).toBeVisible()

  await page.getByRole('listitem').filter({ hasText: nama + ' B' }).getByRole('button', { name: 'Hapus' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Hapus' }).click()
  await expect(page.getByRole('status').first()).toContainText('Dihapus')
  await expect(page.getByText(nama + ' B')).toHaveCount(0)

  await page.getByRole('button', { name: 'Menu akun' }).click()
  await page.getByRole('menuitem', { name: 'Keluar' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Keluar' }).click()
  await expect(page).toHaveURL(/\/admin\/login/)
})
