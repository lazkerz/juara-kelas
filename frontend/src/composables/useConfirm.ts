import { ref } from 'vue'

// Pengganti window.confirm: await confirmDialog('Hapus X?', 'Hapus') -> true/false. Tampilannya di ConfirmHost.vue.
export const confirmState = ref<{ text: string; ok: string; resolve: (v: boolean) => void } | null>(null)

export const confirmDialog = (text: string, ok = 'Ya') =>
  new Promise<boolean>((resolve) => {
    confirmState.value = { text, ok, resolve }
  })
