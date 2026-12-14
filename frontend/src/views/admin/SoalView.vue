<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { roleRank, useAuth } from '@/stores/auth'
import KompetisiForm, { type Competition } from '@/components/KompetisiForm.vue'

interface Item extends Competition {
  status: string
  questions: number
  published: number
  drafts: number
  flagged: number
  locked: boolean
}

const auth = useAuth()
const router = useRouter()
const items = ref<Item[]>([])
const loading = ref(true)
const error = ref('')
const creating = ref(false)
const guru = auth.user?.role === 'guru' // kompetisi hanya untuk dipantau
const bisaBuatKompetisi = computed(() => !!auth.user && (auth.isRegional || roleRank[auth.user.role] >= roleRank.admin)) // guru hanya challenge
const tab = ref<'kompetisi' | 'challenge'>(bisaBuatKompetisi.value ? 'kompetisi' : 'challenge')
const shown = computed(() => items.value.filter((c) => c.kind === tab.value))

const statusLabel: Record<string, string> = { draft: 'Draf', active: 'Berlangsung', finished: 'Selesai' }
const statusDot: Record<string, string> = { draft: 'bg-line', active: 'bg-ok', finished: 'bg-brand' }

async function load() {
  try {
    items.value = await api<Item[]>('/admin/kompetisi')
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
    }
  }
  loading.value = false
}

function saved(id: number) {
  creating.value = false
  router.push({ name: 'kompetisi', params: { id } })
}

onMounted(load)
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Soal</h1>
  <p class="text-sm text-muted">Pilih kompetisi atau challenge untuk mengisi dan mengatur soalnya.</p>

  <div class="mt-3 grid grid-cols-2 gap-2 md:w-80" role="group" aria-label="Jenis">
    <button v-for="[k, label] in ([['kompetisi', 'Kompetisi'], ['challenge', 'Challenge']] as const)" :key="k" type="button" class="h-11 rounded-full border text-sm font-medium" :class="tab === k ? 'border-brand bg-brand text-white' : 'border-line bg-white text-ink'" :aria-pressed="tab === k" @click="tab = k">{{ label }} ({{ items.filter((c) => c.kind === k).length }})</button>
  </div>

  <button v-if="tab === 'challenge' || bisaBuatKompetisi" class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark md:w-auto md:px-8" @click="creating = true">Buat {{ tab }}</button>
  <p v-else class="mt-4 text-sm text-muted">Kompetisi yang diikuti sekolah Anda: pantau jadwal dan hasil siswa. Challenge dibuat di tab Challenge.</p>
  <p v-if="auth.isRegional" class="mt-2 text-sm text-muted">Anda mengelola yang pesertanya hanya sekolah di wilayah Anda. <RouterLink :to="{ name: 'lihat-soal' }" class="inline-flex h-11 items-center font-medium text-brand">Lihat soal kompetisi yang diikuti wilayah</RouterLink></p>
  <p v-if="error" role="alert" class="mt-4 rounded-3xl bg-white p-4 text-danger">{{ error }}</p>
  <p v-if="loading" class="mt-4 text-muted">Memuat...</p>
  <p v-else-if="!shown.length" class="mt-4 text-muted">{{ guru && tab === 'kompetisi' ? 'Sekolah Anda belum diikutkan dalam kompetisi.' : `Belum ada ${tab}. Ketuk "Buat ${tab}".` }}</p>

  <ul v-else class="mt-4 grid gap-3 md:grid-cols-2">
    <li v-for="c in shown" :key="c.id">
      <RouterLink :to="{ name: 'kompetisi', params: { id: c.id } }" class="block rounded-3xl bg-white p-5 hover:bg-brand-soft">
        <div class="flex items-start justify-between gap-3">
          <p class="font-semibold">{{ c.name }}</p>
          <span class="flex shrink-0 items-center gap-2 text-sm"><span class="h-2.5 w-2.5 rounded-full" :class="statusDot[c.status]" />{{ statusLabel[c.status] ?? c.status }}</span>
        </div>
        <p v-if="c.view_only" class="mt-1 text-sm text-muted">{{ c.education_level }} · {{ c.start_date }} s/d {{ c.end_date }}</p>
        <template v-else>
        <p class="mt-1 text-sm text-muted">{{ c.education_level }} · {{ c.duration_minutes }} menit · {{ c.total_question }} soal · {{ c.start_date }}</p>
        <p class="mt-1 text-sm text-muted"><template v-if="c.kind === 'challenge'">Kode <b class="font-display tracking-widest tabular-nums text-ink">{{ c.join_code }}</b></template><template v-else>{{ c.all_schools ? 'Semua sekolah' : `${c.school_ids.length} sekolah` }}</template> · {{ c.mix ? 'Campuran' : 'Per mapel' }}</p>
        <div class="mt-3 h-2.5 rounded-full bg-canvas" role="img" :aria-label="`${c.published} dari ${c.total_question} soal siap`">
          <div class="h-full rounded-full bg-brand" :style="{ width: Math.min(100, (c.published / c.total_question) * 100) + '%' }" />
        </div>
        <p class="mt-1 flex flex-wrap gap-x-3 text-sm text-muted tabular-nums">
          <span>{{ c.published }}/{{ c.total_question }} soal siap</span>
          <span v-if="c.drafts" class="font-medium text-brand">{{ c.drafts }} belum lengkap</span>
          <span v-if="c.flagged" class="font-medium text-danger">{{ c.flagged }} perlu dicek</span>
          <span v-if="c.locked">Terkunci</span>
        </p>
        </template>
      </RouterLink>
    </li>
  </ul>

  <KompetisiForm v-if="creating" :kind="tab" @close="creating = false" @saved="saved" />
</template>
