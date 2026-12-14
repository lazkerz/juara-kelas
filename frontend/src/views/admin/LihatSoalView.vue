<script setup lang="ts">
// Soal hanya-lihat untuk admin Branch/Cluster: kompetisi yang sudah dibuka di wilayahnya, tanpa kunci jawaban.
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { rich } from '@/utils/rich'

interface Comp {
  id: number
  name: string
  kind: string
  education_level: string
  status: string
  start_date: string
  end_date: string
}
interface Soal {
  id: number
  subject: string
  type: string
  text: string
  passage_id: number | null
  has_image: boolean
  options: { label: string; text: string }[]
}
interface Isi {
  competition: Comp
  questions: Soal[]
  passages: { id: number; title: string; body: string }[]
}

const auth = useAuth()
const router = useRouter()
const items = ref<Comp[]>([])
const isi = ref<Isi | null>(null)
const loading = ref(true)
const error = ref('')
const bacaan = computed(() => new Map(isi.value?.passages.map((p) => [p.id, p])))
const status: Record<string, string> = { active: 'Berlangsung', finished: 'Selesai' }

async function guard<T>(fn: () => Promise<T>): Promise<T | undefined> {
  error.value = ''
  try {
    return await fn()
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal memuat. Coba lagi.'
  }
}

async function buka(c: Comp) {
  loading.value = true
  const r = await guard(() => api<Isi>(`/admin/lihat/kompetisi/${c.id}`))
  if (r) {
    isi.value = r
    window.scrollTo({ top: 0 })
  }
  loading.value = false
}

onMounted(async () => {
  items.value = (await guard(() => api<Comp[]>('/admin/lihat/kompetisi'))) ?? []
  loading.value = false
})
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">{{ isi ? isi.competition.name : 'Soal' }}</h1>
  <p class="text-sm text-muted">Hanya lihat, tanpa kunci jawaban. Soal bersifat rahasia: jangan disebarkan.</p>
  <button v-if="isi" class="mt-3 h-11 font-medium text-brand" @click="isi = null">‹ Semua kompetisi</button>

  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>

  <template v-else-if="!isi">
    <p v-if="!items.length && !error" class="mt-4 text-muted">Belum ada kompetisi yang dibuka untuk sekolah di wilayah Anda.</p>
    <ul class="mt-4 space-y-3">
      <li v-for="c in items" :key="c.id">
        <button class="w-full rounded-3xl bg-white p-4 text-left hover:bg-brand-soft" @click="buka(c)">
          <span class="block font-semibold break-words">{{ c.name }}</span>
          <span class="block text-sm text-muted">{{ c.kind === 'challenge' ? 'Challenge' : 'Kompetisi' }} · {{ c.education_level }} · {{ status[c.status] ?? c.status }}</span>
          <span class="block text-sm text-muted tabular-nums">{{ c.start_date }} s.d. {{ c.end_date }}</span>
        </button>
      </li>
    </ul>
  </template>

  <template v-else>
    <p v-if="!isi.questions.length" class="mt-4 text-muted">Belum ada soal terbit.</p>
    <ol class="mt-4 space-y-3">
      <li v-for="(q, i) in isi.questions" :key="q.id" class="rounded-3xl bg-white p-4">
        <p class="text-sm text-muted">Soal {{ i + 1 }} · {{ q.subject }}</p>
        <details v-if="q.passage_id && bacaan.get(q.passage_id)" class="mt-2 rounded-2xl bg-canvas p-3">
          <summary class="min-h-11 cursor-pointer font-medium">Bacaan: {{ bacaan.get(q.passage_id)?.title || 'tanpa judul' }}</summary>
          <!-- rich() meng-escape HTML lebih dulu -->
          <p class="mt-2 break-words" v-html="rich(bacaan.get(q.passage_id)!.body)" />
        </details>
        <p class="mt-2 font-medium break-words" v-html="rich(q.text)" />
        <img v-if="q.has_image" :src="`/api/admin/lihat/soal/${q.id}/gambar`" :alt="`Gambar soal ${i + 1}`" loading="lazy" class="mt-2 h-auto max-w-full rounded-2xl" />
        <ul class="mt-3 space-y-2">
          <li v-for="(o, n) in q.options" :key="o.label" class="flex gap-3 rounded-2xl border border-line p-3">
            <span class="font-semibold">{{ q.type === 'statements' ? `${n + 1}.` : o.label }}</span><span class="min-w-0 break-words" v-html="rich(o.text)" />
          </li>
        </ul>
      </li>
    </ol>
  </template>
</template>
