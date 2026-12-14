import { existsSync } from 'node:fs'
import { homedir } from 'node:os'
import { expect, test } from '@playwright/test'

const user = process.env.ADMIN_USERNAME ?? 'admin'
const pass = process.env.ADMIN_PASSWORD ?? ''
// Contoh PDF soal (tidak ada di repo). Lewati bila tidak ada; set SOAL_PDF_DIR untuk folder lain.
const dir = process.env.SOAL_PDF_DIR ?? `${homedir()}/Downloads`
const pdf = `${dir}/Soal_Matematika_SMA.pdf`

test('buat kompetisi, unggah PDF, periksa, tulis soal, pratinjau siswa (HP)', async ({ page }) => {
  test.setTimeout(90_000)
  test.skip(!existsSync(pdf), 'contoh PDF tidak ditemukan')
  const nama = `Uji E2E Soal ${Date.now() % 100000}`

  await page.goto('/admin/login')
  await page.getByLabel('Nama pengguna').fill(user)
  await page.getByLabel('Kata sandi').fill(pass)
  await page.getByRole('button', { name: 'Masuk' }).click()
  await page.getByRole('link', { name: 'Soal', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Soal', exact: true })).toBeVisible()

  // pengaturan: satu mapel, 20 soal
  await page.getByRole('button', { name: 'Buat kompetisi' }).click()
  const lanjut = page.getByRole('button', { name: 'Lanjut', exact: true })
  await lanjut.click() // nama kosong: tetap di langkah 1
  await expect(page.getByLabel('Nama kompetisi')).toBeVisible()
  await page.getByLabel('Nama kompetisi').fill(nama)
  await page.getByLabel('Jenjang', { exact: true }).selectOption('SMA')
  await page.getByLabel('Nama kompetisi').press('Enter') // tidak boleh menyimpan sebelum langkah terakhir
  await expect(page.getByRole('dialog', { name: 'Pengaturan kompetisi' })).toBeVisible()
  await expect(page.getByLabel('Nama kompetisi')).toBeVisible()
  await lanjut.click() // peserta
  await expect(page.getByRole('heading', { name: 'Sekolah peserta' })).toBeVisible()
  await lanjut.click() // mapel
  await page.getByRole('group', { name: 'Pilih mapel' }).getByRole('button', { name: /Matematika/ }).first().click()
  await page.getByLabel('Jumlah soal', { exact: true }).fill('20')
  await expect(page.getByText('Jumlah soal total:')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/11-pengaturan.png' })
  await lanjut.click() // aturan
  await lanjut.click() // periksa
  await expect(page.getByText('Periksa sebelum disimpan')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/11b-periksa.png' })
  await page.getByRole('button', { name: 'Simpan', exact: true }).click()
  await expect(page.getByRole('heading', { name: nama })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await page.screenshot({ path: 'e2e/shots/12-kompetisi-kosong.png' })

  // unggah PDF -> 20 draf
  await page.getByRole('button', { name: 'Unggah soal dari PDF' }).click()
  await page.getByLabel('Berkas PDF', { exact: true }).setInputFiles(pdf)
  await page.screenshot({ path: 'e2e/shots/13-unggah.png' })
  await page.getByRole('button', { name: 'Unggah dan baca' }).click()
  await expect(page.getByText('20 soal terbaca.')).toBeVisible()
  await page.getByRole('button', { name: 'Lihat soal' }).click()
  await expect(page.getByText('20/20 soal siap')).toBeVisible()
  const first = page.getByRole('listitem').filter({ hasText: 'No. 1' }).first()
  await expect(first.locator('sup').first()).toHaveText('3') // 2^3 dibaca sebagai pangkat
  await page.screenshot({ path: 'e2e/shots/14-draf.png', fullPage: true })

  // unggah ulang berkas yang sama -> terdeteksi duplikat
  await page.getByRole('button', { name: 'Unggah soal dari PDF' }).click()
  await page.getByLabel('Berkas PDF', { exact: true }).setInputFiles(pdf)
  await page.getByRole('button', { name: 'Unggah dan baca' }).click()
  await expect(page.getByText('Berkas ini sudah pernah diunggah.')).toBeVisible()
  await page.getByRole('button', { name: 'Lihat soal' }).click()

  // tulis soal sendiri
  await page.getByRole('button', { name: 'Tulis soal sendiri' }).click()
  await page.locator('#q-teks').fill('Berapakah 3^2?')
  await page.getByLabel('Pilihan A').fill('6')
  await page.getByLabel('Pilihan B').fill('9')
  await page.getByLabel('Pilihan C').fill('12')
  await page.getByLabel('Pilihan D').fill('18')
  await page.getByTitle('Jawaban benar: B').click()
  await page.screenshot({ path: 'e2e/shots/15-editor.png' })
  await page.getByRole('button', { name: 'Simpan soal' }).click()
  await expect(page.getByRole('button', { name: /^Semua 21/ })).toBeVisible()

  // pratinjau siswa: versi diacak, "acak ulang" mengganti kode versi
  await page.getByRole('button', { name: 'Pratinjau siswa' }).click()
  const dialog = page.getByRole('dialog', { name: 'Pratinjau siswa' })
  await expect(dialog.getByText('Soal 1 dari 21')).toBeVisible()
  const code1 = await dialog.locator('b.tabular-nums').first().innerText()
  await dialog.getByRole('radio').first().click()
  await expect(dialog.getByText('Terjawab 1')).toBeVisible()
  await page.screenshot({ path: 'e2e/shots/16-pratinjau.png' })
  await dialog.getByRole('button', { name: 'Berikutnya' }).click()
  await expect(dialog.getByText('Soal 2 dari 21')).toBeVisible()
  await dialog.getByRole('button', { name: /Acak ulang/ }).click()
  await expect(dialog.getByText('Soal 1 dari 21')).toBeVisible()
  expect(await dialog.locator('b.tabular-nums').first().innerText()).not.toBe(code1)
  await dialog.getByRole('button', { name: 'Tutup' }).click()

  // bersihkan: hapus kompetisi uji
  await page.getByRole('button', { name: 'Pengaturan' }).click()
  await page.screenshot({ path: 'e2e/shots/17-ubah.png' })
  await page.getByRole('button', { name: 'Langkah 5: Periksa' }).click()
  await page.getByRole('button', { name: 'Hapus kompetisi ini' }).click()
  await page.getByRole('dialog', { name: 'Konfirmasi' }).getByRole('button', { name: 'Hapus' }).click()
  await expect(page.getByRole('heading', { name: 'Soal', exact: true })).toBeVisible()
  await expect(page.getByText(nama)).toHaveCount(0)
})
