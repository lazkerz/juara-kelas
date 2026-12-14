<script setup lang="ts">
// Layar kerjakan-kuis siswa, tersambung backend (/api/kuis/...). Lihat docs/desain-ui.md.
// Kuis dipecah per mapel (keputusan 2026-11-23): siswa pilih mapel dulu, tiap mapel attempt/timer/skor sendiri.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { onBeforeRouteLeave, RouterLink, useRoute, useRouter } from 'vue-router'
import { api, apiUlang, ApiError } from '@/api'
import { rich } from '@/utils/rich'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import { ditolak, jeda, sesiHabis, tidur, useKunciQueue, type Kunci, type KunciRes } from '@/composables/useKunciQueue'
import NavBawah from '@/components/NavBawah.vue'
import PilihanPernyataan from '@/components/PilihanPernyataan.vue'
import PilihAcara, { jenisAcara, type Acara } from '@/components/PilihAcara.vue'
import mascotJuara from '@/assets/mascot-piko-juara.webp'
import mascotNotebook from '@/assets/mascot-bulb-3.webp'
import mascotBenar from '@/assets/mascot-piko-jempol.webp'
import mascotCepat from '@/assets/mascot-piko-juara.webp'
import mascotSalah from '@/assets/mascot-piko-coba.webp'
import mascotKaget from '@/assets/mascot-piko-kaget.webp'

// Warna aksen per opsi (A-D) dan per mapel, diambil dari palet maskot Piko. Daftar literal supaya terdeteksi Tailwind.
const optionTint = ['bg-gold/20', 'bg-coral/20', 'bg-teal/20', 'bg-brand/10']
const optionSolid = ['bg-gold', 'bg-coral', 'bg-teal', 'bg-brand']
const optionSolidText = ['text-ink', 'text-white', 'text-white', 'text-white']
const subjectChip: Record<string, string> = {
  Matematika: 'bg-coral/20 text-ink',
  Biologi: 'bg-teal/20 text-ink',
  'Bahasa Indonesia': 'bg-gold/20 text-ink',
}
function subjectClass(subject: string) {
  return subjectChip[subject] ?? 'bg-brand-soft text-brand'
}

// Acara yang dibuka: dari ?acara= (Beranda), kode/QR Challenge, pilihan siswa, atau Kompetisi pertama (kode publik, bukan ID).
let compCode = ''
let mapelID = 0

interface Mapel {
  id_subject: number
  subject: string
  total_question: number
  status: 'belum' | 'in_progress' | 'finished'
  score_total: number
  bisa: boolean // boleh dibuka sekarang (server tetap memeriksa ulang saat mulai)
  ket: string // jadwal sesi atau sisa waktu
}
interface Option {
  id: number
  label: string
  text: string
}
interface Question {
  id: number
  type: 'single' | 'multi' | 'truefalse' | 'statements'
  subject: string
  difficulty: 'easy' | 'medium' | 'hard' | 'very_hard'
  text: string
  passage_id?: number
  limit_ms: number // jatah waktu soal ini, dihitung server (durasi dibagi menurut bobot kesulitan)
  has_image?: boolean // ada gambar soal: /api/gambar-soal/{id}
  points_base: number // poin soal ini bila benar
  points_max: number // termasuk bonus kecepatan penuh
  options: Option[]
}
interface Siswa {
  id: number
  name: string
}
// Skor benar/salah dan poin SELURUHNYA dihitung server (kunci jawaban tidak pernah dikirim ke klien): umpan balik datang dari respons
// kunci. Poin dasar/maksimal tiap soal dikirim server (tanpa angka skor tetap di klien).
interface ExamRes {
  attempt_id: number
  duration_minutes: number
  points_base: number
  points_max: number
  attempt_remaining_ms: number
  current: number
  remaining_ms: number
  questions: Question[]
  locked: KunciRes[]
  exam_mode: 'quiz' | 'tka'
  answers: { soal: number; pilihan: number; pilihan_banyak?: number[] }[]
  passages?: Record<string, { title: string; body: string }>
}
interface SubmitRes {
  score_total: number
  correct_count: number
  bonus_total: number
  total_question: number
  rank: number
}

const tanpaAcara = ref(false)
const daftarAcara = ref<Acara[]>([])
const terpilih = ref<Acara>()
const route = useRoute()
const router = useRouter()
if (typeof route.query.acara === 'string') compCode = route.query.acara
const langkah = ref<'pilih' | 'mengerjakan' | 'selesai'>('pilih')
const mapelList = ref<Mapel[]>([])
const siswa = ref<Siswa | null>(null)
const i = ref(0)
const tka = ref(false) // mode TKA: satu timer total, bebas pindah soal, jawaban boleh diganti, tanpa umpan balik benar/salah
const picked = ref<Record<number, number[]>>({}) // pilihan sementara di soal aktif (boleh diganti sampai Berikutnya/Kirim); >1 hanya PG kompleks
const hasilSoal = ref<Record<number, KunciRes>>({}) // soal yang sudah terkunci dan dikonfirmasi server
const questions = ref<Question[]>([])
const passages = ref<NonNullable<ExamRes['passages']>>({})
const loading = ref(true)
const error = ref('')
const hasil = ref<SubmitRes | null>(null)
const sisaMs = ref(0)
const online = ref(navigator.onLine)
const antre = ref(0) // percobaan ke-N saat server penuh (503) dan soal dimuat ulang otomatis; 0 = tidak menunggu
const kirimTertunda = ref(false) // kirim akhir gagal karena jaringan: menunggu siswa mencoba lagi
const feedback = ref<{ benar: boolean; poin: number; dasar: number; bonus: number; teks: string; img: string } | null>(null)
let cheerTerakhir = -2
let mulai = 0 // performance.now() saat soal aktif tampil; dasar spent_ms (diukur di klien, jaringan lambat tidak memotong waktu)
let batasAttempt = 0 // performance.now() saat waktu attempt habis (dari server)
let tick: ReturnType<typeof setInterval> | undefined

// Kebijakan jawaban: boleh diganti selama masih di soal ini; Berikutnya mengunci permanen (dikirim ke server, tidak bisa kembali);
// soal terakhir: Kirim mengunci lalu menyelesaikan attempt. Waktu habis mengunci sesuai pilihan terakhir.
const queue = useKunciQueue(() => `/kuis/${compCode}/jawab?mapel=${mapelID}`, {
  onSaved: (k, r) => {
    if (!tka.value) tampilkanHasil(k.soal, r)
  },
  onStale: () => muatUlang(),
  onRejected: (_k, pesan) => {
    toast(pesan, 'error')
    muatUlang()
  },
})

const q = computed(() => questions.value[Math.min(i.value, questions.value.length - 1)]!)
const bacaan = computed(() => (q.value?.passage_id ? passages.value[q.value.passage_id] : undefined))
// satu kunci jawaban dari pilihan sementara soal aktif
function kunciSoal(spent: number): Kunci {
  const p = picked.value[q.value.id] ?? []
  const base = { soal: q.value.id, spent_ms: Math.round(spent) }
  return q.value.type === 'multi' || q.value.type === 'statements' ? { ...base, pilihan: null, pilihan_banyak: [...p] } : { ...base, pilihan: p[0] ?? null }
}
const dijawab = (k: { pilihan: number | null; pilihan_banyak?: number[] }) => !!(k.pilihan || k.pilihan_banyak?.length)
const sisaDetik = computed(() => Math.ceil(sisaMs.value / 1000))
const skorSementara = computed(() => Object.values(hasilSoal.value).reduce((n, x) => n + x.poin, 0))
// soal tabel baru terhitung terjawab bila semua pernyataannya sudah dipilih
const sudahDipilih = (id: number) => {
  const soal = questions.value.find((x) => x.id === id)
  const n = picked.value[id]?.length ?? 0
  return soal?.type === 'statements' ? n === soal.options.length : n > 0
}
const jam = computed(() => `${Math.floor(sisaDetik.value / 60)}:${String(sisaDetik.value % 60).padStart(2, '0')}`)
const terjawab = computed(
  () => tka.value ? questions.value.filter((x) => sudahDipilih(x.id)).length : Object.values(hasilSoal.value).filter(dijawab).length + queue.pending.value.filter(dijawab).length + (sudahDipilih(q.value?.id) ? 1 : 0),
)
const statusSimpan = computed(() => {
  if (!online.value) return { teks: queue.pending.value.length ? `Tidak ada koneksi · ${queue.pending.value.length} jawaban belum tersimpan` : 'Tidak ada koneksi', warna: 'text-danger', gagal: false }
  if (queue.status.value === 'sesi') return { teks: `${queue.pending.value.length} jawaban belum tersimpan: sesi habis atau akunmu masuk di perangkat lain. Masuk lagi di tab baru, lalu tekan Coba lagi`, warna: 'text-danger', gagal: true }
  if (queue.status.value === 'gagal') return { teks: `${queue.pending.value.length} jawaban belum tersimpan`, warna: 'text-danger', gagal: true }
  if (queue.status.value === 'ulang') return { teks: 'Jaringan lambat, mencoba lagi...', warna: 'text-muted', gagal: false }
  if (queue.pending.value.length) return { teks: 'Menyimpan...', warna: 'text-muted', gagal: false }
  return { teks: 'Tersimpan ✓', warna: 'text-ok', gagal: false }
})

const acak = (a: string[]) => a[Math.floor(Math.random() * a.length)]!
const TEKS_CEPAT = ['Kamu pintar!', 'Cepat dan tepat!', 'Wow, kilat!', 'Otak encer nih!']
const TEKS_BENAR = ['Benar!', 'Mantap!', 'Yes, tepat!']
const TEKS_SALAH = ['Belum tepat, lanjut ya!', 'Tak apa, soal berikutnya pasti bisa!', 'Hampir! Tetap semangat!']
const TEKS_SEMANGAT = ['kamu pasti bisa!', 'terus lanjut, kamu keren!', 'sedikit demi sedikit, jadi juara!', 'jangan menyerah ya!', 'fokus, kamu di jalur yang benar!']

// Umpan balik benar/salah baru muncul setelah server mengonfirmasi kunci (bukan saat memilih).
function tampilkanHasil(soal: number, r: KunciRes) {
  hasilSoal.value[soal] = r
  const s = questions.value.find((x) => x.id === soal)
  const rentang = s ? s.points_max - s.points_base : 0 // 0 = tanpa bonus (Poin Sama)
  const bonus = rentang > 0 ? Math.max(r.poin - s!.points_base, 0) : 0
  const cepat = r.benar && rentang > 0 && bonus >= 0.6 * rentang // ambang pesan "cepat" hanya kosmetik
  feedback.value = {
    benar: r.benar,
    poin: r.poin,
    dasar: r.poin - bonus,
    bonus,
    teks: !dijawab(r) ? 'Waktu habis!' : acak(cepat ? TEKS_CEPAT : r.benar ? TEKS_BENAR : TEKS_SALAH),
    img: !dijawab(r) ? mascotKaget : cepat ? mascotCepat : r.benar ? mascotBenar : mascotSalah,
  }
  setTimeout(() => (feedback.value = null), 1600)
  // pop-up semangat acak: ~1 dari 3 jawaban, tidak berdekatan
  const idx = questions.value.findIndex((x) => x.id === soal)
  if (idx - cheerTerakhir >= 2 && Math.random() < 0.35) {
    cheerTerakhir = idx
    setTimeout(() => toast(`${siswa.value?.name ?? 'Juara'}, ${acak(TEKS_SEMANGAT)}`, 'cheer'), 1700)
  }
}

function pilih(o: Option) {
  if (mengirim.value || sisaMs.value <= 0) return
  const p = picked.value[q.value.id] ?? []
  picked.value[q.value.id] = q.value.type !== 'multi' ? [o.id] : p.includes(o.id) ? p.filter((x) => x !== o.id) : [...p, o.id]
  if (tka.value) queue.push(kunciSoal(0)) // TKA: simpan otomatis tiap kali pilihan berubah
}
function pilihPernyataan(v: number[]) {
  if (mengirim.value || sisaMs.value <= 0) return
  picked.value[q.value.id] = v
  if (tka.value) queue.push(kunciSoal(0))
}
// TKA: pindah ke soal mana pun tanpa mengunci apa pun.
function pindah(n: number) {
  i.value = Math.min(Math.max(n, 0), questions.value.length - 1)
  window.scrollTo({ top: 0 })
}
// Berikutnya: kunci soal ini (dikirim lewat antrean) lalu langsung maju; soal berikutnya mulai dihitung tepat saat ditekan.
function lanjut() {
  if (mengirim.value || i.value >= questions.value.length - 1) return
  const now = performance.now()
  queue.push(kunciSoal(now - mulai))
  delete picked.value[q.value.id]
  i.value++
  mulai = now
  sisaMs.value = q.value.limit_ms
}
function hitung() {
  if (tka.value) {
    sisaMs.value = Math.max(batasAttempt - performance.now(), 0)
    if (sisaMs.value <= 0) kirim(false)
    return
  }
  sisaMs.value = Math.max(q.value.limit_ms - (performance.now() - mulai), 0)
  if (performance.now() >= batasAttempt) kirim(false)
  else if (sisaMs.value <= 0) {
    if (i.value < questions.value.length - 1) lanjut()
    else kirim(false)
  }
}

// Terapkan keadaan dari server (mulai, lanjut setelah refresh, atau sinkron ulang): server adalah sumber kebenaran.
function terapkan(res: ExamRes) {
  const now = performance.now()
  questions.value = res.questions
  passages.value = res.passages ?? {}
  hasilSoal.value = Object.fromEntries(res.locked.map((x) => [x.soal, x]))
  tka.value = res.exam_mode === 'tka'
  picked.value = Object.fromEntries((res.answers ?? []).map((a) => [a.soal, a.pilihan_banyak ?? (a.pilihan ? [a.pilihan] : [])]))
  queue.reset()
  i.value = Math.min(res.current, res.questions.length - 1)
  mulai = now - (q.value.limit_ms - res.remaining_ms)
  batasAttempt = now + res.attempt_remaining_ms
  sisaMs.value = tka.value ? res.attempt_remaining_ms : res.remaining_ms
  langkah.value = 'mengerjakan'
  clearInterval(tick)
  tick = setInterval(hitung, 250)
  if (res.current >= res.questions.length) kirim(false) // semua soal sudah terkunci, tinggal menyelesaikan
}

async function muatUlang() {
  try {
    terapkan(await apiUlang(() => api<ExamRes>(`/kuis/${compCode}/soal?mapel=${mapelID}`), (n) => (antre.value = n)))
  } catch (e) {
    toast(e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.', 'error')
    if (e instanceof ApiError && e.status !== 503 && e.status !== 401) muatMapel() // 503/401: tetap di ujian, bukan dikeluarkan
  }
}

// Gabung Challenge lewat kode 6 digit (diketik di Beranda atau dari QR, keduanya ?kode=), lalu muat daftar mapelnya.
async function gabung(kode: string) {
  try {
    const k = await api<{ code: string; name: string }>(`/kode-kuis/${encodeURIComponent(kode)}`)
    compCode = k.code
    toast(`Masuk ke ${k.name}`)
    await muatMapel()
    if (mapelList.value.length === 1) await mulaiMapel(mapelList.value[0]!) // kompetisi campuran: tak ada pilihan mapel, langsung ke soal
  } catch (e) {
    toast(e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.', 'error')
    router.replace({ name: 'user-beranda' })
  }
}

async function muatMapel() {
  loading.value = true
  error.value = ''
  clearInterval(tick)
  try {
    const aktif = await apiUlang(() => api<Acara[]>('/kuis'), (n) => (antre.value = n)) // dimuat ulang tiap kali: acara bisa dibuka atau diselesaikan kapan saja
    const kompetisi = aktif.filter((a) => a.kind !== 'challenge')
    terpilih.value = aktif.find((a) => a.code === compCode) ?? kompetisi[0]
    // Challenge tidak pernah ikut pilihan acara: hanya dibuka lewat kode/QR atau kartunya di Beranda
    daftarAcara.value = terpilih.value?.kind === 'challenge' ? [] : kompetisi
    compCode = terpilih.value?.code ?? ''
    tanpaAcara.value = !compCode
    if (!compCode) {
      mapelList.value = []
      langkah.value = 'pilih'
      return
    }
    mapelList.value = await apiUlang(() => api<Mapel[]>(`/kuis/${compCode}/mapel`), (n) => (antre.value = n))
    langkah.value = 'pilih'
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    loading.value = false
  }
}
// Challenge baru dihitung diikuti sesudah siswa menekan Mulai; sebelum itu, keluar berarti perlu kode lagi. Peringatan berlaku untuk
// tombol kembali dan tautan di aplikasi; muat ulang atau menutup browser tidak bisa diberi peringatan.
onBeforeRouteLeave(() => {
  if (terpilih.value?.kind !== 'challenge' || langkah.value !== 'pilih' || loading.value || !mapelList.value.length) return true
  if (mapelList.value.some((m) => m.status !== 'belum')) return true
  return confirmDialog('Kamu belum mulai satu mapel pun. Kalau keluar, untuk masuk lagi perlu kode atau QR challenge.', 'Keluar')
})
function pilihAcara(code: string) {
  compCode = code
  muatMapel()
}
const naik = () => {
  online.value = true
  queue.coba()
}
const turun = () => (online.value = false)
// Penghalang screenshot (hanya mempersulit, tidak bisa menjamin di web): soal diburamkan saat jendela/tab kehilangan fokus atau PrintScreen ditekan.
const sembunyi = ref(false)
const fokusHilang = () => (sembunyi.value = true)
const fokusKembali = () => (sembunyi.value = document.hidden)
const tombol = (e: KeyboardEvent) => {
  if (e.key !== 'PrintScreen') return
  sembunyi.value = true
  navigator.clipboard?.writeText('').catch(() => {})
  setTimeout(() => (sembunyi.value = document.hidden), 1500)
}
onMounted(() => {
  window.addEventListener('blur', fokusHilang)
  window.addEventListener('focus', fokusKembali)
  document.addEventListener('visibilitychange', fokusKembali)
  window.addEventListener('keyup', tombol)
  window.addEventListener('online', naik)
  window.addEventListener('offline', turun)
  api<Siswa>('/siswa/me').then((s) => (siswa.value = s)).catch(() => {})
  const kode = route.query.kode
  if (typeof kode === 'string' && /^[0-9]{6}$/.test(kode)) gabung(kode)
  else muatMapel()
})
onUnmounted(() => {
  clearInterval(tick)
  window.removeEventListener('blur', fokusHilang)
  window.removeEventListener('focus', fokusKembali)
  document.removeEventListener('visibilitychange', fokusKembali)
  window.removeEventListener('keyup', tombol)
  window.removeEventListener('online', naik)
  window.removeEventListener('offline', turun)
})

async function mulaiMapel(m: Mapel) {
  if (!m.bisa) return
  if (!(await confirmDialog('Soal bersifat rahasia. Dilarang screenshot, memfoto, merekam, atau menyebarkan soal.', 'Saya mengerti'))) return
  loading.value = true
  error.value = ''
  mapelID = m.id_subject
  cheerTerakhir = -2
  feedback.value = null
  try {
    terapkan(await apiUlang(() => api<ExamRes>(`/kuis/${compCode}/soal?mapel=${mapelID}`, 'GET', undefined, { timeoutMs: 15000 }), (n) => (antre.value = n)))
  } catch (e) {
    toast(e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.', 'error')
    if (e instanceof ApiError && e.status === 409) await muatMapel() // mis. waktu habis / percobaan lama: segarkan daftar mapel
  } finally {
    loading.value = false
  }
}

const mengirim = ref(false)
let kunciAkhir: Kunci | null | undefined // dibekukan saat Kirim pertama kali ditekan; dipakai lagi bila perlu mengulang
async function kirim(tanya = true) {
  if (mengirim.value) return
  const kosong = questions.value.length - terjawab.value
  if (tanya && !(await confirmDialog(`Kirim ${terjawab.value} dari ${questions.value.length} jawaban sekarang?${tka.value && kosong ? ` Masih ada ${kosong} soal kosong.` : ''}`, 'Kirim'))) return
  mengirim.value = true
  kirimTertunda.value = false
  clearInterval(tick)
  if (tka.value) kunciAkhir = null // semua pilihan TKA sudah masuk antrean saat dipilih
  if (kunciAkhir === undefined) {
    // soal aktif ikut dikunci bersama penyelesaian (soal terakhir, atau soal yang sedang dikerjakan saat waktu habis)
    kunciAkhir = i.value < questions.value.length && !hasilSoal.value[q.value.id]
      ? kunciSoal(performance.now() - mulai)
      : null
  }
  try {
    if (!(await queue.kosongkan())) throw new TypeError('antrean belum terkirim')
    for (let n = 1; ; n++) {
      try {
        hasil.value = await api<SubmitRes>(`/kuis/${compCode}/kirim?mapel=${mapelID}`, 'POST', { kunci: kunciAkhir }, { timeoutMs: 10000 })
        langkah.value = 'selesai'
        kunciAkhir = undefined
        return
      } catch (e) {
        if (ditolak(e) || n >= 6) throw e
        await tidur(jeda(n))
      }
    }
  } catch (e) {
    if (ditolak(e)) {
      kunciAkhir = undefined
      toast(e.message, 'error')
      await muatUlang() // sinkron ulang dari server sekaligus menjalankan lagi timer yang dihentikan di atas
    } else {
      toast(sesiHabis(e) ? 'Sesi habis atau akunmu masuk di perangkat lain. Masuk lagi di tab baru, lalu tekan "Coba kirim lagi". Jawabanmu masih di sini.' : 'Jawaban belum tersimpan: koneksi atau server bermasalah. Tunggu sebentar lalu tekan "Coba kirim lagi".', 'error')
      queue.coba()
      if (tka.value && performance.now() < batasAttempt) tick = setInterval(hitung, 250) // waktu masih ada: siswa tetap bisa mengerjakan
      else kirimTertunda.value = true // timer dibekukan; tombol "Coba kirim lagi" menggantikan Berikutnya/Kirim
    }
  } finally {
    mengirim.value = false
  }
}
</script>

<template>
  <main class="mx-auto flex min-h-screen w-full max-w-xl flex-col px-4 py-4">
    <div v-if="loading" class="m-auto text-center">
      <img :src="mascotNotebook" alt="" class="mx-auto h-24 w-24 object-contain" />
      <p class="mt-2 text-muted">{{ antre ? 'Banyak siswa sedang masuk, tunggu sebentar. Jangan ditutup.' : 'Menyiapkan soal...' }}</p>
    </div>
    <section v-else-if="error" class="m-auto rounded-3xl bg-white p-6 text-center">
      <p class="font-semibold text-danger">{{ error }}</p>
      <RouterLink :to="{ name: 'user-beranda' }" class="mt-4 inline-flex h-11 items-center font-medium text-brand">← Beranda</RouterLink>
    </section>

    <template v-else-if="langkah === 'pilih'">
      <RouterLink :to="{ name: 'user-beranda' }" class="self-start text-sm font-medium text-brand">← Beranda</RouterLink>
      <h1 class="mt-3 font-display text-xl font-bold">Pilih mapel</h1>
      <p v-if="tanpaAcara" class="text-sm text-muted">Belum ada kompetisi untukmu. Punya challenge? Masukkan kodenya di Beranda, atau pindai QR.</p>
      <PilihAcara class="mt-2" :daftar="daftarAcara" :aktif="terpilih?.code" @pilih="pilihAcara" />
      <p v-if="terpilih" class="mt-1 rounded-2xl bg-brand-soft px-3 py-2 text-sm font-medium text-brand" data-testid="nama-kompetisi">{{ jenisAcara(terpilih) }}: {{ terpilih.name }}</p>
      <p v-if="siswa" class="text-sm text-muted">Hai, {{ siswa.name }}!</p>
      <div class="mt-3 space-y-2">
        <button
          v-for="m in mapelList"
          :key="m.id_subject"
          type="button"
          class="flex w-full items-center justify-between rounded-3xl bg-white p-4 text-left shadow-card disabled:opacity-60"
          :disabled="!m.bisa"
          @click="mulaiMapel(m)"
        >
          <span>
            <span class="rounded-full px-2.5 py-0.5 text-sm font-medium" :class="subjectClass(m.subject)">{{ m.subject }}</span>
            <span class="mt-1 block text-xs text-muted">{{ m.total_question }} soal</span>
            <span v-if="m.ket" class="block text-xs text-muted">{{ m.ket }}</span>
          </span>
          <span class="font-display font-semibold text-brand">
            <template v-if="m.status === 'finished'">{{ m.score_total }} poin ✓</template>
            <template v-else-if="m.status === 'in_progress'">Lanjutkan →</template>
            <template v-else-if="m.bisa">Mulai →</template>
            <template v-else>Terkunci</template>
          </span>
        </button>
      </div>
      <div class="h-20" aria-hidden="true" />
      <NavBawah />
    </template>

    <template v-else-if="langkah === 'mengerjakan'">
      <div class="sticky top-0 z-10 bg-canvas pt-1 pb-2">
        <p v-if="siswa" class="truncate font-light text-ink">Hai, {{ siswa.name }}</p>
        <header class="mt-4 flex items-center justify-between gap-2">
          <RouterLink :to="{ name: 'user-beranda' }" class="text-sm font-medium text-brand">← Beranda</RouterLink>
          <div class="rounded-full bg-white px-3 py-1.5">
            <p class="text-xs text-muted">{{ tka ? 'Sisa waktu' : 'Waktu soal ini' }}</p>
            <p class="font-display text-sm tabular-nums font-semibold" :class="sisaDetik <= (tka ? 60 : 10) ? 'text-danger' : 'text-ink'">⏱ {{ tka ? jam : `${sisaDetik} dtk` }}</p>
          </div>
          <div class="rounded-full bg-white px-3 py-1.5 text-right">
            <p class="text-xs text-muted">Soal</p>
            <p class="font-display text-sm tabular-nums font-semibold">{{ i + 1 }}/{{ questions.length }}</p>
          </div>
        </header>

        <div class="mt-3 h-2 rounded-full bg-white">
          <div class="h-full rounded-full bg-brand transition-transform duration-300" :style="{ width: ((i + 1) / questions.length) * 100 + '%' }" />
        </div>
        <p class="mt-1 text-right text-xs" :class="statusSimpan.warna" role="status">
          {{ statusSimpan.teks }}
          <button v-if="statusSimpan.gagal" type="button" class="ml-1 font-semibold text-brand underline" @click="queue.coba()">Coba lagi</button>
        </p>
      </div>

      <div v-if="sembunyi" class="fixed inset-0 z-30 flex items-center justify-center bg-black/60 p-6 text-center text-white" role="alert">
        <p class="font-display text-xl font-bold">Dilarang screenshot, memfoto, atau merekam soal</p>
      </div>
      <section class="relative mt-4 flex-1 overflow-hidden rounded-3xl bg-white p-4 select-none transition [-webkit-touch-callout:none] print:hidden" :class="sembunyi && 'pointer-events-none blur-xl'" @copy.prevent @cut.prevent @contextmenu.prevent @dragstart.prevent>
        <div class="flex items-center justify-between gap-2">
          <span class="rounded-full px-2.5 py-0.5 text-sm font-medium" :class="subjectClass(q.subject)">{{ q.subject }}</span>
          <span class="rounded-full bg-brand-soft px-2 py-0.5 text-xs font-medium text-brand">{{ tka ? `Terjawab ${terjawab}/${questions.length}` : `Total ${skorSementara} poin` }}</span>
        </div>
        <p v-if="!tka" class="mt-2 text-xs text-muted">Jawaban benar: <b class="text-ink">{{ q.points_base }} poin</b><template v-if="q.points_max > q.points_base"> + bonus kecepatan sampai <b class="text-ink">{{ q.points_max - q.points_base }}</b></template></p>
        <!-- digulung di dalam kotak supaya soal tetap terjangkau di HP; key = posisi gulung bertahan antarsoal sebacaan -->
        <div v-if="bacaan" :key="q.passage_id" class="mt-3 max-h-[45vh] overflow-y-auto rounded-2xl bg-canvas p-3" role="region" aria-label="Bacaan" tabindex="0">
          <p class="text-sm font-semibold text-brand">{{ bacaan.title || 'Bacaan' }}</p>
          <!-- rich() meng-escape HTML lebih dulu -->
          <p class="mt-1 text-sm break-words" v-html="rich(bacaan.body)" />
        </div>
        <p class="mt-3 font-medium">{{ q.text }}</p>
        <img v-if="q.has_image" :src="`/api/gambar-soal/${q.id}`" alt="Gambar soal" draggable="false" class="pointer-events-none mt-3 max-h-64 w-full rounded-2xl object-contain" />
        <p v-if="q.type === 'multi'" class="mt-2 text-sm text-muted">Pilih semua jawaban yang benar (bisa lebih dari satu).</p>
        <template v-if="q.type === 'statements'">
          <p class="mt-2 text-sm text-muted">Pilih Benar atau Salah untuk setiap pernyataan. Poin diberikan bila semuanya tepat.</p>
          <PilihanPernyataan :key="q.id" class="mt-3" :options="q.options" :pilihan="picked[q.id] ?? []" :disabled="mengirim || sisaMs <= 0" @pilih="pilihPernyataan" />
        </template>
        <div v-else class="mt-4 space-y-2" :role="q.type === 'multi' ? 'group' : 'radiogroup'" :aria-label="`Pilihan soal ${i + 1}`">
          <button
            v-for="(o, idx) in q.options"
            :key="o.id"
            type="button"
            :role="q.type === 'multi' ? 'checkbox' : 'radio'"
            :aria-checked="!!picked[q.id]?.includes(o.id)"
            :disabled="mengirim || sisaMs <= 0"
            class="flex min-h-12 w-full items-center gap-3 rounded-full px-3 py-3 text-left disabled:cursor-default"
            :class="picked[q.id]?.includes(o.id) ? [optionSolid[idx % 4], optionSolidText[idx % 4]] : optionTint[idx % 4]"
            @click="pilih(o)"
          >
            <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-white text-sm font-semibold text-ink">{{ o.label }}</span>
            <span>{{ o.text }}</span>
            <span v-if="picked[q.id]?.includes(o.id)" class="ml-auto shrink-0 font-bold">✓</span>
          </button>
        </div>
        <!-- tanda air: screenshot tidak bisa diblokir di web, jadi sumber bocoran dibuat bisa dilacak. Bukan NISN/nomor HP. -->
        <svg v-if="siswa" class="pointer-events-none absolute inset-0 h-full w-full text-ink opacity-[0.12]" aria-hidden="true">
          <defs>
            <pattern id="tanda-air" width="260" height="90" patternUnits="userSpaceOnUse" patternTransform="rotate(-20)">
              <text x="0" y="45" font-size="13" font-weight="600" fill="currentColor">{{ siswa.name.slice(0, 22) }} · ID {{ siswa.id }}</text>
            </pattern>
          </defs>
          <rect width="100%" height="100%" fill="url(#tanda-air)" />
        </svg>
      </section>

      <nav v-if="tka" class="mt-4 rounded-3xl bg-white p-4" aria-label="Daftar soal">
        <p class="text-sm font-medium">Pilih soal <span class="text-xs text-muted">· berwarna = sudah dijawab</span></p>
        <div class="mt-3 grid grid-cols-[repeat(auto-fill,minmax(2.75rem,1fr))] gap-2">
          <button
            v-for="(s, n) in questions"
            :key="s.id"
            type="button"
            class="h-11 rounded-full border text-sm font-semibold tabular-nums"
            :class="[sudahDipilih(s.id) ? 'border-brand bg-brand text-white' : 'border-line bg-white text-ink', n === i && 'ring-2 ring-brand ring-offset-2']"
            :aria-current="n === i ? 'step' : undefined"
            :aria-label="`Soal ${n + 1}, ${sudahDipilih(s.id) ? 'sudah dijawab' : 'belum dijawab'}`"
            @click="pindah(n)"
          >{{ n + 1 }}</button>
        </div>
      </nav>

      <!-- di bawah layar (menimpa tombol sebentar, tetap bisa diketuk) supaya tidak menutupi pilihan jawaban soal berikutnya -->
      <div v-if="feedback" class="pointer-events-none fixed inset-x-4 bottom-2 z-30 flex justify-center">
        <div class="flex items-center gap-3 rounded-3xl bg-white py-2 pr-5 pl-3 shadow-card">
          <img :src="feedback.img" alt="" class="h-16 w-16 shrink-0 object-contain" :class="feedback.benar ? 'animate-bounce' : ''" />
          <div>
            <p class="font-display text-base font-bold" :class="feedback.benar ? 'text-ok' : 'text-muted'">{{ feedback.teks }} {{ feedback.benar ? '+' + feedback.poin : 0 }} poin</p>
            <p v-if="feedback.bonus > 0" class="text-xs text-muted">{{ feedback.dasar }} poin jawaban + {{ feedback.bonus }} bonus kecepatan</p>
          </div>
        </div>
      </div>

      <footer class="sticky bottom-0 mt-4 flex gap-3 bg-canvas pt-3 pb-1">
        <button v-if="tka && !kirimTertunda" type="button" :disabled="mengirim || i === 0" class="h-12 flex-1 rounded-full border border-line bg-white font-semibold text-ink disabled:opacity-60" @click="pindah(i - 1)">Sebelumnya</button>
        <button v-if="kirimTertunda" class="h-12 flex-1 rounded-full bg-ok font-semibold text-white" @click="kirim(false)">Coba kirim lagi</button>
        <button v-else-if="i < questions.length - 1" :disabled="mengirim" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white disabled:opacity-60" @click="tka ? pindah(i + 1) : lanjut()">Berikutnya</button>
        <button v-else :disabled="mengirim" class="h-12 flex-1 rounded-full bg-ok font-semibold text-white disabled:opacity-60" @click="kirim()">Kirim Jawaban</button>
      </footer>
    </template>

    <section v-else class="m-auto rounded-3xl bg-brand-deep p-6 text-center text-white">
      <img :src="mascotJuara" alt="" class="mx-auto h-32 w-32 object-contain" />
      <p class="mt-2 font-display text-lg font-semibold">Kamu berhasil selesaikan mapel ini!</p>
      <template v-if="hasil">
        <p class="mt-2 font-display text-4xl font-bold text-gold">{{ hasil.score_total }}</p>
        <p class="text-sm text-white/70">{{ tka ? 'nilai sementara (skala 100)' : 'total poin' }}</p>
        <p v-if="hasil.bonus_total > 0" class="mt-2 text-sm">{{ hasil.score_total - hasil.bonus_total }} poin jawaban + {{ hasil.bonus_total }} bonus kecepatan</p>
        <div class="mt-4 grid grid-cols-2 gap-3">
          <div class="rounded-2xl bg-white/10 p-3">
            <p class="font-display text-xl font-bold">{{ hasil.correct_count }}/{{ hasil.total_question }}</p>
            <p class="mt-0.5 text-xs text-white/70">Jawaban benar</p>
          </div>
          <div class="rounded-2xl bg-white/10 p-3">
            <p class="font-display text-xl font-bold">—</p>
            <p class="mt-0.5 text-xs text-white/70">Peringkat dibuka setelah kompetisi selesai</p>
          </div>
        </div>
        <button type="button" class="mt-5 h-11 w-full rounded-full bg-white/20 font-semibold text-white" @click="muatMapel">Pilih mapel lain</button>
        <RouterLink :to="{ name: 'hasil' }" class="mt-2 inline-flex h-11 w-full items-center justify-center rounded-full bg-white font-semibold text-ink">Lihat hasil &amp; evaluasi</RouterLink>
      </template>
    </section>
  </main>
</template>
