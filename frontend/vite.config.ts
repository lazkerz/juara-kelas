import { fileURLToPath, URL } from 'node:url'

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import tailwindcss from '@tailwindcss/vite'

// Windows: bila huruf drive kecil ("c:\"), build memuat Pinia dua kali dan aplikasi jadi halaman kosong. Seragamkan di sini.
const root = fileURLToPath(new URL('.', import.meta.url)).replace(/^[a-z]:/, (d) => d.toUpperCase())

// https://vite.dev/config/
export default defineConfig({
  root,
  plugins: [
    vue(),
    tailwindcss(),
    vueDevTools(),
  ],
  optimizeDeps: { exclude: ['@jsquash/webp'] }, // saran pustakanya: pengoptimal Vite merusak alamat berkas .wasm
  server: {
    proxy: { '/api': 'http://localhost:8081' },
    allowedHosts: ['.trycloudflare.com'],
  },
  preview: {
    proxy: { '/api': 'http://localhost:8081' },
    allowedHosts: ['.trycloudflare.com'],
  },
  resolve: {
    alias: {
      '@': `${root}src`,
    },
  },
})
