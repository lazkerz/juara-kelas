<script setup lang="ts">
// Pratinjau tabel poin rumus tiered-v1 untuk satu batas waktu soal. Angka dihitung server (fungsi yang sama dengan penilaian attempt).
import { ref, watch } from 'vue'
import { api } from '@/api'

const props = defineProps<{
  base: number
  max: number
  tiers: number
  batasAwal: number // detik
  perkiraan?: { label: string; detik: number }[] // perkiraan batas waktu per tingkat kesulitan (hanya contoh)
}>()

interface Baris { from_ms: number; to_ms: number; points: number }
const batas = ref(props.batasAwal > 0 ? props.batasAwal : 60)
const rows = ref<Baris[]>([])
const error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0

const dtk = (ms: number) => (ms / 1000).toLocaleString('id-ID', { maximumFractionDigits: 1 })

async function muat() {
  const mine = ++seq
  const q = `base=${Number(props.base) || 0}&max=${Number(props.max) || 0}&tiers=${Number(props.tiers) || 0}&batas=${Number(batas.value) || 0}`
  try {
    const r = await api<{ rows: Baris[] }>(`/admin/skor/pratinjau?${q}`)
    if (mine !== seq) return
    rows.value = r.rows
    error.value = ''
  } catch (e) {
    if (mine !== seq) return
    rows.value = []
    error.value = e instanceof Error ? e.message : 'Pratinjau gagal dimuat'
  }
}
watch(() => [props.base, props.max, props.tiers, batas.value], () => { clearTimeout(timer); timer = setTimeout(muat, 300) }, { immediate: true })
</script>

<template>
  <div class="mt-3 rounded-2xl border border-line p-3">
    <p class="text-sm font-medium">Pratinjau poin (rumus bertingkat)</p>
    <p class="mt-1 text-sm text-muted">
      Batas waktu tiap soal berbeda: durasi total dibagi menurut bobot kesulitan, jadi soal sulit punya waktu lebih panjang dan tiap tingkatnya ikut lebih lebar.
      Tabel ini hanya contoh untuk satu batas waktu. Jawaban benar setelah waktu habis tetap dicatat benar tetapi mendapat 0 poin.
    </p>
    <label for="pv-batas" class="mt-2 block text-sm font-medium">Batas waktu contoh (detik)</label>
    <input id="pv-batas" v-model.number="batas" type="number" inputmode="numeric" min="1" max="18000" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
    <div v-if="perkiraan?.length" class="mt-2 flex flex-wrap gap-2">
      <button v-for="p in perkiraan" :key="p.label" type="button" class="h-10 rounded-full border border-line px-4 text-sm" @click="batas = p.detik">{{ p.label }} ± {{ p.detik }} dtk</button>
      <p class="w-full text-xs text-muted">Perkiraan bila campuran soal mudah, sedang, dan sulit sama banyak.</p>
    </div>
    <p v-if="error" role="alert" class="mt-2 text-sm text-danger">{{ error }}</p>
    <table v-else-if="rows.length" class="mt-2 w-full text-sm tabular-nums">
      <caption class="sr-only">Poin menurut waktu menjawab</caption>
      <thead><tr class="text-left text-muted"><th class="py-1 font-medium">Waktu menjawab</th><th class="py-1 text-right font-medium">Poin</th></tr></thead>
      <tbody>
        <tr v-for="(r, i) in rows" :key="r.from_ms" class="border-t border-line">
          <td class="py-1">{{ i === 0 ? '0' : '> ' + dtk(r.from_ms) }} – {{ i === rows.length - 1 ? '< ' + dtk(batas * 1000) : dtk(r.to_ms) }} dtk</td>
          <td class="py-1 text-right font-semibold">{{ r.points }}</td>
        </tr>
        <tr class="border-t border-line text-muted"><td class="py-1">≥ {{ dtk(batas * 1000) }} dtk (waktu habis) atau jawaban salah</td><td class="py-1 text-right font-semibold">0</td></tr>
      </tbody>
    </table>
  </div>
</template>
