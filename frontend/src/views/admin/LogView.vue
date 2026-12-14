<script setup lang="ts">
// Log aktivitas panel (superdev): terbaru dulu, hanya baca.
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'

interface Entry {
  id: number
  at: string
  actor_id: number
  actor_role: string
  actor_name: string
  method: string
  path: string
  status: number
  ip: string
  note: string
}

const auth = useAuth()
const router = useRouter()
const items = ref<Entry[]>([])
const next = ref(0)
const loading = ref(false)
const error = ref('')

const waktu = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'medium', timeZone: 'Asia/Jakarta' })
// objek dikenali dari awalan alamat; yang tidak dikenal tampil apa adanya
const objek: [RegExp, string][] = [
  [/^\/api\/admin\/siswa\/password-sementara-massal/, 'password sementara massal'],
  [/\/password-sementara$/, 'password sementara siswa'],
  [/^\/api\/admin\/users\/\d+\/password$/, 'kata sandi akun'],
  [/^\/api\/admin\/me\/password$/, 'kata sandi sendiri'],
  [/^\/api\/admin\/users/, 'akun'],
  [/^\/api\/admin\/(sekolah\/\d+\/pic|pic)/, 'PIC'],
  [/^\/api\/admin\/sekolah/, 'sekolah'],
  [/^\/api\/admin\/siswa/, 'siswa'],
  [/^\/api\/admin\/wilayah/, 'wilayah'],
]
const aksi = (e: Entry) => {
  if (e.path === '/api/admin/login') return e.status === 200 ? 'Masuk' : 'Gagal masuk'
  if (e.path === '/api/admin/logout') return 'Keluar'
  const kata = e.method === 'DELETE' ? 'Hapus' : e.method === 'POST' ? 'Buat/jalankan' : 'Ubah'
  return `${kata} ${objek.find(([r]) => r.test(e.path))?.[1] ?? e.path}`
}

async function load(before = 0) {
  loading.value = true
  error.value = ''
  try {
    const r = await api<{ items: Entry[]; next: number }>('/admin/log' + (before ? `?before=${before}` : ''))
    items.value = before ? [...items.value, ...r.items] : r.items
    next.value = r.next
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal memuat log. Coba lagi.'
  }
  loading.value = false
}

onMounted(() => load())
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Log aktivitas</h1>
  <p class="text-sm text-muted">Perubahan data dan percobaan masuk panel, terbaru dulu (WIB). Tidak bisa diubah dari aplikasi.</p>

  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="!loading && !error && !items.length" class="mt-4 text-muted">Belum ada catatan.</p>
  <ul v-if="items.length" class="mt-4 divide-y divide-line rounded-3xl bg-white px-4">
    <li v-for="e in items" :key="e.id" class="py-3">
      <p class="flex items-start justify-between gap-3">
        <span class="min-w-0 font-medium break-words">{{ aksi(e) }}</span>
        <span v-if="e.status >= 400" class="shrink-0 text-sm font-medium text-danger">Ditolak {{ e.status }}</span>
      </p>
      <p class="text-sm text-muted">
        {{ e.actor_name || 'Tidak dikenal' }}<template v-if="e.actor_role"> ({{ e.actor_role }})</template> · {{ waktu.format(new Date(e.at)) }}
      </p>
      <p class="text-xs break-all text-muted">{{ e.method }} {{ e.path }}<template v-if="e.note"> · {{ e.note }}</template> · {{ e.ip }}</p>
    </li>
  </ul>
  <button v-if="next" class="mt-4 h-12 w-full rounded-full bg-white font-medium disabled:opacity-40" :disabled="loading" @click="load(next)">Tampilkan lebih lama</button>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
</template>
