import { expect, test } from '@playwright/test'

const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''

test('tambah sekolah + PIC, NPSN ganda ditolak, ubah, hapus di tampilan HP', async ({ page }) => {
  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(user)
  await page.getByLabel('Kata sandi').fill(pass)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await page.getByRole('link', { name: 'Sekolah', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Master Sekolah' })).toBeVisible()
  await expect(page.getByText('SD Dummy 1')).toBeVisible() // data seed
  await page.screenshot({ path: 'e2e/shots/4-sekolah.png' })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  // dialog konfirmasi pertama (belum ada toast sebelumnya) harus tampil; batal tidak menghapus apa pun
  await page.getByRole('button', { name: 'Lihat detail SD Dummy 1', exact: true }).click()
  await page.getByRole('button', { name: 'Hapus sekolah' }).click()
  const konfirmasi = page.getByRole('dialog', { name: 'Konfirmasi' })
  await expect(konfirmasi).toBeVisible()
  await konfirmasi.getByRole('button', { name: 'Batal' }).click()
  await expect(konfirmasi).toHaveCount(0)
  await page.getByRole('button', { name: 'Tutup', exact: true }).click()

  const npsn = String(80000000 + (Date.now() % 10000000))
  const nama = `Uji E2E Sekolah ${npsn}`
  const fillSchool = async (n: string, name: string) => {
    await page.getByLabel('NPSN (8 angka)').fill(n)
    await page.getByLabel('Nama sekolah').fill(name)
    // wilayah bertingkat: tingkat yang punya beberapa pilihan dipilih dari atas, yang hanya satu terisi sendiri
    for (const tingkat of ['Area', 'Region', 'Branch', 'Cluster', 'Kota']) {
      const pilih = page.getByLabel(tingkat, { exact: true })
      if (await pilih.count()) await pilih.selectOption({ index: 1 })
    }
    await page.getByRole('button', { name: 'Simpan' }).click()
  }

  await page.getByRole('button', { name: 'Tambah sekolah' }).click()
  await fillSchool(npsn, nama)
  const card = page.getByRole('listitem').filter({ hasText: nama }).first()
  await expect(card).toBeVisible()
  const detail = page.getByRole('dialog', { name: 'Detail sekolah' })

  // NPSN ganda -> pesan galat, sheet tetap terbuka
  await page.getByRole('button', { name: 'Tambah sekolah' }).click()
  await fillSchool(npsn, nama + ' dua')
  await expect(page.getByRole('alert')).toContainText('NPSN sudah dipakai')
  await page.getByRole('button', { name: 'Batal' }).click()

  await card.getByRole('button').click()
  await detail.getByRole('button', { name: 'Tambah PIC' }).click()
  await page.getByLabel('Nama PIC').fill('PIC Uji')
  await page.getByLabel('Nomor telepon').fill('0800000001')
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(page.getByRole('status').first()).toContainText('PIC disimpan')
  await expect(detail.getByText('PIC Uji')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/5-sekolah-pic.png' })

  await detail.getByRole('button', { name: 'Ubah sekolah' }).click()
  await page.getByLabel('Nama sekolah').fill(nama + ' B')
  await page.getByRole('button', { name: 'Simpan' }).click()
  await expect(detail.getByRole('heading', { name: nama + ' B' })).toBeVisible()

  await detail.getByRole('button', { name: 'Hapus sekolah' }).click()
  await page.getByRole('dialog', { name: 'Konfirmasi' }).getByRole('button', { name: 'Hapus' }).click()
  await expect(page.getByRole('status').first()).toContainText('Dihapus')
  await expect(page.getByText(nama + ' B')).toHaveCount(0)
})
