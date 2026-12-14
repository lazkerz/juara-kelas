<script setup lang="ts">
// Satu tempat untuk toast + dialog konfirmasi; dipasang sekali di App.vue.
import { computed, nextTick, ref, watch } from 'vue'
import { toasts, tutupToast } from '@/composables/useToast'
import { confirmState } from '@/composables/useConfirm'
import mascotCheer from '@/assets/mascot-piko-juara.webp'

const popup = computed(() => toasts.value.find((t) => t.kind === 'popup'))

const dlg = ref<HTMLDialogElement | null>(null)
// immediate: komponen ini dimuat malas, jadi dialog pertama sudah ada sebelum watch terpasang.
watch(
  confirmState,
  async (s) => {
    if (!s) return
    await nextTick()
    dlg.value?.showModal()
  },
  { immediate: true },
)
function done(v: boolean) {
  const s = confirmState.value
  dlg.value?.close()
  confirmState.value = null
  s?.resolve(v)
}
</script>

<template>
  <TransitionGroup name="toast" tag="div" role="status" aria-live="polite" class="pointer-events-none fixed inset-x-4 top-4 z-50 flex flex-col items-center gap-2">
    <p v-for="t in toasts.filter((x) => x.kind !== 'popup')" :key="t.id" class="flex items-center gap-2 rounded-full py-2 pr-5 pl-2 text-sm font-medium" :class="t.kind === 'error' ? 'bg-danger text-white' : t.kind === 'cheer' ? 'bg-gold text-ink' : 'bg-ink text-white py-3 pl-5'">
      <img v-if="t.kind === 'cheer'" :src="mascotCheer" alt="" class="h-8 w-8 shrink-0 object-contain" />
      {{ t.text }}
    </p>
  </TransitionGroup>

  <!-- pop up di tengah: hilang sendiri atau saat diketuk -->
  <div role="status">
    <button v-if="popup" type="button" class="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" @click="tutupToast(popup.id)">
      <span class="flex w-full max-w-xs flex-col items-center gap-3 rounded-3xl bg-white p-6 shadow-card">
        <img :src="mascotCheer" alt="" class="h-24 w-24 object-contain" />
        <span class="flex h-12 w-12 items-center justify-center rounded-full bg-teal-deep text-2xl font-bold text-white" aria-hidden="true">✓</span>
        <span class="text-center text-lg font-semibold text-ink">{{ popup.text }}</span>
      </span>
    </button>
  </div>

  <dialog v-if="confirmState" ref="dlg" aria-label="Konfirmasi" class="pop m-auto w-[calc(100%-2rem)] max-w-sm rounded-3xl bg-white p-6 backdrop:bg-black/40"
    @cancel.prevent="done(false)" @click.self="done(false)">
    <p class="text-lg font-semibold">{{ confirmState.text }}</p>
    <div class="mt-6 flex gap-3">
      <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="done(false)">Batal</button>
      <button type="button" class="h-12 flex-1 rounded-full bg-danger font-semibold text-white" @click="done(true)">{{ confirmState.ok }}</button>
    </div>
  </dialog>
</template>
