<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'

interface Node {
  id: number
  name: string
  children: Node[]
}

// Urutan = kedalaman; key dipakai di URL API.
const levels = [
  { key: 'areas', label: 'Area' },
  { key: 'territories', label: 'Region' },
  { key: 'branches', label: 'Branch' },
  { key: 'clusters', label: 'Cluster' },
  { key: 'cities', label: 'Kota' },
]

const auth = useAuth()
const router = useRouter()
const roots = ref<Node[]>([])
const path = ref<number[]>([]) // id node yang sedang dibuka, dari atas ke bawah
const error = ref('')
const loading = ref(true)
const sheet = ref<{ mode: 'add' | 'rename'; id?: number } | null>(null)
const name = ref('')
const nameInput = ref<HTMLInputElement | null>(null)

const trail = computed(() => {
  const out: Node[] = []
  let list = roots.value
  for (const id of path.value) {
    const n = list.find((x) => x.id === id)
    if (!n) break
    out.push(n)
    list = n.children
  }
  return out
})
const depth = computed(() => trail.value.length)
const items = computed(() => (depth.value ? trail.value[depth.value - 1]!.children : roots.value))
const level = computed(() => levels[depth.value]!)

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
    }
  }
}

async function load() {
  const t = await guard(() => api<Node[]>('/admin/wilayah'))
  if (t) roots.value = t
  loading.value = false
}

function openSheet(mode: 'add' | 'rename', n?: Node) {
  sheet.value = { mode, id: n?.id }
  name.value = n?.name ?? ''
  nextTick(() => nameInput.value?.focus())
}

async function save() {
  const s = sheet.value
  if (!s) return
  const base = `/admin/wilayah/${level.value.key}`
  const ok =
    s.mode === 'add'
      ? await guard(() => api(base, 'POST', { name: name.value, parent_id: trail.value.at(-1)?.id ?? 0 }))
      : await guard(() => api(`${base}/${s.id}`, 'PATCH', { name: name.value }))
  if (ok !== undefined || !error.value) {
    toast(`${level.value.label} disimpan`)
    sheet.value = null
    await load()
  }
}

async function remove(n: Node) {
  if (!(await confirmDialog(`Hapus "${n.name}"?`, 'Hapus'))) return
  await guard(() => api(`/admin/wilayah/${level.value.key}/${n.id}`, 'DELETE'))
  if (error.value) toast(error.value, 'error')
  else toast('Dihapus')
  await load()
}

onMounted(load)
</script>

<template>
  <h1 class="text-xl font-bold">Master Wilayah</h1>

  <nav class="mt-2 flex flex-wrap items-center gap-x-1 text-muted" aria-label="Lokasi">
    <button class="h-11 font-medium text-brand" @click="path = []">Semua</button>
    <template v-for="(n, i) in trail" :key="n.id">
      <span aria-hidden="true">/</span>
      <button class="h-11 font-medium text-brand" @click="path = path.slice(0, i + 1)">{{ n.name }}</button>
    </template>
  </nav>

  <h2 class="mt-2 text-lg font-semibold">Daftar {{ level.label }}</h2>
  <p v-if="error" role="alert" class="mt-2 rounded-lg bg-brand-soft p-3 text-danger">{{ error }}</p>

  <button class="mt-3 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark" @click="openSheet('add')">
    Tambah {{ level.label }}
  </button>

  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
  <p v-else-if="!items.length" class="mt-4 text-muted">Belum ada {{ level.label }}. Ketuk "Tambah" untuk membuat.</p>
  <ul v-else class="mt-4 divide-y divide-line rounded-2xl bg-white">
    <li v-for="n in items" :key="n.id" class="flex items-center gap-1 pl-3 pr-1">
      <button v-if="depth < levels.length - 1" class="h-12 flex-1 text-left font-medium" @click="path = [...path, n.id]">
        {{ n.name }} <span class="text-muted">({{ n.children.length }})</span>
      </button>
      <span v-else class="flex-1 py-3 font-medium">{{ n.name }}</span>
      <button class="h-11 px-3 font-medium text-brand" @click="openSheet('rename', n)">Ubah</button>
      <button class="h-11 px-3 font-medium text-danger" @click="remove(n)">Hapus</button>
    </li>
  </ul>

  <div v-if="sheet" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="sheet = null">
    <form class="mx-auto w-full max-w-md rounded-t-2xl bg-white p-4 md:rounded-2xl" @submit.prevent="save">
      <label for="nama" class="block font-medium">
        {{ sheet.mode === 'add' ? `Nama ${level.label} baru` : `Ubah nama ${level.label}` }}
      </label>
      <input id="nama" ref="nameInput" v-model="name" required maxlength="100"
        class="mt-1 h-12 w-full rounded-lg border border-line px-3 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      <p v-if="error" role="alert" class="mt-2 text-danger">{{ error }}</p>
      <div class="mt-4 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-lg border border-line font-medium" @click="sheet = null">Batal</button>
        <button type="submit" class="h-12 flex-1 rounded-lg bg-brand font-semibold text-white hover:bg-brand-dark">Simpan</button>
      </div>
    </form>
  </div>
</template>
