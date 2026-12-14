<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import { rich } from '@/utils/rich'
import KompetisiForm, { type Competition } from '@/components/KompetisiForm.vue'
import QuestionEditor, { type Passage, type Question } from '@/components/QuestionEditor.vue'
import PdfUpload from '@/components/PdfUpload.vue'
import ExamPreview from '@/components/ExamPreview.vue'
import KompetisiBagikan from '@/components/KompetisiBagikan.vue'
import PeringkatAdmin from '@/components/PeringkatAdmin.vue'
import SesiMapel from '@/components/SesiMapel.vue'

interface Comp extends Competition {
  status: string
  questions: number
  published: number
  drafts: number
  flagged: number
  locked: boolean
}
interface Batch {
  id: number
  filename: string
  total: number
  count: number
}

const auth = useAuth()
const route = useRoute()
const router = useRouter()
const id = Number(route.params.id)
const comp = ref<Comp | null>(null)
const qs = ref<Question[]>([])
const passages = ref<Passage[]>([])
const batches = ref<Batch[]>([])
const levelSubjects = ref<{ subject_id: number; name: string }[]>([])
const error = ref('')
const loading = ref(true)
// Guru pada kompetisi yang diikuti sekolahnya: hanya jadwal, status, dan hasil siswanya (server menolak soal/kunci).
const pantau = computed(() => !!comp.value?.view_only)
const filter = ref<'all' | 'check'>('all')
const subjectFilter = ref(0)
const modal = ref<null | 'settings' | 'upload' | 'preview' | { edit?: Question }>(null)
const rumus = ref('') // rumus skor aktif (pengaturan global); percobaan yang sudah dimulai tetap memakai rumus saat dimulai

const flagText: Record<string, string> = {
  opsi_kurang: 'Pilihan kurang dari 4',
  tanpa_kunci: 'Tanpa kunci jawaban',
  kunci_tidak_cocok: 'Kunci tidak cocok',
  soal_kosong: 'Soal kosong',
  rumus: 'Cek rumus',
  perlu_gambar: 'Perlu gambar (belum diunggah)',
}
// tabel Benar/Salah tanpa kunci tidak boleh tampak seperti "semua Salah"
const kunciTeks = (q: Question) =>
  q.type === 'statements'
    ? q.flags.includes('tanpa_kunci') ? '-' : q.options.map((o, n) => `${n + 1} ${o.is_correct ? 'Benar' : 'Salah'}`).join(', ')
    : q.options.filter((o) => o.is_correct).map((o) => o.label).join(', ') || '-'
// status dari server: published = lengkap, draft = belum lengkap (Publish ditolak sampai diperbaiki atau dihapus)
// draf bergambar yang masih bertanda perlu_gambar = gambar hasil potong otomatis yang belum diperiksa
const shownFlags = (q: Question) => q.flags.filter((f) => f !== 'perlu_gambar' || !q.has_image || q.status === 'draft')
// soal hanya bisa diubah saat Draf; sesudah ada siswa yang mengerjakan, hanya yang belum lengkap (server memeriksa ulang)
const editable = computed(() => comp.value?.status === 'draft')
const canEdit = (q: Question) => editable.value && (!comp.value?.started || q.status === 'draft')
const passageTitle = (pid: number | null) => passages.value.find((p) => p.id === pid)?.title || 'Bacaan'
const subjectsForEditor = computed(() => (comp.value?.subjects.length ? comp.value.subjects.map((s) => ({ subject_id: s.subject_id, name: s.name })) : levelSubjects.value))

const counts = computed(() => ({
  all: qs.value.length,
  check: qs.value.filter((q) => q.status === 'draft').length,
  published: qs.value.filter((q) => q.status === 'published').length,
}))
const shown = computed(() =>
  qs.value
    .map((q, i) => ({ q, no: i + 1 }))
    .filter(({ q }) => (subjectFilter.value ? q.subject_id === subjectFilter.value : true))
    .filter(({ q }) => filter.value === 'all' || q.status === 'draft'),
)
const readiness = computed(() =>
  (comp.value?.subjects ?? []).map((s) => ({
    ...s,
    published: qs.value.filter((q) => q.subject_id === s.subject_id && q.status === 'published').length,
    incomplete: qs.value.filter((q) => q.subject_id === s.subject_id && q.status === 'draft').length,
  })),
)
const previewMapel = computed(() =>
  subjectsForEditor.value
    .map((s) => ({ ...s, n: qs.value.filter((q) => q.subject_id === s.subject_id && q.status === 'published').length }))
    .filter((s) => s.n > 0),
)
const step1 = computed(() => !!comp.value?.subjects.length)
const step2 = computed(() => qs.value.length > 0)
// langkah yang sedang dikerjakan = langkah pertama yang belum selesai
const current = computed(() => (!step1.value ? 1 : !step2.value ? 2 : 3))

async function guard<T>(fn: () => Promise<T>): Promise<T | undefined> {
  error.value = ''
  try {
    return await fn()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
      toast(error.value, 'error')
    }
  }
}

async function load() {
  const list = await guard(() => api<Comp[]>('/admin/kompetisi'))
  if (list) comp.value = list.find((c) => c.id === id) ?? null
  // tidak ada di daftar (mis. bukan milik sekolah guru): jangan minta soalnya
  if (list && (!comp.value || pantau.value)) {
    loading.value = false
    return
  }
  const d = await guard(() => api<{ questions: Question[]; passages: Passage[]; batches: Batch[] }>(`/admin/kompetisi/${id}/soal`))
  if (d) {
    qs.value = d.questions
    passages.value = d.passages
    batches.value = d.batches
  }
  if (comp.value && !comp.value.subjects.length) {
    const all = await guard(() => api<{ id: number; name: string; education_level: string }[]>('/admin/mapel'))
    levelSubjects.value = (all ?? []).filter((s) => s.education_level === comp.value!.education_level).map((s) => ({ subject_id: s.id, name: s.name }))
  }
  rumus.value = (await api<{ settings: { active_formula: string } }>('/admin/skor').catch(() => null))?.settings.active_formula ?? ''
  loading.value = false
}

const statusNama: Record<string, string> = { draft: 'Draf', active: 'Berlangsung', finished: 'Selesai' }

async function setStatus(status: string) {
  if (!comp.value || comp.value.status === status) return
  const nama = statusNama[status]
  const akibat =
    status === 'active'
      ? `Siswa peserta bisa mengerjakan dari ${comp.value.start_date} sampai ${comp.value.end_date} (WIB). Setelah dipublish, soal dan pengaturan hanya bisa diubah dalam mode Draf.`
      : status === 'draft'
        ? 'Kompetisi disembunyikan dari siswa dan siswa yang memuat ulang ujiannya tidak bisa melanjutkan.'
        : 'Siswa tidak bisa mulai atau melanjutkan ujian lagi; hasil yang sudah ada tetap tersimpan.'
  const siswa = comp.value.locked ? ' Sudah ada siswa yang mengerjakan.' : ''
  if (!(await confirmDialog(`Ubah status ke "${nama}"? ${akibat}${siswa}`, comp.value.status === 'draft' ? 'Publish' : 'Ya, lanjutkan'))) return
  await guard(() => api(`/admin/kompetisi/${id}/status`, 'PATCH', { status }))
  if (!error.value) {
    comp.value.status = status
    toast(`Status kompetisi sekarang: ${nama}`)
  }
}

async function toggleMapel(s: { subject_id: number; active: boolean }) {
  const aktif = !s.active
  await guard(() => api(`/admin/kompetisi/${id}/mapel/${s.subject_id}`, 'PATCH', { active: aktif }))
  const asli = comp.value?.subjects.find((x) => x.subject_id === s.subject_id)
  if (!error.value && asli) {
    asli.active = aktif
    toast(`${asli.name}: ${aktif ? 'On, tampil untuk siswa' : 'Off, disembunyikan dari siswa'}`)
  }
}

async function reload() {
  modal.value = null
  await load()
}

async function uploaded() {
  filter.value = 'all'
  await reload()
}

async function remove(q: Question, no: number) {
  if (!(await confirmDialog(`Hapus soal nomor ${no}?`, 'Hapus'))) return
  if (await guard(() => api(`/admin/soal/${q.id}`, 'DELETE')).then(() => !error.value)) toast('Soal dihapus')
  await load()
}

async function undo(b: Batch) {
  const yang = comp.value?.started ? 'Soal yang belum lengkap dari unggahan ini' : `${b.count} soal dari unggahan ini`
  if (!(await confirmDialog(`Batalkan unggahan ${b.filename}? ${yang} akan dihapus.`, 'Batalkan'))) return
  if (await guard(() => api(`/admin/impor/${b.id}`, 'DELETE')).then(() => !error.value)) toast('Unggahan dibatalkan')
  await load()
}

onMounted(load)
</script>

<template>
  <RouterLink :to="{ name: 'soal' }" class="inline-flex h-11 items-center font-medium text-brand">← Semua kompetisi</RouterLink>
  <p v-if="loading" class="text-muted">Memuat...</p>
  <p v-else-if="!comp" role="alert" class="rounded-3xl bg-white p-4 text-danger">{{ error || 'Kompetisi tidak ditemukan.' }}</p>

  <template v-else-if="pantau">
    <h1 class="text-2xl leading-tight font-semibold tracking-tight md:text-3xl">{{ comp.name }}</h1>
    <p class="mt-1 text-sm text-muted">{{ comp.education_level }} · {{ comp.start_date }} s/d {{ comp.end_date }} (WIB)</p>
    <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Status kompetisi">
      <h2 class="font-semibold">Status kompetisi</h2>
      <p class="mt-1 text-sm">Status sekarang: <b :class="comp.status === 'active' ? 'text-ok' : ''">{{ statusNama[comp.status] }}</b></p>
      <p class="mt-2 text-sm text-muted">Kompetisi ini dikelola admin. Siswa sekolah Anda melihatnya langsung di aplikasi, tanpa kode.</p>
    </section>
    <PeringkatAdmin :comp-id="id" />
  </template>

  <template v-else>
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <h1 class="text-2xl leading-tight font-semibold tracking-tight md:text-3xl">{{ comp.name }}</h1>
        <p class="mt-1 text-sm text-muted">
          {{ comp.education_level }} · {{ comp.duration_minutes }} menit · {{ comp.total_question }} soal · {{ comp.start_date }} s/d {{ comp.end_date }}<br />
          Acak: soal {{ comp.shuffle_questions ? 'ya' : 'tidak' }}, pilihan {{ comp.shuffle_options ? 'ya' : 'tidak' }}<br />
          Skor: {{ comp.points_by_difficulty ? 'Poin Standar 10 / 15 / 20 / 25 menurut kesulitan + bonus kecepatan sampai 50%' : rumus === 'tiered-v1' ? `bertingkat ${comp.speed_tiers} tingkat kecepatan, benar = ${comp.points_max} turun sampai ${comp.points_base}/soal; lewat batas waktu = 0` : rumus === 'linear-v1' ? `dasar ${comp.points_base} + bonus kecepatan maks ${comp.points_max - comp.points_base} = maks ${comp.points_max}/soal` : `maks ${comp.points_max}/soal` }} · {{ comp.sec_easy ? `waktu per soal mudah ${comp.sec_easy} / sedang ${comp.sec_medium} / sulit ${comp.sec_hard} / sangat sulit ${comp.sec_very_hard} detik` : `bobot waktu mudah ${comp.weight_easy} / sedang ${comp.weight_medium} / sulit ${comp.weight_hard} / sangat sulit ${comp.weight_very_hard}` }} · {{ comp.mix ? "Campuran" : "Per mapel" }}
        </p>
      </div>
      <button class="h-11 rounded-full border border-line bg-white px-5 font-medium disabled:opacity-40" :disabled="!editable" @click="modal = 'settings'">Pengaturan</button>
    </div>

    <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Status kompetisi">
      <h2 class="font-semibold">Status kompetisi</h2>
      <p class="mt-1 text-sm">Status sekarang: <b :class="comp.status === 'active' ? 'text-ok' : ''">{{ statusNama[comp.status] }}</b></p>
      <button v-if="comp.status === 'draft'" type="button" class="mt-3 h-12 w-full rounded-full bg-brand font-semibold text-white" @click="setStatus('active')">Publish kompetisi</button>
      <template v-else-if="comp.status === 'active'">
        <button type="button" class="mt-3 h-12 w-full rounded-full bg-ok font-semibold text-white" @click="setStatus('finished')">Selesaikan kompetisi</button>
        <button type="button" class="mt-1 h-11 w-full text-sm font-medium text-muted" @click="setStatus('draft')">Kembalikan ke Draf</button>
      </template>
      <p class="mt-2 text-sm text-muted">{{ comp.status === 'draft' ? `Publish membuat ${comp.kind} bisa diikuti siswa ${comp.kind === 'challenge' ? 'lewat kode/QR' : 'sekolah peserta tanpa kode'}. Semua soal harus lengkap dan sekolah peserta dipilih. Setelah dipublish, soal dan pengaturan hanya bisa diubah dalam mode Draf.` : comp.status === 'active' ? `Siswa dari sekolah peserta bisa mengikuti ${comp.kind === 'challenge' ? 'lewat kode/QR' : 'tanpa kode'} sampai diselesaikan.` : 'Sudah selesai; hasil tetap tersimpan.' }}</p>
    </section>

    <!-- key: dibuat ulang bila daftar mapel atau jadwal tersimpan berubah -->
    <SesiMapel v-if="comp.mix || comp.subjects.length" :key="`${comp.mix}${JSON.stringify(comp.mix_sessions)}` + comp.subjects.map((s) => `${s.subject_id}${s.session_open}${s.session_close}`).join()" :comp="comp" :editable="editable" @saved="reload" />

    <template v-if="comp.kind === 'challenge'">
      <KompetisiBagikan v-if="comp.status === 'active'" :code="comp.join_code" />
      <p v-else-if="comp.status === 'draft'" class="mt-4 rounded-3xl bg-white p-4 text-sm text-muted">Kode dan QR untuk siswa muncul setelah challenge dipublish.</p>
    </template>
    <section v-else class="mt-4 rounded-3xl bg-white p-4" aria-label="Peserta">
      <h2 class="font-semibold">Peserta</h2>
      <p class="mt-1 text-sm">{{ comp.all_schools ? `Semua sekolah ${comp.education_level}` : comp.school_ids.length ? `${comp.school_ids.length} sekolah` : 'Belum ada sekolah: pilih di Pengaturan.' }}</p>
      <p class="mt-1 text-sm text-muted">Tanpa kode: siswa sekolah peserta langsung melihat kompetisi ini setelah dipublish.</p>
    </section>

    <PeringkatAdmin v-if="comp.status !== 'draft' || comp.locked" :comp-id="id" />

    <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Alur kerja">
      <h2 class="font-semibold">Alur kerja</h2>
      <p v-if="comp.status === 'finished'" class="mt-1 text-sm text-muted">Kompetisi sudah Selesai: semua soal dan pengaturan terkunci. Anda masih bisa melihat pratinjau.</p>
      <p v-else-if="!editable" class="mt-1 text-sm text-muted">Soal dan pengaturan hanya bisa diubah dalam mode Draf. Ketuk "Kembalikan ke Draf" di atas (siswa yang memuat ulang ujiannya tidak bisa melanjutkan selama Draf).</p>
      <p v-else-if="comp.started" class="mt-1 text-sm text-muted">Sudah ada siswa yang mengerjakan: soal lengkap yang sudah ada tidak bisa diubah atau dihapus. Anda masih bisa menambah soal dan mapel.</p>
      <ol class="mt-3 space-y-4">
        <li v-if="editable" class="flex gap-3">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-sm font-semibold" :class="step1 ? 'bg-ok text-white' : current === 1 ? 'bg-brand text-white' : 'bg-canvas text-muted'">{{ step1 ? '✓' : 1 }}</span>
          <div class="min-w-0 flex-1">
            <p class="font-medium">Atur kompetisi</p>
            <p class="text-sm text-muted">Pilih mapel dan jumlah soal tiap mapel, waktu pengerjaan, dan pengacakan. {{ step1 ? 'Sudah diatur.' : 'Mulai dari sini.' }}</p>
            <button class="mt-2 h-11 rounded-full border border-line px-5 font-medium" @click="modal = 'settings'">Atur mapel dan jumlah soal</button>
          </div>
        </li>
        <li v-if="editable" class="flex gap-3">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-sm font-semibold" :class="step2 ? 'bg-ok text-white' : current === 2 ? 'bg-brand text-white' : 'bg-canvas text-muted'">{{ step2 ? '✓' : 2 }}</span>
          <div class="min-w-0 flex-1">
            <p class="font-medium">Isi soal</p>
            <p class="text-sm text-muted">Dua cara: unggah PDF (dibaca otomatis) atau tulis satu per satu. Sekarang ada {{ counts.all }} soal dari {{ comp.total_question }} yang dibutuhkan.</p>
            <div class="mt-2 flex flex-wrap gap-2">
              <button class="h-11 rounded-full bg-brand px-5 font-semibold text-white hover:bg-brand-dark" @click="modal = 'upload'">Unggah soal dari PDF</button>
              <button class="h-11 rounded-full border border-line px-5 font-medium" @click="modal = {}">Tulis soal sendiri</button>
            </div>
          </div>
        </li>
        <li class="flex gap-3">
          <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-sm font-semibold" :class="current === 3 ? 'bg-brand text-white' : 'bg-canvas text-muted'">3</span>
          <div class="min-w-0 flex-1">
            <p class="font-medium">Coba sebagai siswa</p>
            <p class="text-sm text-muted">Simulasi layar ujian siswa di HP: soal dan pilihan diacak. Jawaban tidak disimpan.</p>
            <button class="mt-2 h-11 rounded-full border border-line px-5 font-medium" @click="modal = 'preview'">Pratinjau siswa</button>
          </div>
        </li>
      </ol>
    </section>

    <section class="mt-4 rounded-3xl bg-white p-4">
      <h2 class="font-semibold">Kesiapan</h2>
      <p v-if="!readiness.length" class="text-sm text-muted">Belum ada pembagian mapel. Atur lewat Pengaturan. Saat ini {{ counts.published }} soal siap.</p>
      <ul v-else class="mt-2 space-y-3">
        <li v-for="s in readiness" :key="s.subject_id">
          <div class="flex justify-between gap-3 text-sm"><span class="font-medium">{{ s.name }}</span><span class="tabular-nums text-muted">{{ s.published }}/{{ s.count }} soal siap<template v-if="s.incomplete"> · {{ s.incomplete }} belum lengkap</template></span></div>
          <button type="button" role="switch" :aria-checked="s.active" class="mt-1 flex h-11 items-center gap-2 text-sm font-medium" :class="s.active ? 'text-ok' : 'text-muted'" @click="toggleMapel(s)">
            <span class="flex h-6 w-11 items-center rounded-full p-0.5" :class="s.active ? 'bg-ok justify-end' : 'bg-line justify-start'"><span class="h-5 w-5 rounded-full bg-white" /></span>
            {{ s.active ? 'On: tampil untuk siswa' : 'Off: disembunyikan dari siswa' }}
          </button>
          <div class="mt-1 h-2.5 rounded-full bg-canvas"><div class="h-full rounded-full" :class="s.published >= s.count ? 'bg-ok' : 'bg-brand'" :style="{ width: Math.min(100, (s.published / s.count) * 100) + '%' }" /></div>
        </li>
      </ul>
    </section>

    <section v-if="editable && batches.some((b) => b.count)" class="mt-4 rounded-3xl bg-white p-4">
      <h2 class="font-semibold">Unggahan PDF</h2>
      <ul class="mt-1 divide-y divide-line">
        <li v-for="b in batches.filter((x) => x.count)" :key="b.id" class="flex items-center justify-between gap-2 py-1 text-sm">
          <span class="min-w-0 truncate">{{ b.filename }} · {{ b.count }} soal</span>
          <button class="h-11 shrink-0 px-3 font-medium text-danger" @click="undo(b)">Batalkan</button>
        </li>
      </ul>
    </section>

    <div class="mt-6 flex flex-wrap gap-2" role="group" aria-label="Saring soal">
      <button v-for="[k, label] in ([['all', 'Semua'], ['check', 'Belum lengkap']] as const)" :key="k"
        class="h-11 rounded-full px-4 text-sm font-medium" :class="filter === k ? 'bg-brand text-white' : 'bg-white'" :aria-pressed="filter === k" @click="filter = k">
        {{ label }} <span class="tabular-nums opacity-80">{{ counts[k] }}</span>
      </button>
      <select v-model.number="subjectFilter" aria-label="Saring mapel" class="h-11 rounded-full border border-line bg-white px-4 text-sm">
        <option :value="0">Semua mapel</option>
        <option v-for="s in subjectsForEditor" :key="s.subject_id" :value="s.subject_id">{{ s.name }}</option>
      </select>
    </div>

    <p v-if="!shown.length" class="mt-4 text-muted">{{ qs.length ? 'Tidak ada soal pada saringan ini.' : 'Belum ada soal. Unggah PDF atau tulis soal sendiri.' }}</p>
    <ul v-else class="mt-3 space-y-3">
      <li v-for="{ q, no } in shown" :key="q.id" class="rounded-3xl bg-white p-4">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
          <b class="tabular-nums">No. {{ no }}</b>
          <span class="rounded-full bg-brand-soft px-2.5 py-0.5 font-medium text-brand">{{ q.subject }}</span>
          <span v-if="q.status === 'draft'" class="rounded-full bg-red-50 px-2.5 py-0.5 font-medium text-danger">Belum lengkap</span>
          <span v-if="q.passage_id" class="rounded-full bg-canvas px-2.5 py-0.5 text-muted">{{ passageTitle(q.passage_id) }}</span>
          <span v-if="q.type !== 'single'" class="rounded-full bg-canvas px-2.5 py-0.5 text-muted">{{ q.type === 'multi' ? 'PG kompleks' : q.type === 'statements' ? 'Tabel Benar/Salah' : 'Benar/Salah' }}</span>
        </div>
        <p class="mt-2 line-clamp-3" v-html="rich(q.text)" />
        <p class="mt-1 text-sm text-muted">Kunci: <b class="text-ink">{{ kunciTeks(q) }}</b> · {{ q.options.length }} {{ q.type === 'statements' ? 'pernyataan' : 'pilihan' }}</p>
        <p v-if="shownFlags(q).length" class="mt-2 flex flex-wrap gap-2 text-sm">
          <span v-for="f in shownFlags(q)" :key="f" class="rounded-full px-2.5 py-0.5 font-medium" :class="f === 'rumus' ? 'bg-canvas text-muted' : 'bg-red-50 text-danger'">{{ f === 'perlu_gambar' && q.has_image ? 'Periksa gambar otomatis, lalu Simpan' : (flagText[f] ?? f) }}</span>
        </p>
        <div v-if="canEdit(q)" class="mt-2 flex gap-2 border-t border-line pt-2">
          <button class="h-11 px-3 font-medium text-brand" @click="modal = { edit: q }">Ubah</button>
          <button class="h-11 px-3 font-medium text-danger" @click="remove(q, no)">Hapus</button>
        </div>
      </li>
    </ul>

    <KompetisiForm v-if="modal === 'settings'" :comp="comp" @close="modal = null" @saved="reload" @deleted="router.push({ name: 'soal' })" />
    <PdfUpload v-if="modal === 'upload'" :comp-id="id" :subjects="subjectsForEditor" @close="modal = null" @done="uploaded" />
    <ExamPreview v-if="modal === 'preview'" :comp-id="id" :subjects="previewMapel" @close="modal = null" />
    <QuestionEditor v-if="modal && typeof modal === 'object'" :comp-id="id" :question="modal.edit" :subjects="subjectsForEditor" :passages="passages" @close="modal = null" @saved="reload" />
  </template>
</template>
