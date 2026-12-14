<script setup lang="ts">
// Impor siswa satu sekolah dari CSV. Server memeriksa semua baris; bila ada satu kesalahan, tidak ada yang disimpan.
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { toast } from '@/composables/useToast'
import PilihSekolah from '@/components/PilihSekolah.vue'

const props = defineProps<{ schools: { id: number; name: string }[]; schoolId: number | null }>()
const emit = defineEmits<{ close: []; done: [] }>()
const auth = useAuth()
const router = useRouter()
const guru = auth.user?.role === 'guru'
const school = ref<number | null>(props.schoolId)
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

function template() {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob(['nisn;nama;jenis_kelamin;kelas;password_sementara\r\n0000000001;Contoh Siswa (hapus baris ini);L;X-1;contoh123\r\n'], { type: 'text/csv' }))
  a.download = 'template-siswa.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}

async function send() {
  if (saving.value) return
  error.value = ''
  problems.value = []
  const f = file.value
  if (!school.value) return void (error.value = 'Pilih sekolah')
  if (!f) return void (error.value = 'Pilih berkas CSV')
  if (!/\.(csv|txt)$/i.test(f.name)) return void (error.value = 'Berkas harus CSV. Di Excel: Simpan sebagai, lalu pilih "CSV UTF-8".')
  if (f.size > 400_000) return void (error.value = 'Berkas terlalu besar: pecah menjadi beberapa berkas (maks 1000 siswa).')
  saving.value = true
  try {
    const csv = await f.text()
    if (csv.includes('\ufffd')) return void (error.value = 'Huruf tidak terbaca. Di Excel simpan sebagai "CSV UTF-8".')
    const r = await api<{ imported: number; skipped?: number; errors: string[] }>('/admin/siswa/impor', 'POST', { school_id: school.value, csv }, { timeoutMs: 60000 })
    if (r.errors.length) return void (problems.value = r.errors)
    toast(`${r.imported} siswa ditambahkan` + (r.skipped ? `, ${r.skipped} dilewati (sudah aktif sendiri)` : ''))
    emit('done')
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal: koneksi atau server bermasalah. Periksa daftar siswa sebelum mengunggah ulang.'
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="emit('close')">
    <form class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Impor siswa" @submit.prevent="send">
      <h2 class="text-xl font-semibold">Impor siswa dari CSV</h2>
      <p class="mt-2 text-sm text-muted">Kolom: nisn, nama, jenis_kelamin (L/P), kelas (isinya boleh kosong), password_sementara (boleh kosong: isi bila siswa ingin langsung bisa masuk; wajib diganti siswa saat pertama masuk, jangan memakai password yang sama untuk semua siswa). Nomor WhatsApp tidak diisi di berkas: siswa memverifikasinya sendiri saat masuk. Berkas dengan kolom nomor_telkomsel terisi ditolak, unduh contoh berkas yang baru. Siswa yang sudah aktif sendiri dilewati. Maksimal 1000 siswa untuk satu sekolah; mereka langsung berstatus aktif; yang password_sementara-nya kosong baru bisa masuk sesudah dibuatkan password sementara. Di Excel, format kolom NISN dan nomor sebagai Teks agar angka 0 di depan tidak hilang.</p>
      <button type="button" class="h-11 font-medium text-brand" @click="template">Unduh contoh berkas</button>
      <template v-if="guru">
        <p class="mt-3 font-medium">Sekolah</p>
        <p class="mt-1">{{ schools.find((s) => s.id === school)?.name }}</p>
      </template>
      <template v-else>
        <label for="impor-sekolah" class="mt-3 block font-medium">Sekolah</label>
        <PilihSekolah id="impor-sekolah" v-model="school" :schools="schools" />
      </template>
      <label for="impor-berkas" class="mt-3 block font-medium">Berkas CSV</label>
      <input id="impor-berkas" type="file" accept=".csv,text/csv" class="mt-1 w-full text-sm" @change="pick" />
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
