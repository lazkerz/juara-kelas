import { expect, test } from '@playwright/test'

// Lonjakan login: server menolak dengan 503 + retry_after; halaman Masuk mengulang otomatis (jeda acak) sampai berhasil, tanpa pesan galat.
test('masuk siswa mengantre otomatis saat server meminta menunggu', async ({ page }) => {
  let panggilan = 0
  await page.route('**/api/siswa/masuk', (route) => {
    panggilan++
    if (panggilan <= 2) return route.fulfill({ status: 503, headers: { 'Retry-After': '1' }, json: { error: 'Banyak siswa sedang masuk.', retry_after: 1 } })
    return route.fulfill({ json: { education_level: 'SMA', must_change: false } })
  })
  await page.goto('/user/login?tab=masuk')
  const form = page.locator('form', { has: page.locator('#nisn') })
  await page.locator('#nisn').fill('9900000001')
  await page.locator('#sandi').fill('apasaja123')
  await form.getByRole('button', { name: 'Masuk' }).click()
  await expect(page.getByText('Kamu dalam antrean')).toBeVisible()
  await expect(form.getByRole('button', { name: 'Menunggu giliran...' })).toBeDisabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true) // HP: tanpa geser samping
  await page.screenshot({ path: 'e2e/shots/40-masuk-antre.png' })
  await expect.poll(() => panggilan, { timeout: 15000 }).toBe(3)
  await expect(page.getByText('Kamu dalam antrean')).toHaveCount(0)
  await expect(page.getByRole('alert')).toHaveCount(0)
})
