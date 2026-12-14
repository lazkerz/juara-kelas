<script setup lang="ts">
// Layar "kirim pesan WhatsApp" (Daftar dan ganti nomor). Mengurus hitung mundur dan pengecekan berkala; hasilnya
// ditentukan induk lewat `cek` (induk yang menutup layar ini bila berhasil atau habis waktu).
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import QRCode from 'qrcode'
import { toast } from '@/composables/useToast'
import { lokal } from '@/composables/nomorHP'

const props = defineProps<{
  data: { wa_link?: string; phone?: string; to_number?: string; message?: string; expires_in?: number }
  cek: () => Promise<void>
}>()

const tautan = computed(() => props.data.wa_link ?? '')
const tujuan = computed(() => (props.data.to_number ? '+' + props.data.to_number.replace(/^\+/, '') : ''))
const isiPesan = computed(() => props.data.message ?? '')
const nomorKirim = computed(() => lokal(props.data.phone ?? ''))
const jam = (d: number) => `${Math.floor(d / 60)}:${String(d % 60).padStart(2, '0')}`

const sisa = ref(0)
watch(() => props.data, (d) => (sisa.value = d.expires_in ?? 0), { immediate: true })

const qr = ref('')
watch(tautan, async (t) => (qr.value = t ? await QRCode.toString(t, { margin: 1, width: 192 }).catch(() => '') : ''), { immediate: true })

const lamaTunggu = ref(0)
// panduan disembunyikan: jalur normal cukup tombol WhatsApp; terbuka sendiri bila 45 dtk belum berhasil
const bantuan = ref(false)
watch(lamaTunggu, (n) => n === 45 && (bantuan.value = true))
const mengecek = ref(false)
const info = ref('')
let hidup = true

// tombol "Saya sudah kirim": beri jawaban yang terlihat, jangan diam saja
async function sudahKirim() {
  mengecek.value = true
  info.value = ''
  await props.cek()
  mengecek.value = false
  if (hidup) info.value = 'Pesanmu belum terbaca. Tunggu beberapa detik; halaman ini mengecek otomatis.'
}

async function salin(teks: string, apa: string) {
  const ok = await navigator.clipboard?.writeText(teks).then(() => true, () => false)
  toast(ok ? `${apa} disalin` : 'Tidak bisa menyalin. Tekan lama teksnya lalu salin.', ok ? undefined : 'error')
}

let jalan: ReturnType<typeof setInterval>
// kembali dari WhatsApp: cek saat itu juga
const kembali = () => document.visibilityState === 'visible' && props.cek()
onMounted(() => {
  document.addEventListener('visibilitychange', kembali)
  jalan = setInterval(() => {
    lamaTunggu.value++
    // waktu habis di layar: tanya server dulu, karena pesannya mungkin sudah terkirim tepat waktu
    if (sisa.value > 0 && --sisa.value === 0) props.cek()
    else if (sisa.value > 0 && lamaTunggu.value % 3 === 0) props.cek()
  }, 1000)
})
onUnmounted(() => {
  hidup = false
  clearInterval(jalan)
  document.removeEventListener('visibilitychange', kembali)
})
</script>

<template>
  <div class="space-y-4">
    <div class="rounded-2xl bg-amber-100 p-3 text-center" role="note">
      <p class="text-sm">Kirim <strong>dari WhatsApp nomor ini</strong>, yaitu nomor yang kamu daftarkan. Nomor lain tidak akan berhasil.</p>
      <p class="font-display text-lg font-bold break-all tabular-nums">{{ nomorKirim }}</p>
    </div>

    <div class="space-y-2">
      <a :href="tautan" target="_blank" rel="noopener" class="flex h-12 w-full items-center justify-center rounded-full bg-teal-deep font-semibold text-white">Buka WhatsApp</a>
      <p class="text-center text-sm text-muted">Pesan sudah terisi. <strong class="text-ink">Jangan diubah</strong>, cukup tekan Kirim.</p>
      <div v-if="qr" class="hidden text-center lg:block">
        <div class="mx-auto h-48 w-48 rounded-2xl border border-line p-1 [&>svg]:h-full [&>svg]:w-full" role="img" aria-label="QR untuk membuka pesan di HP" v-html="qr" />
        <p class="mt-1 text-sm text-muted">Pakai laptop? Pindai dengan HP.</p>
      </div>
    </div>

    <button v-if="tujuan && isiPesan" type="button" class="h-11 w-full rounded-full border border-line font-semibold text-teal-deep" :aria-expanded="bantuan" @click="bantuan = !bantuan">{{ bantuan ? 'Tutup bantuan' : 'Butuh bantuan?' }}</button>

    <template v-if="bantuan">
    <!-- ilustrasi: layar chat yang akan dilihat siswa (teks pesan dan nomor asli dari server) -->
    <figure v-if="tujuan && isiPesan" class="mx-auto max-w-xs">
      <figcaption class="mb-2 text-center text-sm font-semibold">Seperti ini nanti di WhatsApp</figcaption>
      <div class="overflow-hidden rounded-2xl border border-line bg-[#efeae2] text-sm shadow-card" aria-hidden="true">
        <div class="flex items-center gap-2 bg-[#075e54] px-3 py-2 text-white">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-white/25"><svg viewBox="0 0 24 24" class="h-5 w-5" fill="currentColor"><path d="M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm0 2c-3.3 0-8 1.7-8 5v1h16v-1c0-3.3-4.7-5-8-5Z" /></svg></span>
          <span class="min-w-0"><span class="block truncate font-semibold leading-tight tabular-nums">{{ tujuan }}</span><span class="block text-xs opacity-80">layanan verifikasi</span></span>
        </div>
        <div class="h-12" />
        <div class="flex items-end gap-2 bg-[#f0f0f0] p-2">
          <div class="relative min-w-0 flex-1 rounded-2xl bg-white px-3 py-2 break-words whitespace-pre-wrap ring-2 ring-amber-400">
            {{ isiPesan }}
            <span class="absolute -top-2.5 -left-2 flex h-6 w-6 items-center justify-center rounded-full bg-teal-deep text-xs font-bold text-white">1</span>
          </div>
          <span class="relative flex h-11 w-11 shrink-0 items-center justify-center rounded-full bg-[#25d366] text-white ring-2 ring-amber-400">
            <svg viewBox="0 0 24 24" class="h-5 w-5" fill="currentColor"><path d="M3 20.5v-6.8l9-1.7-9-1.7V3.5l19 8.5-19 8.5Z" /></svg>
            <span class="absolute -top-2.5 -right-1 flex h-6 w-6 items-center justify-center rounded-full bg-teal-deep text-xs font-bold text-white">2</span>
          </span>
        </div>
      </div>
      <ol class="mt-2 space-y-1 text-sm">
        <li><strong>1.</strong> Pesan sudah terisi sendiri. <strong>Jangan diubah.</strong></li>
        <li><strong>2.</strong> Tekan tombol kirim (panah hijau). Selesai, kembali ke halaman ini.</li>
      </ol>
    </figure>

    <section v-if="tujuan && isiPesan" class="rounded-2xl border border-line" aria-labelledby="judul-manual">
      <h3 id="judul-manual" class="p-3 font-bold">Panduan kirim manual<span class="block text-sm font-normal text-muted">Pakai ini kalau tombol di atas tidak jalan.</span></h3>
      <ol class="space-y-4 border-t border-line p-3">
        <li class="flex gap-3">
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-teal-deep text-sm font-bold text-white" aria-hidden="true">1</span>
          <div class="min-w-0 flex-1">
            <p class="font-semibold">Buat chat baru ke nomor ini</p>
            <p class="text-sm text-muted">Nomor layanan verifikasi. Tidak perlu disimpan di kontak.</p>
            <p class="mt-1 rounded-2xl bg-canvas p-3 text-center text-lg font-bold break-all tabular-nums select-all">{{ tujuan }}</p>
            <button type="button" class="mt-2 h-11 w-full rounded-full border border-line font-semibold text-teal-deep" @click="salin(tujuan, 'Nomor')">Salin nomor</button>
          </div>
        </li>
        <li class="flex gap-3">
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-teal-deep text-sm font-bold text-white" aria-hidden="true">2</span>
          <div class="min-w-0 flex-1">
            <p class="font-semibold">Salin pesan ini, lalu tempel</p>
            <p class="mt-1 rounded-2xl bg-canvas p-3 break-words whitespace-pre-wrap select-all">{{ isiPesan }}</p>
            <button type="button" class="mt-2 h-11 w-full rounded-full border border-line font-semibold text-teal-deep" @click="salin(isiPesan, 'Pesan')">Salin pesan</button>
            <p class="mt-1 text-sm text-muted">Harus sama persis: jangan ditambah atau dihapus.</p>
          </div>
        </li>
        <li class="flex gap-3">
          <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-teal-deep text-sm font-bold text-white" aria-hidden="true">3</span>
          <p class="min-w-0 flex-1"><span class="font-semibold">Kirim dari nomor {{ nomorKirim }}</span><span class="block text-sm text-muted">Lalu kembali ke halaman ini.</span></p>
        </li>
      </ol>
    </section>

    <div class="rounded-2xl bg-cream p-3 text-sm">
      <p class="font-semibold">Belum berhasil juga?</p>
      <ul class="mt-1 list-disc space-y-1 pl-5">
        <li>Kirim dari nomor {{ nomorKirim }}, bukan nomor lain.</li>
        <li>Isi pesan tidak boleh diubah. Kalau sudah terlanjur, kirim ulang pesan yang asli.</li>
        <li>Pastikan pesannya terkirim (ada internet).</li>
      </ul>
    </div>
    </template>

    <div class="space-y-2 rounded-2xl bg-teal/15 p-3 text-center">
      <p class="flex items-center justify-center gap-2 font-semibold">
        <span class="h-2.5 w-2.5 animate-pulse rounded-full bg-teal-deep" aria-hidden="true" />
        <span role="status">Menunggu pesanmu...</span>
        <span class="tabular-nums" aria-hidden="true">{{ jam(sisa) }}</span>
      </p>
      <p class="text-sm text-muted">Sudah kirim? Kembali ke halaman ini di browser yang sama.</p>
      <button type="button" class="h-12 w-full rounded-full border border-line bg-white font-semibold disabled:opacity-60" :disabled="mengecek" @click="sudahKirim">{{ mengecek ? 'Mengecek...' : 'Saya sudah kirim' }}</button>
      <p v-if="info" class="text-sm" role="status">{{ info }}</p>
    </div>

    <p class="text-center text-sm text-muted">Jangan kirim pesan verifikasi titipan orang lain, walaupun mengaku guru atau panitia.</p>
  </div>
</template>
