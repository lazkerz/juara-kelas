<script setup lang="ts">
// Lembar tulis/ubah satu soal: jenis, mapel, tingkat, soal, pilihan + kunci, bacaan (opsional), pembahasan.
import { computed, defineAsyncComponent, ref } from 'vue'
import { api } from '@/api'
import { toast } from '@/composables/useToast'
import { rich } from '@/utils/rich'
import { kompresGambar } from '@/utils/gambarWebp'

export type JenisSoal = 'single' | 'multi' | 'truefalse' | 'statements'
export interface Question {
  id: number
  type: JenisSoal
  subject_id: number
  subject: string
  difficulty: string
  text: string
  explanation: string
  point: number
  status: string
  source: string
  source_no: number | null
  flags: string[]
  passage_id: number | null
  has_image?: boolean
  options: { id: number; label: string; text: string; is_correct: boolean }[]
}
export interface Passage {
  id: number
  title: string
  body: string
}

const props = defineProps<{
  compId: number
  question?: Question
  subjects: { subject_id: number; name: string }[]
  passages: Passage[]
}>()
const emit = defineEmits<{ saved: []; close: [] }>()

const labels = ['A', 'B', 'C', 'D']
const q = props.question
const f = ref({
  type: (q?.type ?? 'single') as JenisSoal,
  subject_id: q?.subject_id ?? props.subjects[0]?.subject_id ?? 0,
  difficulty: q?.difficulty ?? 'medium',
  text: q?.text ?? '',
  explanation: q?.explanation ?? '',
  point: q?.point ?? 0,
  options: labels.map((l) => (q?.type === 'truefalse' ? '' : (q?.options.find((o) => o.label === l)?.text ?? ''))),
  correct: q?.options.filter((o) => o.is_correct).map((o) => o.label) ?? [],
  // tabel Benar/Salah: '' = belum dipilih. Draf tanpa kunci tidak boleh otomatis tampak "semua Salah".
  bs: labels.map((l) => {
    const o = q?.type === 'statements' && !q.flags.includes('tanpa_kunci') ? q.options.find((x) => x.label === l) : undefined
    return o ? (o.is_correct ? 'B' : 'S') : ''
  }),
  passage: q?.passage_id ? String(q.passage_id) : '', // '' = tanpa, 'new' = tulis baru, angka = bacaan yang ada
})
const np = ref({ title: '', body: '' })
const error = ref('')
const saving = ref(false)
const levelName: Record<string, string> = { easy: 'Mudah', medium: 'Sedang', hard: 'Sulit', very_hard: 'Sangat Sulit' }
const preview = computed(() => rich(f.value.text))
const jenisName: Record<JenisSoal, string> = { single: 'PG biasa', multi: 'PG kompleks', truefalse: 'Benar/Salah', statements: 'Tabel B/S' }
const BENAR_SALAH = ['Benar', 'Salah']
const baris = computed(() => (f.value.type === 'truefalse' ? labels.slice(0, 2) : labels))
function gantiJenis(j: JenisSoal) {
  if (f.value.type === j) return
  // kunci lama hanya dibawa antara PG biasa -> PG kompleks; selain itu dipilih ulang supaya tidak tertandai diam-diam
  if (!(f.value.type === 'single' && j === 'multi')) f.value.correct = []
  f.value.type = j
}
function tandai(l: string) {
  const c = f.value.correct
  f.value.correct = f.value.type !== 'multi' ? [l] : c.includes(l) ? c.filter((x) => x !== l) : [...c, l].sort()
}

// Gambar soal (opsional; apa pun sampai 5 MB, dikompres menjadi WebP): diunggah setelah soal tersimpan (soal baru baru punya id).
const MAX_GAMBAR = 1 << 20
const gambar = ref<File | null>(null)
const gambarUrl = ref(q?.has_image ? `/api/admin/soal/${q.id}/gambar` : '')
const mengompres = ref(false) // Simpan ditahan supaya gambar yang masih diproses tidak tertinggal
async function pilihGambar(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  mengompres.value = true
  try {
    pakaiGambar(await kompresGambar(file))
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Gambar gagal diproses'
  } finally {
    mengompres.value = false
  }
}
function pakaiGambar(file: File) {
  error.value = ''
  gambar.value = file
  gambarUrl.value = URL.createObjectURL(file)
}
// potong gambar/tabel dari halaman PDF; dimuat hanya saat dipakai (pustaka PDF besar)
const PotongPdf = defineAsyncComponent(() => import('@/components/PotongPdf.vue'))
const potong = ref(false)
function terimaPotongan(file: File) {
  pakaiGambar(file)
  potong.value = false
}
function buangGambar() {
  gambar.value = null
  gambarUrl.value = ''
}
async function kirimGambar(id: number) {
  if (!gambar.value && !(q?.has_image && !gambarUrl.value)) return
  const res = await fetch(`/api/admin/soal/${id}/gambar`, { method: gambar.value ? 'PUT' : 'DELETE', credentials: 'same-origin', body: gambar.value ?? undefined })
  if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error ?? 'Gambar gagal disimpan')
}

// Tempel soal utuh (mis. dari chat AI): "16. Soal ... a. x b. y c. z d. w" -> isi soal + 4 pilihan. Lambang (², →, ∞) dipertahankan apa adanya.
function onPasteSoal(e: ClipboardEvent) {
  if (f.value.type === 'truefalse' || f.value.type === 'statements') return // pilihannya tetap; jangan memotong teks yang ditempel
  const raw = (e.clipboardData?.getData('text') ?? '').trim()
  const marks = [...raw.matchAll(/(?:^|\s)([a-dA-D])[.)]\s+/g)]
  const last = marks.slice(-4)
  if (last.length < 4 || last.map((m) => m[1]?.toLowerCase()).join('') !== 'abcd') return
  e.preventDefault()
  const start = last.map((m) => m.index! + m[0].length - m[0].trimStart().length) // awal penanda (tanpa spasi depan)
  f.value.text = raw.slice(0, start[0]).replace(/^\d+[.)]\s*/, '').trim()
  f.value.options = last.map((m, i) => raw.slice(start[i]! + m[0].trimStart().length, start[i + 1]).trim())
}

async function save() {
  error.value = ''
  const v = f.value
  const tabel = v.type === 'statements'
  const isi = v.options.reduce((akhir, teks, i) => (teks.trim() ? i + 1 : akhir), 0) // pernyataan 3-4 boleh dikosongkan
  const n = v.correct.length
  if (tabel) {
    if (isi < 2 || v.options.slice(0, isi).some((t) => !t.trim())) error.value = 'Isi 2 sampai 4 pernyataan secara berurutan'
    else if (v.bs.slice(0, isi).includes('')) error.value = 'Pilih Benar atau Salah untuk setiap pernyataan'
  } else if (v.type === 'multi' ? n < 2 || n > 3 : n !== 1) {
    error.value = v.type === 'multi' ? 'Tandai 2 atau 3 jawaban yang benar' : 'Tandai satu jawaban yang benar'
  }
  if (error.value) return
  saving.value = true
  const body = {
    subject_id: v.subject_id,
    difficulty: v.difficulty,
    text: v.text,
    explanation: v.explanation,
    point: Number(v.point) || 0,
    passage_id: /^\d+$/.test(v.passage) ? Number(v.passage) : 0,
    new_passage: v.passage === 'new' ? np.value : null,
    type: v.type,
    options: (tabel ? labels.slice(0, isi) : baris.value).map((l, i) => ({ label: l, text: v.type === 'truefalse' ? BENAR_SALAH[i] : v.options[i] })),
    correct: tabel ? labels.slice(0, isi).filter((_, i) => v.bs[i] === 'B').join('') : v.correct.join(''),
  }
  try {
    const r = q ? await api<{ id: number }>(`/admin/soal/${q.id}`, 'PATCH', body) : await api<{ id: number }>(`/admin/kompetisi/${props.compId}/soal`, 'POST', body)
    await kirimGambar(r.id)
    toast('Soal disimpan')
    emit('saved')
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    saving.value = false
  }
}

const input = 'mt-1 w-full rounded-2xl border border-line bg-white px-4 py-3 text-base focus:border-brand focus:outline-2 focus:outline-brand'
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="emit('close')">
    <form class="mx-auto max-h-[92vh] w-full max-w-xl overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Editor soal" @submit.prevent="save">
      <h2 class="text-xl font-semibold">{{ q ? 'Ubah soal' : 'Tulis soal' }}</h2>

      <div class="mt-4">
        <span class="block font-medium">Jenis soal</span>
        <div class="mt-1 grid auto-rows-[2.5rem] grid-cols-2 rounded-3xl border border-line p-1 md:grid-cols-4" role="radiogroup" aria-label="Jenis soal">
          <button v-for="(n, k) in jenisName" :key="k" type="button" role="radio" :aria-checked="f.type === k"
            class="rounded-full text-sm font-medium" :class="f.type === k ? 'bg-brand text-white' : 'text-muted'" @click="gantiJenis(k)">{{ n }}</button>
        </div>
      </div>

      <div class="mt-4 grid gap-3 md:grid-cols-2">
        <div>
          <label for="q-mapel" class="block font-medium">Mapel</label>
          <select id="q-mapel" v-model.number="f.subject_id" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
            <option v-for="s in subjects" :key="s.subject_id" :value="s.subject_id">{{ s.name }}</option>
          </select>
        </div>
        <div>
          <span class="block font-medium">Tingkat</span>
          <div class="mt-1 grid auto-rows-[2.5rem] grid-cols-2 rounded-3xl border border-line p-1" role="radiogroup" aria-label="Tingkat kesulitan">
            <button v-for="(n, k) in levelName" :key="k" type="button" role="radio" :aria-checked="f.difficulty === k"
              class="flex-1 rounded-full text-sm font-medium" :class="f.difficulty === k ? 'bg-brand text-white' : 'text-muted'" @click="f.difficulty = k">{{ n }}</button>
          </div>
        </div>
      </div>

      <label for="q-teks" class="mt-4 block font-medium">Soal</label>
      <textarea id="q-teks" v-model="f.text" required rows="4" maxlength="2000" :class="input" @paste="onPasteSoal" />
      <p class="text-sm text-muted">Tempel soal lengkap beserta pilihan a-d, otomatis terisi. Pangkat: <code>x^2</code> atau <code>2^{n+1}</code>. Indeks: <code>x_1</code>.</p>
      <p v-if="/[\^_]/.test(f.text)" class="mt-1 rounded-xl bg-canvas px-3 py-2 text-sm">Tampil: <span v-html="preview" /></p>

      <div class="mt-4">
        <span class="block font-medium">Gambar soal (opsional)</span>
        <img v-if="gambarUrl" :src="gambarUrl" alt="Gambar soal" class="mt-2 max-h-48 rounded-2xl border border-line" />
        <div class="mt-2 flex flex-wrap gap-2">
          <label class="flex h-11 cursor-pointer items-center rounded-full border border-line px-5 font-medium">
            {{ gambarUrl ? 'Ganti gambar' : 'Unggah gambar' }}
            <input type="file" accept="image/*" class="sr-only" @change="pilihGambar" />
          </label>
          <button type="button" class="h-11 rounded-full border border-line px-5 font-medium" @click="potong = true">Potong dari PDF</button>
          <button v-if="gambarUrl" type="button" class="h-11 rounded-full px-4 font-medium text-danger" @click="buangGambar">Hapus gambar</button>
        </div>
        <p class="text-sm text-muted">Gambar apa pun sampai 5 MB; disimpan sebagai WebP. Soal cerita: pilih atau tulis bacaan di bawah.</p>
      </div>

      <fieldset v-if="f.type === 'statements'" class="mt-4">
        <legend class="font-medium">Pernyataan (2-4), pilih kunci tiap pernyataan</legend>
        <div v-for="(l, i) in labels" :key="l" class="mt-2 rounded-2xl border border-line p-3">
          <textarea v-model="f.options[i]" rows="2" maxlength="500" :aria-label="`Pernyataan ${i + 1}`" :placeholder="`Pernyataan ${i + 1}${i > 1 ? ' (opsional)' : ''}`" class="w-full rounded-2xl border border-line bg-white px-4 py-2 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
          <div class="mt-2 grid grid-cols-2 gap-2" role="radiogroup" :aria-label="`Kunci pernyataan ${i + 1}`">
            <button v-for="(nama, k) in { B: 'Benar', S: 'Salah' }" :key="k" type="button" role="radio" :aria-checked="f.bs[i] === k"
              class="h-11 rounded-full border font-semibold" :class="f.bs[i] === k ? 'border-ok bg-ok text-white' : 'border-line text-muted'" @click="f.bs[i] = k">{{ nama }}</button>
          </div>
        </div>
      </fieldset>

      <fieldset v-else class="mt-4">
        <legend class="font-medium">{{ f.type === 'multi' ? 'Pilihan jawaban (tandai 2 atau 3 yang benar)' : 'Pilihan jawaban (pilih yang benar)' }}</legend>
        <div v-for="(l, i) in baris" :key="l" class="mt-2 flex items-center gap-2">
          <label class="flex h-12 w-12 shrink-0 cursor-pointer items-center justify-center rounded-full border font-semibold"
            :class="f.correct.includes(l) ? 'border-ok bg-ok text-white' : 'border-line text-muted'" :title="`Jawaban benar: ${l}`">
            <input :type="f.type === 'multi' ? 'checkbox' : 'radio'" name="benar" :checked="f.correct.includes(l)" class="sr-only" :aria-label="`Jawaban benar ${l}`" @change="tandai(l)" /><span v-if="f.type === 'multi' && f.correct.includes(l)" aria-hidden="true">✓</span>{{ l }}
          </label>
          <span v-if="f.type === 'truefalse'" class="flex h-12 min-w-0 flex-1 items-center rounded-full bg-canvas px-4">{{ BENAR_SALAH[i] }}</span>
          <input v-else v-model="f.options[i]" required maxlength="500" :aria-label="`Pilihan ${l}`" class="h-12 min-w-0 flex-1 rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
        </div>
      </fieldset>

      <label for="q-bacaan" class="mt-4 block font-medium">Bacaan (opsional)</label>
      <select id="q-bacaan" v-model="f.passage" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
        <option value="">Tanpa bacaan</option>
        <option v-for="p in passages" :key="p.id" :value="String(p.id)">{{ p.title || 'Bacaan' }}: {{ p.body.slice(0, 40) }}...</option>
        <option value="new">+ Tulis bacaan baru</option>
      </select>
      <div v-if="f.passage === 'new'" class="mt-2 space-y-2">
        <input v-model="np.title" aria-label="Judul bacaan" placeholder="Judul (mis. Teks 1)" maxlength="100" class="h-12 w-full rounded-full border border-line bg-white px-4 text-base" />
        <textarea v-model="np.body" aria-label="Isi bacaan" rows="4" maxlength="5000" placeholder="Isi bacaan" :class="input" />
      </div>

      <label for="q-bahas" class="mt-4 block font-medium">Pembahasan (opsional)</label>
      <textarea id="q-bahas" v-model="f.explanation" rows="2" maxlength="2000" :class="input" />

      <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="emit('close')">Batal</button>
        <button type="submit" :disabled="saving || mengompres" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ mengompres ? 'Memproses gambar...' : saving ? 'Menyimpan...' : 'Simpan soal' }}</button>
      </div>
    </form>
    <PotongPdf v-if="potong" :max-bytes="MAX_GAMBAR" @ambil="terimaPotongan" @close="potong = false" />
  </div>
</template>
