<script setup lang="ts">
// Hero halaman Masuk: satu maskot di latar biru langit , menyapa lewat balon bicara (Piko).
// Ukuran mengikuti tinggi/lebar kotaknya (container query), jadi dipakai sama di HP, kepala form yang pendek, dan desktop.
import { computed } from 'vue'
import logoBranch from '@/assets/logo-branch-padang.svg'
import pikoHalo from '@/assets/mascot-piko-bintang.webp'
import pikoSambut from '@/assets/mascot-piko-jempol.webp'
import pikoSemangat from '@/assets/mascot-piko-juara.webp'
import pikoTunjuk from '@/assets/mascot-piko-ide.webp'

// Tiap layar punya sapaan dan ekspresi sendiri (w x h = ukuran asli gambar). Selain 'awal' hero tampil ringkas.
const props = defineProps<{ layar: 'awal' | 'masuk' | 'daftar' | 'ganti' }>()
const TEMA = {
  awal: { sapaan: 'Aku Piko', gambar: pikoHalo, w: 597, h: 615 },
  masuk: { sapaan: 'Ketemu lagi!', gambar: pikoSambut, w: 431, h: 557 },
  daftar: { sapaan: 'Yuk, gabung!', gambar: pikoSemangat, w: 483, h: 547 },
  ganti: { sapaan: 'Hampir beres!', gambar: pikoTunjuk, w: 651, h: 722 },
}
const tema = computed(() => TEMA[props.layar])
const ringkas = computed(() => props.layar !== 'awal')

// kilau bersudut empat: posisi, ukuran, warna, jeda kedip
const kilau = [
  'top-[45%] left-[11%] h-5 w-5 text-gold',
  'top-[44%] right-[8%] h-4 w-4 text-white [animation-delay:-1s]',
]
</script>

<template>
  <div class="overflow-hidden bg-[#6ccdf5]">
    <div class="hero absolute inset-0" aria-hidden="true">
      <img :src="tema.gambar" alt="" class="absolute -right-[22%] -bottom-[8%] h-[96%] max-w-none rotate-12 opacity-[0.18] brightness-0 invert" />
      <svg v-for="k in kilau" :key="k" viewBox="0 0 24 24" class="kilau absolute" :class="k" fill="currentColor">
        <path d="M12 0c1.2 7 5 10.8 12 12-7 1.2-10.8 5-12 12-1.2-7-5-10.8-12-12C7 10.8 10.8 7 12 0z" />
      </svg>

      <template v-if="!ringkas">
        <!-- pensil -->
        <svg viewBox="0 0 24 80" class="goyang absolute bottom-[20%] left-[9%] h-[14cqmin] max-h-20 -rotate-[28deg]">
          <rect x="4" y="12" width="16" height="48" class="fill-gold" />
          <rect x="4" y="3" width="16" height="11" rx="5" class="fill-pink" />
          <rect x="4" y="11" width="16" height="5" class="fill-white" />
          <path d="M4 60h16l-8 17z" class="fill-fantasy" />
          <path d="M9 70.500h6L12 77z" class="fill-smoky" />
        </svg>
        <!-- buku terbuka -->
        <svg viewBox="0 0 64 48" class="goyang absolute right-[7%] bottom-[14%] w-[13cqmin] max-w-20 rotate-12 [animation-delay:-1.7s]">
          <path d="M2 6c11-5 22-3 30 3 8-6 19-8 30-3v36c-11-4-22-2-30 3-8-5-19-7-30-3z" class="fill-malibu" />
          <path d="M7 11c8-3 16-2 22 2v25c-6-3-14-4-22-2zM57 11c-8-3-16-2-22 2v25c6-3 14-4 22-2z" class="fill-white" />
          <path d="M12 19c4-1 8 0 12 1M12 27c4-1 8 0 12 1M40 20c4-1 8-2 12-1M40 28c4-1 8-2 12-1" class="stroke-lavender" fill="none" stroke-width="3" stroke-linecap="round" />
        </svg>
      </template>

      <div class="relative flex h-full items-center justify-center" :class="ringkas ? 'pt-[4.25rem] pb-2' : 'pt-[max(18cqh,6.25rem)] pb-[5cqh]'">
        <div class="relative flex h-full w-full -translate-x-[13cqw] items-end justify-center" :class="ringkas ? 'max-h-52' : 'max-h-80 md:max-h-96'">
          <span class="absolute bottom-0 h-[4%] w-[38cqmin] max-w-60 rounded-[50%] bg-[#0b3d91]/15" />
          <!-- kotak seukuran gambar, supaya balon sapaan menempel pada Piko di ukuran berapa pun -->
          <div class="melayang relative h-full" :style="{ aspectRatio: `${tema.w} / ${tema.h}` }">
            <img :src="tema.gambar" alt="" :width="tema.w" :height="tema.h" class="h-full w-full" />
            <!-- balon sapaan: gaya poster (balon putih "Hi," di atas pil biru tua, garis kuning) -->
            <div class="absolute flex -rotate-3 flex-col items-start font-display font-extrabold whitespace-nowrap" :class="ringkas ? 'top-[18%] left-[76%]' : 'top-[44%] left-[62%]'">
              <span v-if="!ringkas" class="relative z-10 -mb-2 ml-3 rounded-[50%] bg-white px-4 pt-1 pb-2 text-2xl text-[#0b3d91] md:text-3xl">Hi,</span>
              <p class="relative rounded-full border-[3px] border-white bg-[#0b3d91] text-white shadow-card" :class="ringkas ? 'px-3 py-1 text-sm' : 'px-4 py-1.5 text-xl md:text-2xl'">
                {{ tema.sapaan }}
              </p>
              <svg viewBox="0 0 100 10" preserveAspectRatio="none" class="mt-1 ml-3 h-2 w-4/5 text-[#ffd21f]"><path d="M2 8C30 10 70 7 98 1" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" /></svg>
              <svg v-if="!ringkas" viewBox="0 0 32 32" class="absolute -top-2 right-0 h-8 w-8 text-[#ffd21f]"><path d="M6 18 10 4M14 22 25 11M18 29l12-4" fill="none" stroke="currentColor" stroke-width="4" stroke-linecap="round" /></svg>
            </div>
          </div>
        </div>
      </div>
    </div>
    <!-- di bentuk ringkas digeser ke kanan: kiri atas dipakai tombol kembali -->
    <img :src="logoBranch" alt="Juara Kelas" width="507" height="151" class="absolute h-auto" :class="ringkas ? 'top-4 right-4 w-32' : 'top-5 left-1/2 w-3/5 max-w-52 -translate-x-1/2'" />
  </div>
</template>

<style scoped>
.hero {
  container-type: size;
}
/* gerak pelan lewat properti translate/scale (tidak menimpa rotasi); mati bila HP meminta tanpa animasi */
@media (prefers-reduced-motion: no-preference) {
  .melayang {
    animation: melayang 3.6s ease-in-out infinite;
  }
  .goyang {
    animation: melayang 4.4s ease-in-out infinite;
  }
  .kilau {
    animation: kilau 2.8s ease-in-out infinite;
  }
}
@keyframes melayang {
  50% {
    translate: 0 -8px;
  }
}
@keyframes kilau {
  50% {
    scale: 0.6;
  }
}
</style>
