<script setup lang="ts">
// Pengaturan skor (admin pusat/superdev): preset dan pengaturan global. Perubahan hanya berlaku untuk kompetisi/attempt BARU
// (kompetisi menyimpan salinan nilai, attempt menyimpan snapshot). Backend yang memvalidasi; batas teknis dibaca dari server.
import { onMounted, ref } from 'vue'
import { api } from '@/api'
import { toast } from '@/composables/useToast'
import { confirmDialog } from '@/composables/useConfirm'
import SkorPratinjau from '@/components/SkorPratinjau.vue'

interface Preset {
  id: number
  name: string
  points_base: number
  points_max: number
  speed_tiers: number
  is_default: boolean
  is_archived: boolean
}
interface Settings {
  active_formula: string
  min_points_base: number
  max_points_max: number
  network_pool_ms: number
  grace_question_ms: number
  grace_attempt_ms: number
}
interface Skor {
  presets: Preset[]
  settings: Settings
  formulas: string[]
  limits: { min_sec_per_question: number; max_tech_points: number; max_tech_ms: number; min_speed_tiers: number; max_speed_tiers: number }
}

const data = ref<Skor | null>(null)
const settings = ref<Settings | null>(null)
const sheet = ref<{ id?: number; name: string; points_base: number; points_max: number; speed_tiers: number; is_default: boolean } | null>(null)
const error = ref('')
const loading = ref(true)
const input = 'mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand'
const msg = (e: unknown) => (e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.')

async function load() {
  try {
    data.value = await api<Skor>('/admin/skor')
    settings.value = { ...data.value.settings }
  } catch (e) {
    error.value = msg(e)
  }
  loading.value = false
}
onMounted(load)

async function saveSettings() {
  error.value = ''
  try {
    await api('/admin/skor/pengaturan', 'PATCH', settings.value)
    toast('Pengaturan disimpan. Berlaku untuk kompetisi dan attempt baru')
    await load()
  } catch (e) {
    error.value = msg(e)
  }
}

async function savePreset() {
  const s = sheet.value
  if (!s) return
  error.value = ''
  try {
    const body = { name: s.name, points_base: Number(s.points_base), points_max: Number(s.points_max), speed_tiers: Number(s.speed_tiers), is_default: s.is_default }
    await (s.id ? api(`/admin/skor/preset/${s.id}`, 'PATCH', body) : api('/admin/skor/preset', 'POST', body))
    sheet.value = null
    toast('Preset disimpan')
    await load()
  } catch (e) {
    error.value = msg(e)
  }
}

async function removePreset(p: Preset) {
  if (!(await confirmDialog(`Hapus preset "${p.name}"? Preset yang pernah dipakai hanya diarsipkan.`, 'Hapus'))) return
  error.value = ''
  try {
    const r = await api<{ archived: boolean }>(`/admin/skor/preset/${p.id}`, 'DELETE')
    toast(r.archived ? 'Preset diarsipkan' : 'Preset dihapus')
    await load()
  } catch (e) {
    error.value = msg(e)
  }
}
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Pengaturan skor</h1>
  <p class="mt-1 text-sm text-muted">Perubahan hanya berlaku untuk kompetisi dan attempt baru; yang sudah berjalan memakai nilai saat dimulai.</p>
  <p v-if="error" role="alert" class="mt-3 text-danger">{{ error }}</p>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>

  <template v-else-if="data && settings">
    <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Pengaturan global">
      <h2 class="font-semibold">Pengaturan global</h2>
      <form class="mt-2 grid gap-3 sm:grid-cols-2" @submit.prevent="saveSettings">
        <div class="sm:col-span-2">
          <label for="s-formula" class="block text-sm font-medium">Versi rumus untuk attempt baru</label>
          <select id="s-formula" v-model="settings.active_formula" :class="input"><option v-for="n in data.formulas" :key="n">{{ n }}</option></select>
        </div>
        <div>
          <label for="s-minb" class="block text-sm font-medium">Batas bawah poin dasar</label>
          <input id="s-minb" v-model.number="settings.min_points_base" type="number" inputmode="numeric" min="1" :max="data.limits.max_tech_points" required :class="input" />
        </div>
        <div>
          <label for="s-maxm" class="block text-sm font-medium">Batas atas poin maksimal</label>
          <input id="s-maxm" v-model.number="settings.max_points_max" type="number" inputmode="numeric" min="1" :max="data.limits.max_tech_points" required :class="input" />
        </div>
        <div>
          <label for="s-pool" class="block text-sm font-medium">Toleransi jaringan (ms, 0-{{ data.limits.max_tech_ms }})</label>
          <input id="s-pool" v-model.number="settings.network_pool_ms" type="number" inputmode="numeric" min="0" :max="data.limits.max_tech_ms" required :class="input" />
        </div>
        <div>
          <label for="s-gq" class="block text-sm font-medium">Grace per soal (ms)</label>
          <input id="s-gq" v-model.number="settings.grace_question_ms" type="number" inputmode="numeric" min="0" :max="data.limits.max_tech_ms" required :class="input" />
        </div>
        <div>
          <label for="s-ga" class="block text-sm font-medium">Grace deadline attempt (ms)</label>
          <input id="s-ga" v-model.number="settings.grace_attempt_ms" type="number" inputmode="numeric" min="0" :max="data.limits.max_tech_ms" required :class="input" />
        </div>
        <button type="submit" class="h-12 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark sm:col-span-2">Simpan pengaturan</button>
      </form>
    </section>

    <section class="mt-4 rounded-3xl bg-white p-4" aria-label="Preset skor">
      <div class="flex items-center justify-between gap-3">
        <h2 class="font-semibold">Preset skor</h2>
        <button class="h-11 rounded-full border border-line px-5 font-medium" @click="sheet = { name: '', points_base: 800, points_max: 1000, speed_tiers: 6, is_default: false }">Tambah preset</button>
      </div>
      <ul class="mt-3 space-y-2">
        <li v-for="p in data.presets" :key="p.id" class="rounded-2xl border border-line p-3" :class="{ 'opacity-60': p.is_archived }">
          <p class="font-medium">{{ p.name }} <span v-if="p.is_default" class="ml-1 rounded-full bg-brand-soft px-2 py-0.5 text-xs text-brand">Default</span><span v-if="p.is_archived" class="ml-1 rounded-full bg-canvas px-2 py-0.5 text-xs">Diarsipkan</span></p>
          <p class="text-sm text-muted">Dasar {{ p.points_base }} · maksimal {{ p.points_max }} · bonus kecepatan maks {{ p.points_max - p.points_base }} · {{ p.speed_tiers }} tingkat (rumus bertingkat)</p>
          <div v-if="!p.is_archived" class="mt-2 flex flex-wrap gap-2">
            <button class="h-10 rounded-full border border-line px-4 text-sm font-medium" @click="sheet = { id: p.id, name: p.name, points_base: p.points_base, points_max: p.points_max, speed_tiers: p.speed_tiers, is_default: p.is_default }">Ubah</button>
            <button v-if="!p.is_default" class="h-10 rounded-full px-4 text-sm font-medium text-danger" @click="removePreset(p)">Hapus</button>
          </div>
        </li>
      </ul>
    </section>

    <div v-if="sheet" class="fixed inset-0 z-20 flex items-end bg-black/40 md:items-center" @click.self="sheet = null">
      <form class="mx-auto w-full max-w-lg rounded-t-3xl bg-white p-5 md:rounded-3xl" role="dialog" aria-label="Preset skor" @submit.prevent="savePreset">
        <h2 class="text-xl font-semibold">{{ sheet.id ? 'Ubah preset' : 'Tambah preset' }}</h2>
        <label for="p-nama" class="mt-4 block font-medium">Nama</label>
        <input id="p-nama" v-model="sheet.name" required maxlength="60" :class="input" />
        <div class="mt-3 grid grid-cols-2 gap-3">
          <div>
            <label for="p-b" class="block font-medium">Poin dasar</label>
            <input id="p-b" v-model.number="sheet.points_base" type="number" inputmode="numeric" required :class="input" />
          </div>
          <div>
            <label for="p-m" class="block font-medium">Poin maksimal</label>
            <input id="p-m" v-model.number="sheet.points_max" type="number" inputmode="numeric" required :class="input" />
          </div>
        </div>
        <p class="mt-1 text-sm text-muted">Bonus kecepatan maks = {{ (Number(sheet.points_max) || 0) - (Number(sheet.points_base) || 0) }}. Batas: {{ data.settings.min_points_base }} sampai {{ data.settings.max_points_max }}.</p>
        <label for="p-t" class="mt-3 block font-medium">Jumlah tingkat kecepatan ({{ data.limits.min_speed_tiers }}-{{ data.limits.max_speed_tiers }})</label>
        <input id="p-t" v-model.number="sheet.speed_tiers" type="number" inputmode="numeric" :min="data.limits.min_speed_tiers" :max="data.limits.max_speed_tiers" required :class="input" />
        <p class="mt-1 text-sm text-muted">Hanya dipakai rumus bertingkat (tiered-v1). Waktu tiap soal dibagi rata menjadi sejumlah tingkat; poin turun satu tingkat setiap tingkat berlalu.</p>
        <SkorPratinjau :base="sheet.points_base" :max="sheet.points_max" :tiers="sheet.speed_tiers" :batas-awal="60" />
        <label class="mt-2 flex min-h-11 items-center gap-3"><input v-model="sheet.is_default" type="checkbox" class="h-5 w-5 accent-brand" /> Jadikan preset default (untuk kompetisi baru)</label>
        <p v-if="error" role="alert" class="mt-2 text-danger">{{ error }}</p>
        <div class="mt-4 flex gap-3">
          <button type="button" class="h-12 flex-1 rounded-full border border-line font-medium" @click="sheet = null">Batal</button>
          <button type="submit" class="h-12 flex-1 rounded-full bg-brand font-semibold text-white hover:bg-brand-dark">Simpan</button>
        </div>
      </form>
    </div>
  </template>
</template>
