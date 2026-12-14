import { ref } from 'vue'

// Notifikasi singkat (toast). Dipanggil dari mana saja: toast('Tersimpan') atau toast('Gagal', 'error').
export const toasts = ref<{ id: number; text: string; kind: 'ok' | 'error' | 'cheer' | 'popup' }[]>([])
let seq = 0

export function toast(text: string, kind: 'ok' | 'error' | 'cheer' | 'popup' = 'ok') {
  const id = ++seq
  toasts.value.push({ id, text, kind })
  setTimeout(() => tutupToast(id), kind === 'popup' ? 2000 : 3000)
}

export function tutupToast(id: number) {
  toasts.value = toasts.value.filter((t) => t.id !== id)
}
