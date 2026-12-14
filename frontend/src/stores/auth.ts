import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api'

export type Role = 'guru' | 'admin_cluster' | 'admin_branch' | 'admin' | 'superdev'
export interface Me {
  id: number
  username: string
  name: string
  role: Role
  school_id: number | null // hanya terisi untuk guru
  branch_id: number | null // hanya admin Branch
  cluster_id: number | null // hanya admin Cluster
  must_change_password: boolean // guru: wajib ganti kata sandi dulu
}

// Urutan wewenang atas fitur PUSAT (admin wilayah di bawah admin pusat; haknya diatur terpisah lewat isRegionalRole).
// Backend tetap yang memutuskan: ini hanya untuk menyembunyikan menu.
export const roleRank: Record<Role, number> = { guru: 0, admin_cluster: 0, admin_branch: 0, admin: 1, superdev: 2 }
export const roleLabel: Record<Role, string> = { guru: 'Guru', admin_cluster: 'Admin Cluster', admin_branch: 'Admin Branch', admin: 'Admin', superdev: 'Superdev' }
export const isRegionalRole = (r?: Role) => r === 'admin_branch' || r === 'admin_cluster'

export const useAuth = defineStore('auth', () => {
  const user = ref<Me | null>(null)
  const atLeast = (min: Role) => !!user.value && roleRank[user.value.role] >= roleRank[min]
  const isRegional = computed(() => isRegionalRole(user.value?.role))
  const canManageUsers = computed(() => atLeast('admin') || isRegional.value)
  const canScoring = computed(() => atLeast('admin')) // skor dan gambar Beranda: admin pusat dan superdev
  const canBanner = computed(() => atLeast('admin') || user.value?.role === 'admin_branch') // gambar Beranda siswa: pusat, atau branch sendiri
  const isDev = computed(() => user.value?.role === 'superdev') // OTP, log aktivitas, monitoring

  async function load() {
    user.value = await api<Me>('/admin/me').catch(() => null)
  }
  async function login(username: string, password: string) {
    user.value = await api<Me>('/admin/login', 'POST', { username, password })
  }
  async function logout() {
    await api('/admin/logout', 'POST').catch(() => {})
    user.value = null
  }

  return { user, isRegional, canManageUsers, canScoring, canBanner, isDev, load, login, logout }
})
