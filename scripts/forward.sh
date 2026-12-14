#!/usr/bin/env bash
# Port forwarding publik via Cloudflare quick tunnel (URL acak *.trycloudflare.com). Ctrl+C untuk menutup.
# Yang dibagikan adalah build produksi (vite preview): TANPA Vue DevTools/HMR dev server.
. "$(dirname "$0")/_common.sh"

[ -x "$CLOUDFLARED" ] || { echo "cloudflared tidak ditemukan: $CLOUDFLARED (winget install Cloudflare.cloudflared)"; exit 1; }
port_open $BE_PORT || { echo "Backend belum jalan di :$BE_PORT. Jalankan scripts/start.sh dulu."; exit 1; }
if curl -s -m 5 "http://127.0.0.1:$BE_PORT/api/siswa/daftar" | grep -q '"trial":true'; then
  echo "DITOLAK: backend memakai OTP TIRUAN; siapa pun yang punya URL bisa mendaftar tanpa verifikasi."
  echo "Matikan backend, lalu: OTP_PROVIDER=otpid bash scripts/on.sh   (OTP asli)   atau   OTP_PROVIDER= bash scripts/on.sh   (Daftar mati)"
  exit 1
fi
port_open $PREVIEW_PORT && { echo "Port $PREVIEW_PORT sudah dipakai. Jalankan scripts/stop.sh dulu."; exit 1; }

echo "Build frontend..."
(cd "$ROOT/frontend" && npm run build-only >"$RUN/build.log" 2>&1) || { echo "GAGAL build:"; tail -8 "$RUN/build.log"; exit 1; }
(cd "$ROOT/frontend" && npx vite preview --port $PREVIEW_PORT --strictPort >"$RUN/preview.log" 2>&1 </dev/null &)
wait_port $PREVIEW_PORT 20 || { echo "GAGAL: preview tidak naik:"; tail -5 "$RUN/preview.log"; exit 1; }

: > "$RUN/tunnel.log"
"$CLOUDFLARED" tunnel --no-autoupdate --protocol http2 --url "http://localhost:$PREVIEW_PORT" >"$RUN/tunnel.log" 2>&1 </dev/null &
TPID=$!
cat "/proc/$TPID/winpid" > "$RUN/tunnel.pid" 2>/dev/null   # PID Windows, dipakai stop.sh
cleanup() { kill_tunnel; kill_port preview $PREVIEW_PORT; echo "Tunnel ditutup."; exit 0; }
trap cleanup INT TERM

URL=""
for _ in $(seq 1 30); do
  URL=$(grep -aoE 'https://[a-z0-9-]+\.trycloudflare\.com' "$RUN/tunnel.log" | head -1)
  [ -n "$URL" ] && break; sleep 1
done
[ -n "$URL" ] || { echo "GAGAL: URL tunnel tidak muncul:"; tail -5 "$RUN/tunnel.log"; cleanup; }

echo "PORT FORWARDING (publik, siapa pun yang punya URL bisa akses)"
echo "  $URL        ->  localhost:$PREVIEW_PORT (build frontend)"
echo "  $URL/api/*  ->  localhost:$BE_PORT (backend, lewat proxy Vite)"
echo "Ctrl+C untuk menutup."
wait $TPID
cleanup
