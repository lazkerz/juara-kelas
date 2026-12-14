<script setup lang="ts">
// Gambar Beranda siswa: header dan 3 promo. Admin pusat dan superdev memilih berlaku untuk semua siswa (pusat) atau satu branch (membantu branch itu,
// termasuk gambar Dashboard-nya); admin Branch hanya untuk branch-nya. Siswa di branch yang punya gambar sendiri melihat gambar branch, selain itu gambar pusat.
// Server juga memeriksa hak.
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '@/api'
import { useAuth } from '@/stores/auth'
import { useBanner } from '@/composables/useBanner'

interface Node {
  id: number
  name: string
  children: Node[]
}

const auth = useAuth()
const sendiri = computed(() => (auth.user?.role === 'admin_branch' ? auth.user.branch_id : null)) // admin Branch: branch-nya saja
const target = ref(0) // 0 = pusat; selain itu id branch
const branches = ref<{ id: number; label: string }[]>([])
onMounted(async () => {
  if (sendiri.value) {
    target.value = sendiri.value
    return
  }
  const tree = await api<Node[]>('/admin/wilayah').catch(() => [])
  branches.value = tree.flatMap((a) => a.children.flatMap((r) => r.children.map((b) => ({ id: b.id, label: `${r.name} › ${b.name}` }))))
})

const SLOTS = computed(() => [
  { slot: 'header', label: 'Header', saran: '1200 × 750', kotak: 'aspect-[8/5]' },
  { slot: 'promo1', label: 'Promo 1', saran: '1100 × 400', kotak: 'aspect-[11/4]' },
  { slot: 'promo2', label: 'Promo 2', saran: '1100 × 400', kotak: 'aspect-[11/4]' },
  { slot: 'promo3', label: 'Promo 3', saran: '1100 × 400', kotak: 'aspect-[11/4]' },
  // gambar Dashboard branch: admin Branch mengubahnya langsung di kepala Dashboard-nya
  ...(target.value && !sendiri.value ? [{ slot: 'dashboard', label: 'Dashboard branch', saran: '1672 × 941', kotak: 'aspect-video' }] : []),
])
const { ada, sibuk, pilih, hapus, muat } = useBanner({
  daftar: () => (target.value ? `/admin/branch/${target.value}/gambar` : '/banner'),
  ubah: (slot) => (target.value ? `/api/admin/branch/${target.value}/gambar/${slot}` : `/api/admin/banner/${slot}`),
})
watch(target, muat)
const sumber = (slot: string) => (target.value ? `/api/admin/branch/${target.value}/gambar/${slot}` : `/api/banner/${slot}`) + `?v=${ada.value[slot]}`
</script>

<template>
  <section class="mt-4 rounded-3xl bg-white p-5">
    <h2 class="font-semibold">Gambar Beranda siswa</h2>
    <p class="mt-1 text-sm text-muted">Gambar apa pun sampai 5 MB; sistem mengompresnya menjadi WebP. Taruh tulisan penting di tengah karena tepinya bisa terpotong; bagian bawah header tertutup kartu. Siswa di branch yang punya gambar sendiri melihat gambar branch; selain itu gambar pusat. Tanpa header, Beranda memakai maskot dan logo. Tanpa promo, tampil 3 promo contoh.</p>
    <template v-if="!sendiri">
      <label for="bp-target" class="mt-3 block text-sm font-medium">Berlaku untuk</label>
      <select id="bp-target" v-model="target" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base md:w-80">
        <option :value="0">Semua siswa (pusat)</option>
        <option v-for="b in branches" :key="b.id" :value="b.id">{{ b.label }}</option>
      </select>
    </template>
    <p v-else class="mt-3 text-sm font-medium">Berlaku untuk siswa di branch Anda.</p>
    <ul class="mt-4 grid gap-4 md:grid-cols-4">
      <li v-for="s in SLOTS" :key="s.slot">
        <p class="text-sm font-medium">{{ s.label }} <span class="text-muted">· {{ s.saran }}</span></p>
        <div class="mt-1 flex items-center justify-center overflow-hidden rounded-2xl bg-canvas text-sm text-muted" :class="s.kotak">
          <img v-if="ada[s.slot]" :src="sumber(s.slot)" :alt="`Gambar ${s.label}`" class="h-full w-full object-cover" />
          <span v-else>Belum ada</span>
        </div>
        <div class="mt-2 flex gap-2">
          <label class="flex h-11 flex-1 cursor-pointer items-center justify-center rounded-full border border-line px-4 font-medium text-brand focus-within:outline-2 focus-within:outline-brand" :class="sibuk && 'pointer-events-none opacity-60'">
            {{ sibuk === s.slot ? 'Menyimpan...' : ada[s.slot] ? 'Ganti' : 'Unggah' }}
            <input type="file" accept="image/*" class="sr-only" :aria-label="`Unggah ${s.label}`" :disabled="!!sibuk" @change="pilih(s.slot, $event)" />
          </label>
          <button v-if="ada[s.slot]" type="button" :disabled="!!sibuk" class="h-11 rounded-full px-4 font-medium text-danger disabled:opacity-60" @click="hapus(s.slot, s.label)">Hapus</button>
        </div>
      </li>
    </ul>
  </section>
</template>
