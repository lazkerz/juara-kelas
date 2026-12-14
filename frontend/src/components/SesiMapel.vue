<script setup lang="ts">
// Jadwal sesi (WIB): per mapel, atau 3 gelombang untuk Campuran. Aturan tidak tumpang tindih diperiksa server (saat Simpan dan Publish).
import { computed, ref } from 'vue'
import { api, ApiError } from '@/api'
import { toast } from '@/composables/useToast'
import type { Competition } from '@/components/KompetisiForm.vue'

const props = defineProps<{ comp: Competition; editable: boolean }>()
const emit = defineEmits<{ saved: [] }>()

const mix = props.comp.mix // Campuran: baris = gelombang, subject_id = nomor sesi
const judul = mix ? 'Sesi kompetisi (3 gelombang)' : 'Sesi per mapel'
const awal = (): '' | 'jam' | 'hari' => {
  if (mix) return props.comp.mix_sessions.length ? 'jam' : ''
  return !props.comp.subjects.some((s) => s.session_open) ? '' : props.comp.session_by_day ? 'hari' : 'jam'
}
const mode = ref(awal())
const isiAwal = () =>
  mix
    ? [1, 2, 3].map((n) => ({ subject_id: n, name: `Sesi ${n}`, open: props.comp.mix_sessions[n - 1]?.session_open ?? '', close: props.comp.mix_sessions[n - 1]?.session_close ?? '' }))
    : props.comp.subjects.map((s) => ({ subject_id: s.subject_id, name: s.name, open: s.session_open, close: s.session_close }))
const rows = ref(isiAwal())
// format nilai berbeda antara jam dan hari, jadi isian dikosongkan saat berpindah (kembali ke mode tersimpan memulihkannya)
function gantiMode() {
  rows.value = isiAwal().map((r) => (mode.value === awal() ? r : { ...r, open: '', close: '' }))
  error.value = ''
}

const error = ref('')
const menyimpan = ref(false)
const durasi = computed(() => props.comp.duration_minutes)
const label = computed(() => (mode.value === 'hari' ? { open: 'Dari tanggal', close: 'Sampai tanggal' } : { open: 'Dibuka', close: 'Batas mulai' }))

const simpan = () =>
  kirim({ by_day: mode.value === 'hari', sessions: mode.value ? rows.value.map(({ subject_id, open, close }) => ({ subject_id, open, close })) : [] }, 'Jadwal sesi disimpan')
async function kirim(isi: object, pesan: string) {
  menyimpan.value = true
  error.value = ''
  try {
    await api(`/admin/kompetisi/${props.comp.id}/sesi`, 'PUT', isi)
    toast(pesan)
    emit('saved')
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Terjadi kesalahan, coba lagi.'
    toast(error.value, 'error')
  } finally {
    menyimpan.value = false
  }
}
</script>

<template>
  <section class="mt-4 rounded-3xl bg-white p-4" :aria-label="judul">
    <h2 class="font-semibold">{{ judul }}</h2>
    <p class="mt-1 text-sm text-muted">{{ mix ? 'Satu paket soal dengan 3 pilihan waktu (WIB). Siswa mengerjakan sekali, di sesi mana saja. Antar sesi tidak boleh tumpang tindih.' : 'Atur kapan tiap mapel bisa dikerjakan (WIB). Antar mapel tidak boleh tumpang tindih.' }}{{ editable ? '' : ' Hanya bisa diubah dalam mode Draf.' }}</p>
    <button v-if="mix && editable" type="button" class="mt-3 h-12 w-full rounded-full border border-line font-medium disabled:opacity-40 md:w-auto md:px-8" :disabled="menyimpan" @click="kirim({ auto: true }, '3 sesi otomatis disimpan')">Isi 3 sesi otomatis</button>
    <form @submit.prevent="simpan">
      <fieldset :disabled="!editable || menyimpan">
        <label for="mode-sesi" class="mt-3 block text-sm font-medium">Cara mengatur</label>
        <select id="mode-sesi" v-model="mode" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base md:w-80" @change="gantiMode">
          <option value="">Tanpa sesi (ikut tanggal acara)</option>
          <option value="jam">Menurut jam</option>
          <option v-if="!mix" value="hari">Menurut hari</option>
        </select>
        <template v-if="mode">
          <p class="mt-2 text-sm text-muted">
            <template v-if="mode === 'jam'">Siswa yang mulai sebelum batas mulai tetap mendapat waktu penuh ({{ durasi }} menit). {{ mix ? 'Sesi' : 'Mapel' }} berikutnya paling cepat dibuka {{ durasi }} menit sesudah batas mulai sebelumnya.</template>
            <template v-else>Satu hari hanya untuk satu mapel. Siswa bisa mulai dari 00.00 sampai {{ durasi }} menit sebelum 23.59 di hari terakhir.</template>
          </p>
          <div v-for="r in rows" :key="r.subject_id" class="mt-3 border-t border-line pt-3">
            <p class="text-sm font-medium">{{ r.name }}</p>
            <div class="mt-1 grid gap-2 md:grid-cols-2">
              <label v-for="k in (['open', 'close'] as const)" :key="k" class="block min-w-0 text-sm text-muted">
                {{ label[k] }}
                <input v-model="r[k]" :type="mode === 'hari' ? 'date' : 'datetime-local'" required class="mt-1 block h-12 w-full min-w-0 rounded-full border border-line bg-white px-4 text-base text-ink" />
              </label>
            </div>
          </div>
        </template>
      </fieldset>
      <p v-if="error" role="alert" class="mt-2 text-sm font-medium text-danger">{{ error }}</p>
      <button v-if="editable" type="submit" class="mt-3 h-12 w-full rounded-full border border-line font-medium disabled:opacity-40 md:w-auto md:px-8" :disabled="menyimpan">Simpan jadwal sesi</button>
    </form>
  </section>
</template>
