<script lang="ts">
export interface Acara {
  code: string
  name: string
  kind: 'kompetisi' | 'challenge'
}
export const jenisAcara = (a: Acara) => (a.kind === 'challenge' ? 'Challenge' : 'Kompetisi')
</script>

<script setup lang="ts">
// Pilihan acara bila siswa punya lebih dari satu Kompetisi/Challenge yang berjalan (gaya sama dengan tab mapel di Peringkat).
defineProps<{ daftar: Acara[]; aktif?: string }>()
defineEmits<{ pilih: [code: string] }>()
</script>

<template>
  <div v-if="daftar.length > 1" class="flex gap-2 overflow-x-auto pb-1" role="tablist" aria-label="Pilih kompetisi atau challenge">
    <button
      v-for="a in daftar"
      :key="a.code"
      type="button"
      role="tab"
      :aria-selected="aktif === a.code"
      class="h-11 shrink-0 rounded-full px-4 text-sm font-semibold"
      :class="aktif === a.code ? 'bg-teal-deep text-white' : 'bg-white text-ink'"
      @click="$emit('pilih', a.code)"
    >{{ jenisAcara(a) }}: {{ a.name }}</button>
  </div>
</template>
