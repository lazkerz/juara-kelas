<script setup lang="ts">
// Petunjuk kekuatan password. Hanya saran: yang WAJIB tetap aturan server (min. 8, bukan NISN/nomor sendiri).
import { computed } from 'vue'

const props = defineProps<{ password: string }>()

const saran = computed(() => {
  const p = props.password
  return [
    { teks: 'Minimal 8 karakter (wajib)', ok: [...p].length >= 8 },
    { teks: 'Huruf besar dan huruf kecil', ok: /\p{Ll}/u.test(p) && /\p{Lu}/u.test(p) },
    { teks: 'Angka', ok: /\d/.test(p) },
    { teks: 'Simbol, misalnya ! @ # ?', ok: /[^\p{L}\p{N}]/u.test(p) },
    { teks: '12 karakter atau lebih', ok: [...p].length >= 12 },
  ]
})
// gampang ditebak: satu karakter diulang, urutan angka/huruf, atau kata yang paling sering dipakai
const mudahDitebak = computed(() => {
  const p = props.password.toLowerCase()
  return /^(.)\1+$/.test(p) || '01234567890123456789 98765432109876543210 abcdefghijklmnopqrstuvwxyz'.includes(p) || /password|qwerty|12345678|juarakelas|rahasia/.test(p)
})
const tingkat = computed(() => {
  const [panjang, ...lain] = saran.value
  const nilai = lain.filter((s) => s.ok).length
  if (!panjang?.ok || mudahDitebak.value || nilai <= 1) return { n: 1, teks: 'Lemah', warna: 'bg-danger', huruf: 'text-danger' }
  if (nilai < 4) return { n: 2, teks: 'Cukup', warna: 'bg-gold', huruf: 'text-ink' }
  return { n: 3, teks: 'Sangat kuat', warna: 'bg-ok', huruf: 'text-ok' }
})
</script>

<template>
  <div class="mt-2">
    <template v-if="password">
      <div class="grid grid-cols-3 gap-1" aria-hidden="true">
        <div v-for="i in 3" :key="i" class="h-2 rounded-full" :class="i <= tingkat.n ? tingkat.warna : 'bg-canvas'" />
      </div>
      <p class="mt-1 text-sm" role="status">Kekuatan: <strong :class="tingkat.huruf">{{ tingkat.teks }}</strong><template v-if="mudahDitebak"> · gampang ditebak</template></p>
    </template>
    <ul class="mt-1 space-y-0.5 text-sm" aria-label="Saran password">
      <li v-for="s in saran" :key="s.teks" class="flex items-center gap-2" :class="s.ok ? 'text-ok' : 'text-muted'">
        <span class="w-4 text-center font-bold" aria-hidden="true">{{ s.ok ? '✓' : '•' }}</span>
        <span>{{ s.teks }}<span class="sr-only">{{ s.ok ? ' (sudah)' : ' (belum)' }}</span></span>
      </li>
    </ul>
  </div>
</template>
