<script setup lang="ts">
// Bagian "Sekolah peserta" di form kompetisi. Komponen sendiri supaya mencari/mencentang tidak merender ulang seluruh form (anggaran 5 ms).
// `form` adalah objek form induk dan diubah di sini; induk sengaja tidak membaca school_ids/all_schools di template-nya.
import { computed, ref } from 'vue'

const props = defineProps<{
  form: { kind: 'kompetisi' | 'challenge'; education_level: string; school_ids: number[]; all_schools: boolean }
  schools: { id: number; name: string; education_level: string }[]
  guru: boolean // guru: sekolahnya sudah ditetapkan, tidak bisa dipilih
  wilayah?: boolean // admin Branch/Cluster: daftar dari server hanya sekolah wilayahnya; "semua sekolah" hanya pusat
}>()

// Hanya TAMPIL baris yang dirender; "Pilih semua" tetap mencakup semua hasil.
const TAMPIL = 20
const cari = ref('')
const hasil = computed(() => {
  const q = cari.value.trim().toLowerCase()
  return props.schools.filter((s) => s.education_level === props.form.education_level && s.name.toLowerCase().includes(q))
})
const dipilih = computed(() => new Set(props.form.school_ids))
const ganti = (ids: number[]) => Object.assign(props.form, { school_ids: ids })
function toggle(id: number) {
  const ids = props.form.school_ids
  if (props.form.kind === 'challenge') return ganti(ids[0] === id ? [] : [id]) // challenge: tepat satu sekolah
  ganti(dipilih.value.has(id) ? ids.filter((x) => x !== id) : [...ids, id])
}
const pilihTampil = () => ganti([...new Set([...props.form.school_ids, ...hasil.value.map((s) => s.id)])])
const input = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'
</script>

<template>
  <h3 class="mt-5 font-semibold">Sekolah peserta</h3>
  <template v-if="guru">
    <p class="mt-1">{{ schools.find((s) => s.id === form.school_ids[0])?.name ?? 'Memuat...' }}</p>
    <p class="text-sm text-muted">Challenge Anda hanya untuk sekolah ini: siswa masuk dengan kode/QR.</p>
  </template>
  <template v-else>
    <p class="text-sm text-muted">{{ form.kind === 'challenge' ? 'Challenge hanya untuk satu sekolah: hanya siswa sekolah itu yang bisa bergabung dengan kode/QR.' : 'Siswa dari sekolah peserta langsung melihat kompetisi ini setelah dipublish, tanpa kode.' }}</p>
    <label v-if="form.kind !== 'challenge' && !wilayah" class="mt-1 flex min-h-11 items-center gap-3"><input :checked="form.all_schools" type="checkbox" class="h-5 w-5 shrink-0 accent-brand" @change="Object.assign(form, { all_schools: ($event.target as HTMLInputElement).checked })" /> Semua sekolah {{ form.education_level }} (termasuk yang ditambahkan nanti)</label>
    <!-- v-show: membongkar-pasang baris sekolah melewati anggaran 5 ms -->
    <div v-show="!form.all_schools">
      <input v-model="cari" type="search" aria-label="Cari sekolah" placeholder="Cari nama sekolah" :class="input" @keydown.enter.prevent />
      <div class="mt-1 flex items-center justify-between gap-2 text-sm">
        <span class="text-muted"><b class="text-ink">{{ form.school_ids.length }}</b> dipilih · {{ hasil.length }} {{ cari.trim() ? 'cocok' : 'sekolah' }}</span>
        <span class="flex">
          <button v-if="form.kind !== 'challenge'" type="button" class="h-11 px-3 font-medium text-brand" @click="pilihTampil">Pilih semua{{ cari.trim() ? ' hasil' : '' }}</button>
          <button v-if="form.school_ids.length" type="button" class="h-11 px-3 font-medium text-muted" @click="ganti([])">Kosongkan</button>
        </span>
      </div>
      <ul class="mt-1 max-h-56 space-y-1 overflow-y-auto rounded-2xl border border-line p-1">
        <li v-for="s in hasil.slice(0, TAMPIL)" :key="s.id">
          <label class="flex min-h-11 items-center gap-3 rounded-xl px-3" :class="dipilih.has(s.id) && 'bg-brand-soft'">
            <input type="checkbox" :checked="dipilih.has(s.id)" class="h-5 w-5 shrink-0 accent-brand" @change="toggle(s.id)" />
            <span class="min-w-0">{{ s.name }}</span>
          </label>
        </li>
      </ul>
      <p v-if="hasil.length > TAMPIL" class="mt-1 text-sm text-muted">Daftar menampilkan {{ TAMPIL }} dari {{ hasil.length }}. Cari nama untuk menemukan sekolah lain.</p>
      <p v-if="!hasil.length" class="mt-1 text-sm text-muted">{{ cari.trim() ? 'Tidak ada sekolah yang cocok.' : 'Belum ada sekolah untuk jenjang ini.' }}</p>
    </div>
  </template>
</template>
