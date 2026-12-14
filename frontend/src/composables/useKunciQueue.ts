import { ref } from 'vue'
import { api, ApiError } from '@/api'

// Antrean pengiriman kunci jawaban ke server (Batch 3). Kunci dikirim BERURUTAN, satu per satu. Gagal karena jaringan/timeout ->
// diulang dengan exponential backoff + jitter, maksimal MAKS_ULANG kali, lalu berhenti ('gagal') sampai jaringan pulih atau siswa menekan
// "Coba lagi". Jawaban baru dianggap tersimpan setelah server mengonfirmasi. Galat server 5xx diperlakukan seperti gagal jaringan
// (diulang); hanya penolakan 4xx yang tidak diulang. Sesi tidak sah (401) dan 429 TIDAK membuang jawaban: 401 menahan antrean sampai
// siswa masuk lagi (status 'sesi'), 429 diulang seperti gagal jaringan.
// shortcut: antrean hanya di memori (hilang bila halaman di-refresh saat offline); penyimpanan lokal = Batch 4.
export interface Kunci {
  soal: number
  pilihan: number | null
  pilihan_banyak?: number[] // hanya PG kompleks (pilihan = null)
  spent_ms: number
}
export interface KunciRes {
  soal: number
  pilihan: number
  pilihan_banyak?: number[]
  benar: boolean
  poin: number
  terkunci: boolean
}

const MAKS_ULANG = 6
export const tidur = (ms: number) => new Promise((r) => setTimeout(r, ms))
export const jeda = (n: number) => Math.min(1000 * 2 ** (n - 1), 15000) * (0.5 + Math.random())
export const ditolak = (e: unknown): e is ApiError => e instanceof ApiError && e.status < 500 && e.status !== 401 && e.status !== 429
export const sesiHabis = (e: unknown) => e instanceof ApiError && e.status === 401

export function useKunciQueue(url: () => string, hooks: { onSaved: (k: Kunci, r: KunciRes) => void; onStale: () => void; onRejected: (k: Kunci, pesan: string) => void }) {
  const pending = ref<Kunci[]>([])
  const status = ref<'idle' | 'kirim' | 'ulang' | 'gagal' | 'sesi'>('idle')
  let running = false

  async function run() {
    if (running) return
    running = true
    try {
      while (pending.value.length) {
        const k = pending.value[0]!
        let gagal = 0
        for (;;) {
          try {
            status.value = gagal ? 'ulang' : 'kirim'
            const r = await api<KunciRes>(url(), 'POST', k, { timeoutMs: 8000 })
            pending.value.shift()
            hooks.onSaved(k, r)
            break
          } catch (e) {
            if (sesiHabis(e)) {
              status.value = 'sesi' // jawaban tetap di antrean; terkirim sesudah siswa masuk lagi lalu menekan "Coba lagi"
              return
            }
            if (ditolak(e)) {
              // ditolak server (bukan masalah jaringan): antrean dibuang, keadaan disinkronkan ulang dari server
              pending.value = []
              if (e.status === 409) hooks.onStale()
              else hooks.onRejected(k, e.message)
              status.value = 'idle'
              return
            }
            if (++gagal >= MAKS_ULANG) {
              status.value = 'gagal'
              return
            }
            await tidur(jeda(gagal))
          }
        }
      }
      status.value = 'idle'
    } finally {
      running = false
    }
  }

  function push(k: Kunci) {
    // TKA: jawaban boleh diganti; yang belum terkirim cukup diwakili versi terbaru (indeks 0 mungkin sedang dikirim)
    const n = pending.value.findIndex((x, i) => i > 0 && x.soal === k.soal)
    if (n > 0) pending.value[n] = k
    else pending.value.push(k)
    void run()
  }
  // jaringan kembali / tombol "Coba lagi"
  function coba() {
    if (status.value === 'gagal' || status.value === 'sesi' || !running) void run()
  }
  // tunggu sampai semua kunci terkirim; false bila berhenti karena gagal
  async function kosongkan() {
    void run()
    while (pending.value.length && status.value !== 'gagal' && status.value !== 'sesi') await tidur(150)
    return pending.value.length === 0
  }
  function reset() {
    pending.value = []
    status.value = 'idle'
  }

  return { pending, status, push, coba, kosongkan, reset }
}
