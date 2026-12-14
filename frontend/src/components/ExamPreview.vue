<script setup lang="ts">
// Pratinjau "sebagai siswa": satu versi ujian yang diacak (soal + pilihan), layar penuh, cocok di HP.
import { computed, onMounted, ref } from 'vue'
import { api } from '@/api'
import { rich } from '@/utils/rich'
import PilihanPernyataan from '@/components/PilihanPernyataan.vue'

const props = defineProps<{ compId: number; subjects: { subject_id: number; name: string; n: number }[] }>()
const emit = defineEmits<{ close: [] }>()

interface Exam {
  seed: number
  code: string
  duration_minutes: number
  questions: { id: number; type: string; seq: number; passage_id?: number; has_image?: boolean; text: string; options: { id: number; label: string; text: string }[] }[]
  passages: Record<string, { title: string; body: string }>
}
const exam = ref<Exam | null>(null)
const i = ref(0)
const picked = ref<Record<number, number[]>>({}) // id soal -> id pilihan (lebih dari satu hanya pada PG kompleks)
function tandai(soal: { id: number; type: string }, id: number) {
  const p = picked.value[soal.id] ?? []
  picked.value[soal.id] = soal.type !== 'multi' ? [id] : p.includes(id) ? p.filter((x) => x !== id) : [...p, id]
}
const error = ref('')
const mapel = ref(0) // 0 = belum memilih mapel

async function load(seed?: number) {
  error.value = ''
  try {
    exam.value = await api<Exam>(`/admin/kompetisi/${props.compId}/pratinjau?mapel=${mapel.value}${seed ? `&seed=${seed}` : ''}`)
    i.value = 0
    picked.value = {}
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  }
}
function pilih(id: number) {
  mapel.value = id
  load()
}
function ganti() {
  mapel.value = 0
  exam.value = null
}
onMounted(() => {
  if (props.subjects.length === 1) pilih(props.subjects[0]!.subject_id)
})

const q = computed(() => exam.value?.questions[i.value])
const passage = computed(() => (q.value?.passage_id ? exam.value?.passages[q.value.passage_id] : undefined))
const done = computed(() => Object.values(picked.value).filter((p) => p.length).length)
</script>

<template>
  <div class="fixed inset-0 z-30 flex flex-col bg-canvas" role="dialog" aria-label="Pratinjau siswa">
    <header class="flex items-center justify-between gap-2 bg-white px-4 py-3">
      <div class="min-w-0">
        <p class="truncate font-semibold">Pratinjau siswa</p>
        <p v-if="!mapel" class="text-sm text-muted">Pilih mapel dulu</p>
        <p v-else class="text-sm text-muted">{{ subjects.find((s) => s.subject_id === mapel)?.name }} · Kode <b class="tabular-nums">{{ exam?.code ?? '...' }}</b></p>
      </div>
      <div class="flex shrink-0 gap-2">
        <button v-if="exam && subjects.length > 1" class="h-11 rounded-full px-3 font-medium text-brand" @click="ganti">Ganti mapel</button>
        <button v-if="exam" class="h-11 rounded-full px-3 font-medium text-brand" @click="load()">Acak ulang</button>
        <button class="h-11 rounded-full border border-line px-4 font-medium" @click="emit('close')">Tutup</button>
      </div>
    </header>

    <p class="bg-brand-soft px-4 py-2 text-center text-sm text-brand">Ini simulasi tampilan siswa. Jawaban tidak disimpan.</p>
    <main v-if="!mapel" class="mx-auto w-full max-w-xl flex-1 overflow-y-auto px-4 py-4">
      <p v-if="!subjects.length" class="rounded-3xl bg-white p-4 text-muted">Belum ada soal yang lengkap. Tambah soal dulu untuk melihat pratinjau.</p>
      <ul v-else class="space-y-3">
        <li v-for="s in subjects" :key="s.subject_id">
          <button type="button" class="flex min-h-14 w-full items-center justify-between gap-3 rounded-3xl bg-white p-4 text-left" @click="pilih(s.subject_id)">
            <span class="font-medium">{{ s.name }}</span>
            <span class="text-sm text-muted">{{ s.n }} soal →</span>
          </button>
        </li>
      </ul>
    </main>
    <p v-else-if="error" role="alert" class="m-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
    <p v-else-if="exam && !exam.questions.length" class="m-4 rounded-3xl bg-white p-4 text-muted">Belum ada soal yang lengkap. Tambah soal dulu untuk melihat pratinjau.</p>

    <main v-else-if="q" class="mx-auto w-full max-w-xl flex-1 overflow-y-auto px-4 py-4">
      <div class="flex items-center justify-between text-sm text-muted">
        <span class="tabular-nums">Soal {{ i + 1 }} dari {{ exam!.questions.length }}</span>
        <span class="tabular-nums">Terjawab {{ done }}</span>
      </div>
      <div class="mt-2 h-2 rounded-full bg-white"><div class="h-full rounded-full bg-brand transition-transform duration-300" :style="{ width: ((i + 1) / exam!.questions.length) * 100 + '%' }" /></div>

      <section v-if="passage" class="mt-4 rounded-3xl bg-white p-4">
        <p class="text-sm font-semibold text-brand">{{ passage.title || 'Bacaan' }}</p>
        <p class="mt-1 whitespace-pre-line" v-html="rich(passage.body)" />
      </section>

      <section class="mt-4 rounded-3xl bg-white p-4">
        <p class="font-medium" v-html="rich(q.text)" />
        <img v-if="q.has_image" :src="`/api/admin/soal/${q.id}/gambar`" alt="Gambar soal" class="mt-3 max-h-64 w-full rounded-2xl object-contain" />
        <p v-if="q.type === 'multi'" class="mt-2 text-sm text-muted">Pilih semua jawaban yang benar (bisa lebih dari satu).</p>
        <PilihanPernyataan v-if="q.type === 'statements'" :key="q.id" class="mt-4" :options="q.options" :pilihan="picked[q.id] ?? []" @pilih="(v) => (picked[q!.id] = v)" />
        <div v-else class="mt-4 space-y-2" :role="q.type === 'multi' ? 'group' : 'radiogroup'" :aria-label="`Pilihan soal ${i + 1}`">
          <button v-for="o in q.options" :key="o.id" type="button" :role="q.type === 'multi' ? 'checkbox' : 'radio'" :aria-checked="!!picked[q.id]?.includes(o.id)"
            class="flex min-h-12 w-full items-start gap-3 rounded-2xl border px-3 py-3 text-left" :class="picked[q.id]?.includes(o.id) ? 'border-brand bg-brand-soft' : 'border-line'"
            @click="tandai(q, o.id)">
            <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-sm font-semibold" :class="picked[q.id]?.includes(o.id) ? 'bg-brand text-white' : 'bg-canvas'">{{ o.label }}</span>
            <span v-html="rich(o.text)" />
          </button>
        </div>
      </section>
    </main>

    <footer v-if="q" class="flex gap-3 bg-white p-4">
      <button class="h-12 flex-1 rounded-full border border-line font-medium disabled:opacity-40" :disabled="i === 0" @click="i--">Sebelumnya</button>
      <button v-if="i < exam!.questions.length - 1" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white" @click="i++">Berikutnya</button>
      <button v-else class="h-12 flex-1 rounded-full bg-ok font-semibold text-white" @click="emit('close')">Selesai (pratinjau)</button>
    </footer>
  </div>
</template>
