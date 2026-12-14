<script setup lang="ts">
// Bar navigasi bawah siswa (gaya pil gelap, referensi 2026-11-23). 
import { useRoute, RouterLink } from 'vue-router'

const route = useRoute()
const menu = [
  { nama: 'user-beranda', label: 'Beranda', d: 'M3 11l9-8 9 8M5 10v10h5v-6h4v6h5V10' },
  { nama: 'peringkat', label: 'Peringkat', d: 'M8 21h8M12 17v4M7 4h10v5a5 5 0 01-10 0V4zM17 5h3v2a3 3 0 01-3 3M7 5H4v2a3 3 0 003 3' },
  { nama: 'hasil', label: 'Hasil', d: 'M5 20V10M12 20V4M19 20v-7' },
  { nama: 'user-akun', label: 'Akun', d: 'M12 12a4 4 0 100-8 4 4 0 000 8zM4 21a8 8 0 0116 0' },
] as const
</script>

<template>
  <nav class="fixed bottom-4 left-1/2 z-20 flex w-[calc(100%-2rem)] max-w-md -translate-x-1/2 items-center justify-between gap-1 rounded-full bg-smoky p-1.5" aria-label="Menu utama">
    <RouterLink
      v-for="m in menu"
      :key="m.nama"
      :to="{ name: m.nama }"
      :aria-label="m.label"
      class="flex h-12 items-center justify-center gap-2 rounded-full font-semibold"
      :class="route.name === m.nama ? 'flex-1 bg-teal-deep px-4 text-white' : 'w-12 bg-white text-ink'"
    >
      <svg class="h-5 w-5 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="m.d" /></svg>
      <span v-if="route.name === m.nama" class="text-sm">{{ m.label }}</span>
    </RouterLink>
  </nav>
</template>
