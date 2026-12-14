<script setup lang="ts">
// Masuk siswa (NISN + password), Daftar (verifikasi WhatsApp), dan ganti password sementara dari guru/admin.
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { toast } from '@/composables/useToast'
import { student } from '@/stores/student'
import DaftarSiswa from '@/components/DaftarSiswa.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import GantiNomor from '@/components/GantiNomor.vue'
import KekuatanPassword from '@/components/KekuatanPassword.vue'
import HeroPiko from '@/components/HeroPiko.vue'

const router = useRouter()

// Layar ikut alamat (?tab=) supaya tombol kembali HP bekerja. Tanpa tab = layar pembuka;
// datang dari QR/tautan (?redirect) atau masih memakai password sementara langsung ke form.
const tab = computed<'awal' | 'masuk' | 'daftar'>(() => {
  const { tab: t, redirect, ganti: g, verifikasi: v } = router.currentRoute.value.query
  return t === 'daftar' || t === 'masuk' ? t : redirect || g === '1' || v === '1' ? 'masuk' : 'awal'
})
const ganti = ref(router.currentRoute.value.query.ganti === '1') // masih memakai password sementara
const verifikasi = ref(router.currentRoute.value.query.verifikasi === '1') // belum punya nomor WhatsApp terverifikasi
const perluNomor = ref(false) // dari jawaban Masuk: setelah ganti password masih harus verifikasi nomor
const langkah = computed(() => ganti.value || verifikasi.value)
const bantuan = ref(false)
const akunBaru = ref(false)
const nisn = ref('')
const password = ref('')
const baru = ref('')
const error = ref('')
const sibuk = ref(false)
const antre = ref(0) // percobaan ke-N saat server meminta menunggu giliran masuk (0 = tidak antre)

function selesai() {
  student.ok = true
  toast('Berhasil masuk. Selamat datang!', 'popup')
  const tujuan = router.currentRoute.value.query.redirect // dari QR/tautan kompetisi; hanya halaman siswa
  router.push(typeof tujuan === 'string' && tujuan.startsWith('/user') ? tujuan : { name: 'user-beranda' })
}

async function jalankan(fn: () => Promise<void>) {
  if (sibuk.value) return
  sibuk.value = true
  error.value = ''
  try {
    await fn()
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Koneksi bermasalah, coba lagi.'
    if (e instanceof ApiError && e.status === 401 && langkah.value) ganti.value = verifikasi.value = false // sesi habis: masuk lagi
  } finally {
    sibuk.value = false
  }
}

const masuk = () =>
  jalankan(async () => {
    if (!/^\d{10}$/.test(nisn.value)) return void (error.value = 'NISN harus 10 angka')
    if (!password.value) return void (error.value = 'Isi password')
    // Lonjakan siswa masuk: server menolak cepat (503 + retry_after) atau jawabannya lambat; ulangi otomatis dengan jeda acak sampai dapat giliran.
    let r!: { must_change: boolean; must_verify_phone: boolean }
    for (let i = 1; ; i++) {
      try {
        r = await api<{ must_change: boolean; must_verify_phone: boolean }>('/siswa/masuk', 'POST', { nisn: nisn.value, password: password.value }, { timeoutMs: 45000 })
        break
      } catch (e) {
        // 429: satu Wi-Fi sekolah berbagi kuota IP, jadi diulang bila jedanya pendek (<= 60 dtk), paling banyak 4 kali; lebih lama dari itu tampilkan pesannya
        const tunggu = e instanceof ApiError ? (e.status === 503 ? e.retryAfter : e.status === 429 && e.retryAfter <= 60 && i < 5 ? e.retryAfter : 0) : e instanceof DOMException && e.name === 'TimeoutError' ? 3 : 0
        if (!tunggu || i >= 40) {
          antre.value = 0
          throw e
        }
        antre.value = i
        await new Promise((ok) => setTimeout(ok, (tunggu + Math.random() * tunggu) * 1000))
      }
    }
    antre.value = 0
    password.value = ''
    perluNomor.value = r.must_verify_phone
    if (r.must_change) ganti.value = true
    else if (r.must_verify_phone) verifikasi.value = true
    else selesai()
  })

const simpan = () =>
  jalankan(async () => {
    if (baru.value.length < 8) return void (error.value = 'Password minimal 8 karakter')
    await api('/siswa/password', 'POST', { password: baru.value }, { timeoutMs: 30000 })
    baru.value = ''
    if (perluNomor.value) {
      ganti.value = false
      verifikasi.value = true
    } else selesai()
  })

async function keluar() {
  await jalankan(async () => {
    await api('/siswa/logout', 'POST')
    ganti.value = false
    verifikasi.value = false
  })
}

// akun baru dari Daftar: siswa masuk sendiri dengan password-nya
function dariDaftar(n: string) {
  nisn.value = n
  password.value = ''
  akunBaru.value = true
  pilih('masuk')
}

function pilih(t: 'masuk' | 'daftar') {
  error.value = ''
  const ke = { query: { ...router.currentRoute.value.query, tab: t } }
  // dari pembuka: push (kembali = pembuka lagi); antar form: replace
  if (tab.value === 'awal') router.push(ke)
  else router.replace(ke)
}

function kembali() {
  error.value = ''
  const { tab: _, ...query } = router.currentRoute.value.query
  router.replace({ query: { ...query, redirect: undefined } })
}

const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-teal-deep focus:outline-2 focus:outline-teal-deep'
const utama = 'h-12 w-full rounded-full bg-teal-deep font-semibold text-white hover:brightness-90 disabled:opacity-60'
</script>

<template>
  <main class="min-h-screen bg-white md:bg-fantasy">
    <!-- DaftarSiswa tetap terpasang di semua layar: ia yang tahu bila verifikasi WhatsApp masih menunggu -->
    <section v-show="tab === 'awal' && !langkah" class="mx-auto flex min-h-dvh max-w-sm flex-col bg-white md:grid md:max-w-none md:grid-cols-[5fr_7fr]">
      <div class="relative flex min-h-72 flex-1 flex-col">
        <HeroPiko layar="awal" class="relative flex-1" />
      </div>
      <div class="px-5 pt-4 pb-5 md:mx-auto md:w-full md:max-w-md md:self-center md:px-8 md:py-8">
        <h1 class="font-display text-[1.375rem] md:text-2xl leading-tight font-bold text-ink lg:text-4xl">Perjalanan juaramu <span class="block text-teal-deep">mulai di sini.</span></h1>
        <p class="mt-2 text-sm text-muted md:text-base">Ikut kompetisi sekolah, kumpulkan emblem, dan lihat peringkatmu.</p>
        <button type="button" class="mt-4" :class="utama" @click="pilih('masuk')">Masuk</button>
        <button type="button" class="mt-3 h-12 w-full rounded-full border-2 border-smoky bg-white font-semibold text-ink hover:bg-fantasy" @click="pilih('daftar')">Daftar</button>
      </div>
    </section>

    <div v-show="tab !== 'awal' || langkah" class="mx-auto max-w-sm pb-10 md:grid md:min-h-dvh md:max-w-none md:grid-cols-[5fr_7fr] md:pb-0">
      <header class="relative md:sticky md:top-0 md:h-dvh">
        <HeroPiko :layar="langkah ? 'ganti' : tab === 'daftar' ? 'daftar' : 'masuk'" class="relative h-60 md:h-full" />
        <button v-if="!langkah" type="button" class="absolute top-4 left-4 flex h-11 w-11 items-center justify-center rounded-full bg-white text-ink shadow-card" aria-label="Kembali" @click="kembali">
          <svg viewBox="0 0 24 24" class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H5M11 6l-6 6 6 6" /></svg>
        </button>
      </header>

      <div class="px-4 md:mx-auto md:w-full md:max-w-md md:self-center md:px-6 md:py-10">
        <div class="pt-6 pb-2 text-center md:pt-0 md:pb-4">
          <h1 class="font-display text-2xl font-bold text-ink lg:text-3xl">{{ langkah ? 'Satu langkah lagi' : tab === 'daftar' ? 'Buat akun siswa' : 'Selamat datang!' }}</h1>
        </div>

        <form v-if="ganti" class="space-y-4 py-4 md:rounded-3xl md:bg-white md:p-5 md:shadow-card" novalidate @submit.prevent="simpan">
          <h2 class="font-display text-xl font-bold">Buat password barumu</h2>
          <p class="text-sm text-muted">Password dari guru hanya untuk sekali masuk. Buat password yang cuma kamu tahu.</p>
          <div>
            <label for="baru" class="block font-medium">Password baru</label>
            <PasswordInput id="baru" v-model="baru" autocomplete="new-password" />
            <p class="mt-1 text-sm text-muted">Jangan pakai NISN atau nomormu.</p>
            <KekuatanPassword :password="baru" />
          </div>
          <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
          <button type="submit" :class="utama" :disabled="sibuk || [...baru].length < 8">{{ sibuk ? 'Memproses...' : 'Simpan' }}</button>
          <button type="button" class="h-11 w-full font-semibold text-teal-deep" @click="keluar">Keluar</button>
        </form>

        <div v-else-if="verifikasi" class="space-y-4 py-4">
          <GantiNomor nomor="" @diganti="selesai" />
          <button type="button" class="h-11 w-full font-semibold text-teal-deep" @click="keluar">Keluar</button>
        </div>

        <template v-else>
          <form v-show="tab === 'masuk'" class="space-y-5 px-1 py-4 md:space-y-4 md:rounded-3xl md:bg-white md:p-5 md:shadow-card" novalidate @submit.prevent="masuk">
            <p v-if="akunBaru" class="rounded-2xl bg-malibu/30 p-3 font-semibold" role="status">Akun berhasil dibuat. Isi password untuk masuk.</p>
            <div>
              <label for="nisn" class="block font-medium">NISN</label>
              <input id="nisn" v-model="nisn" inputmode="numeric" autocomplete="username" maxlength="10" required placeholder="10 angka NISN" :class="fld" />
            </div>
            <div>
              <div class="flex items-center justify-between gap-2">
                <label for="sandi" class="font-medium">Password</label>
                <button type="button" class="h-11 text-sm font-semibold text-teal-deep" :aria-expanded="bantuan" aria-controls="bantuan-sandi" @click="bantuan = !bantuan">Lupa password?</button>
              </div>
              <PasswordInput id="sandi" v-model="password" autocomplete="current-password" />
              <div v-if="bantuan" id="bantuan-sandi" class="mt-2 rounded-2xl bg-gold p-3 text-sm text-ink">
                <p class="font-semibold">Lupa password, atau akunmu dibuatkan sekolah?</p>
                <p class="mt-1">Minta password sementara ke guru atau admin sekolahmu. Masuk dengan password itu, lalu buat password baru.</p>
              </div>
            </div>
            <p v-if="antre" role="status" class="rounded-2xl bg-cream p-3 text-sm">Banyak siswa sedang masuk. Kamu dalam antrean, halaman ini mencoba lagi otomatis. Jangan ditutup.</p>
            <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
            <button type="submit" :class="utama" :disabled="sibuk">{{ antre ? 'Menunggu giliran...' : sibuk ? 'Memproses...' : 'Masuk' }}</button>
          </form>

          <DaftarSiswa v-show="tab === 'daftar'" @masuk="dariDaftar" @menunggu="pilih('daftar')" />

          <p class="mt-2 text-center text-muted">
            {{ tab === 'daftar' ? 'Sudah punya akun?' : 'Baru di Juara Kelas?' }}
            <button type="button" class="h-11 px-1 font-bold text-teal-deep underline underline-offset-4" @click="pilih(tab === 'daftar' ? 'masuk' : 'daftar')">{{ tab === 'daftar' ? 'Masuk' : 'Daftar' }}</button>
          </p>
        </template>
      </div>
    </div>
  </main>
</template>
