<script setup lang="ts">
// Lembar pengaturan kompetisi (buat / ubah) dalam 5 langkah: info, peserta, mapel, aturan, periksa.
import { computed, nextTick, onMounted, ref } from 'vue'
import SekolahPeserta from '@/components/SekolahPeserta.vue'
import { api } from '@/api'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import SkorPratinjau from '@/components/SkorPratinjau.vue'
import { roleRank, useAuth } from '@/stores/auth'

export interface Competition {
  view_only?: boolean // akun terbatas: hanya diikuti sekolahnya
  id: number
  name: string
  description: string
  education_level: string
  total_question: number
  duration_minutes: number
  start_date: string
  end_date: string
  shuffle_questions: boolean
  shuffle_options: boolean
  weight_easy: number
  weight_medium: number
  weight_hard: number
  weight_very_hard: number
  sec_easy: number
  sec_medium: number
  sec_hard: number
  sec_very_hard: number
  points_by_difficulty: boolean
  exam_mode: 'quiz' | 'tka'
  mix: boolean
  mix_sessions: { session_open: string; session_close: string }[]
  join_code: string
  school_ids: number[]
  kind: 'kompetisi' | 'challenge'
  all_schools: boolean // semua sekolah sejenjang (hanya kompetisi)
  started?: boolean // sudah ada siswa yang mengerjakan
  points_base: number
  points_max: number
  id_scoring_preset: number | null
  speed_tiers: number
  subjects: { subject_id: number; name: string; count: number; have: number; active: boolean; session_open: string; session_close: string }[]
  session_by_day?: boolean
  locked?: boolean
}
interface Subject {
  id: number
  name: string
  education_level: string
  owner: 'pusat' | 'branch' | 'cluster' // mapel wilayah hanya terlihat di wilayahnya
}

const props = defineProps<{ comp?: Competition; kind?: 'kompetisi' | 'challenge' }>()
const emit = defineEmits<{ saved: [id: number]; close: []; deleted: [] }>()

const iso = (d: Date) => d.toISOString().slice(0, 10)
const f = ref({
  name: props.comp?.name ?? '',
  description: props.comp?.description ?? '',
  education_level: props.comp?.education_level ?? 'SMA',
  total_question: props.comp?.total_question ?? 20,
  duration_minutes: props.comp?.duration_minutes ?? 60,
  start_date: props.comp?.start_date ?? iso(new Date()),
  end_date: props.comp?.end_date ?? iso(new Date(Date.now() + 4 * 864e5)),
  shuffle_questions: props.comp?.shuffle_questions ?? true,
  shuffle_options: props.comp?.shuffle_options ?? true,
  weight_easy: props.comp?.weight_easy ?? 2,
  weight_medium: props.comp?.weight_medium ?? 3,
  weight_hard: props.comp?.weight_hard ?? 4,
  weight_very_hard: props.comp?.weight_very_hard ?? 5,
  sec_easy: props.comp?.sec_easy || 20, // 0 = kompetisi lama (waktu total x bobot): disimpan sebagai detik bila Admin menyimpan ulang
  sec_medium: props.comp?.sec_medium || 30,
  sec_hard: props.comp?.sec_hard || 45,
  sec_very_hard: props.comp?.sec_very_hard || 60,
  points_by_difficulty: props.comp?.points_by_difficulty ?? true, // Poin Standar: dasar menurut kesulitan + bonus kecepatan
  exam_mode: props.comp?.exam_mode ?? 'quiz',
  mix: props.comp?.mix ?? false,
  school_ids: props.comp?.school_ids ?? ([] as number[]),
  kind: props.comp?.kind ?? props.kind ?? 'kompetisi',
  all_schools: props.comp?.all_schools ?? false,
  points_base: props.comp?.points_base ?? 0, // 0 = diisi dari preset default setelah dimuat (nilai awal dikelola Admin, bukan di kode)
  points_max: props.comp?.points_max ?? 0,
  id_scoring_preset: props.comp?.id_scoring_preset ?? (null as number | null),
  speed_tiers: props.comp?.speed_tiers ?? 0, // 0 = diisi dari preset default setelah dimuat
})
const rows = ref<{ subject_id: number; count: number }[]>(props.comp?.subjects.map((s) => ({ subject_id: s.subject_id, count: s.count })) ?? [])
// sudah dikerjakan siswa: jenjang, skor, jenis per mapel/Campuran, dan keberadaan mapel lama dikunci; waktu, pengacakan, jumlah soal boleh diubah
const live = !!props.comp?.started
const oldIds = new Set(props.comp?.subjects.map((s) => s.subject_id))
const subjects = ref<Subject[]>([])
interface School { id: number; name: string; education_level: string }
const schools = ref<School[]>([])
const error = ref('')
const saving = ref(false)
const newSubject = ref<string | null>(null)

const available = computed(() => subjects.value.filter((s) => s.education_level === f.value.education_level))
const sum = computed(() => rows.value.reduce((n, r) => n + (Number(r.count) || 0), 0))
const total = computed(() => (rows.value.length ? sum.value : f.value.total_question))
const rowOf = (id: number) => rows.value.find((r) => r.subject_id === id)

async function loadSubjects() {
  subjects.value = await api<Subject[]>('/admin/mapel')
}
// Preset, batas, dan batas teknis semuanya dari server (Admin/backend adalah sumber kebenaran; tidak ada angka skor di sini).
interface Preset { id: number; name: string; points_base: number; points_max: number; speed_tiers: number; is_default: boolean; is_archived: boolean }
const skor = ref<{ formulas: string[]; presets: Preset[]; settings: { active_formula: string; min_points_base: number; max_points_max: number }; limits: { min_sec_per_question: number; min_speed_tiers: number; max_speed_tiers: number } } | null>(null)
const presets = computed(() => (skor.value?.presets ?? []).filter((p) => !p.is_archived || p.id === f.value.id_scoring_preset))
async function loadSkor() {
  skor.value = await api('/admin/skor')
  if (!f.value.points_base && !f.value.points_max) {
    const d = skor.value?.presets.find((p) => p.is_default)
    if (d) pickPreset(d.id)
  }
}
function pickPreset(id: number | null) {
  const p = skor.value?.presets.find((x) => x.id === id)
  f.value.id_scoring_preset = p ? p.id : null
  if (p) [f.value.points_base, f.value.points_max, f.value.speed_tiers] = [p.points_base, p.points_max, p.speed_tiers]
}
// mengubah angka secara manual = Kustom (tanpa preset)
const custom = () => ([f.value.id_scoring_preset, f.value.points_by_difficulty] = [null, false])
const tmode = ref<'detik' | 'bobot'>(props.comp && !props.comp.sec_easy ? 'bobot' : 'detik') // kompetisi lama (sec 0) tetap memakai total waktu x bobot
const SEC_FIELDS = [['k-s-mudah', 'Mudah', 'sec_easy'], ['k-s-sedang', 'Sedang', 'sec_medium'], ['k-s-sulit', 'Sulit', 'sec_hard'], ['k-s-sangat-sulit', 'Sangat sulit', 'sec_very_hard']] as const
const BOBOT_FIELDS = [['k-b-mudah', 'mudah', 'weight_easy'], ['k-b-sedang', 'sedang', 'weight_medium'], ['k-b-sulit', 'sulit', 'weight_hard'], ['k-b-sangat-sulit', 'sangat sulit', 'weight_very_hard']] as const
// Contoh batas waktu per kesulitan untuk pratinjau poin (angka asli dibekukan server per attempt).
const perkiraan = computed(() => {
  if (tmode.value === 'detik') return SEC_FIELDS.map(([, label, key]) => ({ label, detik: Number(f.value[key]) || 0 }))
  const w = BOBOT_FIELDS.map(([, , key]) => Number(f.value[key]))
  const n = rows.value.length ? Math.max(...rows.value.map((r) => Number(r.count) || 0)) : Number(f.value.total_question)
  const sumW = (n * w.reduce((a, b) => a + b, 0)) / w.length
  if (!(sumW > 0) || !(f.value.duration_minutes > 0)) return []
  return BOBOT_FIELDS.map(([, label], i) => ({ label: label[0]!.toUpperCase() + label.slice(1), detik: Math.max(1, Math.round((f.value.duration_minutes * 60 * w[i]!) / sumW)) }))
})
const auth = useAuth()
const guru = auth.user?.role === 'guru' // guru: hanya challenge sekolahnya, jenjang mengikuti sekolah (server memeriksa ulang)
const adv = computed(() => !!auth.user && roleRank[auth.user.role] >= roleRank.admin)
const SKALA = 1000 // poin maksimal yang ditawarkan ke Admin biasa (batas global dibaca server; lebih tinggi hanya lewat pengaturan lanjutan)
// sama dengan isSamePoints di server: dasar 10-100, maksimal = dasar + bonus 50%
function isSama(b: number, m: number) {
  return b >= 10 && b <= 100 && m === b + Math.ceil(b / 2)
}
// 'lain' = kompetisi lama atau skor kustom: kedua pilihan tidak tercentang, nilainya dipertahankan
const mode = ref<'standar' | 'sama' | 'lain'>(!props.comp || props.comp.points_by_difficulty ? 'standar' : isSama(props.comp.points_base, props.comp.points_max) ? 'sama' : 'lain')
const dasarSama = ref(mode.value === 'sama' ? props.comp!.points_base : 10) // Poin Sama: satu poin dasar untuk semua soal
function isiSama() {
  const n = Math.floor(Number(dasarSama.value) || 0)
  ;[f.value.points_base, f.value.points_max, f.value.id_scoring_preset] = [n, n + Math.ceil(n / 2), null]
}
function setMode(m: 'standar' | 'sama') {
  mode.value = m
  f.value.points_by_difficulty = m === 'standar'
  if (m === 'sama') isiSama()
  else {
    const d = skor.value?.presets.find((p) => p.is_default)
    if (d) pickPreset(d.id)
    if (f.value.points_max !== SKALA) [f.value.points_max, f.value.id_scoring_preset] = [SKALA, null]
  }
}
// Poin standar = rumus & waktu standar; tak dicentang (admin pusat) membuka waktu per soal dan skor kustom di Pengaturan lanjutan.
const standar = ref(!props.comp || (mode.value === 'standar' && tmode.value === 'detik' && f.value.sec_easy === 20 && f.value.sec_medium === 30 && f.value.sec_hard === 45 && f.value.sec_very_hard === 60))
function setStandar() {
  if (!standar.value) return
  setMode('standar')
  tmode.value = 'detik'
  ;[f.value.sec_easy, f.value.sec_medium, f.value.sec_hard, f.value.sec_very_hard] = [20, 30, 45, 60]
}
async function loadSchools() {
  schools.value = await api<School[]>('/admin/sekolah')
  const own = guru ? schools.value[0] : undefined // untuk guru, daftar dari server hanya berisi sekolahnya
  if (own) Object.assign(f.value, { education_level: own.education_level, school_ids: [own.id], all_schools: false })
}
// Dibuka bertahap: bagian atas tampil saat diketuk, sisanya sesudah frame pertama (anggaran 5 ms per ketukan).
const siap = ref(false)
onMounted(async () => {
  requestAnimationFrame(() => requestAnimationFrame(() => (siap.value = true)))
  try {
    await Promise.all([loadSubjects(), loadSkor(), loadSchools()])
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Data form gagal dimuat. Tutup lalu buka lagi.'
  }
})

function toggleMapel(id: number) {
  const i = rows.value.findIndex((r) => r.subject_id === id)
  if (i >= 0) rows.value.splice(i, 1)
  else rows.value.push({ subject_id: id, count: 10 })
}

async function createSubject() {
  const name = (newSubject.value ?? '').trim()
  if (!name) return
  try {
    const s = await api<Subject>('/admin/mapel', 'POST', { name, education_level: f.value.education_level })
    await loadSubjects()
    rows.value.push({ subject_id: s.id, count: 10 })
    newSubject.value = null
    toast('Mapel ditambahkan')
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  }
}

// Semua langkah tetap terpasang (v-show) supaya isiannya tidak hilang. Isian di langkah tersembunyi tidak bisa memunculkan
// gelembung peringatan browser, jadi form memakai novalidate: lompat dulu ke langkahnya, baru laporkan.
const LANGKAH = ['Info', 'Peserta', 'Mapel', 'Aturan', 'Periksa']
const AKHIR = LANGKAH.length - 1
const langkah = ref(0)
const terjauh = ref(props.comp ? AKHIR : 0) // saat mengubah, semua langkah bisa langsung dibuka
const lembar = ref<HTMLFormElement>()
const yangSalah = (di: Element) => [...di.querySelectorAll<HTMLInputElement>('input, select, textarea')].find((e) => !e.checkValidity())
async function tampilkan(i: number) {
  langkah.value = i
  terjauh.value = Math.max(terjauh.value, i)
  await nextTick()
  lembar.value?.scrollTo({ top: 0 })
}
async function tunjukkan(el: HTMLInputElement) {
  await tampilkan(Number(el.closest<HTMLElement>('[data-langkah]')!.dataset.langkah))
  el.reportValidity()
}
function pindah(i: number) {
  if (i > langkah.value) {
    for (let n = langkah.value; n < i; n++) {
      const panel = lembar.value?.querySelector(`[data-langkah="${n}"]`)
      const salah = panel && yangSalah(panel)
      if (salah) return void tunjukkan(salah)
    }
    if (!siap.value) return // langkah 2-5 baru dipasang sesudah frame pertama
  }
  error.value = ''
  tampilkan(i)
}
// Saat membuat, tombol Simpan baru ada di langkah terakhir, jadi Enter di langkah sebelumnya tidak menyimpan.
function kirim() {
  const salah = yangSalah(lembar.value!)
  if (salah) return void tunjukkan(salah)
  save()
}
// Dihitung hanya saat langkah Periksa tampil, supaya mencentang sekolah tidak merender ulang seluruh form.
function ringkasan(): [string, string][] {
  const v = f.value
  const pilih = schools.value.filter((s) => v.school_ids.includes(s.id))
  const poin = standar.value ? 'Pengaturan standar' : mode.value === 'sama' ? `Poin sama, dasar ${v.points_base}` : v.points_by_difficulty ? 'Poin standar, waktu diatur sendiri' : `Kustom ${v.points_base} sampai ${v.points_max}`
  const acak = [v.shuffle_questions && 'urutan soal', v.shuffle_options && 'pilihan A-D'].filter(Boolean).join(' dan ')
  return [
    ['Nama', v.name || '(belum diisi)'],
    ['Model soal', v.exam_mode === 'tka' ? `TKA, ${v.duration_minutes} menit per mapel` : 'Game'],
    ['Jenjang', v.education_level],
    ['Jadwal', `${v.start_date} sampai ${v.end_date}`],
    ['Sekolah peserta', v.all_schools ? `Semua sekolah ${v.education_level}` : pilih.length === 1 ? pilih[0]!.name : pilih.length ? `${pilih.length} sekolah` : 'Belum dipilih'],
    ['Mapel', rows.value.map((r) => `${subjects.value.find((x) => x.id === r.subject_id)?.name} (${r.count})`).join(', ') || 'Belum dipilih'],
    ['Jumlah soal', String(total.value)],
    ['Acak', acak || 'Tidak diacak'],
    ['Campur soal', v.mix ? 'Ya, satu kuis dari semua mapel' : 'Tidak'],
    ...(v.exam_mode === 'quiz' ? [['Poin', poin] as [string, string]] : []),
  ]
}

async function save() {
  error.value = ''
  if (live && !(await confirmDialog('Sudah ada siswa yang mengerjakan. Perubahan waktu, pengacakan, atau jumlah soal hanya berlaku untuk pengerjaan baru, jadi peringkat bisa mencampur aturan lama dan baru. Simpan?', 'Simpan'))) return
  saving.value = true
  try {
    const body = { ...f.value, ...(f.value.all_schools && { school_ids: [] }), ...((tmode.value === 'bobot' || f.value.exam_mode === 'tka') && { sec_easy: 0, sec_medium: 0, sec_hard: 0, sec_very_hard: 0 }), total_question: total.value, subjects: rows.value.map((r) => ({ subject_id: r.subject_id, count: Number(r.count) })) }
    const r = props.comp ? await api<{ id: number }>(`/admin/kompetisi/${props.comp.id}`, 'PATCH', body) : await api<{ id: number }>('/admin/kompetisi', 'POST', body)
    toast(live ? 'Pengaturan disimpan. Mapel yang baru ditambahkan masih Off: nyalakan saklarnya agar tampil untuk siswa' : 'Pengaturan disimpan')
    if (f.value.mix && !props.comp?.mix) {
      // Campuran baru: 3 sesi otomatis di tanggal mulai, bisa diedit di kartu Sesi. Gagal di sini tidak membatalkan pengaturan.
      await api(`/admin/kompetisi/${r.id}/sesi`, 'PUT', { auto: true }).catch((e) => toast(e instanceof Error ? e.message : '3 sesi otomatis gagal dibuat', 'error'))
    }
    emit('saved', r.id)
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (!props.comp || !(await confirmDialog(`Hapus kompetisi "${props.comp.name}" beserta semua soalnya?`, 'Hapus'))) return
  try {
    await api(`/admin/kompetisi/${props.comp.id}`, 'DELETE')
    toast('Kompetisi dihapus')
    emit('deleted')
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  }
}

const input = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="emit('close')">
    <form ref="lembar" novalidate class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white px-5 pt-5 md:rounded-3xl" role="dialog" aria-label="Pengaturan kompetisi" @submit.prevent="kirim">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-xl font-semibold">{{ comp ? 'Pengaturan' : 'Buat' }} {{ f.kind }}</h2>
        <button type="button" class="h-11 w-11 shrink-0 rounded-full text-2xl leading-none text-muted" aria-label="Tutup" @click="emit('close')">×</button>
      </div>

      <ol class="mt-2 flex" aria-label="Langkah">
        <li v-for="(nama, i) in LANGKAH" :key="nama" class="relative flex-1">
          <span v-if="i" class="absolute top-4 right-[calc(50%+1rem)] left-[calc(-50%+1rem)] h-0.5" :class="i <= langkah ? 'bg-brand' : 'bg-line'" aria-hidden="true" />
          <button type="button" class="relative flex w-full flex-col items-center gap-1 disabled:cursor-default" :disabled="i > terjauh" :aria-current="i === langkah ? 'step' : undefined" :aria-label="`Langkah ${i + 1}: ${nama}`" @click="pindah(i)">
            <span class="flex h-8 w-8 items-center justify-center rounded-full border-2 text-sm font-semibold" :class="i === langkah ? 'border-brand bg-brand text-white' : i < langkah ? 'border-brand bg-white text-brand' : 'border-line bg-white text-muted'">{{ i + 1 }}</span>
            <span class="text-xs" :class="i === langkah ? 'font-semibold text-ink' : 'text-muted'">{{ nama }}</span>
          </button>
        </li>
      </ol>

      <p v-if="live" class="mt-4 rounded-2xl bg-cream p-3 text-sm text-muted">Sudah ada siswa yang mengerjakan: jenjang, skor, Campur soal, dan mapel yang ada tidak bisa diganti atau dihapus. Waktu (hapus centang Pengaturan standar), pengacakan, dan jumlah soal masih bisa diubah; berlaku untuk pengerjaan baru. Mapel tambahan mulai dalam keadaan Off.</p>

      <div v-show="langkah === 0" data-langkah="0">
      <label for="k-nama" class="mt-4 block font-medium">Nama kompetisi</label>
      <input id="k-nama" v-model="f.name" required maxlength="150" :class="input" />

      <p class="mt-3 font-medium">Model soal</p>
      <div class="mt-1 grid grid-cols-2 gap-1 rounded-full bg-canvas p-1" role="radiogroup" aria-label="Model soal">
        <button v-for="[k, label] in ([['quiz', 'Game'], ['tka', 'TKA']] as const)" :key="k" type="button" role="radio" :aria-checked="f.exam_mode === k" :disabled="live"
          class="h-11 rounded-full text-sm font-medium disabled:opacity-60" :class="f.exam_mode === k ? 'bg-brand text-white' : 'text-muted'" @click="f.exam_mode = k">{{ label }}</button>
      </div>
      <p class="mt-1 text-sm text-muted">{{ f.exam_mode === 'tka' ? 'Satu durasi per mapel. Siswa bebas pindah soal dan mengganti jawaban sampai dikirim. Nilai sementara 0-100 dari jumlah benar (IRT menyusul).' : 'Timer per soal, jawaban terkunci saat lanjut, ada bonus kecepatan.' }}</p>
      <template v-if="f.exam_mode === 'tka'">
        <label for="k-durasi" class="mt-3 block font-medium">Durasi per mapel (menit)</label>
        <input id="k-durasi" v-model.number="f.duration_minutes" type="number" inputmode="numeric" min="1" max="300" required :class="input" />
      </template>

      <div class="mt-3 grid grid-cols-2 gap-3">
        <div class="col-span-2">
          <label for="k-jenjang" class="block font-medium">Jenjang</label>
          <select id="k-jenjang" v-model="f.education_level" :disabled="live || guru" :class="input" @change="[(rows = []), (f.school_ids = [])]">
            <option v-for="l in ['SD', 'SMP', 'SMA', 'SMK']" :key="l">{{ l }}</option>
          </select>
        </div>
        <div>
          <label for="k-mulai" class="block font-medium">Mulai</label>
          <input id="k-mulai" v-model="f.start_date" type="date" required :class="input" />
        </div>
        <div>
          <label for="k-selesai" class="block font-medium">Selesai</label>
          <input id="k-selesai" v-model="f.end_date" type="date" required :class="input" />
        </div>
        <p class="col-span-2 text-sm text-muted">Siswa hanya bisa mulai mengerjakan dari tanggal Mulai sampai Selesai (WIB).</p>
      </div>
      </div>

      <template v-if="siap">
      <div v-show="langkah === 1" data-langkah="1">
      <SekolahPeserta :form="f" :schools="schools" :guru="guru" :wilayah="auth.isRegional" />
      </div>

      <div v-show="langkah === 2" data-langkah="2">
      <h3 class="mt-5 font-semibold">Mata pelajaran dan jumlah soal</h3>
      <p class="text-sm text-muted">Ketuk mapel yang dipakai, lalu isi jumlah soal tiap mapel. Jumlah soal total otomatis mengikuti.</p>
      <div class="mt-2 flex flex-wrap gap-2" role="group" aria-label="Pilih mapel">
        <button
          v-for="s in available"
          :key="s.id"
          type="button"
          :aria-pressed="!!rowOf(s.id)"
          :disabled="live && oldIds.has(s.id)"
          class="h-11 rounded-full border px-4 text-sm font-medium disabled:opacity-60"
          :class="rowOf(s.id) ? 'border-brand bg-brand text-white' : 'border-line bg-white text-ink'"
          @click="toggleMapel(s.id)"
        >{{ rowOf(s.id) ? '✓ ' : '' }}{{ s.name }}{{ s.owner === 'pusat' ? '' : s.owner === 'branch' ? ' · branch' : ' · cluster' }}</button>
      </div>
      <div v-if="rows.length" class="mt-3 grid grid-cols-2 gap-x-3 gap-y-2">
        <div v-for="r in rows" :key="r.subject_id">
          <label :for="`k-n-${r.subject_id}`" class="block truncate text-sm font-medium">{{ subjects.find((x) => x.id === r.subject_id)?.name }}</label>
          <input :id="`k-n-${r.subject_id}`" v-model.number="r.count" type="number" inputmode="numeric" min="1" max="200" aria-label="Jumlah soal" class="h-11 w-full rounded-full border border-line bg-white px-3 text-center text-base" />
        </div>
      </div>
      <p v-if="!available.length" class="mt-2 text-sm text-muted">Belum ada mapel untuk jenjang ini.</p>
      <div class="mt-2 flex flex-wrap gap-2">
        <button v-if="!guru" type="button" class="h-11 rounded-full px-4 font-medium text-brand" @click="newSubject = ''">Mapel belum ada? Buat baru{{ auth.isRegional ? ' (hanya untuk wilayah Anda)' : '' }}</button>
      </div>
      <div v-if="newSubject !== null" class="mt-2 flex gap-2">
        <input v-model="newSubject" aria-label="Nama mapel baru" placeholder="Nama mapel baru" maxlength="100" class="h-12 min-w-0 flex-1 rounded-full border border-line bg-white px-4 text-base" @keydown.enter.prevent="createSubject" />
        <button type="button" class="h-12 rounded-full bg-brand px-5 font-semibold text-white" @click="createSubject">Tambah</button>
      </div>

      <div v-if="rows.length" class="mt-3 rounded-2xl bg-canvas p-3 text-sm">Jumlah soal total: <b class="tabular-nums">{{ total }}</b></div>
      <div v-else>
        <label for="k-total" class="mt-3 block font-medium">Jumlah soal total</label>
        <input id="k-total" v-model.number="f.total_question" type="number" min="1" max="200" required :class="input" />
      </div>
      </div>

      <div v-show="langkah === 3" data-langkah="3">
      <h3 class="mt-5 font-semibold">Pengacakan</h3>
      <label class="mt-1 flex min-h-11 items-center gap-3"><input v-model="f.shuffle_questions" type="checkbox" class="h-5 w-5 accent-brand" /> Acak urutan soal (tiap siswa berbeda)</label>
      <label class="flex min-h-11 items-center gap-3"><input v-model="f.shuffle_options" type="checkbox" class="h-5 w-5 accent-brand" /> Acak urutan pilihan A-D</label>
      <label class="flex min-h-11 items-center gap-3"><input v-model="f.mix" type="checkbox" :disabled="comp?.started" class="h-5 w-5 accent-brand" /> Campur soal (satu kuis dari semua mapel)</label>

      <template v-if="f.exam_mode === 'quiz'">
      <h3 class="mt-5 font-semibold">Poin</h3>
      <label class="mt-1 flex min-h-11 items-start gap-3"><input v-model="standar" type="checkbox" :disabled="!skor || (live && !standar)" class="mt-1 h-5 w-5 accent-brand" @change="setStandar" /> <span><b>Pengaturan standar</b><br /><span class="text-sm text-muted">Poin 10/15/20/25 menurut kesulitan + bonus kecepatan; waktu per soal 20/30/45/60 detik.</span></span></label>
      <details v-if="!standar" open class="mt-5 rounded-2xl border border-line p-3">
      <summary class="cursor-pointer font-semibold">Pengaturan lanjutan</summary>
      <h3 class="mt-5 font-semibold">Waktu per soal</h3>
      <div class="mt-2 grid grid-cols-2 gap-1 rounded-full bg-canvas p-1" role="radiogroup" aria-label="Cara mengatur waktu">
        <button v-for="[k, label] in ([['detik', 'Detik per soal'], ['bobot', 'Total waktu + bobot']] as const)" :key="k" type="button" role="radio" :aria-checked="tmode === k"
          class="h-11 rounded-full text-sm font-medium disabled:opacity-60" :class="tmode === k ? 'bg-brand text-white' : 'text-muted'" @click="tmode = k">{{ label }}</button>
      </div>
      <template v-if="tmode === 'detik'">
        <p class="mt-2 text-sm text-muted">Isi berapa detik tiap soal menurut tingkat kesulitannya. Waktu total dihitung otomatis.</p>
        <div class="mt-2 grid grid-cols-2 gap-3 md:grid-cols-4">
          <div v-for="[id, label, key] in SEC_FIELDS" :key="id">
            <label :for="id" class="block text-sm font-medium">{{ label }} (detik)</label>
            <input :id="id" v-model.number="f[key]" type="number" inputmode="numeric" min="10" max="600" required :class="input" />
          </div>
        </div>
      </template>
      <template v-else>
        <p class="mt-2 text-sm text-muted">Waktu per soal = waktu total dibagi menurut bobot kesulitan (bobot lebih besar = jatah lebih lama).</p>
        <label for="k-menit" class="mt-2 block text-sm font-medium">Waktu total (menit)</label>
        <input id="k-menit" v-model.number="f.duration_minutes" type="number" min="1" max="300" required :class="input" />
        <div class="mt-2 grid grid-cols-2 gap-3 md:grid-cols-4">
          <div v-for="[id, label, key] in BOBOT_FIELDS" :key="id">
            <label :for="id" class="block text-sm font-medium">Bobot {{ label }}</label>
            <input :id="id" v-model.number="f[key]" type="number" min="1" max="10" required :class="input" />
          </div>
        </div>
      </template>

      <h3 class="mt-5 font-semibold">Cara hitung poin</h3>
      <div class="mt-2 space-y-2" role="radiogroup" aria-label="Cara hitung poin">
        <label class="flex min-h-11 items-start gap-3 rounded-2xl border border-line p-3" :class="mode === 'standar' && 'border-brand'">
          <input type="radio" name="k-mode" class="mt-1 h-5 w-5 accent-brand" :checked="mode === 'standar'" :disabled="live || !skor" @change="setMode('standar')" />
          <span><b>Poin Standar</b> (disarankan)<br /><span class="text-sm text-muted">Semakin sulit soal, semakin besar poin dasarnya.<br />10 · 15 · 20 · 25 poin + bonus kecepatan</span></span>
        </label>
        <label class="flex min-h-11 items-start gap-3 rounded-2xl border border-line p-3" :class="mode === 'sama' && 'border-brand'">
          <input type="radio" name="k-mode" class="mt-1 h-5 w-5 accent-brand" :checked="mode === 'sama'" :disabled="live || !skor" @change="setMode('sama')" />
          <span><b>Poin Sama</b><br /><span class="text-sm text-muted">Semua soal punya poin dasar yang sama, apa pun tingkat kesulitannya.</span></span>
        </label>
      </div>
      <div v-if="mode === 'sama'" class="mt-2">
        <label for="k-sama" class="block text-sm font-medium">Poin dasar semua soal (10-100)</label>
        <input id="k-sama" v-model.number="dasarSama" type="number" inputmode="numeric" min="10" max="100" step="1" required :disabled="live" :class="input" @input="isiSama" />
        <p class="mt-2 rounded-2xl bg-canvas p-3 text-sm">Setiap jawaban benar: <b>{{ f.points_base }}</b> poin, paling banyak <b>{{ f.points_max }}</b> dengan bonus kecepatan. Salah atau tidak dijawab = 0.</p>
      </div>
      <p v-else-if="f.points_by_difficulty" class="mt-2 rounded-2xl bg-canvas p-3 text-sm">Paling banyak per soal dengan bonus: Mudah <b>15</b>, Sedang <b>23</b>, Sulit <b>30</b>, Sangat Sulit <b>38</b>. Salah atau tidak dijawab = 0.</p>
      <p v-else-if="f.points_max > 0" class="mt-2 rounded-2xl bg-canvas p-3 text-sm">Contoh: benar dengan cepat = sampai <b>{{ f.points_max }}</b> poin, di tengah waktu sekitar <b>{{ (Number(f.points_base) || 0) + Math.floor(((Number(f.points_max) || 0) - (Number(f.points_base) || 0)) / 2) }}</b>, hampir habis <b>{{ f.points_base }}</b>. Salah atau tidak dijawab = 0.</p>

      <template v-if="adv">
      <h3 class="mt-5 font-semibold">Skor kustom (admin pusat)</h3>
      <p class="text-sm text-muted">Poin tiap jawaban benar = poin dasar + bonus kecepatan (maks = poin maksimal − poin dasar). Salah atau tidak dijawab = 0.</p>
      <label for="k-preset" class="mt-2 block text-sm font-medium">Preset</label>
      <select id="k-preset" :value="f.id_scoring_preset ?? ''" :disabled="live || !skor" :class="input" @change="pickPreset(($event.target as HTMLSelectElement).value ? Number(($event.target as HTMLSelectElement).value) : null); f.points_by_difficulty = false; mode = 'lain'">
        <option value="">Kustom</option>
        <option v-for="p in presets" :key="p.id" :value="p.id">{{ p.name }} ({{ p.points_base }}/{{ p.points_max }})</option>
      </select>
      <div class="mt-2 grid grid-cols-2 gap-3">
        <div>
          <label for="k-pb" class="block text-sm font-medium">Poin dasar</label>
          <input id="k-pb" v-model.number="f.points_base" type="number" inputmode="numeric" :min="mode === 'sama' ? 10 : skor?.settings.min_points_base" required :disabled="live" :class="input" @input="custom" />
        </div>
        <div>
          <label for="k-pm" class="block text-sm font-medium">Poin maksimal</label>
          <input id="k-pm" v-model.number="f.points_max" type="number" inputmode="numeric" :max="skor?.settings.max_points_max" required :disabled="live" :class="input" @input="custom" />
        </div>
      </div>
      <div v-if="skor" class="mt-2">
        <label for="k-tier" class="block text-sm font-medium">Jumlah tingkat kecepatan ({{ skor.limits.min_speed_tiers }}-{{ skor.limits.max_speed_tiers }})</label>
        <input id="k-tier" v-model.number="f.speed_tiers" type="number" inputmode="numeric" :min="skor.limits.min_speed_tiers" :max="skor.limits.max_speed_tiers" required :disabled="live" :class="input" @input="custom" />
        <p class="mt-1 text-sm text-muted">Dipakai rumus bertingkat (tiered-v1): waktu tiap soal dibagi sejumlah tingkat, poin turun satu tingkat tiap tingkat berlalu.<template v-if="skor.settings.active_formula !== 'tiered-v1'"> Rumus aktif saat ini {{ skor.settings.active_formula }}, jadi angka ini belum dipakai.</template></p>
        <SkorPratinjau v-if="skor.formulas.includes('tiered-v1')" :base="f.points_base" :max="f.points_max" :tiers="f.speed_tiers" :batas-awal="perkiraan[1]?.detik ?? 60" :perkiraan="perkiraan" />
      </div>
      <p v-if="skor && skor.settings.active_formula !== 'tiered-v1'" class="mt-1 text-sm text-muted">
        Bonus kecepatan maks {{ (Number(f.points_max) || 0) - (Number(f.points_base) || 0) }} · batas {{ skor.settings.min_points_base }} sampai {{ skor.settings.max_points_max }}.
        Contoh: instan {{ f.points_max }}, di tengah waktu sekitar {{ (Number(f.points_base) || 0) + Math.floor(((Number(f.points_max) || 0) - (Number(f.points_base) || 0)) / 2) }}, waktu habis {{ f.points_base }}.
      </p>
      </template>
      </details>
      </template>
      </div>

      <div v-if="langkah === AKHIR" :data-langkah="AKHIR">
        <h3 class="mt-5 font-semibold">Periksa sebelum disimpan</h3>
        <dl class="mt-2 divide-y divide-line rounded-2xl border border-line px-3">
          <div v-for="[label, isi] in ringkasan()" :key="label" class="flex justify-between gap-3 py-2 text-sm">
            <dt class="shrink-0 text-muted">{{ label }}</dt>
            <dd class="min-w-0 text-right font-medium break-words">{{ isi }}</dd>
          </div>
        </dl>
        <button v-if="comp && !live" type="button" class="mt-3 h-11 w-full font-medium text-danger" @click="remove">Hapus kompetisi ini</button>
      </div>
      </template>

      <!-- menempel di bawah supaya tombol selalu terjangkau; :key mencegah tombol "Lanjut" berubah menjadi submit saat diketuk -->
      <div class="sticky bottom-0 -mx-5 mt-5 border-t border-line bg-white px-5 py-3">
        <p v-if="error" role="alert" class="mb-2 text-sm text-danger">{{ error }}</p>
        <div class="flex gap-2">
          <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="langkah ? pindah(langkah - 1) : emit('close')">{{ langkah ? 'Kembali' : 'Batal' }}</button>
          <button v-if="langkah < AKHIR" key="lanjut" type="button" class="h-12 flex-1 rounded-full font-semibold" :class="comp ? 'border border-brand text-brand' : 'bg-brand text-white hover:bg-brand-dark'" @click="pindah(langkah + 1)">Lanjut</button>
          <button v-if="comp || langkah === AKHIR" key="simpan" type="submit" :disabled="saving" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ saving ? 'Menyimpan...' : 'Simpan' }}</button>
        </div>
      </div>
    </form>
  </div>
</template>
