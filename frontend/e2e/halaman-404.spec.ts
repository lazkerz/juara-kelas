import { expect, test } from '@playwright/test'

// Alamat yang tidak ada (salah ketik atau coba-coba lewat URL) menampilkan halaman 404 bermaskot, bukan layar kosong.
for (const alamat of ['/admin/1', '/user/xyz', '/entah/apa/ini', '/admin/dashboard/lain']) {
  test(`404 untuk ${alamat}`, async ({ page }) => {
    await page.goto(alamat)
    await expect(page.getByRole('heading', { name: 'Waduh, kamu nyasar!' })).toBeVisible()
    await expect(page.getByRole('img', { name: 'Nindy terkejut' })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    if (alamat === '/admin/1') await page.screenshot({ path: 'e2e/shots/29-404.png' })
    await page.getByRole('link', { name: 'Ayo pulang' }).click()
    await expect(page).toHaveURL(/\/user\/login/) // belum masuk: ke halaman masuk siswa
  })
}
