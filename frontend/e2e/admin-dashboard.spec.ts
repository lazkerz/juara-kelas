import { expect, test } from '@playwright/test'

const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

test('dashboard tampil dengan ringkasan dan grafik di tampilan HP', async ({ page }) => {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(user)
  await page.getByLabel('Kata sandi').fill(pass)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await expect(page.getByRole('heading', { name: /Selamat datang/ })).toBeVisible()
  await expect(page.getByText('Siswa per Region')).toBeVisible()
  await expect(page.getByText('Sebaran nilai', { exact: true })).toBeVisible()
  await expect(page.getByText('Rata-rata nilai per mata pelajaran')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/6-dashboard.png', fullPage: true })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  // grafik interaktif: ketuk batang -> tooltip. Ukur setelah animasi tumbuh selesai + 1x pemanasan; median 5 ketukan < 5 ms (handler + render Vue)
  await page.waitForTimeout(700)
  // ketukan sungguhan: tooltip harus TETAP tampil (hover+klik tidak boleh saling membatalkan)
  await page.locator('[data-bar]').nth(2).click()
  await expect(page.getByText(/siswa · \d+%/)).toBeVisible()
  // warna tua mengikuti kursor: sorot batang pertama -> batang itu yang tua
  await page.locator('[data-bar]').first().hover()
  await expect(page.locator('[data-bar]').first().locator('span.block')).toHaveClass(/(^|\s)bg-brand(\s|$)/)
  const tap = (i: number) =>
    page.locator('[data-bar]').nth(i).evaluate(async (el) => {
      const t0 = performance.now()
      ;(el as HTMLElement).click()
      await new Promise<void>((r) => queueMicrotask(r))
      return performance.now() - t0
    })
  await tap(0)
  const times: number[] = []
  for (const i of [1, 2, 3, 4, 2]) times.push(await tap(i))
  times.sort((x, y) => x - y)
  console.log('waktu ketuk batang (ms), median:', times[2].toFixed(2), 'semua:', times.map((t) => t.toFixed(2)).join(' '))
  expect(times[2]).toBeLessThan(5)
  await expect(page.getByText(/siswa · \d+%/)).toBeVisible()
  const font = await page.evaluate(() => getComputedStyle(document.body).fontFamily)
  expect(font).toContain('Plus Jakarta Sans')
})
