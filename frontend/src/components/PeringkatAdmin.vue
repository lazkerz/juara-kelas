<script setup lang="ts">
// Hasil dan peringkat satu kompetisi untuk Admin: skor dan waktu saja (tanpa jawaban per soal). Per mapel; kompetisi campuran = satu entri "Campuran".
import { computed, onMounted, ref } from 'vue'
import { api } from '@/api'
import { csvHasil, peringkatSekolah, type Row } from '@/utils/hasilSekolah'

const props = defineProps<{ compId: number }>()
const data = ref<{ subjects: { id: number; name: string }[]; rows: Row[] }>({ subjects: [], rows: [] })
const loading = ref(true)
const error = ref('')
const mapel = ref(0)
const cari = ref('')
const sekolah = ref(0) // 0 = semua sekolah

async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await api(`/admin/kompetisi/${props.compId}/peringkat`)
    if (!data.value.subjects.some((s) => s.id === mapel.value)) mapel.value = data.value.subjects[0]?.id ?? 0
    if (!data.value.rows.some((r) => r.school_id === sekolah.value)) sekolah.value = 0
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    loading.value = false
  }
}
onMounted(load)

const daftarSekolah = computed(() => [...new Map(data.value.rows.map((r) => [r.school_id, r.school]))].sort((a, b) => a[1].localeCompare(b[1])))
const diSekolah = computed(() => peringkatSekolah(data.value.rows))
const milik = computed(() => (sekolah.value ? data.value.rows.filter((r) => r.school_id === sekolah.value) : data.value.rows))
const semua = computed(() => milik.value.filter((r) => r.subject_id === mapel.value))
const nomor = (r: Row) => (sekolah.value ? (diSekolah.value.get(r) ?? 0) : r.rank)
const selesai = computed(() => semua.value.filter((r) => r.status === 'finished').length)
const tampil = computed(() => {
  const q = cari.value.trim().toLowerCase()
  return semua.value.filter((r) => !q || r.name.toLowerCase().includes(q) || r.school.toLowerCase().includes(q))
})
function unduh() {
  const nama = daftarSekolah.value.find(([id]) => id === sekolah.value)?.[1] ?? 'semua sekolah'
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([csvHasil(milik.value, new Map(data.value.subjects.map((s) => [s.id, s.name])), diSekolah.value)], { type: 'text/csv' }))
  a.download = `hasil-${nama.toLowerCase().replace(/[^a-z0-9]+/g, '-')}.csv`
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}
const waktu = (d: number) => `${Math.floor(d / 60)}:${String(d % 60).padStart(2, '0')}`
</script>

<template>
  <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Peringkat hasil">
    <div class="flex items-center justify-between gap-2">
      <h2 class="font-semibold">Peringkat hasil</h2>
      <span class="flex shrink-0 gap-2">
        <button type="button" class="flex h-10 w-10 items-center justify-center rounded-full border border-line text-brand disabled:opacity-60" aria-label="Muat ulang" title="Muat ulang" :disabled="loading" @click="load">
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7" /></svg>
        </button>
        <button v-if="data.rows.length" type="button" class="flex h-10 items-center gap-1.5 rounded-full border border-line px-3 text-xs font-semibold text-brand disabled:opacity-60" aria-label="Unduh CSV" title="Unduh CSV" :disabled="loading" @click="unduh">
          <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4v11m-5-4 5 5 5-5M5 20h14" /></svg>
          CSV
        </button>
      </span>
    </div>
    <p v-if="error" role="alert" class="mt-2 text-sm text-danger">{{ error }}</p>
    <p v-else-if="loading" class="mt-2 text-sm text-muted">Memuat...</p>
    <p v-else-if="!data.rows.length" class="mt-2 text-sm text-muted">Belum ada siswa yang mengerjakan.</p>
    <template v-else>
      <div v-if="data.subjects.length > 1" class="mt-2 flex flex-wrap gap-2" role="group" aria-label="Pilih mapel">
        <button v-for="s in data.subjects" :key="s.id" type="button" :aria-pressed="mapel === s.id" class="h-11 rounded-full border px-4 text-sm font-medium" :class="mapel === s.id ? 'border-brand bg-brand text-white' : 'border-line bg-white'" @click="mapel = s.id">{{ s.name }}</button>
      </div>
      <select v-model.number="sekolah" aria-label="Saring sekolah" class="mt-2 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
        <option :value="0">Semua sekolah ({{ daftarSekolah.length }})</option>
        <option v-for="[id, nama] in daftarSekolah" :key="id" :value="id">{{ nama }}</option>
      </select>
      <p class="mt-2 text-sm text-muted tabular-nums"><b class="text-ink">{{ selesai }}</b> selesai · {{ semua.length - selesai }} masih mengerjakan</p>
      <input v-model="cari" type="search" aria-label="Cari siswa atau sekolah" placeholder="Cari nama siswa atau sekolah" class="mt-2 h-12 w-full rounded-full border border-line bg-white px-4 text-base" />
      <ul class="mt-2 divide-y divide-line">
        <li v-for="r in tampil" :key="r.subject_id + r.name + r.rank + r.class + r.school_id" class="flex items-center gap-3 py-2">
          <span class="w-10 shrink-0 text-center font-display text-sm font-bold" :class="nomor(r) && nomor(r) <= 3 ? 'text-brand' : 'text-muted'">{{ nomor(r) ? '#' + nomor(r) : '—' }}</span>
          <span class="min-w-0 flex-1">
            <span class="block truncate font-medium">{{ r.name }}</span>
            <span class="block truncate text-sm text-muted"><template v-if="r.class">{{ r.class }} · </template><template v-if="!sekolah">{{ r.school }}</template><template v-else-if="r.rank">Semua sekolah #{{ r.rank }}</template></span>
          </span>
          <span class="shrink-0 text-right tabular-nums">
            <span v-if="r.status === 'finished'" class="block font-display font-semibold">{{ r.score }}</span>
            <span v-else class="block text-sm text-muted">Mengerjakan</span>
            <span v-if="r.status === 'finished'" class="block text-xs text-muted">{{ waktu(r.seconds) }}</span>
          </span>
        </li>
      </ul>
      <p v-if="!tampil.length" class="mt-2 text-sm text-muted">Tidak ada yang cocok.</p>
    </template>
  </section>
</template>
