# Juara Kelas

Platform kompetisi dan kuis sekolah: admin menyusun kompetisi, bank soal, dan skor; siswa mengerjakan kuis, mengumpulkan emblem, dan melihat peringkat. Dirancang untuk sekitar 15.000 akun siswa dengan kompetisi bergelombang.

Semua data di repo ini dummy. Aset merek klien sudah diganti dengan placeholder.

## Stack
- Frontend: Vue 3, TypeScript, Tailwind (mobile-first)
- Backend: Go, modular monolith (`auth`, `school`, `competition`, `reward`), migrasi SQL dengan goose
- PostgreSQL, Redis, Nginx, Docker Compose (deploy)

## Yang menarik
- Submit jawaban, skor, dan reward bersifat idempotent
- Skor bertingkat (kesulitan, kecepatan, bonus) yang bisa diatur admin
- Peran admin berjenjang (pusat, branch, cluster, guru) dengan cakupan wilayah
- Satu akun satu sesi, verifikasi WhatsApp (OTP) dengan batas harian

## Tampilan

Sisi siswa (HP 390px):

| Beranda | Beranda (tengah) | Beranda (bawah) | Pilih mapel | Ujian | Jawab | Selesai | Hasil & evaluasi |
|---|---|---|---|---|---|---|---|
| ![](docs/screenshots/siswa-01-beranda.png) | ![](docs/screenshots/siswa-01b-beranda-tengah.png) | ![](docs/screenshots/siswa-01c-beranda-bawah.png) | ![](docs/screenshots/siswa-02-pilih-mapel.png) | ![](docs/screenshots/siswa-03-ujian.png) | ![](docs/screenshots/siswa-04-ujian-jawab.png) | ![](docs/screenshots/siswa-05-selesai.png) | ![](docs/screenshots/siswa-06-hasil-evaluasi.png) |

Sisi admin:

| Masuk siswa | Dashboard | Soal |
|---|---|---|
| ![](docs/screenshots/desktop-01-login-siswa.png) | ![](docs/screenshots/desktop-02-admin-dashboard.png) | ![](docs/screenshots/desktop-03-admin-soal.png) |

## Menjalankan lokal
Lihat `frontend/README.md`. Backend: `cd backend && go run ./cmd/server`; frontend: `cd frontend && npm ci && npm run dev`.
