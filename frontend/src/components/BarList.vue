<script setup lang="ts">
import { onMounted, ref } from 'vue'
// Grafik batang horizontal sederhana (tanpa library): satu baris = label + nilai + batang.
defineProps<{ items: { label: string; value: number; text?: string }[]; max: number }>()
const grown = ref(false) // animasi tumbuh (transform saja) setelah tampil
onMounted(() => setTimeout(() => (grown.value = true), 50))
</script>

<template>
  <ul class="space-y-3">
    <li v-for="i in items" :key="i.label" :title="`${i.label}: ${i.text ?? i.value}`">
      <div class="flex items-baseline justify-between gap-3 text-sm">
        <span class="min-w-0 truncate font-medium">{{ i.label }}</span>
        <span class="shrink-0 tabular-nums text-muted">{{ i.text ?? i.value }}</span>
      </div>
      <div class="mt-1 h-2.5 rounded-full bg-canvas">
        <div class="h-full origin-left rounded-full bg-brand transition-transform duration-500 ease-out" :class="grown ? 'scale-x-100' : 'scale-x-0'" :style="{ width: (max ? Math.min(100, (i.value / max) * 100) : 0) + '%' }" />
      </div>
    </li>
  </ul>
</template>
