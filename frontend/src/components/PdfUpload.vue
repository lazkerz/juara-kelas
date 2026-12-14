<script setup lang="ts">
// Unggah PDF soal: pilih mapel -> berkas soal -> sumber kunci -> hasil. Soal lengkap langsung siap dipakai.
import { computed, ref } from 'vue'

const props = defineProps<{ compId: number; subjects: { subject_id: number; name: string }[] }>()
const emit = defineEmits<{ done: []; close: [] }>()

interface Result {
  total: number
  flagged: number
  duplicate: boolean
  warnings: string[]
  ids?: Record<string, number> // nomor di PDF -> id soal
}
const subject = ref(props.subjects[0]?.subject_id ?? 0)
const file = ref<File | null>(null)
const sumberKunci = ref<'berkas' | 'pdf' | 'ketik'>('berkas')
const keyFile = ref<File | null>(null)
const keyText = ref('')
const kunciSiap = computed(() => sumberKunci.value === 'berkas' || (sumberKunci.value === 'pdf' ? !!keyFile.value : !!keyText.value.trim()))
const PILIHAN_KUNCI = [
  { nilai: 'berkas', label: 'Sudah ada di berkas soal' },
  { nilai: 'pdf', label: 'Berkas PDF terpisah' },
  { nilai: 'ketik', label: 'Ketik atau tempel' },
] as const
const busy = ref(false)
const error = ref('')
const result = ref<Result | null>(null)

function pick(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0] ?? null
  file.value = f
  error.value = ''
  // tebak mapel dari nama berkas, mis. Soal_Biologi_SMA.pdf
  const name = f?.name.toLowerCase().replace(/[_-]+/g, ' ') ?? ''
  const hit = props.subjects.find((s) => name.includes(s.name.toLowerCase()))
  if (hit) subject.value = hit.subject_id
}

// Gambar dipotong di browser sesudah soal tersimpan. Gagal di sini tidak membatalkan unggahan; soal tetap bisa dipotong manual.
const mengambilGambar = ref(false)
const bergambar = ref<number[]>([]) // nomor soal yang gambarnya terpasang
const gambarGagal = ref('')
async function pasangGambar(pdf: File, ids: Record<string, number>) {
  mengambilGambar.value = true
  const gagal: number[] = []
  try {
    const { ambilGambarSoal } = await import('@/utils/gambarPdf') // dimuat saat dipakai: pustaka PDF besar
    await ambilGambarSoal(pdf, 1 << 20, async (no, gambar) => {
      const id = ids[no]
      if (!id) return
      const ok = !!gambar && (await fetch(`/api/admin/soal/${id}/gambar?otomatis=1`, { method: 'PUT', credentials: 'same-origin', body: gambar }).then((r) => r.ok, () => false))
      ;(ok ? bergambar.value : gagal).push(no)
    })
    if (gagal.length) gambarGagal.value = `Gambar soal ${gagal.join(', ')} gagal dipasang. Pasang lewat Ubah → Potong dari PDF.`
  } catch {
    gambarGagal.value = 'Gambar tidak bisa diambil otomatis. Pasang lewat Ubah → Potong dari PDF.'
  } finally {
    mengambilGambar.value = false
  }
}

async function upload() {
  if (!file.value || !kunciSiap.value) return
  busy.value = true
  error.value = ''
  const fd = new FormData()
  fd.append('file', file.value)
  fd.append('subject_id', String(subject.value))
  if (sumberKunci.value === 'pdf') fd.append('key_file', keyFile.value!)
  if (sumberKunci.value === 'ketik') fd.append('key_text', keyText.value)
  try {
    const res = await fetch(`/api/admin/kompetisi/${props.compId}/impor`, { method: 'POST', body: fd, credentials: 'same-origin' })
    const j = await res.json().catch(() => ({}))
    if (!res.ok) throw new Error(j.error ?? 'Terjadi kesalahan, coba lagi.')
    if (!j.duplicate) await pasangGambar(file.value, j.ids ?? {})
    result.value = j
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="busy || emit('close')">
    <div class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Unggah PDF soal">
      <h2 class="text-xl font-semibold">Unggah soal dari PDF</h2>

      <template v-if="!result">
        <p class="mt-1 text-sm text-muted">Soal dibaca otomatis. Soal yang lengkap langsung siap dipakai.</p>

        <p class="mt-4 font-medium"><span class="mr-2 inline-flex h-7 w-7 items-center justify-center rounded-full bg-brand text-sm text-white">1</span>Untuk mapel apa?</p>
        <select v-model.number="subject" aria-label="Mapel" class="mt-2 h-12 w-full rounded-full border border-line bg-white px-4 text-base">
          <option v-for="s in subjects" :key="s.subject_id" :value="s.subject_id">{{ s.name }}</option>
        </select>

        <p class="mt-4 font-medium"><span class="mr-2 inline-flex h-7 w-7 items-center justify-center rounded-full bg-brand text-sm text-white">2</span>Pilih berkas PDF</p>
        <label class="mt-2 flex min-h-24 cursor-pointer flex-col items-center justify-center rounded-3xl border-2 border-dashed border-line px-4 py-4 text-center hover:bg-brand-soft">
          <input type="file" accept="application/pdf,.pdf" class="sr-only" aria-label="Berkas PDF" @change="pick" />
          <span class="font-medium text-brand">{{ file ? file.name : 'Ketuk untuk memilih PDF' }}</span>
          <span class="text-sm text-muted">{{ file ? (file.size / 1024).toFixed(0) + ' KB' : 'Maksimal 10 MB' }}</span>
        </label>

        <fieldset class="mt-4">
          <legend class="font-medium"><span class="mr-2 inline-flex h-7 w-7 items-center justify-center rounded-full bg-brand text-sm text-white">3</span>Kunci jawabannya di mana?</legend>
          <label v-for="p in PILIHAN_KUNCI" :key="p.nilai" class="mt-2 flex min-h-11 cursor-pointer items-center gap-3 rounded-full border px-4" :class="sumberKunci === p.nilai ? 'border-brand bg-brand-soft' : 'border-line'">
            <input v-model="sumberKunci" type="radio" name="sumber-kunci" :value="p.nilai" class="h-5 w-5 accent-brand" @change="error = ''" />
            <span>{{ p.label }}</span>
          </label>
        </fieldset>
        <label v-if="sumberKunci === 'pdf'" class="mt-2 flex min-h-20 cursor-pointer flex-col items-center justify-center rounded-3xl border-2 border-dashed border-line px-4 py-3 text-center break-all hover:bg-brand-soft focus-within:outline-2 focus-within:outline-brand">
          <input type="file" accept="application/pdf,.pdf" class="sr-only" aria-label="Berkas PDF kunci jawaban" @change="keyFile = ($event.target as HTMLInputElement).files?.[0] ?? null; error = ''" />
          <span class="font-medium text-brand">{{ keyFile ? keyFile.name : 'Ketuk untuk memilih PDF kunci' }}</span>
          <span class="text-sm text-muted">Berisi 1. B 2. C ...</span>
        </label>
        <template v-else-if="sumberKunci === 'ketik'">
          <textarea v-model="keyText" rows="4" aria-label="Kunci jawaban" placeholder="1.B 2.C 3.A 4.D" autocapitalize="characters" spellcheck="false" class="mt-2 w-full rounded-3xl border border-line px-4 py-3 text-base" @input="error = ''" />
          <p class="text-sm text-muted">Nomor lalu huruf A-D (Tabel Benar/Salah: 25. B,S,S,B). Boleh dipisah spasi, koma, atau baris baru.</p>
        </template>

        <details class="mt-3 text-sm">
          <summary class="min-h-11 cursor-pointer py-2 font-medium text-brand">Format PDF yang bisa dibaca</summary>
          <ul class="list-disc space-y-1 pl-5 text-muted">
            <li>PDF berisi teks (bukan foto/hasil scan).</li>
            <li>Soal bernomor <code>1.</code> <code>2.</code> ..., pilihan <code>a.</code> sampai <code>d.</code>.</li>
            <li>Kunci jawaban di halaman akhir: <code>KUNCI JAWABAN</code> lalu <code>1. B 2. C ...</code>. Kalau terpisah, pilih di langkah 3.</li>
            <li>Tabel Benar/Salah (kolom <code>No · Pernyataan · Benar · Salah</code>), kunci: <code>25. B,S,S,B</code></li>
            <li>Bacaan bersama: <code>Teks 1 (untuk soal nomor 1-4)</code>.</li>
            <li>Rumus: pangkat dan indeks dibaca otomatis (<code>x^2</code>), tetap periksa hasilnya.</li>
          </ul>
        </details>

        <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
        <div class="mt-5 flex gap-3">
          <button type="button" :disabled="busy" class="h-12 flex-1 rounded-full border border-line font-medium disabled:opacity-50" @click="emit('close')">Batal</button>
          <button type="button" :disabled="!file || !kunciSiap || busy" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-50" @click="upload">{{ mengambilGambar ? 'Mengambil gambar...' : busy ? 'Membaca...' : 'Unggah dan baca' }}</button>
        </div>
      </template>

      <template v-else>
        <p class="mt-4 text-lg font-semibold" :class="result.duplicate ? '' : 'text-ok'">
          {{ result.duplicate ? 'Berkas ini sudah pernah diunggah.' : `${result.total} soal terbaca.` }}
        </p>
        <p v-if="result.duplicate && sumberKunci !== 'berkas'" role="alert" class="mt-1 text-danger">Kunci terpisah TIDAK dipasang. Batalkan unggahan lama lalu unggah lagi, atau tandai jawaban di tiap soal.</p>
        <p v-if="!result.duplicate" class="mt-1 text-muted">
          <template v-if="result.flagged">{{ result.flagged }} soal belum lengkap (ditandai merah di daftar). Perbaiki atau hapus sebelum publish.</template>
          <template v-else>Semua soal punya 4 pilihan dan kunci jawaban.</template>
        </p>
        <p v-if="bergambar.length" class="mt-2 rounded-xl bg-brand-soft px-3 py-2 text-sm text-brand">{{ bergambar.length }} gambar diambil otomatis (soal {{ bergambar.join(', ') }}). Soal itu masih draf: buka Ubah, periksa gambarnya, lalu Simpan.</p>
        <p v-if="gambarGagal" role="alert" class="mt-2 text-danger">{{ gambarGagal }}</p>
        <p v-for="w in result.warnings" :key="w" class="mt-2 rounded-xl bg-canvas px-3 py-2 text-sm">{{ w }}</p>
        <button type="button" class="mt-5 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark" @click="emit('done')">Lihat soal</button>
      </template>
    </div>
  </div>
</template>
