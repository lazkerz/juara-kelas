<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import PilihSekolah from '@/components/PilihSekolah.vue'
import ImporSiswa from '@/components/ImporSiswa.vue'
import PasswordMassal from '@/components/PasswordMassal.vue'
import { confirmDialog } from '@/composables/useConfirm'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'

interface Student {
  id: number
  nisn: string
  name: string
  gender: string
  education_level: string
  class: string
  school_id: number
  school_name: string
  telkomsel_number: string
  status: string
}
interface Detail {
  student: Student
  results: {
    history: { code: string; kind: string; competition: string; subject: string; score: number; rank: number; completion_time: number; at: string }[]
    subjects: { kind: string; subject: string; correct: number; total: number; pct: number; recommendation: string }[]
  }
}

const auth = useAuth()
const router = useRouter()
const items = ref<Student[]>([])
const total = ref(0)
const size = 20
const page = ref(1)
const schools = ref<{ id: number; name: string; education_level: string }[]>([])
const noHp = ['guru', 'admin_cluster'].includes(auth.user?.role ?? '') // nomor hanya dari verifikasi siswa (server menolak)
const isGuru = auth.user?.role === 'guru' // server membatasi guru ke sekolahnya; di sini hanya menyembunyikan pilihan sekolah
// jenjang siswa selalu mengikuti sekolahnya (server menolak bila berbeda)
const schoolById = computed(() => new Map(schools.value.map((s) => [s.id, s])))
const schoolOf = (id: number | null) => (id ? schoolById.value.get(id) : undefined)
const f = ref({ q: '', cluster_id: 0, school_id: 0, level: '', status: '' })
type Node = { id: number; name: string; children: Node[] }
const clusters = ref<{ id: number; label: string }[]>([])
const loading = ref(true)
const error = ref('')
const detail = ref<Detail | null>(null)

const pages = computed(() => Math.max(1, Math.ceil(total.value / size)))
const mmss = (s: number) => `${Math.floor(s / 60)} mnt ${s % 60} dtk`

async function guard<T>(fn: () => Promise<T>): Promise<T | undefined> {
  error.value = ''
  try {
    return await fn()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      // 4xx membawa pesan server; selain itu masalah jaringan/server, isian tetap ada.
      error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal: koneksi atau server bermasalah. Isian tidak hilang, coba lagi.'
    }
  }
}

// CSV dari server (cookie sesi ikut terkirim); saringan sama dengan daftar
const eksporUrl = () => '/api/admin/siswa/ekspor?' + new URLSearchParams({ q: f.value.q.trim(), school_id: String(f.value.school_id), cluster_id: String(f.value.cluster_id), level: f.value.level, status: f.value.status })

async function load(p = 1) {
  const qs = new URLSearchParams({ q: f.value.q.trim(), school_id: String(f.value.school_id), cluster_id: String(f.value.cluster_id), level: f.value.level, status: f.value.status, page: String(p), size: String(size) })
  const r = await guard(() => api<{ items: Student[]; total: number }>('/admin/siswa?' + qs))
  if (r) {
    items.value = r.items
    total.value = r.total
    page.value = p
  }
  loading.value = false
}

function pilihSaringan(id: number | null) {
  f.value.school_id = id ?? 0
  load(1)
}

async function open(s: Student) {
  const r = await guard(() => api<Detail>('/admin/siswa/' + s.id))
  if (r) detail.value = r
}

// id 0 = siswa baru; school_id null = belum dipilih
type Draft = Omit<Student, 'school_id'> & { school_id: number | null }
const edit = ref<Draft | null>(null)
const saving = ref(false)
const importing = ref(false)
const massal = ref(false)
// password sementara satu siswa: hanya hidup di memori selama detailnya terbuka
const sementara = ref<{ id: number; password: string } | null>(null)
watch(detail, (d) => {
  if (d?.student.id !== sementara.value?.id) sementara.value = null
})
async function buatPassword(s: Student) {
  if (!(await confirmDialog(`Buat password sementara untuk ${s.name}? Password lama tidak berlaku lagi dan siswa dikeluarkan dari perangkat mana pun. Pastikan yang meminta memang siswa ini.`, 'Buat password'))) return
  if (saving.value) return
  saving.value = true
  const r = await guard(() => api<{ password: string }>(`/admin/siswa/${s.id}/password-sementara`, 'POST'))
  saving.value = false
  if (!r) return toast(error.value, 'error')
  sementara.value = { id: s.id, password: r.password }
}
async function salin(teks: string) {
  const ok = await navigator.clipboard?.writeText(teks).then(() => true, () => false)
  toast(ok ? 'Disalin' : 'Tidak bisa menyalin, catat manual', ok ? undefined : 'error')
}
function imported() {
  importing.value = false
  load(1)
}
const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'

function openEdit(s?: Student) {
  error.value = ''
  detail.value = null
  edit.value = s
    ? { ...s }
    : { id: 0, nisn: '', name: '', gender: '', education_level: '', class: '', school_id: isGuru ? (auth.user?.school_id ?? null) : f.value.school_id || null, school_name: '', telkomsel_number: '', status: 'active' }
}

// body: jenjang diambil dari sekolah terpilih; bila daftar sekolah belum termuat, nilai lama dipakai dan server yang memeriksa.
const bodyOf = (s: Draft) => ({ ...s, education_level: schoolOf(s.school_id)?.education_level ?? s.education_level })

async function showDetail(id: number) {
  const d = await guard(() => api<Detail>('/admin/siswa/' + id))
  if (d) detail.value = d
}

async function saveEdit() {
  const s = edit.value
  if (!s || saving.value) return
  if (!s.school_id) {
    error.value = 'Pilih sekolah'
    return
  }
  saving.value = true
  const r = await guard(() => api<{ id: number }>(s.id ? '/admin/siswa/' + s.id : '/admin/siswa', s.id ? 'PATCH' : 'POST', bodyOf(s)))
  saving.value = false
  if (!r) return
  edit.value = null
  toast(s.id ? 'Data siswa disimpan' : 'Siswa ditambahkan')
  load(s.id ? page.value : 1)
  await showDetail(r.id)
}

// Siswa tidak dihapus (riwayat nilai tetap ada): hanya dinonaktifkan atau diaktifkan lagi.
async function toggleStatus(s: Student) {
  const off = s.status === 'active'
  if (off && !(await confirmDialog(`Nonaktifkan ${s.name}? Siswa tidak bisa masuk lagi; bila sedang masuk, ia langsung dikeluarkan. Riwayat nilai tetap tersimpan.`, 'Nonaktifkan'))) return
  if (saving.value) return
  saving.value = true
  const r = await guard(() => api('/admin/siswa/' + s.id, 'PATCH', { ...s, status: off ? 'inactive' : 'active' }))
  saving.value = false
  if (!r) return toast(error.value, 'error')
  toast(off ? 'Siswa dinonaktifkan' : 'Siswa diaktifkan')
  load(page.value)
  await showDetail(s.id)
}

// sekolah yang sedang dipilih bisa di luar cluster baru: kembali ke "Semua sekolah"
function pilihCluster() {
  f.value.school_id = 0
  load(1)
}

onMounted(async () => {
  load()
  // area > region > branch > cluster; server sudah memangkas sesuai wilayah akun (guru tidak punya akses)
  if (!isGuru)
    api<Node[]>('/admin/wilayah').then((tree) => {
      clusters.value = tree.flatMap((a) => a.children.flatMap((r) => r.children.flatMap((b) => b.children.map((c) => ({ id: c.id, label: `${b.name} › ${c.name}` })))))
    }).catch(() => {}) // tanpa daftar cluster, halaman tetap jalan
  const s = await guard(() => api<{ id: number; name: string; education_level: string }[]>('/admin/sekolah'))
  if (s) schools.value = s
})
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Master Siswa</h1>
  <p class="text-sm text-muted">Data siswa dummy. {{ total }} siswa ditemukan.</p>

  <!-- tambah siswa: superdev, admin pusat, admin Branch/Cluster di wilayahnya, guru di sekolahnya (server juga menolak peran lain) -->
  <template v-if="['superdev', 'admin', 'admin_branch', 'admin_cluster', 'guru'].includes(auth.user?.role ?? '')">
    <button class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark md:w-auto md:px-8" @click="openEdit()">Tambah siswa</button>
    <button class="mt-2 block h-11 w-full font-medium text-brand md:w-auto" @click="importing = true">Impor dari CSV</button>
  </template>
  <a v-if="['superdev', 'admin', 'admin_branch', 'admin_cluster', 'guru'].includes(auth.user?.role ?? '')" :href="eksporUrl()" download class="mt-2 flex h-11 w-full items-center font-medium text-brand md:w-auto">Ekspor ke Excel (sesuai saringan)</a>
  <button v-if="auth.user?.role === 'superdev'" class="mt-2 block h-11 w-full font-medium text-brand md:w-auto" @click="massal = true">Password sementara massal</button>

  <form class="mt-4 space-y-3 rounded-3xl bg-white p-4" role="search" @submit.prevent="load(1)">
    <input v-model="f.q" type="search" aria-label="Cari nama atau NISN" placeholder="Cari nama atau NISN"
      class="h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
    <div class="grid gap-3 md:grid-cols-2 lg:grid-cols-4">
      <select v-if="clusters.length > 1" v-model="f.cluster_id" aria-label="Cluster" class="h-12 w-full min-w-0 rounded-full border border-line bg-white px-4 text-base" @change="pilihCluster">
        <option :value="0">Semua cluster</option>
        <option v-for="c in clusters" :key="c.id" :value="c.id">{{ c.label }}</option>
      </select>
      <div v-if="!isGuru">
        <label for="saring-sekolah" class="sr-only">Sekolah</label>
        <PilihSekolah id="saring-sekolah" v-model="f.school_id" :schools="schools" semua="Semua sekolah" @update:model-value="pilihSaringan" />
      </div>
      <select v-model="f.level" aria-label="Jenjang" class="h-12 rounded-full border border-line bg-white px-4 text-base" @change="load(1)">
        <option value="">Semua jenjang</option>
        <option v-for="l in ['SD', 'SMP', 'SMA', 'SMK']" :key="l">{{ l }}</option>
      </select>
      <select v-model="f.status" aria-label="Status" class="h-12 rounded-full border border-line bg-white px-4 text-base" @change="load(1)">
        <option value="">Semua status</option>
        <option value="active">Aktif</option>
        <option value="inactive">Belum aktif</option>
      </select>
    </div>
    <button type="submit" class="h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark">Cari</button>
  </form>

  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
  <p v-else-if="!items.length" class="mt-4 text-muted">Tidak ada siswa yang cocok.</p>
  <ul v-else class="mt-4 rounded-3xl bg-white p-2 md:p-4">
    <li class="hidden border-b border-line pb-2 text-sm text-muted md:grid md:grid-cols-[minmax(0,2fr)_1.2fr_1.4fr_minmax(0,1.6fr)_.8fr_1fr] md:gap-3" aria-hidden="true">
      <span>Nama</span><span>NISN</span><span>Nomor HP</span><span>Sekolah</span><span>Kelas</span><span>Status</span>
    </li>
    <li v-for="s in items" :key="s.id" v-memo="[s]" class="border-b border-line last:border-0">
      <button class="grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5 rounded-2xl px-2 py-3 text-left hover:bg-canvas md:grid-cols-[minmax(0,2fr)_1.2fr_1.4fr_minmax(0,1.6fr)_.8fr_1fr] md:gap-3"
        :aria-label="`Lihat detail ${s.name}`" @click="open(s)">
        <span class="min-w-0 truncate font-medium">{{ s.name }}</span>
        <span class="flex items-center gap-2 text-sm md:order-last">
          <span class="h-2.5 w-2.5 rounded-full" :class="s.status === 'active' ? 'bg-ok' : 'bg-line'" />{{ s.status === 'active' ? 'Aktif' : 'Belum aktif' }}
        </span>
        <span class="col-span-2 text-sm text-muted md:hidden">NISN {{ s.nisn }} · {{ s.telkomsel_number || 'tanpa nomor' }} · {{ s.school_name }}<template v-if="s.class"> · {{ s.class }}</template></span>
        <span class="hidden tabular-nums md:block">{{ s.nisn }}</span>
        <span class="hidden tabular-nums md:block">{{ s.telkomsel_number || '-' }}</span>
        <span class="hidden truncate md:block">{{ s.school_name }}</span>
        <span class="hidden md:block">{{ s.class }}</span>
      </button>
    </li>
  </ul>

  <div v-if="total > size" class="mt-4 flex items-center justify-between gap-3">
    <button class="h-12 rounded-full bg-white px-5 font-medium disabled:opacity-40" :disabled="page <= 1" @click="load(page - 1)">Sebelumnya</button>
    <span class="text-sm text-muted tabular-nums">Halaman {{ page }} dari {{ pages }}</span>
    <button class="h-12 rounded-full bg-white px-5 font-medium disabled:opacity-40" :disabled="page >= pages" @click="load(page + 1)">Berikutnya</button>
  </div>

  <ImporSiswa v-if="importing" :schools="schools" :school-id="isGuru ? (auth.user?.school_id ?? null) : f.school_id || null" @close="importing = false" @done="imported" />

  <PasswordMassal v-if="massal" :schools="schools" :school-id="f.school_id || null" @close="massal = false" />

  <div v-if="detail" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="detail = null">
    <div class="mx-auto max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Detail siswa">
      <h2 class="text-xl font-semibold">{{ detail.student.name }}</h2>
      <dl class="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        <dt class="text-muted">NISN</dt><dd class="tabular-nums">{{ detail.student.nisn }}</dd>
        <dt class="text-muted">Jenis kelamin</dt><dd>{{ detail.student.gender === 'L' ? 'Laki-laki' : 'Perempuan' }}</dd>
        <dt class="text-muted">Sekolah</dt><dd>{{ detail.student.school_name }}</dd>
        <dt class="text-muted">Jenjang / kelas</dt><dd>{{ detail.student.education_level }} / {{ detail.student.class || '-' }}</dd>
        <dt class="text-muted">Nomor Telkomsel</dt>
        <dd class="tabular-nums">
          {{ detail.student.telkomsel_number || 'Belum ada. Siswa verifikasi WhatsApp sendiri saat masuk.' }}
        </dd>
        <dt class="text-muted">Status</dt><dd>{{ detail.student.status === 'active' ? 'Aktif' : 'Belum aktif' }}</dd>
      </dl>

      <h3 class="mt-5 font-semibold">Hasil kompetisi</h3>
      <p v-if="!detail.results.history.length" class="text-sm text-muted">Belum pernah mengikuti kompetisi.</p>
      <ul v-else class="mt-2 divide-y divide-line">
        <li v-for="h in detail.results.history" :key="h.code + h.at" class="py-2 text-sm">
          <p class="font-medium">{{ h.competition }}<template v-if="h.subject"> · {{ h.subject }}</template></p>
          <p class="text-muted">{{ h.kind === 'challenge' ? 'Challenge' : 'Kompetisi' }}</p>
          <p class="text-muted tabular-nums">Skor {{ h.score }} · peringkat {{ h.rank }} · waktu {{ mmss(h.completion_time) }}</p>
        </li>
      </ul>

      <template v-if="detail.results.subjects.length">
        <h3 class="mt-5 font-semibold">Performa per mata pelajaran</h3>
        <ul class="mt-2 space-y-3">
          <li v-for="s in detail.results.subjects" :key="s.kind + s.subject" class="text-sm">
            <div class="flex justify-between gap-3"><span class="font-medium">{{ s.subject }} · {{ s.kind === 'challenge' ? 'Challenge' : 'Kompetisi' }}</span><span class="text-muted tabular-nums">{{ s.correct }}/{{ s.total }} · {{ s.pct.toFixed(1) }}%</span></div>
            <div class="mt-1 h-2.5 rounded-full bg-canvas"><div class="h-full rounded-full bg-brand" :style="{ width: s.pct + '%' }" /></div>
            <p class="mt-1 text-muted">{{ s.recommendation }}</p>
          </li>
        </ul>
      </template>

      <div v-if="detail.student.status === 'active'" class="mt-5">
        <div v-if="sementara?.id === detail.student.id" class="rounded-2xl bg-canvas p-3" role="status">
          <p class="text-sm text-muted">Password sementara (berlaku 7 hari)</p>
          <div class="flex items-center justify-between gap-3">
            <code class="text-2xl font-bold tracking-wider">{{ sementara.password }}</code>
            <button class="h-11 shrink-0 px-3 font-semibold text-brand" @click="salin(sementara.password)">Salin</button>
          </div>
          <p class="text-sm text-danger">Hanya tampil sekali. Berikan langsung ke siswa, jangan lewat grup.</p>
        </div>
        <button v-else class="h-12 w-full rounded-full border border-line font-medium text-brand disabled:opacity-60" :disabled="saving" @click="buatPassword(detail.student)">Buat password sementara</button>
      </div>

      <div class="mt-6 flex gap-3">
        <button class="h-12 flex-1 rounded-full border border-line font-medium" @click="detail = null">Tutup</button>
        <button class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark" @click="openEdit(detail.student)">Ubah data</button>
      </div>
      <button class="mt-3 h-11 w-full font-medium disabled:opacity-60" :class="detail.student.status === 'active' ? 'text-danger' : 'text-brand'" :disabled="saving" @click="toggleStatus(detail.student)">{{ detail.student.status === 'active' ? 'Nonaktifkan siswa' : 'Aktifkan siswa' }}</button>
    </div>
  </div>

  <div v-if="edit" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="edit = null">
    <form class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Form siswa" @submit.prevent="saveEdit">
      <h2 class="text-xl font-semibold">{{ edit.id ? 'Ubah data siswa' : 'Tambah siswa' }}</h2>
      <label for="e-nama" class="mt-4 block font-medium">Nama</label>
      <input id="e-nama" v-model="edit.name" required maxlength="100" :class="fld" />
      <label for="e-nisn" class="mt-3 block font-medium">NISN</label>
      <input id="e-nisn" v-model="edit.nisn" required inputmode="numeric" pattern="\d{10}" title="10 angka" :class="fld" />
      <div class="mt-3 grid grid-cols-2 gap-3">
        <div>
          <label for="e-jk" class="block font-medium">Jenis kelamin</label>
          <select id="e-jk" v-model="edit.gender" required :class="fld"><option value="" disabled>Pilih</option><option value="L">Laki-laki</option><option value="P">Perempuan</option></select>
        </div>
        <div>
          <label for="e-status" class="block font-medium">Status</label>
          <select id="e-status" v-model="edit.status" :class="fld"><option value="active">Aktif</option><option value="inactive">Belum aktif</option></select>
        </div>
        <div class="col-span-2">
          <label for="e-kelas" class="block font-medium">Kelas (boleh kosong)</label>
          <input id="e-kelas" v-model="edit.class" maxlength="20" :class="fld" />
        </div>
      </div>
      <template v-if="isGuru">
        <p class="mt-3 font-medium">Sekolah</p>
        <p class="mt-1">{{ schoolOf(edit.school_id)?.name }}</p>
      </template>
      <template v-else>
        <label for="e-sekolah" class="mt-3 block font-medium">Sekolah</label>
        <PilihSekolah id="e-sekolah" v-model="edit.school_id" :schools="schools" />
      </template>
      <p v-if="schoolOf(edit.school_id)" class="mt-1 text-sm text-muted">Jenjang mengikuti sekolah: {{ schoolOf(edit.school_id)?.education_level }}</p>
      <label for="e-hp" class="mt-3 block font-medium">Nomor Telkomsel (boleh dikosongkan)<template v-if="noHp"> - diisi siswa sendiri</template></label>
      <input id="e-hp" v-model="edit.telkomsel_number" type="tel" inputmode="tel" placeholder="081234567890" :disabled="noHp" :class="fld" />
      <p class="mt-1 text-sm text-muted">Bila kosong, siswa wajib verifikasi WhatsApp sendiri saat pertama masuk.</p>
      <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="edit = null">Batal</button>
        <button type="submit" :disabled="saving" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ saving ? 'Menyimpan...' : 'Simpan' }}</button>
      </div>
    </form>
  </div>
</template>
