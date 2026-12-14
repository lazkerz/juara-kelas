<script lang="ts">
// berkas dan halaman terakhir diingat selama halaman admin terbuka, supaya tidak memilih ulang tiap soal
let berkasTerakhir: File | undefined
let halamanTerakhir = 1
</script>

<script setup lang="ts">
// Potong gambar/tabel dari halaman PDF di browser (PDF tidak dikirim ke server): geser kotak, potongannya jadi gambar soal.
import { computed, onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { pdfjs, potongKanvas, LEBAR_RENDER } from '@/utils/gambarPdf'

const props = defineProps<{ maxBytes: number }>()
const emit = defineEmits<{ ambil: [gambar: File]; close: [] }>()

const kanvas = useTemplateRef<HTMLCanvasElement>('kanvas')
const nama = ref('')
const halaman = ref(1)
const jumlah = ref(0)
const sibuk = ref(false)
const error = ref('')
// kotak pilihan sebagai pecahan 0..1 dari halaman, tidak bergantung ukuran tampil
const kotak = ref<{ x0: number; y0: number; x1: number; y1: number } | null>(null)
const pilihan = computed(() => {
  const k = kotak.value
  return k && { x: Math.min(k.x0, k.x1), y: Math.min(k.y0, k.y1), w: Math.abs(k.x1 - k.x0), h: Math.abs(k.y1 - k.y0) }
})
const cukupBesar = computed(() => !!pilihan.value && pilihan.value.w > 0.03 && pilihan.value.h > 0.02)

let tugas: ReturnType<typeof pdfjs.getDocument> | undefined
let dok: Awaited<ReturnType<typeof pdfjs.getDocument>['promise']> | undefined
let render: { cancel: () => void; promise: Promise<unknown> } | undefined

async function tampilkan(n: number) {
  if (!dok) return
  halaman.value = halamanTerakhir = Math.min(Math.max(n, 1), jumlah.value)
  kotak.value = null
  sibuk.value = true
  try {
    render?.cancel()
    await render?.promise.catch(() => {})
    const page = await dok.getPage(halaman.value)
    const c = kanvas.value
    if (!c) return
    const viewport = page.getViewport({ scale: LEBAR_RENDER / page.getViewport({ scale: 1 }).width })
    c.width = Math.floor(viewport.width)
    c.height = Math.floor(viewport.height)
    render = page.render({ canvas: c, viewport })
    await render.promise
    sibuk.value = false
  } catch (e) {
    if (e instanceof Error && e.name === 'RenderingCancelledException') return
    sibuk.value = false
    error.value = 'Halaman tidak bisa ditampilkan'
  }
}

async function buka(file: File, mulai = 1) {
  error.value = ''
  sibuk.value = true
  try {
    await tugas?.destroy()
    tugas = pdfjs.getDocument({ data: new Uint8Array(await file.arrayBuffer()) })
    dok = await tugas.promise
    berkasTerakhir = file
    nama.value = file.name
    jumlah.value = dok.numPages
    await tampilkan(mulai)
  } catch {
    dok = undefined
    jumlah.value = 0
    sibuk.value = false
    error.value = 'PDF tidak bisa dibuka (rusak atau berkata sandi)'
  }
}
function pilihBerkas(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (file) buka(file)
}

function titik(e: PointerEvent) {
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const jepit = (v: number) => Math.min(Math.max(v, 0), 1)
  return { x: jepit((e.clientX - r.left) / r.width), y: jepit((e.clientY - r.top) / r.height) }
}
function mulaiGeser(e: PointerEvent) {
  if (sibuk.value) return
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  const p = titik(e)
  kotak.value = { x0: p.x, y0: p.y, x1: p.x, y1: p.y }
}
function geser(e: PointerEvent) {
  if (!kotak.value || !(e.currentTarget as HTMLElement).hasPointerCapture(e.pointerId)) return
  const p = titik(e)
  kotak.value = { ...kotak.value, x1: p.x, y1: p.y }
}

async function ambil() {
  const src = kanvas.value
  const p = pilihan.value
  if (!src || !p || !cukupBesar.value) return
  const hasil = await potongKanvas(src, p.x * src.width, p.y * src.height, p.w * src.width, p.h * src.height, props.maxBytes)
  if (hasil) emit('ambil', hasil)
  else error.value = 'Potongan terlalu besar, pilih area yang lebih kecil'
}

onMounted(() => {
  if (berkasTerakhir) buka(berkasTerakhir, halamanTerakhir)
})
onUnmounted(() => {
  render?.cancel()
  tugas?.destroy()
})
</script>

<template>
  <div class="fixed inset-0 z-40 flex flex-col bg-canvas" role="dialog" aria-label="Potong gambar dari PDF">
    <header class="flex items-center justify-between gap-2 bg-white px-4 py-3">
      <div class="min-w-0">
        <p class="truncate font-semibold">Potong dari PDF</p>
        <p class="truncate text-sm text-muted">{{ nama || 'Belum ada berkas' }}</p>
      </div>
      <label class="flex h-11 shrink-0 cursor-pointer items-center rounded-full px-3 font-medium text-brand focus-within:outline-2 focus-within:outline-brand">
        {{ jumlah ? 'Ganti PDF' : 'Pilih PDF' }}
        <input type="file" accept="application/pdf,.pdf" class="sr-only" aria-label="Berkas PDF untuk dipotong" @change="pilihBerkas" />
      </label>
    </header>
    <p v-if="error" role="alert" class="bg-white px-4 py-2 text-danger">{{ error }}</p>

    <main class="flex-1 overflow-auto p-3">
      <p v-if="!jumlah && !sibuk" class="rounded-3xl bg-white p-4 text-muted">Pilih berkas PDF soalnya, buka halamannya, lalu geser jari atau mouse di sekitar gambar atau tabel.</p>
      <p v-if="sibuk" class="text-center text-muted" role="status">Menampilkan halaman...</p>
      <!-- touch-none: geser jari = membuat kotak, bukan menggulung -->
      <div v-show="jumlah" class="relative mx-auto w-full max-w-2xl cursor-crosshair touch-none select-none" @pointerdown="mulaiGeser" @pointermove="geser">
        <canvas ref="kanvas" class="block h-auto w-full bg-white" />
        <div v-if="pilihan" class="pointer-events-none absolute border-2 border-brand bg-brand/15" :style="{ left: pilihan.x * 100 + '%', top: pilihan.y * 100 + '%', width: pilihan.w * 100 + '%', height: pilihan.h * 100 + '%' }" />
      </div>
    </main>

    <footer class="space-y-3 bg-white p-4">
      <div v-if="jumlah" class="flex items-center justify-center gap-3">
        <button type="button" class="h-11 rounded-full border border-line px-4 font-medium disabled:opacity-40" :disabled="halaman <= 1" @click="tampilkan(halaman - 1)">← Hal.</button>
        <span class="tabular-nums">{{ halaman }} / {{ jumlah }}</span>
        <button type="button" class="h-11 rounded-full border border-line px-4 font-medium disabled:opacity-40" :disabled="halaman >= jumlah" @click="tampilkan(halaman + 1)">Hal. →</button>
      </div>
      <div class="flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="emit('close')">Batal</button>
        <button type="button" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white disabled:opacity-60" :disabled="!cukupBesar || sibuk" @click="ambil">Pakai potongan</button>
      </div>
    </footer>
  </div>
</template>
