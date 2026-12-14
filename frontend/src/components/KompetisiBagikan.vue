<script setup lang="ts">
// Kartu "Bagikan ke siswa": kode 6 digit + QR yang membuka kompetisi ini setelah siswa login.
import { onMounted, ref, watch } from 'vue'
import QRCode from 'qrcode'
import { toast } from '@/composables/useToast'

const props = defineProps<{ code: string }>()
const svg = ref('')
const tautan = () => `${location.origin}/user/kuis?kode=${props.code}`

async function buat() {
  svg.value = await QRCode.toString(tautan(), { margin: 1, width: 192 }).catch(() => '')
}
async function salin(teks: string, pesan: string) {
  try {
    await navigator.clipboard.writeText(teks)
    toast(pesan)
  } catch {
    toast('Tidak bisa menyalin, salin manual', 'error')
  }
}
onMounted(buat)
watch(() => props.code, buat)
</script>

<template>
  <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Bagikan ke siswa">
    <h2 class="font-semibold">Bagikan ke siswa</h2>
    <p class="text-sm text-muted">Siswa memasukkan kode ini di layar kuis, atau memindai QR (setelah login). Kompetisi harus berstatus Berlangsung.</p>
    <div class="mt-3 flex flex-wrap items-center gap-4">
      <div v-if="svg" class="h-40 w-40 shrink-0 rounded-2xl border border-line bg-white p-1 [&>svg]:h-full [&>svg]:w-full" role="img" :aria-label="`QR kode ${code}`" v-html="svg" />
      <div class="min-w-0">
        <p class="text-sm text-muted">Kode kompetisi</p>
        <p class="font-display text-4xl font-bold tracking-widest tabular-nums" data-testid="join-code">{{ code }}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <button type="button" class="h-11 rounded-full border border-line px-4 font-medium" @click="salin(code, 'Kode disalin')">Salin kode</button>
          <button type="button" class="h-11 rounded-full border border-line px-4 font-medium" @click="salin(tautan(), 'Tautan disalin')">Salin tautan</button>
        </div>
      </div>
    </div>
  </section>
</template>
