<script setup lang="ts">
// Monitoring server (khusus superdev): dibaca ulang tiap 10 detik selama halaman terlihat.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'

interface Usage { used: number; total: number; pct: number }
interface Data {
  server: {
    uptime_seconds: number
    cpu_pct: number | null
    cpu_cores: number
    memory: Usage | null
    disk: Usage | null
    goroutines: number
    heap_bytes: number
    db: { ok: boolean; ping_ms: number; size_bytes: number; connections: number; pool_used: number; pool_max: number }
    redis: { ok: boolean; ping_ms: number; used_bytes: number; keys: number }
  }
  exams: { attempts: number; students: number } | null
  logs: { at: string; level: string; text: string }[]
}

const auth = useAuth()
const router = useRouter()
const d = ref<Data | null>(null)
const error = ref('')
const at = ref('')
let timer = 0
let busy = false

async function load() {
  if (busy) return
  busy = true
  try {
    d.value = await api<Data>('/admin/monitor', 'GET', undefined, { timeoutMs: 8000 })
    at.value = new Date().toLocaleTimeString('id-ID')
    error.value = ''
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = 'Server tidak bisa dihubungi. Angka di bawah (bila ada) adalah bacaan terakhir.'
    }
  } finally {
    busy = false
  }
}
onMounted(() => {
  load()
  timer = window.setInterval(() => document.visibilityState === 'visible' && load(), 10_000)
})
onUnmounted(() => clearInterval(timer))

const size = (n: number) => (n >= 2 ** 30 ? (n / 2 ** 30).toFixed(1) + ' GB' : n >= 2 ** 20 ? (n / 2 ** 20).toFixed(1) + ' MB' : Math.round(n / 1024) + ' KB')
const uptime = (s: number) => `${Math.floor(s / 86400)} hari ${Math.floor((s % 86400) / 3600)} jam ${Math.floor((s % 3600) / 60)} menit`
const bars = computed(() => {
  const s = d.value?.server
  if (!s) return []
  return [
    { label: 'CPU', pct: s.cpu_pct, detail: `${s.cpu_cores} inti` },
    { label: 'RAM', pct: s.memory?.pct ?? null, detail: s.memory ? `${size(s.memory.used)} dari ${size(s.memory.total)}` : '' },
    { label: 'Disk', pct: s.disk?.pct ?? null, detail: s.disk ? `${size(s.disk.used)} dari ${size(s.disk.total)}` : '' },
  ]
})
const services = computed(() => {
  const s = d.value?.server
  if (!s) return []
  return [
    { label: 'PostgreSQL', ok: s.db.ok, detail: s.db.ok ? `balasan ${s.db.ping_ms.toFixed(1)} ms · ukuran ${size(s.db.size_bytes)} · ${s.db.connections} koneksi · pool ${s.db.pool_used}/${s.db.pool_max}` : 'Tidak merespons' },
    { label: 'Redis', ok: s.redis.ok, detail: s.redis.ok ? `balasan ${s.redis.ping_ms.toFixed(1)} ms · memori ${size(s.redis.used_bytes)} · ${s.redis.keys} kunci` : 'Tidak merespons' },
    { label: 'Aplikasi', ok: true, detail: `aktif ${uptime(s.uptime_seconds)} · ${s.goroutines} goroutine · heap ${size(s.heap_bytes)}` },
  ]
})
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Monitoring server</h1>
  <p class="text-sm text-muted">Diperbarui tiap 10 detik.<template v-if="at"> Bacaan terakhir {{ at }}.</template></p>
  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="!d && !error" class="mt-4 text-muted">Memuat...</p>

  <template v-if="d">
    <div class="mt-4 grid gap-4 md:grid-cols-4">
      <div v-for="b in bars" :key="b.label" class="rounded-3xl bg-white p-5">
        <p class="text-sm text-muted">{{ b.label }}</p>
        <p class="mt-2 text-4xl font-semibold tracking-tight tabular-nums">{{ b.pct === null ? '-' : Math.round(b.pct) + '%' }}</p>
        <div class="mt-3 h-2.5 rounded-full bg-canvas"><div class="h-full rounded-full" :class="(b.pct ?? 0) >= 85 ? 'bg-danger' : 'bg-brand'" :style="{ width: (b.pct ?? 0) + '%' }" /></div>
        <p class="mt-2 text-sm text-muted tabular-nums">{{ b.pct === null ? 'Tidak tersedia' : b.detail }}</p>
      </div>
      <div class="rounded-3xl bg-white p-5">
        <p class="text-sm text-muted">Siswa sedang ujian</p>
        <p class="mt-2 text-4xl font-semibold tracking-tight tabular-nums">{{ d.exams?.students ?? '-' }}</p>
        <p class="mt-2 text-sm text-muted tabular-nums">{{ d.exams ? `${d.exams.attempts} percobaan berjalan` : 'Tidak tersedia' }}</p>
      </div>
    </div>

    <section class="mt-4 rounded-3xl bg-white p-5">
      <h2 class="font-semibold">Layanan</h2>
      <ul class="mt-2 divide-y divide-line">
        <li v-for="s in services" :key="s.label" class="py-2">
          <p class="flex items-center gap-2 font-medium"><span class="h-2.5 w-2.5 rounded-full" :class="s.ok ? 'bg-ok' : 'bg-danger'" />{{ s.label }}<span class="sr-only">{{ s.ok ? 'berjalan' : 'bermasalah' }}</span></p>
          <p class="text-sm text-muted tabular-nums">{{ s.detail }}</p>
        </li>
      </ul>
    </section>

    <section class="mt-4 rounded-3xl bg-white p-5">
      <h2 class="font-semibold">Peringatan dan galat terbaru</h2>
      <p class="text-sm text-muted">Maksimal 50, tersimpan sejak server terakhir dimulai.</p>
      <p v-if="!d.logs.length" class="mt-2 text-muted">Belum ada.</p>
      <ul v-else class="mt-2 divide-y divide-line">
        <li v-for="(l, i) in d.logs" :key="l.at + i" class="py-2 text-sm">
          <p class="text-muted tabular-nums"><b :class="l.level === 'ERROR' ? 'text-danger' : 'text-ink'">{{ l.level }}</b> · {{ new Date(l.at).toLocaleString('id-ID') }}</p>
          <p class="break-words">{{ l.text }}</p>
        </li>
      </ul>
    </section>
  </template>
</template>
