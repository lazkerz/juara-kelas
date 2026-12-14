<script setup lang="ts">
// Ganti nomor WhatsApp di halaman Akun. SOP sama dengan Daftar; nomor lama berlaku sampai nomor baru terverifikasi.
import { computed, onMounted, ref, watch } from 'vue'
import { api, ApiError } from '@/api'
import { lokal, nomorHP, salahNomorHP } from '@/composables/nomorHP'
import PasswordInput from '@/components/PasswordInput.vue'
import VerifikasiWA from '@/components/VerifikasiWA.vue'

const props = defineProps<{ nomor: string }>()
const emit = defineEmits<{ diganti: [nomor: string] }>()

interface Status { status: 'none' | 'pending' | 'expired' | 'verified'; wa_link?: string; phone?: string; to_number?: string; message?: string; expires_in?: number }

// nomor kosong = siswa tambahan guru/admin yang wajib verifikasi WhatsApp dulu (tanpa jalan kembali)
const wajib = !props.nomor
const tercatat = ref(false) // nomor dari sekolah sudah terisi: boleh dipakai bila benar milik siswa
const layar = ref<'awal' | 'isi' | 'konfirmasi' | 'tunggu' | 'habis' | 'berhasil'>(wajib ? 'isi' : 'awal')
const baru = ref('')
const password = ref('')
const tunggu = ref<Status | null>(null)
const error = ref('')
const sibuk = ref(false)

const salah = computed(() => salahNomorHP(baru.value))
const sah = computed(() => !salah.value && !!nomorHP(baru.value))
const baruLokal = computed(() => '0' + (nomorHP(baru.value) ?? ''))
watch([baru, password], () => (error.value = ''))

function mulai() {
  baru.value = password.value = error.value = ''
  layar.value = 'isi'
}

function lanjut() {
  if (!sah.value || !password.value) return
  baru.value = baruLokal.value
  error.value = ''
  layar.value = 'konfirmasi'
}

async function kirim() {
  if (sibuk.value) return
  sibuk.value = true
  error.value = ''
  try {
    tunggu.value = await api<Status>('/siswa/nomor', 'POST', { phone: baru.value, password: password.value }, { timeoutMs: 30000 })
    password.value = ''
    layar.value = 'tunggu'
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Koneksi bermasalah, coba lagi.'
    if (e instanceof ApiError && e.message === 'Password salah') layar.value = 'isi'
  } finally {
    sibuk.value = false
  }
}

function terapkan(s: Status) {
  if (s.status === 'pending') {
    tunggu.value = s
    layar.value = 'tunggu'
  } else if (s.status === 'verified') {
    layar.value = 'berhasil'
    emit('diganti', s.phone ?? '')
  } else if (s.status === 'expired') layar.value = 'habis'
}

let sedangCek = false
async function cek() {
  if (sedangCek) return
  sedangCek = true
  try {
    const s = await api<Status>('/siswa/nomor', 'GET', undefined, { timeoutMs: 15000 })
    if (layar.value !== 'tunggu') return // dibatalkan saat menunggu jawaban
    error.value = ''
    if (s.status === 'none') layar.value = 'habis'
    else terapkan(s)
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) {
      layar.value = 'isi'
      error.value = e.message
    } else error.value = 'Belum bisa mengecek. Periksa koneksi, kami coba lagi otomatis.'
  } finally {
    sedangCek = false
  }
}

async function batal() {
  await api('/siswa/nomor/batal', 'POST').catch(() => {})
  error.value = ''
  layar.value = wajib ? 'isi' : 'awal'
}

// halaman dimuat ulang saat menunggu: lanjutkan
onMounted(async () => {
  const s = await api<Status>('/siswa/nomor').catch(() => null)
  if (s) terapkan(s)
  if (wajib && s?.status === 'none' && s.phone) {
    baru.value = lokal(s.phone)
    tercatat.value = true
  }
})

const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'
const utama = 'h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60'
</script>

<template>
  <section class="rounded-3xl bg-white p-5 shadow-card" aria-labelledby="judul-nomor">
    <h2 id="judul-nomor" class="font-bold">{{ wajib ? 'Verifikasi nomor WhatsApp' : 'Nomor WhatsApp' }}</h2>

    <template v-if="layar === 'awal'">
      <p class="mt-1 text-lg font-semibold break-all tabular-nums">{{ lokal(props.nomor) }}</p>
      <button type="button" class="mt-3 h-12 w-full rounded-full border border-line font-semibold text-brand" @click="mulai">Ganti nomor</button>
    </template>

    <form v-else-if="layar === 'isi'" class="mt-3 space-y-4" novalidate @submit.prevent="lanjut">
      <p v-if="wajib && tercatat" class="text-sm text-muted">Sekolah sudah mencatat nomor ini untukmu. Verifikasi dulu untuk lanjut: pakai nomor ini bila benar dan aktif di WhatsApp, atau ganti dengan nomormu.</p>
      <p v-else-if="wajib" class="text-sm text-muted">Akunmu dibuat sekolah dan belum punya nomor WhatsApp. Verifikasi nomor Telkomsel/by.U-mu dulu untuk lanjut.</p>
      <p v-else class="text-sm text-muted">Nomor sekarang {{ lokal(props.nomor) }}. Nomor ini tetap dipakai sampai nomor baru terverifikasi.</p>
      <div>
        <label for="ganti-wa" class="block font-medium">{{ wajib ? 'Nomor WhatsApp' : 'Nomor WhatsApp baru' }}</label>
        <input id="ganti-wa" v-model="baru" type="tel" inputmode="tel" autocomplete="tel" placeholder="081234567890" :class="[fld, salah && '!border-danger']" :aria-invalid="!!salah" aria-describedby="info-ganti" />
        <p v-if="salah" id="info-ganti" class="mt-1 text-sm font-semibold text-danger" role="alert">{{ salah }}</p>
        <p v-else-if="sah" id="info-ganti" class="mt-1 text-sm text-ok">✓ Nomor Telkomsel/by.U</p>
        <p v-else id="info-ganti" class="mt-1 text-sm text-muted">Harus nomor Telkomsel atau by.U, dan aktif di WhatsApp.</p>
      </div>
      <div>
        <label for="ganti-sandi" class="block font-medium">Password kamu</label>
        <PasswordInput id="ganti-sandi" v-model="password" autocomplete="current-password" />
      </div>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="submit" :class="utama" :disabled="!sah || !password">Lanjut</button>
      <button v-if="!wajib" type="button" class="h-11 w-full font-semibold text-brand" @click="layar = 'awal'">Batal</button>
    </form>

    <div v-else-if="layar === 'konfirmasi'" class="mt-3 space-y-3">
      <p>Pesan harus dikirim dari WhatsApp nomor <strong v-if="!wajib">baru</strong> ini:</p>
      <p class="rounded-2xl bg-cream p-3 text-center font-display text-lg font-bold break-all">{{ baru }}</p>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="button" :class="utama" :disabled="sibuk" @click="kirim">{{ sibuk ? 'Memproses...' : 'Ya, lanjut' }}</button>
      <button type="button" class="h-11 w-full font-semibold text-brand" :disabled="sibuk" @click="layar = 'isi'">Ubah nomor</button>
    </div>

    <div v-else-if="layar === 'berhasil'" class="mt-3 space-y-3 text-center" role="status">
      <p class="font-display text-xl font-bold">Nomor berhasil diganti</p>
      <p class="rounded-2xl bg-cream p-3 font-bold break-all tabular-nums">{{ lokal(props.nomor) }}</p>
      <button type="button" :class="utama" @click="batal">Selesai</button>
    </div>

    <div v-else class="mt-3 space-y-4">
      <p v-if="layar === 'habis'" role="status" class="rounded-2xl bg-cream p-3">Waktu verifikasi habis. Nomormu belum berubah.</p>
      <VerifikasiWA v-else-if="tunggu" :data="tunggu" :cek="cek" />
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="button" class="h-11 w-full font-semibold text-brand" @click="batal">Batalkan</button>
    </div>
  </section>
</template>
