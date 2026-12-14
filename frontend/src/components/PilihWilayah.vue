<script setup lang="ts">
// Pilih kota bertingkat dari atas: Area > Region > Branch > Cluster > Kota. Pohon dari server sudah dipangkas sesuai hak akun (admin Branch hanya jalur
// branch-nya, admin Cluster hanya cluster-nya), jadi tingkat yang hanya punya satu pilihan terisi sendiri dan tampil sebagai keterangan, bukan kotak pilihan.
import { computed, ref, watch } from 'vue'

interface Node {
  id: number
  name: string
  children: Node[]
}
const props = defineProps<{ tree: Node[]; disabled?: boolean }>()
const kota = defineModel<number>({ required: true })
const TINGKAT = ['Area', 'Region', 'Branch', 'Cluster', 'Kota']
const fld = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'

const jalur = ref<number[]>([0, 0, 0, 0, 0]) // id terpilih tiap tingkat (0 = belum)
// daftar pilihan tiap tingkat: akar pohon, lalu anak dari simpul yang terpilih di tingkat di atasnya
const pilihan = computed(() => {
  const out: Node[][] = []
  let cur = props.tree
  for (let t = 0; t < 5; t++) {
    out.push(cur)
    cur = cur.find((n) => n.id === jalur.value[t])?.children ?? []
  }
  return out
})

const dipilih = (t: number) => jalur.value[t] ?? 0
const daftar = (t: number) => pilihan.value[t] ?? []

// jalur dari akar ke kota `id`, atau null bila tidak ada
function cari(list: Node[], id: number, depan: number[] = []): number[] | null {
  for (const n of list) {
    const j = [...depan, n.id]
    if (n.id === id && j.length === 5) return j
    const hasil = cari(n.children, id, j)
    if (hasil) return hasil
  }
  return null
}
function dariKota() {
  jalur.value = (kota.value && cari(props.tree, kota.value)) || [0, 0, 0, 0, 0]
}
watch(() => props.tree, dariKota, { immediate: true })
watch(kota, (v) => v !== dipilih(4) && dariKota())

// tingkat dengan satu pilihan terisi sendiri
watch(
  pilihan,
  (p) =>
    p.forEach((list, t) => {
      const satu = list.length === 1 ? list[0] : undefined
      if (satu && dipilih(t) !== satu.id) jalur.value[t] = satu.id
    }),
  { immediate: true },
)
watch(() => dipilih(4), (v) => (kota.value = v))

function ubah(t: number, id: number) {
  jalur.value = jalur.value.map((x, i) => (i < t ? x : i === t ? id : 0))
}
const namaTerpilih = (t: number) => daftar(t).find((n) => n.id === dipilih(t))?.name
// keterangan wilayah yang sudah pasti (satu pilihan, atau semuanya bila form terkunci)
const tetap = computed(() => TINGKAT.map((_, t) => t).filter((t) => (props.disabled ? dipilih(t) > 0 : daftar(t).length === 1 && dipilih(t) > 0)).map(namaTerpilih))
// tingkat yang perlu dipilih: bisa dipilih bila tingkat di atasnya sudah terpilih
const perluPilih = (t: number) => !props.disabled && daftar(t).length > 1 && (t === 0 || dipilih(t - 1) > 0)
const kosong = computed(() => !props.disabled && TINGKAT.some((_, t) => t > 0 && dipilih(t - 1) > 0 && dipilih(t) === 0 && daftar(t).length === 0))
</script>

<template>
  <p v-if="tetap.length" class="mt-3 text-sm text-muted">Wilayah: <span class="font-medium text-ink">{{ tetap.join(' › ') }}</span></p>
  <template v-for="(nama, t) in TINGKAT" :key="nama">
    <template v-if="perluPilih(t)">
      <label :for="t === 4 ? 'kota' : `wil-${t}`" class="mt-3 block font-medium">{{ nama }}</label>
      <select :id="t === 4 ? 'kota' : `wil-${t}`" :value="dipilih(t)" required :class="fld" @change="ubah(t, Number(($event.target as HTMLSelectElement).value))">
        <option :value="0" disabled>Pilih {{ nama.toLowerCase() }}</option>
        <option v-for="n in daftar(t)" :key="n.id" :value="n.id">{{ n.name }}</option>
      </select>
    </template>
  </template>
  <p v-if="kosong" class="mt-3 text-sm text-danger">Belum ada pilihan di wilayah ini. Tambahkan dulu di menu Wilayah.</p>
</template>
