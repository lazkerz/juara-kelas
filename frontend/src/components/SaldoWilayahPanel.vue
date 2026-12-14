<script setup lang="ts">
// Saldo OTP per wilayah (satuan rupiah). Tampilan ditentukan server menurut peran: pusat (semua branch, isi saldo, putuskan pengajuan, saklar superdev),
// admin Branch (dompet, bagi/tarik ke cluster, usulan, ajukan isi saldo), admin Cluster (jatah sendiri). Server juga memeriksa hak.
import { computed, onMounted, ref } from 'vue'
import { api, ApiError } from '@/api'
import { toast } from '@/composables/useToast'
import { useAuth } from '@/stores/auth'

interface Row { id: number; nama: string; siswa: number; saldo: number; tertahan: number; terpakai: number }
interface Ajuan { id: number; id_branch: number; nama: string; nilai: number; catatan: string; status: string }
interface Data {
  peran: 'pusat' | 'branch' | 'cluster'
  aktif: boolean
  harga: number
  nyata?: number | null
  total?: number
  branches?: Row[]
  saldo?: Row
  clusters?: Row[]
  pengajuan?: Ajuan[]
}

const auth = useAuth()
const d = ref<Data | null>(null)
const error = ref('')
const sibuk = ref(false)
const angka = (v: string) => v.replace(/\D/g, '')
const titik = (v: string) => (v ? Number(v).toLocaleString('id-ID') : '') // 100000 -> 100.000
function ketik(e: Event) {
  const el = e.target as HTMLInputElement
  if (form.value) form.value.nilai = angka(el.value).slice(0, 10)
  el.value = titik(form.value?.nilai ?? '') // huruf dan tanda lain langsung dibuang
}
const rp = (n: number) => 'Rp' + n.toLocaleString('id-ID')
const lagi = (r: Row) => Math.max(0, Math.floor((r.saldo - r.tertahan) / (d.value?.harga || 120))).toLocaleString('id-ID')

// satu formulir untuk semua aksi bernominal
const form = ref<{ jenis: 'isi' | 'ajukan' | 'bagi' | 'tarik'; id: number; judul: string; nilai: string; catatan: string } | null>(null)
const buka = (jenis: 'isi' | 'ajukan' | 'bagi' | 'tarik', id: number, judul: string) => (form.value = { jenis, id, judul, nilai: '', catatan: '' })
const usul = ref<{ id: number; nama: string; nilai: number }[]>([])

async function muat() {
  error.value = ''
  try {
    d.value = await api<Data>('/admin/otp/dompet')
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : 'Data saldo belum bisa dimuat.'
  }
}
onMounted(muat)

async function kirim(fn: () => Promise<unknown>, ok: string) {
  if (sibuk.value) return
  sibuk.value = true
  try {
    await fn()
    toast(ok)
    form.value = null
    usul.value = []
    await muat()
  } catch (e) {
    toast(e instanceof ApiError ? e.message : 'Gagal, coba lagi.', 'error')
    usul.value = [] // sebagian usulan mungkin sudah terterapkan: muat ulang supaya tidak dibagi dua kali
    await muat()
  } finally {
    sibuk.value = false
  }
}

function simpan() {
  const f = form.value
  const n = Number(f?.nilai)
  if (!f || !Number.isInteger(n) || n <= 0) return toast('Isi nominal rupiah (angka bulat)', 'error')
  const jalan = {
    isi: () => api('/admin/otp/dompet/isi', 'POST', { id_branch: f.id, nilai: n, catatan: f.catatan }),
    ajukan: () => api('/admin/otp/pengajuan', 'POST', { nilai: n, catatan: f.catatan }),
    bagi: () => api('/admin/otp/bagi', 'POST', { id_cluster: f.id, nilai: n }),
    tarik: () => api('/admin/otp/bagi', 'POST', { id_cluster: f.id, nilai: -n }),
  }
  kirim(jalan[f.jenis], { isi: 'Saldo dicatat', ajukan: 'Pengajuan terkirim', bagi: 'Saldo dibagi', tarik: 'Saldo ditarik kembali' }[f.jenis])
}

const putuskan = (a: Ajuan, setuju: boolean) => kirim(() => api(`/admin/otp/pengajuan/${a.id}`, 'POST', { setuju, catatan: '' }), setuju ? 'Pengajuan disetujui, saldo masuk' : 'Pengajuan ditolak')
const saklar = () => kirim(() => api('/admin/otp/saklar', 'PUT', { on: !d.value?.aktif }), d.value?.aktif ? 'Dompet dimatikan' : 'Dompet dinyalakan')

// usulan: saldo tersedia dompet branch dibagi sebanding jumlah siswa (rata bila belum ada siswa), dibulatkan ke bawah kelipatan harga satu OTP
function usulkan() {
  const h = d.value?.harga || 120
  const tersedia = (d.value?.saldo?.saldo ?? 0) - (d.value?.saldo?.tertahan ?? 0)
  const cs = d.value?.clusters ?? []
  const siswa = cs.reduce((a, c) => a + c.siswa, 0)
  // belum ada siswa di mana pun: bagi rata
  usul.value = cs.map((c) => ({ id: c.id, nama: c.nama, nilai: Math.floor((siswa ? (tersedia * c.siswa) / siswa : tersedia / cs.length) / h) * h })).filter((u) => u.nilai > 0)
  if (!usul.value.length) toast('Tidak ada saldo tersedia untuk dibagi', 'error')
}
const terapkan = () =>
  kirim(async () => {
    for (const u of usul.value) await api('/admin/otp/bagi', 'POST', { id_cluster: u.id, nilai: u.nilai })
  }, 'Usulan diterapkan')

const selisih = computed(() => (d.value?.nyata == null ? null : d.value.nyata - (d.value.total ?? 0)))
// pengajuan menunggu dari branch yang sedang diisi manual: pengingat agar transfer yang sama tidak dicatat dua kali
const menunggu = computed(() => (form.value?.jenis === 'isi' ? (d.value?.pengajuan ?? []).filter((a) => a.id_branch === form.value?.id).reduce((n, a) => n + a.nilai, 0) : 0))
const menipis =(r: Row) => r.saldo - r.tertahan < 100 * (d.value?.harga || 120)
const status: Record<string, string> = { menunggu: 'Menunggu', disetujui: 'Disetujui', ditolak: 'Ditolak' }
</script>

<template>
  <section class="mt-4 rounded-3xl bg-white p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">Saldo OTP wilayah</h2>
      <span v-if="d" class="rounded-full px-2.5 py-0.5 text-sm font-semibold" :class="d.aktif ? 'bg-brand-soft text-brand' : 'bg-canvas text-muted'">{{ d.aktif ? 'Dompet aktif' : 'Dompet belum dinyalakan' }}</span>
    </div>
    <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
    <p v-else-if="!d" class="mt-3 text-muted">Memuat...</p>

    <template v-else>
      <p v-if="!d.aktif" class="mt-2 text-sm text-muted">Selama belum dinyalakan, pendaftaran siswa tidak memotong saldo ini.</p>

      <!-- formulir nominal -->
      <form v-if="form" class="mt-3 rounded-2xl bg-canvas p-4" @submit.prevent="simpan">
        <p class="font-medium">{{ form.judul }}</p>
        <label for="sw-nilai" class="mt-2 block text-sm text-muted">Nominal (rupiah)</label>
        <input id="sw-nilai" :value="titik(form.nilai)" inputmode="numeric" autocomplete="off" @input="ketik" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base" />
        <p v-if="Number(form.nilai) > 0" class="mt-1 text-sm text-muted">≈ {{ Math.floor(Number(form.nilai) / d.harga).toLocaleString('id-ID') }} pendaftar (Rp{{ d.harga }} per OTP)</p>
        <p v-if="form.jenis === 'isi' && selisih !== null" class="mt-1 text-sm font-medium" :class="Number(form.nilai) > selisih ? 'text-danger' : 'text-muted'">Bisa dicatat: {{ rp(Math.max(0, selisih)) }}</p>
        <p v-if="menunggu" role="alert" class="mt-2 text-sm font-medium text-danger">Ada pengajuan {{ rp(menunggu) }} dari branch ini. Kalau transfernya sama, tekan Setujui saja, jangan isi manual.</p>
        <template v-if="form.jenis === 'isi' || form.jenis === 'ajukan'">
          <label for="sw-cat" class="mt-2 block text-sm text-muted">Catatan (bukti transfer, opsional)</label>
          <input id="sw-cat" v-model="form.catatan" maxlength="200" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base" />
        </template>
        <div class="mt-3 flex gap-2">
          <button type="submit" :disabled="sibuk" class="h-11 flex-1 rounded-full bg-brand font-medium text-white disabled:opacity-60">Simpan</button>
          <button type="button" class="h-11 rounded-full px-4 font-medium text-muted" @click="form = null">Batal</button>
        </div>
      </form>

      <!-- admin pusat / superdev -->
      <template v-if="d.peran === 'pusat'">
        <div class="mt-4 grid grid-cols-2 gap-3">
          <div class="rounded-2xl bg-canvas p-4"><p class="text-sm text-muted">Saldo OTP.ID</p><p class="mt-1 text-xl font-semibold tabular-nums">{{ d.nyata == null ? 'tidak terbaca' : rp(d.nyata) }}</p></div>
          <div class="rounded-2xl bg-canvas p-4"><p class="text-sm text-muted">Jumlah semua dompet</p><p class="mt-1 text-xl font-semibold tabular-nums">{{ rp(d.total ?? 0) }}</p></div>
        </div>
        <p v-if="selisih === null" class="mt-2 text-sm text-danger">Saldo OTP.ID tidak terbaca: isi saldo dan Setujui belum bisa dipakai.</p>
        <p v-else-if="selisih < 0" class="mt-2 text-sm text-danger">Dompet melebihi saldo OTP.ID {{ rp(-selisih) }}: isi dulu OTP.ID.</p>
        <p v-else class="mt-2 text-sm text-muted">Bisa dicatat: {{ rp(selisih) }}. Isi OTP.ID dulu, baru catat di sini.</p>
        <button v-if="auth.isDev" type="button" :disabled="sibuk" class="mt-2 h-11 rounded-full border border-line px-4 text-sm font-medium text-brand" @click="saklar">{{ d.aktif ? 'Matikan dompet' : 'Nyalakan dompet' }}</button>
        <ul class="mt-3 grid gap-3 md:grid-cols-3">
          <li v-for="b in d.branches" :key="b.id" class="rounded-2xl border border-line p-4">
            <p class="font-medium">{{ b.nama }}</p>
            <p class="mt-1 text-2xl font-semibold tabular-nums" :class="b.saldo - b.tertahan <= 0 && 'text-danger'">{{ rp(b.saldo) }}</p>
            <p class="text-sm text-muted">≈ {{ lagi(b) }} pendaftar lagi · terpakai {{ rp(b.terpakai) }}</p>
            <p v-if="b.saldo - b.tertahan <= 0" class="mt-1 text-sm font-medium text-danger">Habis{{ d.aktif ? ': pendaftaran di branch ini diblokir' : '' }}</p>
            <p v-else-if="menipis(b)" class="mt-1 text-sm font-medium text-danger">Menipis</p>
            <button type="button" class="mt-3 h-11 w-full rounded-full border border-line font-medium text-brand" @click="buka('isi', b.id, `Isi saldo ${b.nama}`)">Isi saldo</button>
          </li>
        </ul>
        <div v-if="d.pengajuan?.length" class="mt-3">
          <h3 class="text-sm font-semibold">Pengajuan isi saldo</h3>
          <ul class="mt-1 grid gap-2">
            <li v-for="a in d.pengajuan" :key="a.id" class="rounded-2xl bg-canvas p-3 text-sm">
              <p><span class="font-medium">{{ a.nama }}</span> mengajukan {{ rp(a.nilai) }}<span v-if="a.catatan" class="text-muted"> · {{ a.catatan }}</span></p>
              <div class="mt-2 flex gap-2">
                <button type="button" :disabled="sibuk" class="h-11 flex-1 rounded-full bg-brand font-medium text-white disabled:opacity-60" @click="putuskan(a, true)">Setujui</button>
                <button type="button" :disabled="sibuk" class="h-11 rounded-full px-4 font-medium text-danger disabled:opacity-60" @click="putuskan(a, false)">Tolak</button>
              </div>
            </li>
          </ul>
        </div>
      </template>

      <!-- admin Branch -->
      <template v-else-if="d.peran === 'branch' && d.saldo">
        <div class="mt-4 rounded-2xl bg-canvas p-4">
          <p class="text-sm text-muted">Dompet branch (belum dibagi)</p>
          <p class="mt-1 text-3xl font-semibold tabular-nums" :class="d.saldo.saldo - d.saldo.tertahan <= 0 && 'text-danger'">{{ rp(d.saldo.saldo) }}</p>
          <p class="text-sm text-muted">≈ {{ lagi(d.saldo) }} pendaftar lagi · terpakai {{ rp(d.saldo.terpakai) }}</p>
          <p v-if="d.saldo.saldo - d.saldo.tertahan <= 0" class="mt-1 text-sm font-medium text-danger">Habis: cluster tanpa jatah tidak bisa mendaftarkan siswa</p>
          <div class="mt-3 grid grid-cols-2 gap-2">
            <button type="button" class="h-11 rounded-full bg-brand font-medium text-white" @click="usulkan">Usulkan pembagian</button>
            <button type="button" class="h-11 rounded-full border border-line font-medium text-brand" @click="buka('ajukan', 0, 'Ajukan isi saldo branch')">Ajukan isi saldo</button>
          </div>
        </div>
        <div v-if="usul.length" class="mt-3 rounded-2xl border border-line p-4">
          <p class="text-sm font-semibold">Usulan (sebanding jumlah siswa; rata bila belum ada)</p>
          <ul class="mt-1 text-sm"><li v-for="u in usul" :key="u.id" class="flex justify-between gap-2"><span>{{ u.nama }}</span><span class="tabular-nums">{{ rp(u.nilai) }}</span></li></ul>
          <div class="mt-3 flex gap-2">
            <button type="button" :disabled="sibuk" class="h-11 flex-1 rounded-full bg-brand font-medium text-white disabled:opacity-60" @click="terapkan">Terapkan</button>
            <button type="button" class="h-11 rounded-full px-4 font-medium text-muted" @click="usul = []">Batal</button>
          </div>
        </div>
        <ul class="mt-3 grid gap-3 md:grid-cols-3">
          <li v-for="c in d.clusters" :key="c.id" class="rounded-2xl border border-line p-4">
            <p class="font-medium">{{ c.nama }} <span class="text-sm font-normal text-muted">· {{ c.siswa.toLocaleString('id-ID') }} siswa</span></p>
            <p class="mt-1 text-sm text-muted">Jatah {{ rp(c.saldo) }} · terpakai {{ rp(c.terpakai) }}</p>
            <p class="text-sm text-muted">≈ {{ lagi(c) }} pendaftar lagi<template v-if="!c.saldo"> · memakai dompet branch</template></p>
            <div class="mt-2 flex gap-2">
              <button type="button" class="h-11 flex-1 rounded-full border border-line text-sm font-medium text-brand" @click="buka('bagi', c.id, `Bagi saldo ke ${c.nama}`)">Bagi</button>
              <button v-if="c.saldo - c.tertahan > 0" type="button" class="h-11 flex-1 rounded-full border border-line text-sm font-medium text-muted" @click="buka('tarik', c.id, `Tarik kembali dari ${c.nama}`)">Tarik</button>
            </div>
          </li>
        </ul>
        <div v-if="d.pengajuan?.length" class="mt-3">
          <h3 class="text-sm font-semibold">Pengajuan isi saldo Anda</h3>
          <ul class="mt-1 text-sm"><li v-for="a in d.pengajuan" :key="a.id" class="flex justify-between gap-2 py-1"><span class="tabular-nums">{{ rp(a.nilai) }}</span><span :class="a.status === 'ditolak' ? 'text-danger' : 'text-muted'">{{ status[a.status] }}</span></li></ul>
        </div>
      </template>

      <!-- admin Cluster -->
      <template v-else-if="d.peran === 'cluster'">
        <div v-for="c in d.clusters" :key="c.id" class="mt-4 rounded-2xl bg-canvas p-4">
          <p class="text-sm text-muted">Jatah {{ c.nama }}</p>
          <p class="mt-1 text-3xl font-semibold tabular-nums" :class="c.saldo - c.tertahan <= 0 && 'text-danger'">{{ rp(c.saldo) }}</p>
          <p class="text-sm text-muted">≈ {{ lagi(c) }} pendaftar lagi · terpakai {{ rp(c.terpakai) }}</p>
          <p v-if="!c.saldo && !c.terpakai" class="mt-2 text-sm text-muted">Belum ada jatah: pendaftaran memakai dompet branch.</p>
          <p v-else class="mt-2 text-sm text-muted">Butuh tambahan? Hubungi admin Branch Anda.</p>
        </div>
      </template>
    </template>
  </section>
</template>
