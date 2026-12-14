<script setup lang="ts">
// Akun siswa: data dari sekolah, hanya dibaca (siswa tidak mengubah identitas sendiri).
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '@/api'
import NavBawah from '@/components/NavBawah.vue'
import GantiNomor from '@/components/GantiNomor.vue'

interface Siswa {
  name: string
  education_level: string
  class: string
  school_name: string
  telkomsel_number: string
}
const siswa = ref<Siswa | null>(null)
onMounted(async () => {
  siswa.value = await api<Siswa>('/siswa/me').catch(() => null)
})
</script>

<template>
  <main class="mx-auto min-h-screen max-w-xl px-4 pt-6 pb-28">
    <RouterLink :to="{ name: 'user-beranda' }" class="text-brand">← Beranda</RouterLink>
    <h1 class="mt-3 font-display text-2xl font-bold">Akun saya</h1>
    <section class="mt-4 rounded-3xl bg-white p-5 shadow-card">
      <p v-if="!siswa" class="text-muted">Memuat…</p>
      <template v-else>
        <div class="flex items-center gap-3">
          <span class="flex h-14 w-14 items-center justify-center rounded-full bg-brand-soft text-xl font-bold text-brand uppercase" aria-hidden="true">{{ siswa.name[0] }}</span>
          <p class="text-lg font-semibold">{{ siswa.name }}</p>
        </div>
        <dl class="mt-4 divide-y divide-line">
          <div class="flex justify-between gap-3 py-3"><dt class="text-muted">Jenjang</dt><dd class="font-medium">{{ siswa.education_level }}</dd></div>
          <div v-if="siswa.class" class="flex justify-between gap-3 py-3"><dt class="text-muted">Kelas</dt><dd class="font-medium">{{ siswa.class }}</dd></div>
          <div class="flex justify-between gap-3 py-3"><dt class="text-muted">Sekolah</dt><dd class="text-right font-medium">{{ siswa.school_name }}</dd></div>
        </dl>
        <p class="mt-2 rounded-2xl bg-cream p-3 text-sm text-muted">Data ini dikelola sekolah. Kalau ada yang salah, hubungi guru atau admin sekolahmu. Nomor WhatsApp bisa kamu ganti sendiri di bawah.</p>
      </template>
    </section>
    <GantiNomor v-if="siswa" class="mt-4" :nomor="siswa.telkomsel_number" @diganti="(n) => siswa && (siswa.telkomsel_number = n)" />
    <NavBawah />
  </main>
</template>
