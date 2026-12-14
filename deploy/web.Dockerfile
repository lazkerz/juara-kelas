# Build frontend Vue, disajikan Nginx; /api diteruskan ke container api. Konteks build: akar repo.
FROM node:24-bookworm-slim AS build
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ .
RUN npm run build

# Minimal 1.30.8 (perbaikan keamanan November 2026, nginx.org/en/security_advisories.html). Naikkan bila ada advisory baru:
# pembaruan otomatis server TIDAK memperbarui image ini; perlu diubah di sini lalu deploy ulang.
FROM nginx:1.30.8-alpine
COPY --from=build /src/dist /usr/share/nginx/html
COPY deploy/web.conf.template /etc/nginx/templates/default.conf.template
# Bawaan 1024 sambungan per worker, dan tiap permintaan ke api memakai dua: ±2.000 siswa serentak per container. Ujian puluhan ribu butuh jauh lebih.
RUN sed -i -E -e "s/worker_connections[[:space:]]+1024;/worker_connections  16384;/" -e "/^worker_processes/a worker_rlimit_nofile 65535;" /etc/nginx/nginx.conf \
  && grep -q "worker_connections  16384" /etc/nginx/nginx.conf && grep -q "worker_rlimit_nofile" /etc/nginx/nginx.conf
