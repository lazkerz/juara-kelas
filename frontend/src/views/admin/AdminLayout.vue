<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, RouterView, useRouter } from 'vue-router'
import { useAuth } from '@/stores/auth'
import { confirmDialog } from '@/composables/useConfirm'

const auth = useAuth()
const router = useRouter()

// Satu daftar menu dipakai sidebar (layar lebar, ikon + tooltip) dan bilah bawah (HP, ikon + teks).
const staffMenu = [
  { name: 'dashboard', label: 'Beranda', d: 'M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z' },
  { name: 'wilayah', label: 'Wilayah', d: 'M12 21s-7-6.2-7-11a7 7 0 0 1 14 0c0 4.8-7 11-7 11zM12 12a2 2 0 1 0 0-4 2 2 0 0 0 0 4' },
  { name: 'sekolah', label: 'Sekolah', d: 'M3 21h18M5 21V9l7-5 7 5v12M9 21v-6h6v6' },
  { name: 'soal', label: 'Soal', d: 'M6 3h9l4 4v14H6zM14 3v5h5M9 13h6M9 17h4' },
  { name: 'siswa', label: 'Siswa', d: 'M16 19v-1a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v1M10 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M20 19v-1a3 3 0 0 0-2-2.8M16 5.2a3 3 0 0 1 0 5.6' },
]
// Wilayah hanya untuk superdev.
// Guru: Beranda, Soal (challenge), dan Siswa; menu Sekolah tidak untuknya.
const menu = computed(() => {
  const items = auth.user?.role === 'superdev' ? staffMenu : staffMenu.filter((m) => m.name !== 'wilayah')
  return auth.user?.role === 'guru' ? items.filter((m) => m.name !== 'sekolah') : items
})
const menuOpen = ref(false)

async function logout() {
  if (!(await confirmDialog('Keluar dari akun ini?', 'Keluar'))) return
  await auth.logout()
  router.replace({ name: 'login' })
}
</script>

<template>
  <!-- Sidebar: hanya layar lebar -->
  <aside class="fixed inset-y-0 left-0 hidden w-24 flex-col items-center justify-between py-6 md:flex">
    <span class="h-0" />
    <nav v-if="menu.length" class="flex flex-col gap-2 rounded-full bg-white p-2" aria-label="Menu admin">
      <RouterLink v-for="m in menu" :key="m.name" :to="{ name: m.name }" :title="m.label" :aria-label="m.label"
        class="flex h-12 w-12 items-center justify-center rounded-full text-muted hover:bg-brand-soft" active-class="!bg-brand !text-white">
        <svg viewBox="0 0 24 24" class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="m.d" /></svg>
      </RouterLink>
    </nav>
    <span class="h-0" />
  </aside>

  <div class="md:pl-24">
    <header class="relative mx-auto flex max-w-6xl items-center justify-between px-4 pt-4 md:px-6">
      <div class="flex h-14 flex-1 items-center justify-between rounded-full bg-white pr-2 pl-2 md:flex-none md:gap-16">
        <span class="flex items-center gap-2 text-lg font-bold text-brand-deep">
          <span class="flex h-10 w-10 items-center justify-center rounded-full bg-brand text-sm font-extrabold text-white" aria-hidden="true">JK</span>
          Juara Kelas
        </span>
        <button class="flex h-11 w-11 items-center justify-center rounded-full bg-brand-soft font-bold text-brand uppercase md:hidden" aria-label="Menu akun" aria-haspopup="menu" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen">{{ auth.user?.username?.[0] }}</button>
      </div>
      <button class="hidden h-14 items-center gap-3 rounded-full bg-white pr-5 pl-2 hover:bg-brand-soft md:flex" aria-label="Menu akun" aria-haspopup="menu" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen">
        <span class="flex h-10 w-10 items-center justify-center rounded-full bg-brand-soft font-bold text-brand uppercase" aria-hidden="true">{{ auth.user?.username?.[0] }}</span>
        <span class="font-medium">{{ auth.user?.name || auth.user?.username }}</span>
      </button>
      <template v-if="menuOpen">
        <button class="fixed inset-0 z-20 cursor-default" tabindex="-1" aria-label="Tutup menu" @click="menuOpen = false" />
        <div role="menu" class="absolute top-full right-4 z-30 mt-2 w-56 rounded-3xl bg-white p-2 shadow-card md:right-6">
          <RouterLink role="menuitem" :to="{ name: 'akun' }" class="flex h-12 items-center rounded-full px-4 font-medium hover:bg-brand-soft" @click="menuOpen = false">Kelola akun</RouterLink>
          <RouterLink v-if="auth.canScoring" role="menuitem" :to="{ name: 'skor' }" class="flex h-12 items-center rounded-full px-4 font-medium hover:bg-brand-soft" @click="menuOpen = false">Pengaturan skor</RouterLink>
          <RouterLink v-if="auth.isDev" role="menuitem" :to="{ name: 'log' }" class="flex h-12 items-center rounded-full px-4 font-medium hover:bg-brand-soft" @click="menuOpen = false">Log aktivitas</RouterLink>
          <RouterLink v-if="auth.user?.role === 'superdev'" role="menuitem" :to="{ name: 'monitor' }" class="flex h-12 items-center rounded-full px-4 font-medium hover:bg-brand-soft" @click="menuOpen = false">Monitoring server</RouterLink>
          <button role="menuitem" class="flex h-12 w-full items-center rounded-full px-4 font-medium text-brand hover:bg-brand-soft" @click="menuOpen = false; logout()">Keluar</button>
        </div>
      </template>
    </header>
    <main class="mx-auto max-w-6xl px-4 pt-6 pb-28 md:px-6 md:pb-10">
      <RouterView v-slot="{ Component, route }">
        <Transition name="page" mode="out-in"><div :key="route.path"><component :is="Component" /></div></Transition>
      </RouterView>
    </main>
  </div>

  <!-- Bilah bawah: hanya HP -->
  <nav v-if="menu.length" class="fixed inset-x-4 bottom-3 z-10 flex rounded-full bg-white p-1.5 shadow-card md:hidden" aria-label="Menu admin">
    <RouterLink v-for="m in menu" :key="m.name" :to="{ name: m.name }"
      class="flex h-14 flex-1 flex-col items-center justify-center gap-0.5 rounded-full text-sm font-medium text-muted" active-class="!bg-brand !text-white">
      <svg viewBox="0 0 24 24" class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="m.d" /></svg>
      {{ m.label }}
    </RouterLink>
  </nav>
</template>
