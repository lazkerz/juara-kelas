<script setup lang="ts">
// Master Sekolah: tabel per halaman (gaya sama dengan Master Siswa); ketuk baris untuk detail, PIC, ubah, dan hapus.
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import PilihWilayah from '@/components/PilihWilayah.vue'
import ImporSekolah from '@/components/ImporSekolah.vue'

interface Pic {
  id: number
  name: string
  email: string
  phone: string
  document_role: string
}
interface School {
  id: number
  npsn: string
  name: string
  education_level: string
  address: string
  ownership: string
  city_id: number
  city_name: string
  pics: Pic[]
}
interface Node {
  id: number
  name: string
  children: Node[]
}

const auth = useAuth()
const router = useRouter()
const items = ref<School[]>([])
const total = ref(0)
const size = 20
const page = ref(1)
const wilayah = ref<Node[]>([]) // pohon wilayah sesuai hak akun (Area > Region > Branch > Cluster > Kota)
const filter = ref({ q: '', level: '', ownership: '' })
const loading = ref(true)
const error = ref('')
const detail = ref<School | null>(null)
// kind 'school' | 'pic'; id = id yang diubah (kosong = tambah); schoolId = induk PIC baru
const sheet = ref<{ kind: 'school' | 'pic'; id?: number; schoolId?: number } | null>(null)
const importing = ref(false) // impor CSV: hanya admin pusat dan superdev (server juga menolak peran lain)
const bisaImpor = computed(() => auth.user?.role === 'admin' || auth.user?.role === 'superdev')
const f = ref({ npsn: '', name: '', education_level: 'SMA', ownership: '', city_id: 0, address: '', email: '', phone: '', document_role: '' })
const saving = ref(false)
const firstInput = ref<HTMLInputElement | null>(null)

const pages = computed(() => Math.max(1, Math.ceil(total.value / size)))
const levels = ['SD', 'SMP', 'SMA', 'SMK']
const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'

async function guard<T>(fn: () => Promise<T>): Promise<{ v: T } | undefined> {
  error.value = ''
  try {
    return { v: await fn() }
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

async function load(p = 1) {
  const qs = new URLSearchParams({ q: filter.value.q.trim(), level: filter.value.level, ownership: filter.value.ownership, page: String(p), size: String(size) })
  const r = await guard(() => api<{ items: School[]; total: number }>('/admin/sekolah?' + qs))
  if (r) {
    items.value = r.v.items
    total.value = r.v.total
    page.value = p
  }
  loading.value = false
}

async function loadWilayah() {
  const r = await guard(() => api<Node[]>('/admin/wilayah'))
  if (r) wilayah.value = r.v
}

// Muat ulang halaman ini dan segarkan detail yang terbuka (hilang dari halaman = tutup).
async function refresh(openId?: number) {
  await load(page.value)
  if (openId) detail.value = items.value.find((s) => s.id === openId) ?? null
}

function open(kind: 'school' | 'pic', opts: { s?: School; p?: Pic; schoolId?: number } = {}) {
  const { s, p } = opts
  sheet.value = { kind, id: (s ?? p)?.id, schoolId: opts.schoolId }
  f.value = {
    npsn: s?.npsn ?? '',
    name: (s ?? p)?.name ?? '',
    education_level: s?.education_level ?? 'SMA',
    ownership: s?.ownership ?? '',
    city_id: s?.city_id ?? 0, // sekolah baru: wilayah dipilih bertingkat (tingkat yang hanya punya satu pilihan terisi sendiri)
    address: s?.address ?? '',
    email: p?.email ?? '',
    phone: p?.phone ?? '',
    document_role: p?.document_role ?? '',
  }
  error.value = ''
  nextTick(() => firstInput.value?.focus())
}

async function save() {
  const s = sheet.value
  if (!s || saving.value) return
  const v = f.value
  const openId = detail.value?.id
  saving.value = true
  const r =
    s.kind === 'school'
      ? await guard(() => api(s.id ? `/admin/sekolah/${s.id}` : '/admin/sekolah', s.id ? 'PATCH' : 'POST', { npsn: v.npsn, name: v.name, education_level: v.education_level, ownership: v.ownership, city_id: v.city_id, address: v.address }))
      : await guard(() => api(s.id ? `/admin/pic/${s.id}` : `/admin/sekolah/${s.schoolId}/pic`, s.id ? 'PATCH' : 'POST', { name: v.name, email: v.email, phone: v.phone, document_role: v.document_role }))
  saving.value = false
  if (!r) return
  toast(s.kind === 'school' ? 'Sekolah disimpan' : 'PIC disimpan')
  sheet.value = null
  await refresh(openId)
}

// Data PIC dikirim lewat history state, bukan query, supaya nama orang tidak masuk URL.
const buatGuru = (s: School, p: Pic) => router.push({ name: 'pengguna', state: { guru: { school_id: s.id, school: s.name, name: p.name } } })

async function remove(label: string, path: string) {
  if (!(await confirmDialog(`Hapus ${label}?`, 'Hapus'))) return
  const openId = detail.value?.id
  if (await guard(() => api(path, 'DELETE'))) toast('Dihapus')
  else if (error.value) toast(error.value, 'error')
  await refresh(openId)
}

onMounted(() => {
  load()
  loadWilayah()
})
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Master Sekolah</h1>
  <p class="text-sm text-muted">{{ total }} sekolah ditemukan.</p>

  <button class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark md:w-auto md:px-8" @click="open('school')">Tambah sekolah</button>
  <button v-if="bisaImpor" class="mt-2 block h-11 w-full font-medium text-brand md:w-auto" @click="importing = true">Impor dari CSV</button>

  <form class="mt-4 space-y-3 rounded-3xl bg-white p-4" role="search" @submit.prevent="load(1)">
    <input v-model="filter.q" type="search" aria-label="Cari nama atau NPSN" placeholder="Cari nama atau NPSN"
      class="h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
    <div class="grid gap-3 md:grid-cols-2">
      <select v-model="filter.level" aria-label="Jenjang" class="h-12 rounded-full border border-line bg-white px-4 text-base" @change="load(1)">
        <option value="">Semua jenjang</option>
        <option v-for="l in levels" :key="l">{{ l }}</option>
      </select>
      <select v-model="filter.ownership" aria-label="Status sekolah" class="h-12 rounded-full border border-line bg-white px-4 text-base" @change="load(1)">
        <option value="">Negeri dan swasta</option>
        <option>Negeri</option>
        <option>Swasta</option>
      </select>
    </div>
    <button type="submit" class="h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark">Cari</button>
  </form>

  <p v-if="error && !sheet" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
  <p v-else-if="!items.length" class="mt-4 text-muted">Tidak ada sekolah yang cocok.</p>
  <ul v-else class="mt-4 rounded-3xl bg-white p-2 md:p-4">
    <li class="hidden border-b border-line pb-2 text-sm text-muted md:grid md:grid-cols-[minmax(0,2fr)_1.2fr_minmax(0,1.6fr)_.8fr_1fr] md:gap-3" aria-hidden="true">
      <span>Nama sekolah</span><span>NPSN</span><span>Kota</span><span>Jenjang</span><span>Status</span>
    </li>
    <!-- v-memo: membuka detail atau form tidak merender ulang baris -->
    <li v-for="s in items" :key="s.id" v-memo="[s]" class="border-b border-line last:border-0">
      <button class="grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-0.5 rounded-2xl px-2 py-3 text-left hover:bg-canvas md:grid-cols-[minmax(0,2fr)_1.2fr_minmax(0,1.6fr)_.8fr_1fr] md:gap-3"
        :aria-label="`Lihat detail ${s.name}`" @click="detail = s">
        <span class="min-w-0 truncate font-medium">{{ s.name }}</span>
        <span class="text-sm md:order-last">{{ s.ownership || '-' }}</span>
        <span class="col-span-2 text-sm text-muted md:hidden">NPSN {{ s.npsn }} · {{ s.education_level }} · {{ s.city_name }}</span>
        <span class="hidden tabular-nums md:block">{{ s.npsn }}</span>
        <span class="hidden truncate md:block">{{ s.city_name }}</span>
        <span class="hidden md:block">{{ s.education_level }}</span>
      </button>
    </li>
  </ul>

  <div v-if="total > size" class="mt-4 flex items-center justify-between gap-3">
    <button class="h-12 rounded-full bg-white px-5 font-medium disabled:opacity-40" :disabled="page <= 1" @click="load(page - 1)">Sebelumnya</button>
    <span class="text-sm text-muted tabular-nums">Halaman {{ page }} dari {{ pages }}</span>
    <button class="h-12 rounded-full bg-white px-5 font-medium disabled:opacity-40" :disabled="page >= pages" @click="load(page + 1)">Berikutnya</button>
  </div>

  <div v-if="detail && !sheet" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="detail = null">
    <div class="mx-auto max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Detail sekolah">
      <h2 class="text-xl font-semibold">{{ detail.name }}</h2>
      <dl class="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        <dt class="text-muted">NPSN</dt><dd class="tabular-nums">{{ detail.npsn }}</dd>
        <dt class="text-muted">Jenjang</dt><dd>{{ detail.education_level }}</dd>
        <dt class="text-muted">Status</dt><dd>{{ detail.ownership || 'Belum diisi' }}</dd>
        <dt class="text-muted">Kota</dt><dd>{{ detail.city_name }}</dd>
        <dt class="text-muted">Alamat</dt><dd>{{ detail.address || 'Belum diisi' }}</dd>
      </dl>

      <h3 class="mt-5 font-semibold">PIC ({{ detail.pics.length }})</h3>
      <ul class="divide-y divide-line">
        <li v-for="p in detail.pics" :key="p.id" class="py-2">
          <p class="font-medium">{{ p.name }}<span v-if="p.document_role" class="text-muted"> · {{ p.document_role }}</span></p>
          <p class="text-sm break-words text-muted">{{ p.phone }}<span v-if="p.email"> · {{ p.email }}</span></p>
          <div class="flex flex-wrap gap-x-4">
            <button class="h-11 font-medium text-brand" :aria-label="`Buat akun guru untuk ${p.name}`" @click="buatGuru(detail, p)">Buat akun guru</button>
            <button class="h-11 font-medium text-brand" @click="open('pic', { p })">Ubah</button>
            <button class="h-11 font-medium text-danger" @click="remove(`PIC ${p.name}`, `/admin/pic/${p.id}`)">Hapus</button>
          </div>
        </li>
      </ul>
      <button class="h-11 font-medium text-brand" @click="open('pic', { schoolId: detail.id })">Tambah PIC</button>

      <div class="mt-6 flex gap-3">
        <button class="h-12 flex-1 rounded-full border border-line font-medium" @click="detail = null">Tutup</button>
        <button class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark" @click="open('school', { s: detail })">Ubah sekolah</button>
      </div>
      <button class="mt-3 h-11 w-full font-medium text-danger" @click="remove(`sekolah ${detail.name} beserta PIC-nya`, `/admin/sekolah/${detail.id}`)">Hapus sekolah</button>
    </div>
  </div>

  <div v-if="sheet" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="sheet = null">
    <form class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Form sekolah" @submit.prevent="save">
      <h2 class="text-xl font-semibold">
        {{ sheet.kind === 'school' ? (sheet.id ? 'Ubah sekolah' : 'Tambah sekolah') : sheet.id ? 'Ubah PIC' : 'Tambah PIC' }}
      </h2>
      <template v-if="sheet.kind === 'school'">
        <label for="npsn" class="mt-4 block font-medium">NPSN (8 angka)</label>
        <input id="npsn" ref="firstInput" v-model="f.npsn" required inputmode="numeric" maxlength="8" pattern="\d{8}" :class="fld" />
        <label for="nama" class="mt-3 block font-medium">Nama sekolah</label>
        <input id="nama" v-model="f.name" required maxlength="150" :class="fld" />
        <div class="mt-3 grid grid-cols-2 gap-3">
          <div>
            <label for="jenjang" class="block font-medium">Jenjang</label>
            <select id="jenjang" v-model="f.education_level" :class="fld"><option v-for="l in levels" :key="l">{{ l }}</option></select>
          </div>
          <div>
            <label for="status-sekolah" class="block font-medium">Status</label>
            <select id="status-sekolah" v-model="f.ownership" :class="fld"><option value="">Belum diisi</option><option>Negeri</option><option>Swasta</option></select>
          </div>
        </div>
        <PilihWilayah v-model="f.city_id" :tree="wilayah" :disabled="auth.isRegional && !!sheet.id" />
        <p v-if="auth.isRegional && sheet.id" class="mt-1 text-sm text-muted">Memindahkan sekolah hanya bisa dilakukan admin pusat.</p>
        <label for="alamat" class="mt-3 block font-medium">Alamat (boleh kosong)</label>
        <input id="alamat" v-model="f.address" maxlength="300" :class="fld" />
      </template>
      <template v-else>
        <label for="pic-nama" class="mt-4 block font-medium">Nama PIC</label>
        <input id="pic-nama" ref="firstInput" v-model="f.name" required maxlength="100" :class="fld" />
        <label for="pic-hp" class="mt-3 block font-medium">Nomor telepon</label>
        <input id="pic-hp" v-model="f.phone" required type="tel" maxlength="20" :class="fld" />
        <label for="pic-email" class="mt-3 block font-medium">Email (boleh kosong)</label>
        <input id="pic-email" v-model="f.email" type="email" maxlength="100" :class="fld" />
        <label for="pic-peran" class="mt-3 block font-medium">Peran dokumen (boleh kosong)</label>
        <input id="pic-peran" v-model="f.document_role" maxlength="100" :class="fld" />
      </template>
      <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="sheet = null">Batal</button>
        <button type="submit" :disabled="saving" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ saving ? 'Menyimpan...' : 'Simpan' }}</button>
      </div>
    </form>
  </div>

  <ImporSekolah v-if="importing" @close="importing = false" @done="importing = false; refresh()" />
</template>
