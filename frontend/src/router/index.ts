import { createRouter, createWebHistory } from 'vue-router'
import { api, apiUlang, ApiError } from '@/api'
import { useAuth } from '@/stores/auth'
import { student } from '@/stores/student'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', redirect: '/user/login' },
    { path: '/admin/login', name: 'login', component: () => import('../views/admin/LoginView.vue') },
    { path: '/user', name: 'user-beranda', meta: { requiresStudent: true }, component: () => import('../views/user/BerandaView.vue') },
    { path: '/user/akun', name: 'user-akun', meta: { requiresStudent: true }, component: () => import('../views/user/AkunView.vue') },
    { path: '/user/login', name: 'user-login', component: () => import('../views/user/LoginView.vue') },
    { path: '/user/kuis', name: 'kuis', meta: { requiresStudent: true }, component: () => import('../views/user/KuisView.vue') },
    { path: '/user/peringkat', name: 'peringkat', meta: { requiresStudent: true }, component: () => import('../views/user/PeringkatView.vue') },
    { path: '/user/hasil', name: 'hasil', meta: { requiresStudent: true }, component: () => import('../views/user/HasilView.vue') },
    {
      path: '/admin',
      component: () => import('../views/admin/AdminLayout.vue'),
      meta: { requiresAuth: true },
      children: [
        { path: '', redirect: { name: 'dashboard' } },
        { path: 'dashboard', name: 'dashboard', component: () => import('../views/admin/DashboardView.vue') },
        { path: 'beranda', name: 'beranda-guru', component: () => import('../views/admin/GuruBerandaView.vue') },
        { path: 'wilayah', name: 'wilayah', meta: { needsDev: true }, component: () => import('../views/admin/WilayahView.vue') },
        { path: 'lihat-soal', name: 'lihat-soal', component: () => import('../views/admin/LihatSoalView.vue') },
        { path: 'akun', name: 'akun', component: () => import('../views/admin/AkunView.vue') },
        { path: 'pengguna', name: 'pengguna', meta: { needsManager: true }, component: () => import('../views/admin/PenggunaView.vue') },
        { path: 'soal', name: 'soal', component: () => import('../views/admin/SoalView.vue') },
        { path: 'soal/:id(\\d+)', name: 'kompetisi', component: () => import('../views/admin/KompetisiView.vue') },
        { path: 'skor', name: 'skor', meta: { needsScoring: true }, component: () => import('../views/admin/SkorView.vue') },
        { path: 'log', name: 'log', meta: { needsDev: true }, component: () => import('../views/admin/LogView.vue') },
        { path: 'monitor', name: 'monitor', meta: { needsDev: true }, component: () => import('../views/admin/MonitorView.vue') },
        { path: 'siswa', name: 'siswa', component: () => import('../views/admin/SiswaView.vue') },
        { path: 'sekolah', name: 'sekolah', component: () => import('../views/admin/SekolahView.vue') },
      ],
    },
    // alamat yang tidak dikenal (salah ketik atau coba-coba lewat URL), termasuk /admin/xyz dan /user/xyz
    { path: '/:pathMatch(.*)*', name: 'tidak-ditemukan', component: () => import('../views/NotFoundView.vue') },
  ],
})

let checked = false
router.beforeEach(async (to) => {
  const auth = useAuth()
  if (!checked) {
    await auth.load()
    checked = true
  }
  if (to.meta.requiresStudent && !student.ok) {
    // belum tahu status sesi: tanya server (401 = belum login)
    // 428 = sesi sah tetapi masih memakai password sementara
    // 503 = server penuh, bukan belum login: diulang sebentar, lalu siswa dibiarkan masuk (halamannya menampilkan pesan antre sendiri)
    const status = await apiUlang(() => api('/kuis'), undefined, 3).then(() => 200, (e) => (e instanceof ApiError ? e.status : 0))
    student.ok = status === 200
    // 412 = password sudah milik sendiri, tetapi nomor WhatsApp belum diverifikasi (siswa tambahan guru/admin)
    if (!student.ok && status !== 503) return { name: 'user-login', query: { redirect: to.fullPath, ...(status === 428 ? { ganti: '1' } : status === 412 ? { verifikasi: '1' } : {}) } }
  }
  if (to.meta.requiresAuth && !auth.user) return { name: 'login' }
  if (to.meta.requiresAuth && auth.user?.must_change_password && to.name !== 'akun') return { name: 'akun' }
  // Daftar izin halaman guru (server tetap yang memutuskan); selain itu ke beranda sekolahnya. Beranda guru khusus guru.
  if (to.meta.requiresAuth && auth.user?.role === 'guru' && !['dashboard', 'beranda-guru', 'akun', 'siswa', 'soal', 'kompetisi'].includes(String(to.name))) return { name: 'dashboard' }
  if (to.name === 'beranda-guru' && auth.user && auth.user.role !== 'guru') return { name: 'dashboard' }
  // Admin Branch/Cluster: daftar izin juga; datanya dibatasi server ke wilayahnya.
  if (to.meta.requiresAuth && auth.isRegional && !['dashboard', 'sekolah', 'siswa', 'soal', 'kompetisi', 'lihat-soal', 'pengguna', 'akun'].includes(String(to.name))) return { name: 'dashboard' }
  if (to.meta.needsManager && !auth.canManageUsers) return { name: 'dashboard' }
  if (to.meta.needsScoring && !auth.canScoring) return { name: 'dashboard' }
  if (to.meta.needsDev && auth.user?.role !== 'superdev') return { name: 'dashboard' }
  if (to.name === 'login' && auth.user) return { name: 'dashboard' }
})

export default router
