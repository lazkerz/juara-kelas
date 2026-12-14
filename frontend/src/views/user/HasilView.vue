<script setup lang="ts">
import NavBawah from '@/components/NavBawah.vue'
// Layar hasil & evaluasi siswa: dipisah Kompetisi / Challenge, riwayat dikelompokkan per acara + ringkasan per mapel.
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, ApiError } from '@/api'
import BarList from '@/components/BarList.vue'
import mascotJuara from '@/assets/mascot-piko-juara.webp'
import mascotBulb from '@/assets/mascot-bulb-4.webp'

const subjectChip: Record<string, string> = {
  Matematika: 'bg-coral/20 text-ink',
  Biologi: 'bg-teal/20 text-ink',
  'Bahasa Indonesia': 'bg-gold/20 text-ink',
}
function subjectClass(subject: string) {
  return subjectChip[subject] ?? 'bg-brand-soft text-brand'
}

type Jenis = 'kompetisi' | 'challenge'
interface HistoryItem {
  competition: string
  subject: string
  score: number
  rank: number
  completion_time: number
  at: string
  code: string
  kind: Jenis
  ended: boolean
  points_by_difficulty: boolean
}
interface SubjectResult {
  kind: Jenis
  subject: string
  correct: number
  total: number
  pct: number
  recommendation: string
}
interface HasilRes {
  history: HistoryItem[]
  subjects: SubjectResult[]
}

const hasil = ref<HasilRes | null>(null)
const loading = ref(true)
const error = ref('')
const pilihan = [
  { jenis: 'kompetisi', label: 'Kompetisi' },
  { jenis: 'challenge', label: 'Challenge' },
] as const
const jenis = ref<Jenis>('kompetisi')
const label = computed(() => (jenis.value === 'challenge' ? 'challenge' : 'kompetisi'))
const jumlahAcara = (j: Jenis) => new Set(hasil.value?.history.filter((h) => h.kind === j).map((h) => h.code)).size

// dikelompokkan menurut kode acara (dua acara bisa bernama sama)
const acara = computed(() => {
  const per = new Map<string, { code: string; nama: string; selesai: boolean; standar: boolean; poin: number; mapel: HistoryItem[] }>()
  for (const h of hasil.value?.history ?? []) {
    if (h.kind !== jenis.value) continue
    const a = per.get(h.code) ?? { code: h.code, nama: h.competition, selesai: h.ended, standar: true, poin: 0, mapel: [] }
    a.standar &&= h.points_by_difficulty
    a.poin += h.score
    a.mapel.push(h)
    per.set(h.code, a)
  }
  return [...per.values()]
})
const subjects = computed(() => hasil.value?.subjects.filter((s) => s.kind === jenis.value) ?? [])

onMounted(async () => {
  try {
    hasil.value = await api<HasilRes>('/kuis/hasil')
    if (!jumlahAcara('kompetisi') && jumlahAcara('challenge')) jenis.value = 'challenge'
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    loading.value = false
  }
})

function waktu(detik: number) {
  const m = Math.floor(detik / 60)
  const s = detik % 60
  return `${m}:${String(s).padStart(2, '0')}`
}
function tanggal(iso: string) {
  return new Date(iso).toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' })
}
</script>

<template>
  <main class="mx-auto w-full max-w-xl px-4 pt-4 pb-28">
    <RouterLink :to="{ name: 'user-beranda' }" class="inline-flex h-11 items-center font-medium text-brand">← Beranda</RouterLink>
    <div class="mt-2 flex items-center gap-3">
      <img :src="mascotJuara" alt="" class="h-16 w-16 shrink-0 object-contain" />
      <h1 class="font-display text-2xl leading-tight font-semibold tracking-tight">Hasil &amp; Evaluasi</h1>
    </div>

    <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
    <p v-else-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>

    <template v-else-if="hasil">
      <div class="mt-4 grid grid-cols-2 gap-2" role="tablist" aria-label="Jenis hasil">
        <button
          v-for="p in pilihan"
          :key="p.jenis"
          type="button"
          role="tab"
          :aria-selected="jenis === p.jenis"
          class="h-11 rounded-full px-4 text-sm font-semibold"
          :class="jenis === p.jenis ? 'bg-teal-deep text-white' : 'bg-white text-ink'"
          @click="jenis = p.jenis"
        >{{ p.label }} ({{ jumlahAcara(p.jenis) }})</button>
      </div>

      <section class="mt-4 rounded-3xl bg-white p-4">
        <h2 class="font-display font-semibold">Riwayat {{ label }}</h2>
        <p v-if="!acara.length" class="mt-1 text-sm text-muted">Belum ada {{ label }} yang selesai dikerjakan.</p>
        <p v-else class="mt-1 text-sm text-muted">Peringkat dihitung per mapel dan baru dibuka setelah acara selesai.</p>
        <div v-for="a in acara" :key="a.code" class="mt-4 border-t border-line pt-3">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h3 class="truncate font-semibold" :title="a.nama">{{ a.nama }}</h3>
              <p class="text-sm text-muted">{{ a.selesai ? 'Selesai' : 'Masih berlangsung' }} · {{ a.standar ? 'Poin Standar' : 'Skor lain' }}</p>
            </div>
            <p class="shrink-0 text-sm text-muted">Total <b class="font-display text-ink tabular-nums">{{ a.poin }}</b> poin</p>
          </div>
          <ul class="mt-1 divide-y divide-line">
            <li v-for="h in a.mapel" :key="h.subject + h.at" class="flex items-start justify-between gap-3 py-3">
              <div class="min-w-0">
                <span v-if="h.subject" class="rounded-full px-2 py-0.5 text-xs font-medium" :class="subjectClass(h.subject)">{{ h.subject }}</span>
                <p class="text-sm text-muted">{{ tanggal(h.at) }} · {{ waktu(h.completion_time) }}</p>
              </div>
              <div class="shrink-0 text-right">
                <p class="font-display text-xl tabular-nums font-bold text-coral">{{ h.score }}</p>
                <p class="text-sm tabular-nums text-muted">{{ a.selesai ? `peringkat ${h.rank}` : 'peringkat menyusul' }}</p>
              </div>
            </li>
          </ul>
        </div>
      </section>

      <section class="mt-4 rounded-3xl bg-white p-4">
        <h2 class="font-display font-semibold">Ringkasan per mapel ({{ label }})</h2>
        <p v-if="!subjects.length" class="mt-1 text-sm text-muted">Belum ada data.</p>
        <BarList v-else :key="jenis" class="mt-3" :items="subjects.map((s) => ({ label: s.subject, value: s.pct, text: `${s.correct}/${s.total} benar` }))" :max="100" />

        <div v-if="subjects.length" class="mt-5 flex items-center gap-2">
          <img :src="mascotBulb" alt="" class="h-10 w-10 shrink-0 object-contain" />
          <h3 class="font-semibold">Rekomendasi belajar</h3>
        </div>
        <ul v-if="subjects.length" class="mt-2 space-y-2 text-sm">
          <li v-for="s in subjects" :key="s.subject" class="flex flex-wrap items-baseline gap-x-1.5">
            <span class="rounded-full px-2 py-0.5 font-medium" :class="subjectClass(s.subject)">{{ s.subject }}</span>
            <span class="text-muted">{{ s.recommendation }}</span>
          </li>
        </ul>
      </section>
    </template>
    <NavBawah />
  </main>
</template>
