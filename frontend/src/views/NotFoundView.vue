<script setup lang="ts">
// Halaman 404 untuk alamat yang tidak ada (salah ketik atau coba-coba lewat URL). Berlaku untuk siswa dan admin.
import { computed } from 'vue'
import { useAuth } from '@/stores/auth'
import { student } from '@/stores/student'
import mascotKaget from '@/assets/mascot-piko-kaget.webp'

const auth = useAuth()
// tujuan pulang: siswa yang sedang masuk ke Beranda, admin ke Dashboard, selain itu ke halaman masuk siswa
const pulang = computed(() => (student.ok ? { name: 'user-beranda' } : auth.user ? { name: 'dashboard' } : { name: 'user-login' }))
</script>

<template>
  <main class="flex min-h-dvh flex-col items-center justify-center bg-cream px-6 py-10 text-center">
    <img :src="mascotKaget" alt="Piko terkejut" class="goyang h-52 w-52 object-contain md:h-64 md:w-64" />
    <p class="mt-2 font-display text-7xl leading-none font-bold text-brand md:text-8xl" aria-hidden="true">404</p>
    <h1 class="mt-4 font-display text-2xl leading-tight font-bold text-ink md:text-3xl">Waduh, kamu nyasar!</h1>
    <p class="mt-3 max-w-sm text-muted md:text-lg">Halaman yang kamu cari tidak ada. Mungkin alamatnya salah ketik, atau Piko sudah menyembunyikannya.</p>
    <RouterLink :to="pulang" class="mt-8 flex h-12 items-center justify-center rounded-full bg-brand px-8 font-semibold text-white hover:bg-brand-dark focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand">Ayo pulang</RouterLink>
  </main>
</template>

<style scoped>
.goyang {
  transform-origin: 50% 90%;
}
@media (prefers-reduced-motion: no-preference) {
  .goyang {
    animation: goyang 2.4s ease-in-out infinite;
  }
}
@keyframes goyang {
  0%, 100% { transform: rotate(-4deg); }
  50% { transform: rotate(4deg) translateY(-6px); }
}
</style>
