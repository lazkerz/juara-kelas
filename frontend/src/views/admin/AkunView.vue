<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, ApiError } from '@/api'
import { roleLabel, useAuth, type Me } from '@/stores/auth'
import { toast } from '@/composables/useToast'

const auth = useAuth()
const router = useRouter()
const name = ref(auth.user?.name ?? '')
const cur = ref('')
const next = ref('')
const again = ref('')
const nameErr = ref('')
const pwErr = ref('')

async function saveName() {
  nameErr.value = ''
  try {
    auth.user = await api<Me>('/admin/me', 'PATCH', { name: name.value })
    toast('Nama disimpan')
  } catch (e) {
    nameErr.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  }
}

async function savePassword() {
  pwErr.value = ''
  if (next.value !== again.value) {
    pwErr.value = 'Kata sandi baru dan ulangannya tidak sama'
    return
  }
  try {
    await api('/admin/me/password', 'POST', { current_password: cur.value, new_password: next.value })
    cur.value = next.value = again.value = ''
    const wajib = auth.user?.must_change_password
    if (auth.user) auth.user.must_change_password = false
    toast('Kata sandi diubah. Perangkat lain harus masuk ulang.')
    if (wajib) router.replace({ name: 'dashboard' })
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      auth.user = null
      router.replace({ name: 'login' })
    } else {
      pwErr.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
    }
  }
}
</script>

<template>
  <h1 class="text-3xl leading-tight font-semibold tracking-tight">Akun saya</h1>
  <p class="text-sm text-muted">Kelola profil dan kata sandi.</p>
  <p v-if="auth.user?.must_change_password" role="alert" class="mt-3 rounded-2xl bg-danger/10 p-4 font-medium text-danger">Demi keamanan, ganti kata sandi bawaan dulu sebelum memakai panel.</p>

  <div class="mt-4 grid gap-4 md:grid-cols-2">
    <form class="rounded-3xl bg-white p-5" @submit.prevent="saveName">
      <h2 class="font-semibold">Profil</h2>
      <dl class="mt-3 grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-2 text-sm">
        <dt class="text-muted">Nama pengguna</dt><dd class="font-medium">{{ auth.user?.username }}</dd>
        <dt class="text-muted">Peran</dt>
        <dd><span class="rounded-full bg-brand-soft px-2.5 py-0.5 font-semibold text-brand">{{ auth.user && roleLabel[auth.user.role] }}</span></dd>
      </dl>
      <label for="nama" class="mt-4 block font-medium">Nama tampilan</label>
      <input id="nama" v-model="name" maxlength="100" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      <p v-if="nameErr" role="alert" class="mt-2 text-danger">{{ nameErr }}</p>
      <button type="submit" class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark">Simpan nama</button>
    </form>

    <form class="rounded-3xl bg-white p-5" @submit.prevent="savePassword">
      <h2 class="font-semibold">Ubah kata sandi</h2>
      <label for="cur" class="mt-3 block font-medium">Kata sandi saat ini</label>
      <input id="cur" v-model="cur" type="password" autocomplete="current-password" required class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      <label for="new" class="mt-3 block font-medium">Kata sandi baru (min. 8 karakter)</label>
      <input id="new" v-model="next" type="password" autocomplete="new-password" required minlength="8" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      <label for="again" class="mt-3 block font-medium">Ulangi kata sandi baru</label>
      <input id="again" v-model="again" type="password" autocomplete="new-password" required minlength="8" class="mt-1 h-12 w-full rounded-full border border-line bg-white px-4 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      <p v-if="pwErr" role="alert" class="mt-2 text-danger">{{ pwErr }}</p>
      <button type="submit" class="mt-4 h-12 w-full rounded-full bg-brand font-semibold text-white hover:bg-brand-dark">Simpan kata sandi</button>
    </form>

    <RouterLink v-if="auth.canManageUsers" :to="{ name: 'pengguna' }" class="flex items-center justify-between rounded-3xl bg-white p-5 hover:bg-brand-soft md:col-span-2">
      <span>
        <span class="block font-semibold">Kelola pengguna</span>
        <span class="text-sm text-muted">Tambah, ubah, atur ulang kata sandi, atau hapus akun panel.</span>
      </span>
      <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-canvas" aria-hidden="true">
        <svg viewBox="0 0 24 24" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17L17 7M8 7h9v9" /></svg>
      </span>
    </RouterLink>
  </div>
</template>
