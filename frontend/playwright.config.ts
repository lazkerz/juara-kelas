import { defineConfig, devices } from '@playwright/test'

// Uji E2E tampilan HP. Jalankan lewat scripts/e2e.sh (DB scratch + server uji); bawaan baseURL sengaja bukan server dev.
export default defineConfig({
  testDir: './e2e',
  reporter: 'list',
  workers: 1, // spec berbagi satu DB dan batas login
  use: { baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:5190' },
  projects: [{ name: 'hp', use: { ...devices['Pixel 5'] } }],
})
