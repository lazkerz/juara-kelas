<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { roleLabel, useAuth, type Role } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import PilihSekolah from '@/components/PilihSekolah.vue'

interface User {
  id: number
  username: string
  name: string
  role: Role
  school_id: number | null
  branch_id: number | null
  cluster_id: number | null
  is_active: boolean
}
interface Node {
  id: number
  name: string
  children: Node[]
}
interface School {
  id: number
  name: string
}

const auth = useAuth()
const router = useRouter()
const users = ref<User[]>([])
const schools = ref<School[]>([])
const schoolNames = computed(() => new Map(schools.value.map((s) => [s.id, s.name])))
const schoolName = (id: number) => schoolNames.value.get(id) ?? `Sekolah #${id}`
// pilihan wilayah dari pohon Area > Region > Branch > Cluster (label tanpa Area supaya muat di HP)
const branches = ref<{ id: number; label: string }[]>([])
const clusters = ref<{ id: number; label: string }[]>([])
const wilayahName = (u: User) =>
  u.role === 'admin_branch' ? (branches.value.find((x) => x.id === u.branch_id)?.label ?? `Branch #${u.branch_id}`)
  : u.role === 'admin_cluster' ? (clusters.value.find((x) => x.id === u.cluster_id)?.label ?? `Cluster #${u.cluster_id}`)
  : ''
const busy = ref(false)
const loading = ref(true)
const error = ref('')
// kind: 'form' (tambah/ubah) atau 'password' (atur ulang)
const sheet = ref<{ kind: 'form' | 'password'; user?: User } | null>(null)
const f = ref({ username: '', name: '', role: 'guru' as Role, school_id: null as number | null, branch_id: null as number | null, cluster_id: null as number | null, is_active: true, password: '' })

// Peran yang boleh dikelola tiap peran; sama dengan backend (internal/auth `managed`), yang memeriksa ulang.
const wilayahRoles: Role[] = ['admin_branch', 'admin_cluster']
const managed: Record<Role, Role[]> = {
  superdev: ['guru', 'admin_cluster', 'admin_branch', 'admin', 'superdev'],
  admin: ['guru', ...wilayahRoles],
  admin_branch: ['guru', 'admin_cluster'],
  admin_cluster: ['guru'],
  guru: [],
}
const roles = computed<Role[]>(() => (auth.user ? managed[auth.user.role] : []))
const canEdit = (u: User) => u.id !== auth.user?.id && roles.value.includes(u.role)
async function guard(fn: () => Promise<unknown>): Promise<boolean> {
  error.value = ''
  try {
    await fn()
    return true
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      // 4xx membawa pesan server; selain itu masalah jaringan/server, isian tetap ada.
      error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal: koneksi atau server bermasalah. Isian tidak hilang, coba lagi.'
    }
    return false
  }
}

async function load() {
  await guard(async () => {
    const [u, s, tree] = await Promise.all([api<User[]>('/admin/users'), api<School[]>('/admin/sekolah'), api<Node[]>('/admin/wilayah')])
    const b: { id: number; label: string }[] = []
    const c: { id: number; label: string }[] = []
    for (const area of tree)
      for (const region of area.children)
        for (const br of region.children) {
          b.push({ id: br.id, label: `${region.name} › ${br.name}` })
          for (const cl of br.children) c.push({ id: cl.id, label: `${br.name} › ${cl.name}` })
        }
    ;[users.value, schools.value, branches.value, clusters.value] = [u, s, b, c]
  })
  loading.value = false
}

function open(kind: 'form' | 'password', user?: User) {
  sheet.value = { kind, user }
  f.value = { username: user?.username ?? '', name: user?.name ?? '', role: user?.role ?? 'guru', school_id: user?.school_id ?? null, branch_id: user?.branch_id ?? null, cluster_id: user?.cluster_id ?? null, is_active: user?.is_active ?? true, password: '' }
  error.value = ''
  nextTick(() => document.getElementById(kind === 'password' ? 'u-pw' : user ? 'u-name' : 'u-user')?.focus())
}

async function save() {
  const s = sheet.value
  if (!s || busy.value) return
  const v = f.value
  const school_id = v.role === 'guru' ? v.school_id : null
  // `required` tidak menahan opsi bernilai null, jadi diperiksa di sini.
  if (s.kind === 'form' && v.role === 'guru' && !school_id) {
    error.value = 'Pilih sekolah untuk akun guru'
    return
  }
  const branch_id = v.role === 'admin_branch' ? v.branch_id : null
  const cluster_id = v.role === 'admin_cluster' ? v.cluster_id : null
  if (s.kind === 'form' && ((v.role === 'admin_branch' && !branch_id) || (v.role === 'admin_cluster' && !cluster_id))) {
    error.value = v.role === 'admin_branch' ? 'Pilih branch untuk akun Admin Branch' : 'Pilih cluster untuk akun Admin Cluster'
    return
  }
  busy.value = true
  const ok = await guard(() => {
    if (s.kind === 'password') return api(`/admin/users/${s.user!.id}/password`, 'POST', { new_password: v.password })
    if (s.user) return api(`/admin/users/${s.user.id}`, 'PATCH', { name: v.name, role: v.role, school_id, branch_id, cluster_id, is_active: v.is_active })
    return api('/admin/users', 'POST', { username: v.username, name: v.name, role: v.role, school_id, branch_id, cluster_id, password: v.password })
  })
  busy.value = false
  if (ok) {
    toast(s.kind === 'password' ? 'Kata sandi diatur ulang' : s.user ? 'Pengguna disimpan' : 'Pengguna ditambahkan')
    sheet.value = null
    await load()
  }
}

async function remove(u: User) {
  if (!(await confirmDialog(`Hapus pengguna "${u.username}"?`, 'Hapus'))) return
  if (await guard(() => api(`/admin/users/${u.id}`, 'DELETE'))) toast('Pengguna dihapus')
  else toast(error.value, 'error')
  await load()
}

onMounted(async () => {
  await load()
  // Datang dari "Buat akun guru" di data PIC: isi form sekali saja (dibersihkan agar tidak terbuka lagi saat muat ulang).
  const pic = history.state.guru as { school_id: number; school: string; name: string } | undefined
  if (!pic) return
  history.replaceState({ ...history.state, guru: undefined }, '')
  if (!schools.value.some((s) => s.id === pic.school_id)) schools.value.push({ id: pic.school_id, name: pic.school })
  open('form')
  Object.assign(f.value, { school_id: pic.school_id, name: pic.name })
})
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Pengguna</h1>
  <p class="text-sm text-muted">Akun yang bisa masuk ke panel admin.</p>

  <button class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark md:w-auto md:px-8" @click="open('form')">Tambah pengguna</button>
  <p v-if="error && !sheet" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>

  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
  <ul v-else class="mt-4 space-y-3">
    <!-- v-memo: membuka form atau mengetik di dalamnya tidak merender ulang daftar akun -->
    <li v-for="u in users" :key="u.id" v-memo="[u, schoolNames, roles, branches, clusters]" class="rounded-3xl bg-white p-4">
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0">
          <p class="truncate font-semibold">{{ u.name || u.username }}<span v-if="u.id === auth.user?.id" class="text-muted"> (Anda)</span></p>
          <p class="text-sm text-muted">{{ u.username }}</p>
          <p v-if="u.school_id" class="truncate text-sm text-muted">{{ schoolName(u.school_id) }}</p>
          <p v-if="wilayahName(u)" class="text-sm break-words text-muted">{{ wilayahName(u) }}</p>
        </div>
        <div class="flex shrink-0 flex-col items-end gap-1 text-sm">
          <span class="rounded-full bg-brand-soft px-2.5 py-0.5 font-semibold text-brand">{{ roleLabel[u.role] }}</span>
          <span class="flex items-center gap-2"><span class="h-2.5 w-2.5 rounded-full" :class="u.is_active ? 'bg-ok' : 'bg-line'" />{{ u.is_active ? 'Aktif' : 'Nonaktif' }}</span>
        </div>
      </div>
      <div v-if="canEdit(u)" class="mt-2 flex flex-wrap gap-x-2 border-t border-line pt-2">
        <button class="h-11 px-3 font-medium text-brand" @click="open('form', u)">Ubah</button>
        <button class="h-11 px-3 font-medium text-brand" @click="open('password', u)">Atur ulang kata sandi</button>
        <button class="h-11 px-3 font-medium text-danger" @click="remove(u)">Hapus</button>
      </div>
    </li>
  </ul>

  <div v-if="sheet" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="sheet = null">
    <form class="mx-auto max-h-full w-full max-w-md overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Form pengguna" @submit.prevent="save">
      <h2 class="text-lg font-semibold">
        {{ sheet.kind === 'password' ? `Atur ulang kata sandi: ${sheet.user?.username}` : sheet.user ? `Ubah ${sheet.user.username}` : 'Tambah pengguna' }}
      </h2>
      <template v-if="sheet.kind === 'form'">
        <template v-if="!sheet.user">
          <label for="u-user" class="mt-3 block font-medium">Nama pengguna</label>
          <input id="u-user" v-model="f.username" required maxlength="45" autocapitalize="none"
            class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
          <p class="mt-1 text-sm text-muted">3-45 karakter: huruf kecil, angka, titik, strip, garis bawah.</p>
        </template>
        <label for="u-name" class="mt-3 block font-medium">Nama tampilan (boleh kosong)</label>
        <input id="u-name" v-model="f.name" maxlength="100"
          class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
        <label for="u-role" class="mt-3 block font-medium">Peran</label>
        <select id="u-role" v-model="f.role" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
          <option v-for="r in roles" :key="r" :value="r">{{ roleLabel[r] }}</option>
        </select>
        <template v-if="f.role === 'guru'">
          <label for="u-school" class="mt-3 block font-medium">Sekolah</label>
          <PilihSekolah id="u-school" v-model="f.school_id" :schools="schools" />
          <p class="mt-1 text-sm text-muted">Guru hanya mengurus sekolah ini.</p>
        </template>
        <template v-if="f.role === 'admin_branch'">
          <label for="u-branch" class="mt-3 block font-medium">Branch</label>
          <select id="u-branch" v-model="f.branch_id" required class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
            <option :value="null" disabled>Pilih branch</option>
            <option v-for="x in branches" :key="x.id" :value="x.id">{{ x.label }}</option>
          </select>
          <p class="mt-1 text-sm text-muted">Mengurus sekolah, PIC, siswa, dan akun guru di semua cluster branch ini.</p>
        </template>
        <template v-if="f.role === 'admin_cluster'">
          <label for="u-cluster" class="mt-3 block font-medium">Cluster</label>
          <select id="u-cluster" v-model="f.cluster_id" required class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
            <option :value="null" disabled>Pilih cluster</option>
            <option v-for="x in clusters" :key="x.id" :value="x.id">{{ x.label }}</option>
          </select>
          <p class="mt-1 text-sm text-muted">Mengurus sekolah, PIC, siswa, dan akun guru di cluster ini saja.</p>
        </template>
        <label v-if="sheet.user" class="mt-4 flex h-11 items-center gap-3 font-medium">
          <input v-model="f.is_active" type="checkbox" class="h-5 w-5 accent-brand" /> Akun aktif (bisa masuk)
        </label>
      </template>
      <template v-if="sheet.kind === 'password' || !sheet.user">
        <label for="u-pw" class="mt-3 block font-medium">{{ sheet.kind === 'password' ? 'Kata sandi baru' : 'Kata sandi awal' }} (min. 8 karakter)</label>
        <input id="u-pw" v-model="f.password" type="password" required minlength="8" autocomplete="new-password"
          class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      </template>
      <p v-if="error" role="alert" class="mt-2 text-danger">{{ error }}</p>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="sheet = null">Batal</button>
        <button type="submit" :disabled="busy" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ busy ? 'Menyimpan...' : 'Simpan' }}</button>
      </div>
    </form>
  </div>
</template>
