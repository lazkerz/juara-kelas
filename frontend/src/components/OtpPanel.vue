<script setup lang="ts">
// Verifikasi WhatsApp (OTP): saldo, pemakaian, batas bulanan, buka jatah nomor. Peringatan mengarahkan ke bagian terkait.
import { computed, nextTick, onMounted, ref } from 'vue'
import { api, ApiError } from '@/api'
import { toast } from '@/composables/useToast'

interface Otp {
  mode: '' | 'stub' | 'otpid'
  balance: number | null
  webhook: boolean
  price: number
  month_spend: number
  month_count: number
  month_verified: number
  monthly_cap: number
  low_balance: number
  today_count: number
  today_limit: number
}

const d = ref<Otp | null>(null)
const error = ref('')
const buka = ref(false)
const batas = ref({ monthly_cap: 0, low_balance: 0 })
const nomor = ref('')
const sibuk = ref(false)
const rp = (n: number) => 'Rp' + n.toLocaleString('id-ID')
const pct = computed(() => (d.value?.monthly_cap ? Math.min(100, Math.round((d.value.month_spend / d.value.monthly_cap) * 100)) : 0))

type Tujuan = 'otp-batas' | 'otp-saldo'
const peringatan = computed(() => {
  const o = d.value
  if (!o) return []
  const out: { teks: string; aksi: string; ke: Tujuan }[] = []
  if (o.mode && o.balance === null) out.push({ teks: 'Saldo OTP.ID tidak bisa dibaca. Periksa kunci API dan koneksi server.', aksi: 'Lihat', ke: 'otp-saldo' })
  else if (o.mode === 'otpid' && o.balance !== null && o.balance <= o.low_balance) out.push({ teks: `Saldo OTP.ID tinggal ${rp(o.balance)}. Isi ulang sebelum habis.`, aksi: 'Cara isi ulang', ke: 'otp-saldo' })
  if (o.monthly_cap && o.month_spend + o.price > o.monthly_cap) out.push({ teks: 'Batas biaya bulan ini tercapai: Daftar dan ganti nomor ditutup sementara.', aksi: 'Atur batas', ke: 'otp-batas' })
  else if (o.monthly_cap && pct.value >= 80) out.push({ teks: `Biaya bulan ini sudah ${pct.value}% dari batas.`, aksi: 'Atur batas', ke: 'otp-batas' })
  if (!o.monthly_cap) out.push({ teks: 'Batas biaya bulanan belum diatur (tanpa batas).', aksi: 'Atur batas', ke: 'otp-batas' })
  if (o.today_count >= o.today_limit * 0.8) out.push({ teks: `Hari ini sudah ${o.today_count} dari ${o.today_limit} permintaan verifikasi.`, aksi: 'Lihat', ke: 'otp-saldo' })
  return out
})

async function muat() {
  error.value = ''
  try {
    d.value = await api<Otp>('/admin/otp')
    batas.value = { monthly_cap: d.value.monthly_cap, low_balance: d.value.low_balance }
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Data OTP belum bisa dimuat.'
  }
}

async function arahkan(ke: Tujuan) {
  buka.value = true
  await nextTick()
  const el = document.getElementById(ke)
  el?.scrollIntoView({ block: 'center' })
  el?.focus({ preventScroll: true })
}

async function kirim(fn: () => Promise<void>) {
  if (sibuk.value) return
  sibuk.value = true
  try {
    await fn()
  } catch (e) {
    toast(e instanceof ApiError ? e.message : 'Gagal, coba lagi.', 'error')
  } finally {
    sibuk.value = false
  }
}
const simpan = () =>
  kirim(async () => {
    await api('/admin/otp', 'PUT', batas.value)
    toast('Batas disimpan')
    await muat()
  })
const bukaJatah = () =>
  kirim(async () => {
    const r = await api<{ unlocked: boolean }>('/admin/otp/buka-nomor', 'POST', { phone: nomor.value })
    toast(r.unlocked ? 'Jatah nomor dibuka' : 'Nomor itu tidak sedang dibatasi')
    nomor.value = ''
  })

onMounted(muat)
const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'
</script>

<template>
  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <section v-else-if="d" class="mt-4 rounded-3xl bg-white p-5" aria-label="Verifikasi WhatsApp">
    <ul v-if="peringatan.length" class="mb-4 space-y-2">
      <li v-for="p in peringatan" :key="p.teks" role="alert" class="flex flex-wrap items-center justify-between gap-2 rounded-2xl bg-canvas p-3">
        <span class="font-medium text-danger">{{ p.teks }}</span>
        <button type="button" class="h-11 rounded-full bg-brand px-4 font-semibold text-white" @click="arahkan(p.ke)">{{ p.aksi }}</button>
      </li>
    </ul>

    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">Verifikasi WhatsApp (OTP)</h2>
      <button type="button" class="h-11 font-semibold text-brand" :aria-expanded="buka" @click="buka = !buka">{{ buka ? 'Tutup' : 'Kelola OTP' }}</button>
    </div>
    <p v-if="d.mode !== 'otpid'" class="text-sm text-muted">{{ d.mode === 'stub' ? 'Mode UJI: verifikasi tiruan, saldo dan biaya hanya angka contoh.' : 'Daftar mandiri sedang mati.' }}</p>
    <div class="mt-2 grid grid-cols-2 gap-3 md:grid-cols-3">
      <div><p class="text-sm text-muted">Saldo</p><p class="text-2xl font-semibold tabular-nums">{{ d.balance === null ? '-' : rp(d.balance) }}</p></div>
      <div><p class="text-sm text-muted">Biaya bulan ini (perkiraan)</p><p class="text-2xl font-semibold tabular-nums">{{ rp(d.month_spend) }}</p></div>
      <div><p class="text-sm text-muted">Permintaan hari ini</p><p class="text-2xl font-semibold tabular-nums">{{ d.today_count }}</p></div>
    </div>
    <div v-if="d.monthly_cap" class="mt-3">
      <div class="h-2.5 rounded-full bg-canvas" role="img" :aria-label="`${pct}% dari batas bulanan`"><div class="h-full rounded-full" :class="pct >= 80 ? 'bg-danger' : 'bg-brand'" :style="{ width: pct + '%' }" /></div>
      <p class="mt-1 text-sm text-muted tabular-nums">{{ pct }}% dari batas {{ rp(d.monthly_cap) }} per bulan</p>
    </div>

    <div v-if="buka" class="mt-4 space-y-5 border-t border-line pt-4">
      <div id="otp-saldo" tabindex="-1" class="rounded-2xl bg-canvas p-3 text-sm">
        <p>Bulan ini: {{ d.month_count }} permintaan, {{ d.month_verified }} terverifikasi. Biaya dihitung dari semua permintaan, termasuk yang tidak diselesaikan.</p>
        <p class="mt-1">Isi ulang saldo dilakukan di dashboard OTP.ID (akun pemilik kunci API).</p>
        <p class="mt-1">Webhook: {{ d.webhook ? 'rahasia terpasang di server' : 'belum dipasang (status dicek berkala)' }}.</p>
      </div>

      <form class="space-y-3" @submit.prevent="simpan">
        <div class="grid gap-3 md:grid-cols-2">
          <div>
            <label for="otp-batas" class="block font-medium">Batas biaya per bulan (Rp)</label>
            <input id="otp-batas" v-model.number="batas.monthly_cap" type="number" inputmode="numeric" min="0" required :class="fld" />
            <p class="mt-1 text-sm text-muted">0 = tanpa batas.</p>
          </div>
          <div>
            <label for="otp-rendah" class="block font-medium">Peringatkan bila saldo di bawah (Rp)</label>
            <input id="otp-rendah" v-model.number="batas.low_balance" type="number" inputmode="numeric" min="0" required :class="fld" />
          </div>
        </div>
        <button type="submit" :disabled="sibuk" class="h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60 md:w-auto md:px-8">Simpan batas</button>
      </form>

      <form @submit.prevent="bukaJatah">
        <label for="otp-nomor" class="block font-medium">Buka jatah satu nomor</label>
        <input id="otp-nomor" v-model="nomor" type="tel" inputmode="tel" placeholder="081234567890" required :class="fld" />
        <p class="mt-1 text-sm text-muted">Untuk siswa yang terkena jeda atau jatah nomor. Batas per browser (bisa menunggu sampai 5 menit), per jaringan, dan seluruh sistem tetap berlaku.</p>
        <button type="submit" :disabled="sibuk" class="mt-2 h-12 w-full rounded-full border border-line font-semibold text-brand disabled:opacity-60 md:w-auto md:px-8">Buka jatah</button>
      </form>
    </div>
  </section>
</template>
