#!/usr/bin/env bash
# OFF semua: tunnel, preview, frontend, backend, PostgreSQL project, Redis (Memurai; UAC muncul).
# Di akhir diverifikasi: bila ada yang masih hidup, exit 1 dan dilaporkan.
. "$(dirname "$0")/_common.sh"

kill_tunnel
kill_port preview $PREVIEW_PORT
kill_port frontend $FE_PORT
kill_air
kill_port backend $BE_PORT
if [ -n "$PG_BIN" ] && [ -f "$PG_DATA/PG_VERSION" ] && port_open $PG_PORT; then
  "$PG_BIN/pg_ctl.exe" -D "$(cygpath -w "$PG_DATA")" -m fast -w stop >/dev/null 2>&1 </dev/null && echo "[db]       dimatikan" || echo "[db]       GAGAL dimatikan"
else echo "[db]       tidak jalan"; fi
if port_open $REDIS_PORT; then
  echo "[redis]    mematikan Memurai (UAC akan muncul, setujui)..."
  admin_run "net stop Memurai" || true
  wait_closed $REDIS_PORT 20 && echo "[redis]    dimatikan" || echo "[redis]    GAGAL dimatikan (UAC ditolak?)"
else echo "[redis]    tidak jalan"; fi

# Verifikasi akhir
alive=0
for spec in "frontend:$FE_PORT" "preview:$PREVIEW_PORT" "backend:$BE_PORT" "db:$PG_PORT" "redis:$REDIS_PORT"; do
  port_open "${spec##*:}" && { echo "MASIH HIDUP: ${spec%%:*} (:${spec##*:})"; alive=1; }
done
tunnel_up && { echo "MASIH HIDUP: tunnel cloudflared"; alive=1; }
[ $alive = 0 ] && echo "Semua mati." || exit 1
