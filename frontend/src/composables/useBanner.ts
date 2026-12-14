import { onMounted, ref } from 'vue'
import { api } from '@/api'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import { kompresGambar } from '@/utils/gambarWebp'

// Unggah/hapus gambar per slot; dipakai gambar Beranda siswa dan gambar Dashboard.
// daftar: alamat daftar slot terisi -> versi (di bawah /api; null = tidak dimuat); ubah: alamat lengkap untuk PUT/DELETE satu slot.

interface Opsi {
  daftar?: () => string | null
  ubah?: (slot: string) => string
}

export function useBanner(opsi: Opsi = {}) {
  const ada = ref<Record<string, number>>({}) // slot terisi -> versi
  const sibuk = ref('')

  async function muat() {
    const alamat = (opsi.daftar ?? (() => '/banner'))()
    if (!alamat) {
      ada.value = {}
      return
    }
    try {
      ada.value = await api<Record<string, number>>(alamat)
    } catch {
      toast('Daftar gambar gagal dimuat', 'error')
    }
  }
  onMounted(muat)

  async function kirim(slot: string, method: 'PUT' | 'DELETE', file?: File) {
    sibuk.value = slot
    try {
      const res = await fetch((opsi.ubah ?? ((s) => `/api/admin/banner/${s}`))(slot), { method, credentials: 'same-origin', body: file })
      if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error ?? 'Gagal menyimpan gambar')
      toast(method === 'PUT' ? 'Gambar disimpan' : 'Gambar dihapus')
      await muat()
    } catch (e) {
      toast(e instanceof Error ? e.message : 'Gagal menyimpan gambar', 'error')
    } finally {
      sibuk.value = ''
    }
  }
  async function pilih(slot: string, e: Event) {
    const input = e.target as HTMLInputElement
    const file = input.files?.[0]
    input.value = '' // berkas yang sama bisa dipilih lagi
    if (!file) return
    sibuk.value = slot
    try {
      await kirim(slot, 'PUT', await kompresGambar(file)) // gambar apa pun (maks 5 MB) disimpan sebagai WebP di bawah batas server
    } catch (e) {
      toast(e instanceof Error ? e.message : 'Gagal menyimpan gambar', 'error')
      sibuk.value = ''
    }
  }
  async function hapus(slot: string, label: string) {
    if (await confirmDialog(`Hapus gambar ${label}?`, 'Hapus')) kirim(slot, 'DELETE')
  }

  return { ada, sibuk, pilih, hapus, muat }
}
