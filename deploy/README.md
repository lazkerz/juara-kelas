# Pemasangan server P1ntarQ

Rancangan dan keputusan: `docs/rencana-server.md`. Dipasang di VPS 2026-11-30 untuk stack `rauf` dan `nurul`; `live` belum pernah di-deploy. Kondisi terkini: `.claude/memory/project_server_vps.md`. Daftar periksa di bawah belum dicentang satu per satu.

## Isi

| Berkas | Fungsi |
|---|---|
| `compose.yaml`, `api.Dockerfile`, `web.Dockerfile`, `web.conf.template` | isi satu stack (db, redis, api, web) |
| `env.contoh` | contoh pengaturan per stack (asli: `/etc/p1ntarq/<stack>.env`, di luar repo) |
| `nginx-host.conf.contoh` | pintu depan di host: domain -> stack |
| `server/setup.sh` | persiapan VPS Ubuntu 24.04, per tahap |
| `server/jk` | pengelola stack; `qqq`, `www`, `sss` tautan ke file ini. Alur branch→container→domain: `docs/alur-deploy.md` |
| `maintenance/` | container halaman maintenance (port 8103, semua alamat 503) |

| Stack | Port lokal | Jaringan | Untuk |
|---|---|---|---|
| rauf | 8101 | 172.30.1.0/24 | tempat coba, data dummy |
| nurul | 8102 | 172.30.2.0/24 | tempat coba, data dummy |
| live | 8100 | 172.30.3.0/24 | siswa, hanya dari `origin/main` |

## Urutan pertama kali

Semua perintah di server. Satu tahap, periksa hasilnya, baru lanjut. Berkas harus sudah di-push ke GitHub.

1. Cek awal tanpa mengubah apa pun: versi Ubuntu, RAM, disk, swap, port yang terbuka.
2. Salin folder `deploy/server/` ke server. Jalankan `sudo bash setup.sh dasar`, lalu `swap`.
3. `setup.sh akun rauf "<public key rauf>"` (nurul dengan key nurul sendiri). **Dari terminal kedua** buktikan login key dan `sudo -v`.
4. `setup.sh akses-claude "<public key khusus claude>"`.
5. `setup.sh firewall`, lalu `fail2ban`, `docker`, `nginx`, `jk`.
6. Buat deploy key **hanya-baca** untuk root, daftarkan di GitHub, lalu `git clone` ke `/srv/p1ntarq/<stack>/repo` untuk tiap stack.
7. `jk init rauf` -> `jk deploy rauf` -> `jk seed rauf` -> `qqq`.
8. Domain: pasang `nginx-host.conf.contoh`, buat htpasswd tempat coba, `nginx -t`, `certbot --nginx`.
9. Jalankan daftar periksa di bawah.
10. Terakhir: pastikan konsol darurat di panel penyedia bisa dipakai, lalu `setup.sh kunci-ssh` dan uji dari terminal ketiga.

## Daftar periksa wajib di stack rauf

- [ ] Gagal masuk admin sekali dari HP, lalu lihat Log aktivitas: IP tercatat = IP publik HP, **bukan** `172.30.x.x`. Ulangi dengan header `X-Real-IP` palsu: yang tercatat tetap IP asli.
- [ ] Sesudah HTTPS: cookie login bertanda `Secure`.
- [ ] Dari luar server hanya port SSH (2222 di VPS ini), 80, 443 yang terbuka (periksa dari komputer lain).
- [ ] Restart server: semua stack hidup lagi dan data masih ada.
- [ ] `jk backup rauf` lalu `jk restore-uji rauf` lulus.
- [ ] Deploy commit yang sengaja rusak: kembali ke versi lama.
- [ ] `sss` menampilkan jail sshd. (Akun `claude` tidak dibuat di VPS ini, keputusan rauf 2026-11-30; bila kelak dibuat: hanya bisa `qqq`/`sss`.)

## Belum ada

- Akun superdev pertama untuk **live**: `cmd/seed` hanya membuat data dummy, jadi tidak boleh dipakai di live. Perlu perintah kecil tersendiri.
- Pengiriman backup otomatis ke luar server. Backup harian terjadwal sudah ada (`setup.sh backup-harian`), tetapi `jk backup` dan jadwal itu hanya menyimpan di server.
- Pemantau dari luar yang memberi tahu bila situs mati.
- OTP di tempat coba (Daftar mandiri mati).

## Hal yang perlu diingat

- `jk deploy` menjalankan `compose.yaml` dari commit yang dipasang sebagai root. Siapa pun yang bisa mendorong kode ke repo dan di-deploy bisa mengendalikan server: jaga akses GitHub (2FA).
- `/usr/local/bin/jk` adalah salinan. Sesudah `deploy/server/jk` berubah, jalankan lagi `setup.sh jk`.
- Rollback hanya mengembalikan aplikasi. Migrasi database tidak dibatalkan otomatis.
- Jangan jalankan `docker compose down -v` atau `docker volume rm`: data database ikut terhapus.
