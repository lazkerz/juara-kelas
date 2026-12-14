<script setup lang="ts">
// Papan peringkat siswa per mapel (kompetisi aktif jenjangnya). Nama siswa lain disingkat dari server. Referensi: docs/desain-ui.md.
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api, ApiError } from '@/api'
import NavBawah from '@/components/NavBawah.vue'
import PilihAcara, { type Acara } from '@/components/PilihAcara.vue'
import mascotPiko from '@/assets/mascot-piko-juara.webp'

interface Mapel {
  id_subject: number
  subject: string
}
interface Baris {
  rank: number
  name: string
  score: number
  me: boolean
  school_rank?: number
}

const mapel = ref<Mapel[]>([])
const aktif = ref(0)
const baris = ref<Baris[]>([])
const loading = ref(true)
const pesan = ref('')
const daftarAcara = ref<Acara[]>([])
const kode = ref('')

const podium = computed(() => {
  const t = baris.value.slice(0, 2)
  // susunan visual: juara 2 di kiri, juara 1 di kanan
  return [t[1], t[0]].map((b, i) => (b ? { ...b, tinggi: ['h-24', 'h-32'][i]!, warna: ['bg-malibu', 'bg-lavender'][i]! } : null))
})
const sisa = computed(() => baris.value.slice(2))
const saya = computed(() => baris.value.find((b) => b.me))

const belumBuka = ref('') // peringkat baru dibuka setelah kompetisi selesai (server menjawab 409 dengan pesannya)
async function muatPeringkat() {
  loading.value = true
  pesan.value = ''
  belumBuka.value = ''
  baris.value = []
  try {
    baris.value = await api<Baris[]>(`/kuis/${kode.value}/peringkat?mapel=${aktif.value}`)
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) belumBuka.value = e.message
    else pesan.value = 'Gagal memuat peringkat, coba lagi.'
  } finally {
    loading.value = false
  }
}
function pilih(m: Mapel) {
  aktif.value = m.id_subject
  muatPeringkat()
}
async function pilihAcara(code: string) {
  kode.value = code
  loading.value = true
  pesan.value = ''
  mapel.value = []
  baris.value = []
  try {
    mapel.value = await api<Mapel[]>(`/kuis/${code}/mapel`)
    aktif.value = mapel.value[0]?.id_subject ?? 0
    await muatPeringkat()
  } catch {
    pesan.value = 'Gagal memuat peringkat, coba lagi.'
    loading.value = false
  }
}
onMounted(async () => {
  try {
    const semua = await api<Acara[]>('/kuis')
    // Challenge hanya bila sudah diikuti (minimal satu mapel dimulai); Kompetisi didahulukan
    const diikuti = await Promise.all(
      semua.filter((a) => a.kind === 'challenge').map(async (a) => ((await api<{ status: string }[]>(`/kuis/${a.code}/mapel`)).some((m) => m.status !== 'belum') ? a : null)),
    )
    daftarAcara.value = [...semua.filter((a) => a.kind !== 'challenge'), ...diikuti.filter((a) => a !== null)]
    if (!daftarAcara.value[0]) throw new Error()
    await pilihAcara(daftarAcara.value[0].code)
  } catch {
    pesan.value = 'Belum ada kompetisi atau challenge yang berjalan.'
    loading.value = false
  }
})
</script>

<template>
  <main class="mx-auto w-full max-w-xl px-4 pt-4 pb-28">
    <RouterLink :to="{ name: 'user-beranda' }" class="inline-flex h-11 items-center font-medium text-brand">← Beranda</RouterLink>
    <div class="mt-2 flex items-center gap-3">
      <img :src="mascotPiko" alt="" class="h-14 w-14 shrink-0 object-contain" />
      <h1 class="font-display text-3xl leading-tight font-bold tracking-tight">Peringkat</h1>
    </div>

    <PilihAcara class="mt-4" :daftar="daftarAcara" :aktif="kode" @pilih="pilihAcara" />

    <div v-if="mapel.length" class="mt-4 flex gap-2 overflow-x-auto pb-1" role="tablist" aria-label="Pilih mapel">
      <button
        v-for="m in mapel"
        :key="m.id_subject"
        type="button"
        role="tab"
        :aria-selected="aktif === m.id_subject"
        class="h-11 shrink-0 rounded-full px-4 text-sm font-semibold"
        :class="aktif === m.id_subject ? 'bg-teal-deep text-white' : 'bg-white text-ink'"
        @click="pilih(m)"
      >{{ m.subject }}</button>
    </div>

    <p v-if="loading" class="mt-8 text-center text-muted">Memuat peringkat...</p>
    <p v-else-if="pesan" class="mt-8 text-center font-semibold text-danger">{{ pesan }}</p>
    <p v-else-if="belumBuka" role="status" class="mt-8 rounded-3xl bg-white p-6 text-center font-medium">{{ belumBuka }}</p>
    <p v-else-if="!baris.length" class="mt-8 rounded-3xl bg-white p-6 text-center text-muted">Belum ada yang selesai di mapel ini. Jadilah yang pertama!</p>

    <template v-else>
      <dl v-if="saya" class="mt-4 grid grid-cols-2 gap-3 text-center">
        <div class="flex flex-col-reverse rounded-3xl bg-white p-3">
          <dt class="text-sm text-muted">Di sekolahmu</dt>
          <dd class="font-display text-2xl font-bold">{{ saya.school_rank ? '#' + saya.school_rank : '—' }}</dd>
        </div>
        <div class="flex flex-col-reverse rounded-3xl bg-white p-3">
          <dt class="text-sm text-muted">Semua sekolah</dt>
          <dd class="font-display text-2xl font-bold">#{{ saya.rank }}</dd>
        </div>
      </dl>
      <section class="mt-6 grid grid-cols-2 items-end gap-3" aria-label="Dua teratas">
        <template v-for="(p, i) in podium" :key="i">
          <div v-if="p" class="text-center">
            <p class="truncate text-sm font-semibold" :class="p.me ? 'text-brand' : ''">{{ p.me ? 'Kamu' : p.name }}</p>
            <div class="mt-1 flex items-start justify-center rounded-t-3xl pt-2" :class="[p.tinggi, p.warna, p.me ? 'ring-4 ring-gold' : '']">
              <span class="rounded-full bg-white px-2 py-0.5 font-display text-sm font-bold">{{ p.score }}</span>
            </div>
            <p class="rounded-b-xl bg-smoky py-1 font-display text-sm font-bold text-white">#{{ p.rank }}</p>
          </div>
          <div v-else />
        </template>
      </section>

      <section v-if="sisa.length" class="mt-4 rounded-[2rem] bg-smoky p-4" aria-label="Peringkatmu">
        <h2 class="font-display text-lg font-bold text-white">Peringkatmu</h2>
        <ul class="mt-3 space-y-2">
          <li v-for="b in sisa" :key="b.rank + b.name" class="flex items-center gap-3 rounded-full px-4 py-3" :class="b.me ? 'bg-gold text-ink' : 'bg-white text-ink'">
            <span class="w-8 shrink-0 font-display text-sm font-bold">#{{ b.rank }}</span>
            <span class="min-w-0 flex-1 truncate font-medium">{{ b.me ? `Kamu (${b.name})` : b.name }}</span>
            <span class="shrink-0 font-display text-sm font-bold">{{ b.score }}</span>
          </li>
        </ul>
      </section>
    </template>
    <NavBawah />
  </main>
</template>
