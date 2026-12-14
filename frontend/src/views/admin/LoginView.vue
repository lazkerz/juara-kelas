<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuth } from '@/stores/auth'
import bg from '@/assets/login-admin-bg.svg'

const auth = useAuth()
const router = useRouter()
const username = ref('')
const password = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await auth.login(username.value, password.value)
    router.replace({ name: 'dashboard' })
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Terjadi kesalahan, coba lagi.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="relative flex min-h-screen items-center justify-center overflow-hidden bg-brand-deep px-4 py-8">
    <img :src="bg" alt="" fetchpriority="high" class="absolute inset-0 h-full w-full object-cover" />
    <div class="absolute inset-0 bg-brand-deep/55" aria-hidden="true"></div>

    <form class="relative w-full max-w-sm rounded-3xl bg-white p-6 shadow-2xl sm:p-8" @submit.prevent="submit">
      <h1 class="text-2xl font-bold text-brand">Juara Kelas</h1>
      <p class="mt-1 text-muted">Masuk sebagai admin</p>
      <div class="mt-6 space-y-5">
      <div>
        <label for="username" class="block font-medium">Nama pengguna</label>
        <input id="username" v-model="username" autocomplete="username" required
          class="mt-1 h-12 w-full rounded-lg border border-line px-3 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      </div>
      <div>
        <label for="password" class="block font-medium">Kata sandi</label>
        <input id="password" v-model="password" type="password" autocomplete="current-password" required
          class="mt-1 h-12 w-full rounded-lg border border-line px-3 text-base focus:border-brand focus:outline-2 focus:outline-brand" />
      </div>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <button type="submit" :disabled="loading"
        class="h-12 w-full rounded-lg bg-brand font-semibold text-white hover:bg-brand-dark disabled:opacity-60">
        {{ loading ? 'Memproses...' : 'Masuk' }}
      </button>
      </div>
    </form>
  </main>
</template>
