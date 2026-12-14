<script setup lang="ts">
// Carousel promo: bergeser otomatis ke kiri, bisa diusap. Berhenti saat disentuh/difokus, lewat tombol Jeda, atau bila HP meminta tanpa animasi.
import { computed, onMounted, onUnmounted, ref } from 'vue'

const props = defineProps<{ slides: { src: string; alt: string }[] }>()
const emit = defineEmits<{ gagal: [src: string] }>()
const banyak = computed(() => props.slides.length > 1)
// salinan slide pertama di ujung: putaran terakhir tetap bergerak ke kiri, lalu lompat diam-diam ke awal
const tampil = computed(() => (banyak.value ? [...props.slides, props.slides[0]!] : props.slides))
const rel = ref<HTMLElement>()
const aktif = ref(0)
const jeda = ref(window.matchMedia('(prefers-reduced-motion: reduce)').matches)
let ditahan = false
let timer: ReturnType<typeof setInterval> | undefined

const posisi = () => Math.round(rel.value!.scrollLeft / (rel.value!.clientWidth || 1))
const catat = () => (aktif.value = posisi() % props.slides.length)
function geser() {
  const el = rel.value
  if (!el || jeda.value || ditahan || document.hidden || !banyak.value) return
  let n = posisi()
  if (n >= props.slides.length) {
    el.scrollTo({ left: 0, behavior: 'instant' })
    n = 0
  }
  el.scrollTo({ left: (n + 1) * el.clientWidth, behavior: 'smooth' })
}
const tahan = (v: boolean) => (ditahan = v)
onMounted(() => (timer = setInterval(geser, 3500)))
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <div role="region" aria-roledescription="carousel" aria-label="Promo">
    <div
      ref="rel"
      class="flex snap-x snap-mandatory overflow-x-auto rounded-3xl [scrollbar-width:none]"
      @scroll.passive="catat"
      @mousedown="tahan(true)"
      @mouseup="tahan(false)"
      @mouseleave="tahan(false)"
      @touchstart.passive="tahan(true)"
      @touchend.passive="tahan(false)"
      @touchcancel.passive="tahan(false)"
    >
      <img v-for="(s, n) in tampil" :key="n" :src="s.src" :alt="s.alt" :aria-hidden="n >= slides.length || undefined" draggable="false" @error="emit('gagal', s.src)" class="aspect-[11/4] w-full shrink-0 snap-start object-cover" />
    </div>
    <div v-if="banyak" class="flex items-center justify-center gap-1.5">
      <span v-for="(_, n) in slides" :key="n" class="h-2 rounded-full" :class="n === aktif ? 'w-5 bg-teal-deep' : 'w-2 bg-line'" aria-hidden="true" />
      <button type="button" class="ml-2 flex h-11 min-w-11 items-center justify-center text-sm font-semibold text-teal-deep" :aria-pressed="jeda" @click="jeda = !jeda">{{ jeda ? 'Putar' : 'Jeda' }}</button>
    </div>
  </div>
</template>
