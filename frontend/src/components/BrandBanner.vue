<script setup lang="ts">
// Kepala Dashboard: gambar branding dengan sapaan (slot) dan kartu angka (slot "kartu") yang menumpang di tepi bawahnya.
// Tiap akun melihat gambarnya sendiri: admin pusat dan superdev masing-masing miliknya (tidak saling mengubah); admin Branch, admin Cluster, dan guru
// melihat gambar branch-nya. Mengubah: admin pusat, superdev (milik sendiri), admin Branch (gambar branch-nya). Server juga memeriksa.
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '@/api'
import { useAuth } from '@/stores/auth'
import { useBanner } from '@/composables/useBanner'

const auth = useAuth()
const role = computed(() => auth.user?.role)
const bolehUbah = computed(() => role.value === 'superdev' || role.value === 'admin' || role.value === 'admin_branch')
const { sibuk, pilih, hapus } = useBanner({ daftar: () => null, ubah: () => '/api/admin/dashboard/gambar' })
const versi = ref(0) // 0 = belum ada gambar
async function muat() {
  versi.value = (await api<{ v: number }>('/admin/dashboard/gambar').catch(() => ({ v: 0 }))).v
}
onMounted(muat)
watch(sibuk, (v) => !v && muat()) // selesai unggah/hapus: ambil gambar yang berlaku sekarang
const adaGambar = computed(() => versi.value > 0)
const sumber = computed(() => `/api/admin/dashboard/gambar/berkas?v=${versi.value}`)
</script>

<template>
  <!-- Dua lapis gambar yang sama: salinan blur mengisi latar, gambar tajam di atasnya memudar ke bawah (blur bertahap, warna asli).
       HP: gambar tajam utuh 16:9 (logo tidak terpotong), sapaan di bagian blur. Layar lebar: sapaan di tengah gambar. -->
  <div class="relative flex flex-col" :class="adaGambar && 'isolate overflow-hidden rounded-3xl bg-brand-deep pb-14 lg:aspect-[5/2] lg:pb-0'">
    <template v-if="adaGambar">
      <img :src="sumber" alt="" aria-hidden="true" class="absolute inset-0 -z-10 h-full w-full scale-125 object-cover blur-2xl" />
      <img :src="sumber" alt="Gambar Dashboard" class="aspect-video w-full object-cover object-top [mask-image:linear-gradient(black_72%,transparent)] lg:absolute lg:inset-0 lg:-z-10 lg:aspect-auto lg:h-full lg:[mask-image:linear-gradient(black_52%,transparent_96%)]" />
      <div class="pointer-events-none absolute inset-0 -z-10 bg-linear-to-t from-brand-deep/70 via-brand-deep/20 via-45% to-transparent" />
    </template>

    <div :class="adaGambar && 'px-5 pt-1 lg:pointer-events-none lg:absolute lg:inset-x-0 lg:top-[36%] lg:px-6 lg:pt-0'">
      <slot :di-gambar="adaGambar" />
    </div>

    <div v-if="bolehUbah" class="mt-3 flex gap-2" :class="adaGambar ? 'px-5 lg:absolute lg:top-4 lg:left-1/2 lg:mt-0 lg:-translate-x-1/2 lg:px-0' : 'justify-end'">
      <label class="flex h-11 cursor-pointer items-center justify-center rounded-full border border-white/60 bg-white/80 px-5 font-medium whitespace-nowrap text-brand backdrop-blur-md focus-within:outline-2 focus-within:outline-brand" :class="[sibuk && 'pointer-events-none opacity-60', !adaGambar && '!border-line']">
        {{ sibuk ? 'Menyimpan...' : adaGambar ? 'Ganti gambar' : 'Unggah gambar Dashboard' }}
        <input type="file" accept="image/*" class="sr-only" aria-label="Unggah gambar Dashboard (gambar apa pun, maksimal 5 MB)" :disabled="!!sibuk" @change="pilih('dashboard', $event)" />
      </label>
      <button v-if="adaGambar" type="button" :disabled="!!sibuk" class="h-11 rounded-full bg-white/80 px-4 font-medium text-danger backdrop-blur-md disabled:opacity-60" @click="hapus('dashboard', role === 'admin_branch' ? 'Dashboard branch ini' : 'Dashboard')">Hapus</button>
    </div>
  </div>

  <div class="relative z-10" :class="adaGambar ? '-mt-10 px-2 lg:-mt-16 lg:px-4' : 'mt-6'">
    <slot name="kartu" :di-gambar="adaGambar" />
  </div>
</template>
