<script setup lang="ts">
// Impor data sekolah dari CSV (admin pusat dan superdev). Server memeriksa semua baris; bila ada satu kesalahan, tidak ada yang disimpan.
// NPSN yang sudah ada dilewati, jadi berkas yang sama aman diunggah ulang.
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'

const emit = defineEmits<{ close: []; done: [] }>()
const auth = useAuth()
const router = useRouter()
const file = ref<File | null>(null)
const error = ref('')
const problems = ref<string[]>([])
const saving = ref(false)
const SHOWN = 20

function pick(e: Event) {
  file.value = (e.target as HTMLInputElement).files?.[0] ?? null
  error.value = ''
  problems.value = []
}

async function send() {
  if (saving.value) return
  error.value = ''
  problems.value = []
  const f = file.value
  if (!f) return void (error.value = 'Pilih berkas CSV')
  if (!/\.(csv|txt)$/i.test(f.name)) return void (error.value = 'Berkas harus CSV. Di Excel: Simpan sebagai, lalu pilih "CSV UTF-8".')
  if (f.size > 900_000) return void (error.value = 'Berkas terlalu besar: pecah menjadi beberapa berkas (maks 5000 sekolah).')
  saving.value = true
  try {
    const csv = await f.text()
    if (csv.includes('�')) return void (error.value = 'Huruf tidak terbaca. Di Excel simpan sebagai "CSV UTF-8".')
    const r = await api<{ imported: number; skipped: number; errors: string[] }>('/admin/sekolah/impor', 'POST', { csv }, { timeoutMs: 60000 })
    if (r.errors.length) return void (problems.value = r.errors)
    toast(r.skipped ? `${r.imported} sekolah ditambahkan, ${r.skipped} dilewati (NPSN sudah ada)` : `${r.imported} sekolah ditambahkan`)
    emit('done')
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal: koneksi atau server bermasalah. Periksa daftar sekolah sebelum mengunggah ulang.'
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="emit('close')">
    <form class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Impor sekolah" @submit.prevent="send">
      <h2 class="text-xl font-semibold">Impor sekolah dari CSV</h2>
      <p class="mt-2 text-sm text-muted">Kolom: npsn (8 angka), nama_sekolah, jenjang (SD/SMP/SMA/SMK), status (Negeri/Swasta, boleh kosong), kota (persis seperti di menu Wilayah), alamat (boleh kosong). Maksimal 5000 sekolah per berkas. NPSN yang sudah ada dilewati, tidak ditimpa.</p>
      <a href="/api/admin/sekolah/template" download="template-sekolah.csv" class="flex h-11 items-center font-medium text-brand">Unduh template (berisi daftar nama kota)</a>
      <label for="impor-sekolah-berkas" class="mt-3 block font-medium">Berkas CSV</label>
      <input id="impor-sekolah-berkas" type="file" accept=".csv,text/csv" class="mt-1 w-full text-sm" @change="pick" />
      <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
      <div v-if="problems.length" role="alert" class="mt-3 rounded-2xl bg-canvas p-3 text-sm">
        <p class="font-medium text-danger">Belum ada yang disimpan. Perbaiki {{ problems.length }} kesalahan, lalu unggah ulang:</p>
        <ul class="mt-1 space-y-1">
          <li v-for="p in problems.slice(0, SHOWN)" :key="p">{{ p }}</li>
        </ul>
        <p v-if="problems.length > SHOWN" class="mt-1 text-muted">dan {{ problems.length - SHOWN }} lainnya.</p>
      </div>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="emit('close')">Batal</button>
        <button type="submit" :disabled="saving" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">{{ saving ? 'Memeriksa...' : 'Impor' }}</button>
      </div>
    </form>
  </div>
</template>
