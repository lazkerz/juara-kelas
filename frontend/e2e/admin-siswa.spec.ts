import { expect, test } from '@playwright/test'

const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

test('daftar siswa: cari, filter, halaman, detail di tampilan HP', async ({ page }) => {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(user)
  await page.getByLabel('Kata sandi').fill(pass)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await page.getByRole('link', { name: 'Siswa', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Master Siswa' })).toBeVisible()
  await expect(page.getByText('240 siswa ditemukan')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/8-siswa.png' })

  await page.getByLabel('Status').selectOption('inactive')
  await expect(page.getByText('24 siswa ditemukan')).toBeVisible()
  await page.getByLabel('Status').selectOption('')

  await page.getByRole('button', { name: 'Berikutnya' }).click()
  await expect(page.getByText('Halaman 2 dari 12')).toBeVisible()

  await page.getByLabel('Cari nama atau NISN').fill('7000000010')
  await page.getByRole('button', { name: 'Cari', exact: true }).click()
  await expect(page.getByText('1 siswa ditemukan')).toBeVisible()
  await page.getByRole('button', { name: /Lihat detail/ }).click()
  await expect(page.getByRole('dialog').getByText('7000000010')).toBeVisible()
  await expect(page.getByText('Nomor Telkomsel')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/9-siswa-detail.png' })
  await page.getByRole('button', { name: 'Tutup' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
})
