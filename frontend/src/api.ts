import { student } from '@/stores/student'

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
    public retryAfter = 0, // detik, dari jawaban 429/503 (isian retry_after atau header Retry-After)
  ) {
    super(message)
  }
}

// Semua endpoint ada di bawah /api (satu hostname; cookie sesi ikut otomatis).
// opts.timeoutMs / opts.signal (opsional, boleh bersamaan): batalkan request bila server tak menjawab atau dibatalkan pemanggil;
// kegagalan jaringan/timeout/batal dilempar apa adanya (bukan ApiError). Timeout = DOMException bernama TimeoutError.
export async function api<T = void>(path: string, method = 'GET', body?: unknown, opts?: { timeoutMs?: number; signal?: AbortSignal }): Promise<T> {
  // AbortSignal.any/.timeout tidak ada di iPhone iOS < 17.4/16.4: sinyal digabung dengan AbortController biasa
  const ctl = new AbortController()
  const batal = () => ctl.abort()
  let habisWaktu = false
  const timer = opts?.timeoutMs ? setTimeout(() => ((habisWaktu = true), ctl.abort()), opts.timeoutMs) : undefined
  if (opts?.signal?.aborted) ctl.abort()
  else opts?.signal?.addEventListener('abort', batal)
  try {
    const res = await fetch('/api' + path, {
      method,
      credentials: 'same-origin',
      signal: ctl.signal,
      headers: body ? { 'Content-Type': 'application/json' } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    })
    if (!res.ok) {
      // 412 di tengah sesi (halaman tidak di-reload): nomor WhatsApp belum terverifikasi, kembali ke layar verifikasi
      if (res.status === 412 && student.ok) {
        student.ok = false
        location.assign('/user/login?verifikasi=1&redirect=' + encodeURIComponent(location.pathname + location.search))
      }
      const e = await res.json().catch(() => ({}))
      throw new ApiError(res.status, e.error ?? 'Terjadi kesalahan, coba lagi.', e.retry_after ?? (Number(res.headers.get('Retry-After')) || 0))
    }
    return res.status === 204 ? (undefined as T) : await res.json()
  } catch (e) {
    if (habisWaktu) throw new DOMException('signal timed out', 'TimeoutError')
    throw e
  } finally {
    clearTimeout(timer)
    opts?.signal?.removeEventListener('abort', batal)
  }
}

// Detik menunggu sebelum mengulang saat server sedang penuh (503, 429, atau timeout); 0 = jangan diulang.
export function detikTunggu(e: unknown): number {
  if (e instanceof ApiError) return e.status === 503 || e.status === 429 ? Math.max(e.retryAfter, 1) : 0
  return e instanceof DOMException && e.name === 'TimeoutError' ? 3 : 0
}

// Ulangi fn saat server penuh: jeda = Retry-After + acak 0-2 dtk (supaya ribuan siswa tidak mengulang bersamaan), paling banyak maks kali.
// antre(n) dipanggil dengan nomor percobaan yang sedang menunggu (0 = selesai) untuk menampilkan pesan.
export async function apiUlang<T>(fn: () => Promise<T>, antre?: (n: number) => void, maks = 8): Promise<T> {
  for (let n = 1; ; n++) {
    try {
      const r = await fn()
      antre?.(0)
      return r
    } catch (e) {
      const dtk = detikTunggu(e)
      if (!dtk || n >= maks) {
        antre?.(0)
        throw e
      }
      antre?.(n)
      await new Promise((ok) => setTimeout(ok, (dtk + Math.random() * 2) * 1000))
    }
  }
}
