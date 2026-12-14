<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import BarList from '@/components/BarList.vue'
import ScoreBars from '@/components/ScoreBars.vue'
import OtpPanel from '@/components/OtpPanel.vue'
import BannerPanel from '@/components/BannerPanel.vue'
import SaldoWilayahPanel from '@/components/SaldoWilayahPanel.vue'
import BrandBanner from '@/components/BrandBanner.vue'

interface Dash {
  school: { schools: number; students: number; active_students: number; by_territory: { name: string; count: number }[]; group_by: string; scope_name: string }
  competition: {
    competitions: number
    attempts: number
    list: { id: number; name: string; status: string; participants: number; finished: number; avg_score: number; max_score: number }[]
    distribution_of: string
    distribution: { label: string; count: number }[]
    legacy_count: number
    unscorable: number
    over_estimate: number
    subjects: { name: string; pct: number }[]
  }
}

const auth = useAuth()
const router = useRouter()
const d = ref<Dash | null>(null)
const error = ref('')

const nf = (n: number) => n.toLocaleString('id-ID')
const today = new Date().toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' })
const statusLabel: Record<string, string> = { active: 'Berlangsung', finished: 'Selesai', draft: 'Draf' }
const statusDot: Record<string, string> = { active: 'bg-ok', finished: 'bg-brand', draft: 'bg-line' }
const arrow = 'M7 17L17 7M8 7h9v9'


const activePct = computed(() => (d.value?.school.students ? Math.round((d.value.school.active_students / d.value.school.students) * 100) : 0))
const tiles = computed(() => {
  if (!d.value) return []
  const { school: s, competition: c } = d.value
  const done = c.list.reduce((n, x) => n + x.finished, 0)
  const live = c.list.filter((x) => x.status === 'active').length
  return [
    { label: 'Sekolah', value: s.schools, badge: '', to: auth.user?.role === 'guru' ? '' : 'sekolah' },
    { label: 'Siswa', value: s.students, badge: activePct.value + '% aktif' },
    { label: 'Kompetisi', value: c.competitions, badge: live + ' berlangsung' },
    { label: 'Pengerjaan kuis', value: c.attempts, badge: c.attempts ? Math.round((done / c.attempts) * 100) + '% selesai' : '' },
  ]
})
const maxTerritory = computed(() => Math.max(0, ...(d.value?.school.by_territory.map((t) => t.count) ?? [])))

onMounted(async () => {
  try {
    d.value = await api<Dash>('/admin/dashboard')
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
    }
  }
})
</script>

<template>
  <BrandBanner>
    <template #default="{ diGambar }">
      <div class="flex flex-wrap items-end justify-between gap-3" :class="diGambar && 'flex-col !items-start lg:!items-center lg:text-center'">
        <h1 class="text-3xl leading-tight font-semibold tracking-tight md:text-4xl" :class="diGambar && 'text-white drop-shadow-[0_2px_8px_rgba(0,0,0,0.7)]'">
          Selamat datang, <span class="text-muted" :class="diGambar && '!text-white'">{{ auth.user?.username }}</span>
        </h1>
        <span class="rounded-full px-4 py-2 text-sm font-medium" :class="diGambar ? 'border border-white/30 bg-white/20 text-white backdrop-blur-md' : 'bg-white'">{{ today }}</span>
      </div>
    </template>
    <template #kartu="{ diGambar }">
      <div v-if="d" class="grid grid-cols-2 gap-4 md:grid-cols-4">
        <div v-for="t in tiles" :key="t.label" class="relative rounded-3xl p-5" :class="diGambar ? 'border border-white/60 bg-white/75 shadow-card backdrop-blur-xl' : 'bg-white'">
          <p class="text-sm text-muted">{{ t.label }}</p>
          <p class="mt-2 text-4xl font-semibold tracking-tight tabular-nums">{{ nf(t.value) }}</p>
          <span v-if="t.badge" class="mt-3 inline-block rounded-full bg-brand-soft px-2.5 py-0.5 text-sm font-semibold text-brand">{{ t.badge }}</span>
          <RouterLink v-if="t.to" :to="{ name: t.to }" aria-label="Kelola daftar" class="absolute top-4 right-4 flex h-10 w-10 items-center justify-center rounded-full bg-canvas text-muted hover:bg-brand-soft">
            <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="arrow" /></svg>
          </RouterLink>
        </div>
      </div>
    </template>
  </BrandBanner>

  <!-- saldo & biaya verifikasi WhatsApp: superdev; gambar Beranda: admin pusat ke atas (server juga menolak peran lain) -->
  <OtpPanel v-if="auth.isDev" />
  <SaldoWilayahPanel v-if="auth.user?.role !== 'guru'" />
  <BannerPanel v-if="auth.canBanner" />

  <p v-if="d?.school.scope_name" class="mt-4 rounded-3xl bg-white px-5 py-3 font-medium">Wilayah Anda: {{ d.school.scope_name }}</p>

  <p v-if="error" role="alert" class="mt-6 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-else-if="!d" class="mt-6 text-muted">Memuat...</p>

  <template v-else>
    <div class="mt-4 grid gap-4 md:grid-cols-3">
      <section class="rounded-3xl bg-white p-5 md:col-span-2">
        <h2 class="font-semibold">Sebaran nilai</h2>
        <p class="text-sm text-muted">{{ d.competition.distribution_of || 'Belum ada hasil' }} · jumlah siswa per rentang % skor maksimum</p>
        <ScoreBars v-if="d.competition.distribution.length" :items="d.competition.distribution" />
        <p v-if="d.competition.legacy_count > 0" class="mt-2 text-sm text-muted">Termasuk percobaan lama ({{ d.competition.legacy_count }}): skor maksimumnya hanya estimasi dari poin soal dan bonus aturan lama, bukan data pasti.</p>
        <p v-if="d.competition.over_estimate > 0" class="text-sm text-muted">{{ d.competition.over_estimate }} percobaan melebihi estimasi dan dihitung di rentang tertinggi.</p>
        <p v-if="d.competition.unscorable > 0" class="text-sm text-muted">{{ d.competition.unscorable }} percobaan tidak dapat dihitung (data soal tidak lengkap) dan tidak masuk rentang mana pun.</p>
      </section>

      <section class="rounded-3xl bg-white p-5">
        <h2 class="font-semibold">Status siswa</h2>
        <p class="text-sm text-muted">Akun yang sudah diverifikasi</p>
        <div class="mt-5 flex items-center gap-5 md:flex-col md:items-start">
          <div class="relative h-32 w-32 shrink-0" role="img" :aria-label="`${activePct}% siswa aktif`">
            <svg viewBox="0 0 36 36" class="h-full w-full -rotate-90">
              <circle cx="18" cy="18" r="15.9155" fill="none" stroke="var(--color-canvas)" stroke-width="4" />
              <circle cx="18" cy="18" r="15.9155" fill="none" stroke="var(--color-brand)" stroke-width="4" stroke-linecap="round" :stroke-dasharray="`${activePct} ${100 - activePct}`" />
            </svg>
            <span class="absolute inset-0 flex items-center justify-center text-2xl font-semibold tabular-nums">{{ activePct }}%</span>
          </div>
          <dl class="space-y-2 text-sm">
            <div>
              <dt class="flex items-center gap-2 text-muted"><span class="h-3 w-3 rounded-full bg-brand" />Aktif</dt>
              <dd class="text-lg font-semibold tabular-nums">{{ nf(d.school.active_students) }}</dd>
            </div>
            <div>
              <dt class="flex items-center gap-2 text-muted"><span class="h-3 w-3 rounded-full bg-canvas ring-1 ring-line" />Belum aktif</dt>
              <dd class="text-lg font-semibold tabular-nums">{{ nf(d.school.students - d.school.active_students) }}</dd>
            </div>
          </dl>
        </div>
      </section>

      <section class="rounded-3xl bg-white p-5 md:col-span-2">
        <h2 class="font-semibold">Kompetisi</h2>
        <p class="text-sm text-muted">Peserta dan hasil per kompetisi</p>
        <p v-if="!d.competition.list.length" class="mt-4 text-muted">Belum ada kompetisi.</p>
        <ul v-else class="mt-4">
          <li class="hidden border-b border-line pb-2 text-sm text-muted md:grid md:grid-cols-[minmax(0,2.4fr)_1.2fr_1fr_1fr_1fr] md:gap-3" aria-hidden="true">
            <span>Kompetisi</span><span>Status</span><span class="text-right">Peserta</span><span class="text-right">Selesai</span><span class="text-right">Rata-rata</span>
          </li>
          <li v-for="c in d.competition.list" :key="c.id"
            class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-b border-line py-3 last:border-0 md:grid-cols-[minmax(0,2.4fr)_1.2fr_1fr_1fr_1fr]">
            <span class="font-medium">{{ c.name }}</span>
            <span class="flex items-center gap-2 text-sm"><span class="h-2.5 w-2.5 rounded-full" :class="statusDot[c.status]" />{{ statusLabel[c.status] ?? c.status }}</span>
            <span class="col-span-2 text-sm text-muted tabular-nums md:hidden">{{ nf(c.participants) }} peserta · {{ nf(c.finished) }} selesai<template v-if="c.finished"> · rata-rata {{ c.avg_score.toFixed(1) }}</template></span>
            <span class="hidden text-right tabular-nums md:block">{{ nf(c.participants) }}</span>
            <span class="hidden text-right tabular-nums md:block">{{ nf(c.finished) }}</span>
            <span class="hidden text-right tabular-nums md:block">{{ c.finished ? c.avg_score.toFixed(1) : '-' }}</span>
          </li>
        </ul>
      </section>

      <section class="rounded-3xl bg-white p-5">
        <div class="flex items-start justify-between gap-3">
          <div>
            <h2 class="font-semibold">Siswa per {{ d.school.group_by }}</h2>
            <p class="text-sm text-muted">Jumlah siswa terdaftar</p>
          </div>
          <RouterLink v-if="auth.user?.role === 'superdev'" :to="{ name: 'wilayah' }" aria-label="Kelola daftar" class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-canvas text-muted hover:bg-brand-soft">
            <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="arrow" /></svg>
          </RouterLink>
        </div>
        <p v-if="!d.school.by_territory.length" class="mt-4 text-muted">Belum ada data.</p>
        <BarList v-else class="mt-4" :items="d.school.by_territory.map((t) => ({ label: t.name, value: t.count, text: nf(t.count) }))" :max="maxTerritory" />
      </section>

      <section class="rounded-3xl bg-white p-5 md:col-span-3">
        <h2 class="font-semibold">Rata-rata nilai per mata pelajaran</h2>
        <p class="text-sm text-muted">Dari seluruh siswa yang sudah selesai mengerjakan</p>
        <p v-if="!d.competition.subjects.length" class="mt-4 text-muted">Belum ada data.</p>
        <BarList v-else class="mt-4 md:grid md:grid-cols-2 md:gap-x-10 md:gap-y-3 md:space-y-0" :items="d.competition.subjects.map((s) => ({ label: s.name, value: s.pct, text: s.pct.toFixed(1) + '%' }))" :max="100" />
      </section>
    </div>
  </template>
</template>
