<script setup lang="ts">
// Password sementara massal satu sekolah. Hasil hanya ada di layar ini: cetak sekarang atau buat ulang.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, ApiError } from '@/api'
import { confirmDialog } from '@/composables/useConfirm'
import PilihSekolah from '@/components/PilihSekolah.vue'

const props = defineProps<{ schools: { id: number; name: string }[]; schoolId: number | null }>()
const emit = defineEmits<{ close: [] }>()
const school = ref<number | null>(props.schoolId)
const ulang = ref(false)
const hitung = ref<{ total: number; unchanged_temp: number; since: string } | null>(null)
const hasil = ref<{ items: { name: string; nisn: string; password: string }[]; remaining: number; expires_at: string; since: string } | null>(null)
const belumCetak = ref(false)
const sibuk = ref(false)
const error = ref('')
const namaSekolah = computed(() => props.schools.find((s) => s.id === school.value)?.name ?? '')
const sampai = computed(() => (hasil.value ? new Date(hasil.value.expires_at).toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' }) : ''))
const alamat = location.origin

async function panggil<T>(run: boolean, since?: string) {
  sibuk.value = true
  error.value = ''
  try {
    return await api<T>('/admin/siswa/password-sementara-massal', 'POST', { school_id: school.value ?? 0, redo: ulang.value, run, since }, { timeoutMs: 120000 })
  } catch (e) {
    error.value = e instanceof ApiError && e.status < 500 ? e.message : 'Gagal: koneksi atau server bermasalah. Bila ragu apakah sudah dibuat, centang "buat ulang" lalu jalankan lagi.'
  } finally {
    sibuk.value = false
  }
}

async function periksa() {
  hitung.value = null
  if (school.value) hitung.value = (await panggil<NonNullable<typeof hitung.value>>(false)) ?? null
}
watch([school, ulang], () => {
  if (!hasil.value) periksa()
})

async function buat() {
  if (sibuk.value) return
  if (hasil.value && belumCetak.value && !(await confirmDialog('Lembar ini belum dicetak dan tidak bisa ditampilkan lagi. Lanjut?', 'Lanjut'))) return
  const lanjutan = !!hasil.value
  if (!lanjutan && ulang.value && !(await confirmDialog('Password sementara yang sudah dibagikan tetapi belum diganti tidak akan berlaku lagi. Lanjutkan?', 'Buat ulang'))) return
  const r = await panggil<NonNullable<typeof hasil.value>>(true, hasil.value?.since ?? hitung.value?.since)
  if (!r) return
  hasil.value = r
  belumCetak.value = r.items.length > 0
}

function cetak() {
  window.print()
  belumCetak.value = false
}

async function tutup() {
  if (sibuk.value) return
  if (belumCetak.value && !(await confirmDialog('Lembar belum dicetak dan tidak bisa ditampilkan lagi. Tutup?', 'Tutup'))) return
  emit('close')
}

const tahan = (e: BeforeUnloadEvent) => {
  if (belumCetak.value || (sibuk.value && hitung.value)) e.preventDefault()
}
onMounted(() => {
  window.addEventListener('beforeunload', tahan)
  periksa()
})
onUnmounted(() => window.removeEventListener('beforeunload', tahan))
</script>

<template>
  <div class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="tutup">
    <div class="mx-auto max-h-[92vh] w-full max-w-lg overflow-y-auto rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Password sementara massal">
      <h2 class="text-xl font-semibold">Password sementara massal</h2>
      <template v-if="!hasil">
        <p class="mt-2 text-sm text-muted">Untuk siswa yang akunnya dibuat admin atau impor CSV. Password buatan siswa sendiri tidak pernah diubah. Maksimal 100 siswa per proses.</p>
        <label for="massal-sekolah" class="mt-3 block font-medium">Sekolah</label>
        <PilihSekolah id="massal-sekolah" v-model="school" :schools="schools" />
        <label class="mt-3 flex min-h-11 items-start gap-3">
          <input v-model="ulang" type="checkbox" class="mt-1 h-5 w-5 shrink-0" />
          <span>Buat ulang juga untuk siswa yang belum mengganti password sementara<template v-if="hitung?.unchanged_temp"> ({{ hitung.unchanged_temp }} siswa)</template></span>
        </label>
        <p v-if="hitung" class="mt-2 rounded-2xl bg-canvas p-3" role="status">{{ hitung.total ? `${hitung.total} siswa akan dibuatkan password.` : 'Tidak ada siswa yang perlu dibuatkan password.' }}</p>
      </template>
      <template v-else>
        <p class="mt-2" role="status"><strong>{{ hasil.items.length }}</strong> password dibuat, berlaku sampai {{ sampai }}.</p>
        <p class="mt-2 rounded-2xl bg-canvas p-3 text-sm text-danger">Hanya tampil sekali. Cetak sekarang, potong, berikan langsung ke tiap siswa, dan musnahkan sisanya. Jangan difoto atau dikirim ke grup.</p>
        <button type="button" class="mt-3 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark" :disabled="!hasil.items.length" @click="cetak">Cetak lembar</button>
        <ul class="mt-3 max-h-60 divide-y divide-line overflow-y-auto text-sm">
          <li v-for="x in hasil.items" :key="x.nisn" class="flex justify-between gap-3 py-2"><span class="min-w-0 truncate">{{ x.name }} · {{ x.nisn }}</span><code class="shrink-0 font-semibold">{{ x.password }}</code></li>
        </ul>
        <p v-if="hasil.remaining" class="mt-3 text-sm">Masih {{ hasil.remaining }} siswa lagi.</p>
      </template>
      <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
      <div class="mt-5 flex gap-3">
        <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" :disabled="sibuk" @click="tutup">Tutup</button>
        <button v-if="!hasil || hasil.remaining" type="button" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60" :disabled="sibuk || (!hasil && !hitung?.total)" @click="buat">
          {{ sibuk ? 'Memproses...' : hasil ? 'Buat berikutnya' : 'Buat password' }}
        </button>
      </div>
    </div>
  </div>

  <Teleport to="body">
    <div v-if="hasil" class="lembar-cetak hidden print:grid print:grid-cols-2">
      <div v-for="x in hasil.items" :key="x.nisn" class="break-inside-avoid border border-dashed border-ink p-3 text-sm">
        <p class="font-bold">Juara Kelas · {{ namaSekolah }}</p>
        <p>{{ x.name }}</p>
        <p>NISN: {{ x.nisn }}</p>
        <p>Password sementara: <strong>{{ x.password }}</strong></p>
        <p>Berlaku sampai {{ sampai }}. Buka {{ alamat }} lalu buat password baru.</p>
        <p>Rahasia: jangan dibagikan ke siapa pun.</p>
      </div>
    </div>
  </Teleport>
</template>

<style>
/* saat lembar ada, yang tercetak hanya lembarnya */
@media print {
  body:has(> .lembar-cetak) > *:not(.lembar-cetak) {
    display: none !important;
  }
}
</style>
