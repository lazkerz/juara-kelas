<script setup lang="ts">
// Beranda guru: hanya data sekolahnya (server yang membatasi). Gaya kartu dan tabel sama dengan beranda admin.
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'

interface Ringkas {
  school: { name: string; education_level: string; students: number; active_students: number }
  competitions: { id: number; name: string; kind: string; status: string; start_date: string; end_date: string; participants: number; finished: number; avg_score: number }[]
}

const auth = useAuth()
const router = useRouter()
const d = ref<Ringkas | null>(null)
const error = ref('')

const nf = (n: number) => n.toLocaleString('id-ID')
const statusLabel: Record<string, string> = { active: 'Berlangsung', finished: 'Selesai', draft: 'Draf' }
const statusDot: Record<string, string> = { active: 'bg-ok', finished: 'bg-brand', draft: 'bg-line' }

const tiles = computed(() => {
  if (!d.value) return []
  const { school: s, competitions: c } = d.value
  const live = (kind: string) => c.filter((x) => x.kind === kind && x.status === 'active').length + ' berlangsung'
  return [
    { label: 'Siswa', value: s.students, badge: '', to: 'siswa' },
    { label: 'Siswa aktif', value: s.active_students, badge: s.students ? Math.round((s.active_students / s.students) * 100) + '%' : '' },
    { label: 'Challenge', value: c.filter((x) => x.kind === 'challenge').length, badge: live('challenge'), to: 'soal' },
    { label: 'Kompetisi diikuti', value: c.filter((x) => x.kind === 'kompetisi').length, badge: live('kompetisi') },
  ]
})

async function load() {
  error.value = ''
  try {
    d.value = await api<Ringkas>('/admin/beranda-sekolah')
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal memuat: koneksi atau server bermasalah.'
    }
  }
}
onMounted(load)
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight md:text-4xl">Selamat datang, <span class="text-muted">{{ auth.user?.username }}</span></h1>
  <p v-if="d" class="mt-1 text-sm text-muted">{{ d.school.name }} · {{ d.school.education_level }}</p>

  <div v-if="error" role="alert" class="mt-6 rounded-3xl bg-white p-4">
    <p class="text-danger">{{ error }}</p>
    <button class="mt-2 h-11 font-medium text-brand" @click="load">Coba lagi</button>
  </div>
  <p v-else-if="!d" class="mt-6 text-muted">Memuat...</p>

  <template v-else>
    <div class="mt-6 grid grid-cols-2 gap-4 md:grid-cols-4">
      <div v-for="t in tiles" :key="t.label" class="relative rounded-3xl bg-white p-5">
        <p class="text-sm text-muted">{{ t.label }}</p>
        <p class="mt-2 text-4xl font-semibold tracking-tight tabular-nums">{{ nf(t.value) }}</p>
        <span v-if="t.badge" class="mt-3 inline-block rounded-full bg-brand-soft px-2.5 py-0.5 text-sm font-semibold text-brand">{{ t.badge }}</span>
        <RouterLink v-if="t.to" :to="{ name: t.to }" :aria-label="`Buka ${t.label}`" class="absolute top-4 right-4 flex h-10 w-10 items-center justify-center rounded-full bg-canvas text-muted hover:bg-brand-soft">
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 17L17 7M8 7h9v9" /></svg>
        </RouterLink>
      </div>
    </div>

    <section class="mt-4 rounded-3xl bg-white p-5">
      <h2 class="font-semibold">Challenge dan kompetisi</h2>
      <p class="text-sm text-muted">Peserta dan hasil siswa sekolah Anda saja. Ketuk untuk membuka.</p>
      <p v-if="!d.competitions.length" class="mt-4 text-muted">Belum ada. Buat challenge lewat menu Soal.</p>
      <ul v-else class="mt-4">
        <li v-for="c in d.competitions" :key="c.id" class="border-b border-line last:border-0">
          <RouterLink :to="{ name: 'kompetisi', params: { id: c.id } }" class="block rounded-2xl px-2 py-3 hover:bg-canvas">
            <span class="flex items-start justify-between gap-3">
              <span class="min-w-0 font-medium">{{ c.name }}</span>
              <span class="flex shrink-0 items-center gap-2 text-sm"><span class="h-2.5 w-2.5 rounded-full" :class="statusDot[c.status]" />{{ statusLabel[c.status] ?? c.status }}</span>
            </span>
            <span class="block text-sm text-muted tabular-nums">{{ c.kind === 'challenge' ? 'Challenge' : 'Kompetisi' }} · {{ c.start_date }} s/d {{ c.end_date }}</span>
            <span class="block text-sm text-muted tabular-nums">{{ nf(c.participants) }} peserta · {{ nf(c.finished) }} selesai<template v-if="c.finished"> · rata-rata {{ c.avg_score.toFixed(1) }}</template></span>
          </RouterLink>
        </li>
      </ul>
    </section>
  </template>
</template>
