<script setup lang="ts">
// Soal tabel Benar/Salah: tiap pernyataan dijawab sendiri. Nilai = daftar id bertanda: +id = Benar, -id = Salah.
import { rich } from '@/utils/rich'

const props = defineProps<{ options: { id: number; text: string }[]; pilihan: number[]; disabled?: boolean }>()
const emit = defineEmits<{ pilih: [pilihan: number[]] }>()

const jawaban = [
  { nama: 'Benar', tanda: 1 },
  { nama: 'Salah', tanda: -1 },
]
const jawab = (nilai: number) => emit('pilih', [...props.pilihan.filter((x) => Math.abs(x) !== Math.abs(nilai)), nilai])
</script>

<template>
  <ol class="space-y-2">
    <li v-for="(o, n) in options" :key="o.id" class="rounded-2xl border border-line p-3">
      <p class="flex gap-2">
        <span class="font-semibold">{{ n + 1 }}.</span>
        <!-- rich() meng-escape HTML lebih dulu -->
        <span class="min-w-0 break-words" v-html="rich(o.text)" />
      </p>
      <div class="mt-2 grid grid-cols-2 gap-2" role="radiogroup" :aria-label="`Pernyataan ${n + 1}`">
        <button
          v-for="j in jawaban"
          :key="j.nama"
          type="button"
          role="radio"
          :aria-checked="pilihan.includes(j.tanda * o.id)"
          :disabled="disabled"
          class="h-11 rounded-full border font-semibold disabled:cursor-default"
          :class="pilihan.includes(j.tanda * o.id) ? 'border-brand bg-brand text-white' : 'border-line bg-white text-ink'"
          @click="jawab(j.tanda * o.id)"
        >
          {{ j.nama }}
        </button>
      </div>
    </li>
  </ol>
</template>
