<script setup lang="ts">
// Grafik batang berbentuk pil dengan tooltip (hover/fokus/ketuk). Sengaja komponen sendiri: ketukan hanya merender ulang 5 batang.
import { computed, onMounted, ref } from 'vue'

const props = defineProps<{ items: { label: string; count: number }[] }>()
const tip = ref<number | null>(null)
const grown = ref(false) // animasi tumbuh (transform saja) setelah tampil
onMounted(() => setTimeout(() => (grown.value = true), 50))

const maxBucket = computed(() => Math.max(0, ...props.items.map((b) => b.count)))
const axisMax = computed(() => Math.max(10, Math.ceil(maxBucket.value / 10) * 10))
const ticks = computed(() => [1, 0.75, 0.5, 0.25, 0].map((f) => Math.round(axisMax.value * f)))
const total = computed(() => props.items.reduce((n, b) => n + b.count, 0))
// batang berwarna tua = yang sedang disorot; bila tidak ada, batang tertinggi
const hi = computed(() => tip.value ?? props.items.findIndex((b) => b.count === maxBucket.value))
const pct = (n: number) => Math.round((n / (total.value || 1)) * 100)
</script>

<template>
  <div class="mt-5 flex gap-3" role="group" aria-label="Jumlah siswa per rentang nilai">
    <div class="relative h-52 w-7 text-right text-sm text-muted tabular-nums" aria-hidden="true">
      <span v-for="(t, i) in ticks" :key="i" class="absolute right-0 -translate-y-1/2" :style="{ top: i * 25 + '%' }">{{ t }}</span>
    </div>
    <div class="min-w-0 flex-1">
      <div class="relative h-52">
        <div class="absolute inset-0 flex flex-col justify-between" aria-hidden="true">
          <div v-for="i in 5" :key="i" class="border-t border-dashed border-line" />
        </div>
        <div class="relative grid h-full grid-cols-5 gap-2">
          <button v-for="(b, i) in items" :key="b.label" type="button" data-bar
            class="flex h-full w-full flex-col items-center justify-end rounded-full focus-visible:outline-2 focus-visible:outline-brand"
            :aria-label="`${b.label.replace('%', '')}: ${b.count} siswa (${pct(b.count)}%)`"
            @mouseenter="tip = i" @mouseleave="tip = null" @focus="tip = i" @blur="tip = null" @click="tip = i">
            <span class="relative w-full max-w-14" :style="{ height: Math.max(8, (b.count / axisMax) * 100) + '%' }">
              <span v-if="tip === i" class="absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 rounded-full bg-ink px-3 py-1 text-sm font-medium whitespace-nowrap text-white tabular-nums">{{ b.count }} siswa · {{ pct(b.count) }}%</span>
              <span v-else-if="tip === null && hi === i" class="absolute bottom-full left-1/2 mb-1 -translate-x-1/2 rounded-full bg-brand px-2 py-0.5 text-sm font-semibold text-white tabular-nums">{{ pct(b.count) }}%</span>
              <span class="block h-full w-full origin-bottom rounded-full [transition-property:transform,background-color] [transition-duration:500ms,150ms] ease-out"
                :class="[hi === i ? 'bg-brand' : 'bg-brand-mid/50', grown ? 'scale-y-100' : 'scale-y-0']" />
            </span>
          </button>
        </div>
      </div>
      <div class="mt-2 grid grid-cols-5 gap-2 text-center text-sm whitespace-nowrap text-muted">
        <span v-for="b in items" :key="b.label">{{ b.label.replace('%', '') }}</span>
      </div>
    </div>
  </div>
</template>
