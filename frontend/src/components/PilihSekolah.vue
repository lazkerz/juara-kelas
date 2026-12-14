<script setup lang="ts">
// Pemilih satu sekolah: kotak cari + pilihan dibatasi (200 <option> sekaligus melewati anggaran 5 ms per ketukan).
import { computed, ref } from 'vue'

// semua: bila diisi, ada pilihan tambahan bernilai 0 (untuk saringan daftar, mis. "Semua sekolah").
const props = defineProps<{ id: string; schools: { id: number; name: string }[]; semua?: string }>()
const model = defineModel<number | null>({ required: true })
const SHOWN = 20
const query = ref('')
const matches = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? props.schools.filter((s) => s.name.toLowerCase().includes(q)) : props.schools
})
// Sekolah terpilih selalu ada di pilihan, walau tidak cocok dengan pencarian.
const options = computed(() => {
  const list = matches.value.slice(0, SHOWN)
  if (!model.value || list.some((s) => s.id === model.value)) return list
  return [{ id: model.value, name: props.schools.find((s) => s.id === model.value)?.name ?? `Sekolah #${model.value}` }, ...list]
})
</script>

<template>
  <input v-if="schools.length > SHOWN" v-model="query" type="search" aria-label="Cari sekolah" placeholder="Cari nama sekolah" @keydown.enter.prevent
    class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
  <select :id="id" v-model="model" :required="!semua" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
    <option v-if="semua" :value="0">{{ semua }}</option>
    <option v-else :value="null" disabled>Pilih sekolah</option>
    <option v-for="s in options" :key="s.id" :value="s.id">{{ s.name }}</option>
  </select>
  <p v-if="matches.length > SHOWN" class="mt-1 text-sm text-muted">Pilihan berisi {{ SHOWN }} dari {{ matches.length }} sekolah. Ketik nama untuk mencari.</p>
  <p v-else-if="schools.length && !matches.length" class="mt-1 text-sm text-danger">Tidak ada sekolah yang cocok.</p>
  <p v-else-if="!schools.length" class="mt-1 text-sm text-muted">Belum ada sekolah. Tambahkan dulu di menu Sekolah.</p>
</template>
