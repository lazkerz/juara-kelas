<script setup lang="ts">
// Daftar siswa 3 langkah: data diri, nomor & password, verifikasi WhatsApp. Server yang menentukan terverifikasi atau tidak.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, ApiError } from '@/api'
import { lokal, nomorHP, salahNomorHP } from '@/composables/nomorHP'
import VerifikasiWA from '@/components/VerifikasiWA.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import KekuatanPassword from '@/components/KekuatanPassword.vue'

// masuk: akun sudah jadi; siswa diarahkan ke form Masuk (tidak langsung masuk)
const emit = defineEmits<{ masuk: [nisn: string]; menunggu: [] }>()

interface Sekolah { id: number; npsn: string; name: string; education_level: string; city: string }
interface Status { status: 'none' | 'pending' | 'expired' | 'verified'; wa_link?: string; phone?: string; to_number?: string; message?: string; expires_in?: number; nisn?: string }

const langkah = ref<1 | 2 | 'konfirmasi' | 3>(1)
const nama = ref('')
const nisn = ref('')
const jk = ref('')
const nomor = ref('')
const password = ref('') // hanya di memori, tidak pernah disimpan di browser
const sekolah = ref<Sekolah | null>(null)
const cari = ref('')
const hasil = ref<Sekolah[] | null>(null)
const error = ref('')
const sibuk = ref(false)
const jeda = ref(0) // detik sampai boleh minta lagi
const tersedia = ref(true)

const tunggu = ref<Status | null>(null) // data layar verifikasi dari server
const akunJadi = ref('') // NISN akun yang baru dibuat; terisi = layar berhasil
const habis = ref(false)
const jam = (d: number) => `${Math.floor(d / 60)}:${String(d % 60).padStart(2, '0')}`

// pesan salah isian hilang begitu isiannya diperbaiki
watch([nama, nisn, jk, sekolah, nomor, password], () => (error.value = ''))

let tunda: ReturnType<typeof setTimeout> | undefined
watch(cari, (q) => {
  clearTimeout(tunda)
  hasil.value = null
  if (q.trim().length < 3) return
  tunda = setTimeout(async () => {
    const r = await api<Sekolah[]>('/sekolah/cari?q=' + encodeURIComponent(q.trim())).catch(() => null)
    if (q !== cari.value) return // jawaban basi
    hasil.value = r
    if (!r) error.value = 'Sekolah belum bisa dicari. Coba lagi.'
  }, 300)
})

function rapikan() {
  const n = nomorHP(nomor.value)
  if (n) nomor.value = '0' + n
}

// Isian yang belum beres per langkah ("" = boleh Lanjut). Server tetap memeriksa ulang semuanya.
const kurang1 = computed(() => {
  const k = []
  if (!nama.value.trim()) k.push('nama')
  if (!/^\d{10}$/.test(nisn.value)) k.push('NISN 10 angka')
  if (!jk.value) k.push('jenis kelamin')
  if (!sekolah.value) k.push('sekolah')
  return k.join(', ')
})

const salahNomor = computed(() => salahNomorHP(nomor.value))
const nomorSah = computed(() => !salahNomor.value && !!nomorHP(nomor.value))
const salahSandi = computed(() => {
  const p = password.value
  return p && (p === nisn.value || (nomorHP(p) && nomorHP(p) === nomorHP(nomor.value))) ? 'Password tidak boleh sama dengan NISN atau nomormu.' : ''
})
const kurang2 = computed(() => {
  const k = []
  if (!nomorSah.value) k.push('nomor Telkomsel/by.U yang benar')
  if ([...password.value].length < 8 || salahSandi.value) k.push('password minimal 8 karakter')
  return k.join(', ')
})

function lanjut1() {
  error.value = ''
  if (!kurang1.value) langkah.value = 2
}

function lanjut2() {
  rapikan()
  error.value = ''
  if (!kurang2.value) langkah.value = 'konfirmasi'
}

async function kirim() {
  if (sibuk.value || jeda.value) return
  sibuk.value = true
  error.value = ''
  try {
    tampilTunggu(await api<Status>('/siswa/daftar', 'POST', {
      name: nama.value.trim(), nisn: nisn.value, gender: jk.value, school_id: sekolah.value?.id ?? 0, phone: nomor.value, password: password.value,
    }, { timeoutMs: 30000 }))
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Koneksi bermasalah. Isianmu tidak hilang, coba lagi.'
    if (e instanceof ApiError) jeda.value = e.retryAfter
  } finally {
    sibuk.value = false
  }
}

function tampilTunggu(s: Status) {
  habis.value = false
  tunggu.value = s
  langkah.value = 3
}

let sedangCek = false
async function cek() {
  if (langkah.value !== 3 || habis.value || akunJadi.value || sedangCek) return
  sedangCek = true
  try {
    const s = await api<Status>('/siswa/otp', 'GET', undefined, { timeoutMs: 15000 })
    if (langkah.value !== 3) return // pengguna menekan Ganti nomor saat menunggu jawaban
    if (s.status === 'verified') berhasil(s.nisn)
    else if (s.status === 'pending') {
      tunggu.value = s
      error.value = ''
    } else habis.value = true
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) {
      langkah.value = 1
      error.value = e.message
    } else error.value = 'Belum bisa mengecek. Periksa koneksi, kami coba lagi otomatis.'
  } finally {
    sedangCek = false
  }
}

function berhasil(n = '') {
  akunJadi.value = n
  password.value = ''
  error.value = ''
  langkah.value = 3
}

async function keMasuk() {
  const n = akunJadi.value
  await api('/siswa/otp/batal', 'POST').catch(() => {})
  akunJadi.value = ''
  nama.value = nisn.value = jk.value = nomor.value = ''
  sekolah.value = null
  langkah.value = 1
  emit('masuk', n)
}

// Ganti nomor / ulang: jeda antarpermintaan tetap dijaga server.
async function ganti(ke: 1 | 2) {
  await api('/siswa/otp/batal', 'POST').catch(() => {})
  error.value = ''
  langkah.value = password.value ? ke : 1 // setelah muat ulang halaman, isian sudah tidak ada
}

const jalan = setInterval(() => {
  if (jeda.value) jeda.value--
}, 1000)

onMounted(async () => {
  const d = await api<{ available: boolean }>('/siswa/daftar').catch(() => null)
  if (d) tersedia.value = d.available
  const s = await api<Status>('/siswa/otp').catch(() => null)
  if (s?.status === 'pending') {
    tampilTunggu(s)
    emit('menunggu')
  } else if (s?.status === 'verified') {
    berhasil(s.nisn)
    emit('menunggu')
  } else if (s?.status === 'expired') {
    habis.value = true
    langkah.value = 3
    emit('menunggu')
  }
})
onUnmounted(() => {
  clearInterval(jalan)
  clearTimeout(tunda)
})

const judul = computed(() => (akunJadi.value ? 'Selesai' : langkah.value === 1 ? 'Data diri' : langkah.value === 3 ? 'Verifikasi WhatsApp' : 'Nomor & password'))
const urut = computed(() => (langkah.value === 'konfirmasi' ? 2 : langkah.value))
const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-teal-deep focus:outline-2 focus:outline-teal-deep'
const utama = 'h-12 w-full rounded-full bg-teal-deep font-semibold text-white hover:brightness-90 disabled:opacity-60'
</script>

<template>
  <div v-if="!tersedia && langkah !== 3" class="px-1 py-4 md:rounded-3xl md:bg-white md:p-5 md:shadow-card">
    <p class="rounded-2xl bg-cream p-3">Daftar sendiri belum tersedia. Minta akun ke guru atau admin sekolahmu, lalu pilih <strong>Masuk</strong>.</p>
  </div>
  <section v-else class="px-1 py-4 md:rounded-3xl md:bg-white md:p-5 md:shadow-card">
    <div class="flex items-baseline justify-between gap-2">
      <h2 class="font-semibold">{{ judul }}</h2>
      <p class="text-sm text-muted">Langkah {{ urut }} dari 3</p>
    </div>
    <div class="mt-2 h-2 rounded-full bg-canvas" aria-hidden="true"><div class="h-full rounded-full bg-teal-deep" :style="{ width: `${(Number(urut) / 3) * 100}%` }" /></div>

    <form v-if="langkah === 1" class="mt-4 space-y-4" novalidate @submit.prevent="lanjut1">
      <div>
        <label for="reg-nama" class="block font-medium">Nama lengkap</label>
        <input id="reg-nama" v-model="nama" autocomplete="name" maxlength="100" :class="fld" />
      </div>
      <div>
        <label for="reg-nisn" class="block font-medium">NISN</label>
        <input id="reg-nisn" v-model="nisn" inputmode="numeric" maxlength="10" autocomplete="username" :class="fld" />
        <p v-if="/\D/.test(nisn)" class="mt-1 text-sm text-danger" role="alert">NISN hanya berisi angka.</p>
        <p v-else class="mt-1 text-sm text-muted">10 angka<template v-if="nisn && nisn.length < 10"> (baru {{ nisn.length }})</template>. Ada di rapor atau kartu pelajar.</p>
      </div>
      <fieldset>
        <legend class="font-medium">Jenis kelamin</legend>
        <div class="mt-1 grid grid-cols-2 gap-2">
          <label v-for="j in [{ v: 'L', t: 'Laki-laki' }, { v: 'P', t: 'Perempuan' }]" :key="j.v"
            class="flex h-12 cursor-pointer items-center justify-center rounded-full border font-medium has-focus-visible:outline-2 has-focus-visible:outline-teal-deep" :class="jk === j.v ? 'border-teal-deep bg-teal/15 text-teal-deep' : 'border-line'">
            <input v-model="jk" type="radio" name="jk" :value="j.v" class="sr-only" />{{ j.t }}
          </label>
        </div>
      </fieldset>
      <div>
        <label for="reg-sekolah" class="block font-medium">Sekolah</label>
        <div v-if="sekolah" class="mt-1 flex items-center gap-2 rounded-2xl bg-teal/15 p-3">
          <span class="min-w-0 flex-1"><span class="block font-semibold">{{ sekolah.name }}</span><span class="block text-sm text-muted">{{ sekolah.education_level }} · {{ sekolah.city }} · NPSN {{ sekolah.npsn }}</span></span>
          <button type="button" class="h-11 shrink-0 px-2 font-semibold text-teal-deep" @click="sekolah = null">Ganti</button>
        </div>
        <template v-else>
          <input id="reg-sekolah" v-model="cari" type="search" autocomplete="off" placeholder="Ketik nama atau NPSN" :class="fld" @keydown.enter.prevent />
          <p v-if="cari.trim().length < 3" class="mt-1 text-sm text-muted">Ketik minimal 3 huruf.</p>
          <p v-else-if="hasil && !hasil.length" class="mt-1 text-sm text-muted">Sekolah tidak ditemukan. Coba kata lain atau hubungi gurumu.</p>
          <ul v-else-if="hasil" class="mt-2 divide-y divide-line rounded-2xl border border-line">
            <li v-for="s in hasil" :key="s.id">
              <button type="button" class="min-h-12 w-full px-3 py-2 text-left hover:bg-teal/15" @click="sekolah = s; cari = ''">
                <span class="block font-medium">{{ s.name }}</span><span class="block text-sm text-muted">{{ s.education_level }} · {{ s.city }} · NPSN {{ s.npsn }}</span>
              </button>
            </li>
          </ul>
        </template>
      </div>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="submit" :class="utama" :disabled="!!kurang1" aria-describedby="kurang-1">Lanjut</button>
      <p v-if="kurang1" id="kurang-1" class="text-center text-sm text-muted">Lengkapi dulu: {{ kurang1 }}.</p>
    </form>

    <form v-else-if="langkah === 2" class="mt-4 space-y-4" novalidate @submit.prevent="lanjut2">
      <div>
        <label for="reg-wa" class="block font-medium">Nomor WhatsApp</label>
        <input id="reg-wa" v-model="nomor" type="tel" inputmode="tel" autocomplete="tel" placeholder="081234567890" :class="[fld, salahNomor && '!border-danger']" :aria-invalid="!!salahNomor" aria-describedby="info-wa" @change="rapikan" />
        <p v-if="salahNomor" id="info-wa" class="mt-1 text-sm font-semibold text-danger" role="alert">{{ salahNomor }}</p>
        <p v-else-if="nomorSah" id="info-wa" class="mt-1 text-sm text-ok">✓ Nomor Telkomsel/by.U</p>
        <p v-else id="info-wa" class="mt-1 text-sm text-muted">Harus nomor Telkomsel atau by.U, dan aktif di WhatsApp.</p>
      </div>
      <div>
        <label for="reg-sandi" class="block font-medium">Buat password</label>
        <PasswordInput id="reg-sandi" v-model="password" autocomplete="new-password" />
        <p v-if="salahSandi" class="mt-1 text-sm font-semibold text-danger" role="alert">{{ salahSandi }}</p>
        <KekuatanPassword :password="password" />
      </div>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="submit" :class="utama" :disabled="!!kurang2" aria-describedby="kurang-2">Lanjut</button>
      <p v-if="kurang2" id="kurang-2" class="text-center text-sm text-muted">Lengkapi dulu: {{ kurang2 }}.</p>
      <button type="button" class="h-11 w-full font-semibold text-teal-deep" @click="langkah = 1; error = ''">Kembali</button>
    </form>

    <div v-else-if="langkah === 'konfirmasi'" class="mt-4 space-y-3">
      <p>Pesan harus dikirim dari WhatsApp nomor ini:</p>
      <p class="rounded-2xl bg-cream p-3 text-center font-display text-lg font-bold break-all">{{ lokal(nomor) }}</p>
      <p class="text-muted">Sudah benar?</p>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="button" :class="utama" :disabled="sibuk || jeda > 0" @click="kirim">{{ sibuk ? 'Memproses...' : jeda ? `Tunggu ${jam(jeda)}` : 'Ya, lanjut' }}</button>
      <button type="button" class="h-11 w-full font-semibold text-teal-deep" :disabled="sibuk" @click="langkah = 2; error = ''">Ubah nomor</button>
    </div>

    <div v-else-if="akunJadi" class="mt-4 space-y-4 text-center" role="status">
      <div class="mx-auto flex h-20 w-20 items-center justify-center rounded-full bg-teal-deep text-white" aria-hidden="true">
        <svg viewBox="0 0 24 24" class="h-10 w-10" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg>
      </div>
      <div>
        <p class="font-display text-xl font-bold">Verifikasi berhasil!</p>
        <p class="mt-1 text-muted">Akunmu sudah jadi. Sekarang masuk dengan password yang tadi kamu buat.</p>
      </div>
      <p class="rounded-2xl bg-cream p-3">NISN <strong class="tabular-nums">{{ akunJadi }}</strong></p>
      <button type="button" :class="utama" @click="keMasuk">Masuk sekarang</button>
    </div>

    <div v-else class="mt-4 space-y-4">
      <template v-if="habis">
        <p role="status" class="rounded-2xl bg-cream p-3">Waktu verifikasi habis dan pesanmu tidak terbaca.</p>
        <button type="button" :class="utama" @click="ganti(2)">Coba lagi</button>
      </template>
      <VerifikasiWA v-else-if="tunggu" :data="tunggu" :cek="cek" />
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="button" class="h-11 w-full font-semibold text-teal-deep" @click="ganti(2)">Ganti nomor</button>
    </div>
  </section>
</template>
