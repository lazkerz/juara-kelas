<script setup lang="ts">
import { defineAsyncComponent, ref, watch } from 'vue'
import { RouterView } from 'vue-router'
import { toasts } from '@/composables/useToast'
import { confirmState } from '@/composables/useConfirm'

// Toast + dialog konfirmasi baru diunduh saat pertama dipakai, supaya muat awal (login/dashboard) tidak bertambah berat.
const AppFeedback = defineAsyncComponent(() => import('@/components/AppFeedback.vue'))
const used = ref(false)
watch([() => toasts.value.length, confirmState], ([n, c]) => {
  if (n || c) used.value = true
})
</script>

<template>
  <RouterView />
  <AppFeedback v-if="used" />
</template>
