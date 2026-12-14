<script setup lang="ts">
// Beranda siswa: personalisasi dari sesi login (NISN), lihat docs/desain-ui.md (aksen warna + gaya "Kiddo"/"Indopendence": keputusan 2026-11-22).
import { computed, onMounted, ref } from 'vue'
import { useRouter, RouterLink } from 'vue-router'
import { api, ApiError } from '@/api'
import { student } from '@/stores/student'
import { confirmDialog } from '@/composables/useConfirm'
import { toast } from '@/composables/useToast'
import NavBawah from '@/components/NavBawah.vue'
import PromoCarousel from '@/components/PromoCarousel.vue'
import promo1 from '@/assets/promo-contoh-1.svg'
import promo2 from '@/assets/promo-contoh-2.svg'
import promo3 from '@/assets/promo-contoh-3.svg'
import { jenisAcara, type Acara } from '@/components/PilihAcara.vue'
import mascotPiko from '@/assets/mascot-piko-bintang.webp'
import logoByu from '@/assets/logo-program.svg'
import mascotNotebook from '@/assets/mascot-bulb-3.webp'
import mascotBulb from '@/assets/mascot-bulb-2.webp'
import emblemAtom from '@/assets/emblem-atom.webp'
import emblemBahasa from '@/assets/emblem-bahasa.webp'
import emblemBintang from '@/assets/emblem-bintang.webp'
import emblemBuku from '@/assets/emblem-buku.webp'
import emblemPiala from '@/assets/emblem-piala.webp'
import emblemSigma from '@/assets/emblem-sigma.webp'
import emblemTarget from '@/assets/emblem-target.webp'
import emblemUlang from '@/assets/emblem-ulang.webp'

const router = useRouter()

interface Siswa {
  name: string
  education_level: string
  class: string
  school_name: string
}
interface HistoryItem {
  competition: string
  subject: string
  score: number
  rank: number
  completion_time: number
  at: string
  code: string
  kind: Acara['kind']
  ended: boolean
  points_by_difficulty: boolean
}
interface Emblem {
  name: string
  desc: string
  have: number
  need: number
}
interface HasilRes {
  history: HistoryItem[]
  emblems: Emblem[]
}
interface Mapel {
  id_subject: number
  subject: string
  total_question: number
  status: 'belum' | 'in_progress' | 'finished'
  score_total: number
  bisa: boolean
  ket: string
}

const siswa = ref<Siswa | null>(null)
const banner = ref<Record<string, number> | null>(null) // slot -> versi; null = belum dimuat
const urlBanner = (slot: string) => `/api/beranda/banner/${slot}?v=${banner.value?.[slot]}`
const headerGagal = ref(false)
const header = computed(() => (banner.value?.header && !headerGagal.value ? urlBanner('header') : ''))
const promoGagal = ref<string[]>([]) // alamat promo yang gagal dimuat: dibuang dari carousel
// promo unggahan admin; bila belum ada satu pun (atau semuanya gagal dimuat), tampil 3 contoh (dummy)
const slides = computed(() => {
  const unggahan = ['promo1', 'promo2', 'promo3'].filter((s) => banner.value?.[s]).map((s, n) => ({ src: urlBanner(s), alt: `Promo ${n + 1}` })).filter((x) => !promoGagal.value.includes(x.src))
  return unggahan.length ? unggahan : [promo1, promo2, promo3].map((src, n) => ({ src, alt: `Contoh promo ${n + 1}` }))
})
const riwayat = ref<HistoryItem[]>([])
const emblem = ref<Emblem[]>([])
// hanya Poin Standar yang dijumlah: skala skema lain berbeda jauh. null = belum ada ("-", bukan 0)
const poin = computed(() => {
  const standar = riwayat.value.filter((h) => h.points_by_difficulty)
  return standar.length ? standar.reduce((sum, h) => sum + h.score, 0) : null
})
// satu baris per acara yang pernah diselesaikan minimal satu mapelnya
const diikuti = computed(() => [...new Map(riwayat.value.map((h) => [h.code, h])).values()])
// hanya acara yang sudah Selesai (peringkat acara berlangsung belum dibuka)
const terbaik = computed(() => riwayat.value.filter((h) => h.ended).reduce<HistoryItem | null>((a, h) => (!a || h.rank < a.rank ? h : a), null))
// Juara Kompetisi: peringkat 1-3 terbaik tiap kompetisi, hanya sesudah Selesai (peringkat tidak berubah lagi)
const juara = computed(() => {
  const per = new Map<string, HistoryItem>()
  for (const h of riwayat.value) {
    if (h.kind !== 'challenge' && h.ended && h.rank <= 3 && h.score > 0 && h.rank < (per.get(h.code)?.rank ?? 4)) per.set(h.code, h)
  }
  return [...per.values()].sort((a, b) => a.rank - b.rank)
})
const acaraAktif = ref<(Acara & { selesai: number; total: number; mulai: boolean; bisa: boolean; ket: string })[]>([])
const kompetisi = computed(() => acaraAktif.value.filter((a) => a.kind !== 'challenge'))
// Challenge tampil hanya bila sudah diikuti (minimal satu mapel dimulai) dan belum semua mapelnya selesai
const challenge = computed(() => acaraAktif.value.filter((a) => a.kind === 'challenge' && a.mulai && a.selesai < a.total))
const bisaDikerjakan = computed(() => kompetisi.value.find((a) => a.bisa)) // kompetisi pertama yang masih ada mapel bisa dikerjakan
const kodeInput = ref('')
const errKode = ref('')
const mengecek = ref(false)
const kodeLain = ref(false) // kotak kode dibuka lagi saat kartu challenge sedang tampil

// kode diperiksa di sini supaya pesan salah muncul di tempat; layar Kuis yang membuka challenge-nya (jalur yang sama dengan QR)
async function masukKode() {
  const kode = kodeInput.value
  errKode.value = ''
  mengecek.value = true
  try {
    await api(`/kode-kuis/${encodeURIComponent(kode)}`)
    router.push({ name: 'kuis', query: { kode } })
  } catch (e) {
    errKode.value = e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    mengecek.value = false
  }
}
const menuBuka = ref(false)
const siap = ref(false) // data kompetisi sudah dimuat (agar tombol tidak berkedip gelap)

async function keluar() {
  menuBuka.value = false
  if (!(await confirmDialog('Keluar dari akun ini?', 'Keluar'))) return
  try {
    await api('/siswa/logout', 'POST')
  } catch {
    // sesi masih hidup di server: jangan pura-pura keluar (komputer bersama bisa dipakai siswa berikutnya)
    toast('Gagal keluar, coba lagi.', 'error')
    return
  }
  student.ok = false
  router.replace({ name: 'user-login' })
}

onMounted(async () => {
  api<Record<string, number>>('/beranda/banner').then((b) => (banner.value = b)).catch(() => (banner.value = {}))
  siswa.value = await api<Siswa>('/siswa/me').catch(() => null)

  const hasil = await api<HasilRes>('/kuis/hasil').catch(() => null)
  if (hasil) {
    riwayat.value = hasil.history
    emblem.value = hasil.emblems
  }

  const aktif = await api<Acara[]>('/kuis').catch(() => [])
  const progres = await Promise.all(
    aktif.map(async (a) => {
      const mapel = await api<Mapel[]>(`/kuis/${a.code}/mapel`).catch(() => [])
      const selesai = mapel.filter((m) => m.status === 'finished').length
      const bisa = mapel.some((m) => m.bisa)
      const ket = bisa ? '' : selesai === mapel.length ? 'Semua mapel selesai' : (mapel.find((m) => m.ket && m.status !== 'finished')?.ket ?? '')
      return { ...a, selesai, total: mapel.length, mulai: mapel.some((m) => m.status !== 'belum'), bisa, ket }
    }),
  )
  acaraAktif.value = progres.filter((a) => a.total)
  siap.value = true
})

// Warna solid (bukan tint pudar) biar colorful seperti referensi Kiddo/Indopendence; text-ink dipakai di
// ketiganya (bukan text-muted/text-white) karena sudah dicek kontras WCAG: ink aman di gold/coral/teal
// (rasio ~11.6:1 / 7:1 / 8.6:1), sementara muted gagal AA di coral & teal, dan putih gagal di ketiganya.
const ringkasan = computed(() => [
  { label: 'Poin', nilai: poin.value?.toLocaleString('id-ID') ?? '-', bg: 'bg-gold', rincian: ['dari Poin Standar'] },
  {
    label: 'Diikuti', nilai: String(diikuti.value.length), bg: 'bg-coral',
    rincian: [`${diikuti.value.filter((h) => h.kind !== 'challenge').length} kompetisi`, `${diikuti.value.filter((h) => h.kind === 'challenge').length} challenge`],
  },
  {
    label: 'Peringkat terbaik', nilai: terbaik.value ? `#${terbaik.value.rank}` : '-', bg: 'bg-malibu',
    rincian: terbaik.value ? [terbaik.value.competition] : [],
  },
])

const manfaat = [
  { judul: 'Adil & terstandar', bg: 'bg-teal' },
  { judul: 'Hasil langsung', bg: 'bg-pink' },
  { judul: 'Dari HP kapan saja', bg: 'bg-gold' },
] as const

function mulai() {
  const code = bisaDikerjakan.value?.code
  router.push({ name: 'kuis', query: code ? { acara: code } : {} }) // jenjang kompetisi mengikuti akun siswa (dari sesi)
}

// Daftar dan urutan emblem mengikuti brief. Tampil sebagai gambar (referensi "My Badges" Kiddo); syaratnya baru muncul saat diketuk.
type EmblemTampil = Emblem & { img: string }
const daftarEmblem = computed<EmblemTampil[]>(() => {
  const dariServer = (name: string, img: string): EmblemTampil[] => emblem.value.filter((e) => e.name === name).map((e) => ({ ...e, img }))
  return [
    ...dariServer('Penjelajah Mapel', emblemBuku),
    ...dariServer('Pemburu Poin', emblemBintang),
    ...dariServer('Tepat Sasaran', emblemTarget),
    { name: 'Juara Kompetisi', desc: 'Peringkat 1–3 di kompetisi yang sudah selesai.', have: juara.value.length ? 1 : 0, need: 1, img: emblemPiala },
    ...dariServer('Math Master', emblemSigma),
    ...dariServer('Science Explorer', emblemAtom),
    ...dariServer('Literasi Hebat', emblemBahasa),
    ...dariServer('Problem Solver', emblemUlang),
  ]
})
const diraih = computed(() => daftarEmblem.value.filter((e) => e.have >= e.need).length)
const dipilih = ref('')
const rincianEmblem = computed(() => daftarEmblem.value.find((e) => e.name === dipilih.value))
const angka = (n: number) => n.toLocaleString('id-ID')
</script>

<template>
  <div class="min-h-screen bg-fantasy pb-28">
    <header class="relative mx-auto w-full text-center lg:max-w-4xl" :class="header ? '' : 'rounded-b-[2.5rem] bg-cream px-4 pt-16 pb-14 lg:pt-5'">
      <button v-if="siswa" type="button" class="absolute top-4 right-4 z-10 flex h-11 w-11 items-center justify-center rounded-full bg-white font-bold text-brand uppercase shadow-card" aria-label="Menu akun" aria-haspopup="menu" :aria-expanded="menuBuka" @click="menuBuka = !menuBuka">{{ siswa.name[0] }}</button>
      <template v-if="menuBuka && siswa">
        <button type="button" class="fixed inset-0 z-20 cursor-default" tabindex="-1" aria-label="Tutup menu" @click="menuBuka = false" />
        <div role="menu" class="absolute top-16 right-4 z-30 w-64 rounded-3xl bg-white p-4 text-left shadow-card">
          <p class="font-semibold">{{ siswa.name }}</p>
          <p class="mt-0.5 text-sm text-muted">{{ siswa.education_level }}<template v-if="siswa.class"> · Kelas {{ siswa.class }}</template></p>
          <p class="text-sm text-muted">{{ siswa.school_name }}</p>
          <RouterLink role="menuitem" :to="{ name: 'user-akun' }" class="mt-3 flex h-11 w-full items-center rounded-full px-4 font-medium hover:bg-brand-soft" @click="menuBuka = false">Kelola akun</RouterLink>
          <button type="button" role="menuitem" class="flex h-11 w-full items-center rounded-full px-4 font-medium text-brand hover:bg-brand-soft" @click="keluar">Keluar</button>
        </div>
      </template>

      <template v-if="header">
        <h1 class="sr-only">Juara Kelas</h1>
        <img :src="header" alt="Header Juara Kelas" class="aspect-[8/5] max-h-80 w-full object-cover lg:rounded-b-[2.5rem]" @error="headerGagal = true" />
      </template>
      <template v-else>
        <div class="absolute top-6 left-6 h-14 w-14 rounded-full bg-teal" aria-hidden="true" />
        <div class="absolute top-24 right-5 h-8 w-8 rounded-full bg-coral" aria-hidden="true" />
        <div class="absolute top-20 left-8 h-4 w-4 rotate-12 rounded-sm bg-lavender" aria-hidden="true" />
        <div class="absolute top-8 left-24 h-3 w-3 rounded-full bg-pink" aria-hidden="true" />

      <h1 class="sr-only">Juara Kelas</h1>
      <div class="relative flex items-end justify-center gap-1">
        <img :src="mascotPiko" alt="" class="h-28 w-28 shrink-0 object-contain lg:h-24 lg:w-24" />
        <img :src="logoByu" alt="Juara Kelas" width="480" height="474" class="h-auto w-3/5 max-w-56 min-w-0 lg:max-w-40" />
      </div>
      <p v-if="!siswa" class="relative mt-2 text-muted">Kompetisi Pendidikan Nasional untuk siswa SD, SMP, dan SMA/SMK</p>
      </template>
    </header>

    <div v-if="siswa" class="relative z-10 mx-auto flex w-full max-w-xl justify-start px-4 pt-3 lg:max-w-4xl lg:px-6">
      <p class="flex h-11 max-w-full flex-col justify-center rounded-full bg-white px-4 text-left leading-tight shadow-card">
        <span class="truncate text-sm font-semibold">Halo, {{ siswa.name }}</span>
        <span class="truncate text-xs text-muted">{{ siswa.education_level }} {{ siswa.class }} · {{ siswa.school_name }}</span>
      </p>
    </div>

    <main class="relative mx-auto mt-3 flex w-full max-w-xl flex-col gap-4 px-4 lg:grid lg:max-w-4xl lg:grid-cols-2 lg:items-start lg:gap-6 lg:px-6">
      <div class="space-y-3 lg:col-span-2">
        <p v-if="!siap" class="flex min-h-24 items-center justify-center rounded-[2rem] bg-white text-sm text-muted shadow-card">Memuat kompetisi...</p>
        <RouterLink v-for="a in [...challenge, ...kompetisi]" :key="a.code" :to="{ name: 'kuis', query: { acara: a.code } }" class="flex items-center gap-3 rounded-[2rem] bg-lavender p-5 shadow-card">
          <img :src="mascotNotebook" alt="" class="h-16 w-16 shrink-0 rounded-2xl bg-white object-contain p-1" />
          <div class="min-w-0 flex-1 text-ink">
            <p class="text-xs font-medium">{{ jenisAcara(a) }}{{ a.bisa ? ' aktif' : '' }}</p>
            <p class="truncate font-display font-semibold">{{ a.name }}</p>
            <div class="mt-2 h-2.5 w-full overflow-hidden rounded-full bg-white">
              <div class="h-full rounded-full bg-smoky" :style="{ width: `${(a.selesai / a.total) * 100}%` }" />
            </div>
            <p class="mt-1 text-xs">{{ a.selesai }} dari {{ a.total }} mapel selesai</p>
            <p v-if="a.ket" class="text-xs">{{ a.ket }}</p>
          </div>
        </RouterLink>
        <p v-if="siap && !kompetisi.length" class="flex min-h-20 items-center justify-center rounded-[2rem] bg-white p-4 text-center text-sm text-muted shadow-card">Belum ada kompetisi yang berjalan.</p>
      </div>

      <section class="min-w-0 lg:col-span-2">
        <h2 class="mb-2 font-display font-semibold">Promo</h2>
        <PromoCarousel v-if="banner" :slides="slides" @gagal="promoGagal.push($event)" />
      </section>

      <div v-if="siap" class="lg:col-span-2">
        <form v-if="siap && (!challenge.length || kodeLain)" class="rounded-3xl bg-pink p-4" @submit.prevent="masukKode">
          <label for="kode-gabung" class="block font-display text-sm font-semibold">Masukkan kode challenge</label>
          <div class="mt-2 flex gap-2">
            <input id="kode-gabung" v-model="kodeInput" inputmode="numeric" maxlength="6" pattern="[0-9]{6}" placeholder="6 digit" autocomplete="off" class="h-12 min-w-0 flex-1 rounded-full border border-line bg-white px-4 text-center font-display text-lg tracking-widest tabular-nums" />
            <button type="submit" class="h-12 rounded-full bg-smoky px-5 font-semibold text-white disabled:opacity-60" :disabled="kodeInput.length !== 6 || mengecek">Gabung</button>
          </div>
          <p v-if="errKode" role="alert" class="mt-2 rounded-full bg-white px-3 py-1 text-sm font-medium text-danger">{{ errKode }}</p>
        </form>
        <button v-if="challenge.length && !kodeLain" type="button" class="block h-11 w-full rounded-full bg-pink text-sm font-semibold text-ink" @click="kodeLain = true">Punya kode lain?</button>
      </div>

      <section class="lg:col-span-2">
        <div class="flex items-center justify-between gap-2">
          <h2 class="font-display font-semibold">Ringkasan</h2>
          <RouterLink :to="{ name: 'hasil' }" class="flex h-11 items-center text-sm font-semibold text-teal-deep">Hasil &amp; evaluasi →</RouterLink>
        </div>
        <div class="grid grid-cols-3 gap-3">
          <div v-for="r in ringkasan" :key="r.label" class="rounded-3xl p-3 text-center" :class="r.bg">
            <p class="font-display text-2xl font-bold break-words text-ink">{{ r.nilai }}</p>
            <p class="mt-0.5 text-xs font-semibold text-ink">{{ r.label }}</p>
            <p v-for="x in r.rincian" :key="x" class="line-clamp-2 text-xs break-words text-ink" :title="x">{{ x }}</p>
          </div>
        </div>
      </section>

      <section class="rounded-3xl bg-white p-4 shadow-card lg:col-span-2">
        <div class="flex items-center gap-2">
          <img :src="mascotBulb" alt="" class="h-10 w-10 shrink-0 object-contain" />
          <h2 class="font-display font-semibold">Emblem kamu</h2>
          <p class="ml-auto text-sm text-muted">{{ diraih }}/{{ daftarEmblem.length }} diraih</p>
        </div>
        <ul class="mt-3 grid grid-cols-4 gap-x-1 gap-y-4">
          <li v-for="e in daftarEmblem" :key="e.name">
            <button type="button" class="flex h-full w-full flex-col items-center rounded-2xl p-1 text-center" :class="dipilih === e.name && 'bg-lavender/30'" :aria-expanded="dipilih === e.name" aria-controls="rincian-emblem" @click="dipilih = dipilih === e.name ? '' : e.name">
              <img :src="e.img" alt="" class="aspect-square w-full max-w-24 object-contain" :class="e.have < e.need && 'opacity-40 grayscale'" />
              <span class="mt-1 text-xs leading-tight font-semibold">{{ e.name }}</span>
              <span class="text-xs text-muted tabular-nums">{{ e.have >= e.need ? 'Diraih ✓' : `${angka(e.have)}/${angka(e.need)}` }}</span>
            </button>
          </li>
        </ul>
        <div id="rincian-emblem" aria-live="polite">
          <div v-if="rincianEmblem" class="mt-3 rounded-2xl bg-canvas p-3">
            <p class="font-semibold">{{ rincianEmblem.name }}</p>
            <p class="mt-0.5 text-sm text-muted">{{ rincianEmblem.desc }}</p>
            <ul v-if="rincianEmblem.name === 'Juara Kompetisi'" class="mt-2 space-y-1">
              <li v-for="j in juara" :key="j.code" class="text-sm break-words"><b>Juara {{ j.rank }}</b> · {{ j.competition }}<template v-if="j.subject"> ({{ j.subject }})</template></li>
            </ul>
          </div>
          <p v-else class="mt-3 text-center text-xs text-muted">Ketuk emblem untuk melihat syaratnya.</p>
        </div>
      </section>

      <section class="grid grid-cols-3 gap-3 lg:col-span-2">
        <div v-for="m in manfaat" :key="m.judul" class="rounded-2xl p-3 text-center text-sm font-semibold text-ink" :class="m.bg">{{ m.judul }}</div>
      </section>

      <button type="button" :disabled="siap && !bisaDikerjakan" class="h-12 w-full rounded-full font-semibold text-white disabled:cursor-not-allowed lg:col-span-2" :class="siap && !bisaDikerjakan ? 'bg-muted' : 'bg-teal-deep'" @click="mulai">
        Mulai Kompetisi
      </button>
    </main>
    <NavBawah />
  </div>
</template>
