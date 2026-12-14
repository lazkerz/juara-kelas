<script setup lang="ts">
// Isian password dengan tombol Lihat.
import { ref } from 'vue'

defineProps<{ id: string; autocomplete: 'current-password' | 'new-password' }>()
const model = defineModel<string>({ required: true })
const lihat = ref(false)
</script>

<template>
  <div class="relative mt-1">
    <input :id="id" v-model="model" :type="lihat ? 'text' : 'password'" :autocomplete="autocomplete" autocapitalize="none" spellcheck="false" maxlength="72" required
      class="h-12 w-full rounded-full border border-line bg-white pr-24 pl-4 text-base focus:border-teal-deep focus:outline-2 focus:outline-teal-deep" />
    <button type="button" class="absolute top-0.5 right-1 h-11 rounded-full px-4 text-sm font-semibold text-teal-deep" :aria-pressed="lihat" :aria-controls="id" @click="lihat = !lihat">{{ lihat ? 'Tutup' : 'Lihat' }}</button>
  </div>
</template>
