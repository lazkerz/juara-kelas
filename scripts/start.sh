#!/usr/bin/env bash
# Menu ON/OFF semua layanan dev. Pakai: scripts/start.sh  (menu)  atau  scripts/start.sh on|off|status|forward
. "$(dirname "$0")/_common.sh"
D="$(dirname "$0")"

show_status() {
  echo "STATUS"
  for spec in "PostgreSQL (project):$PG_PORT" "Redis (Memurai):$REDIS_PORT" "Backend:$BE_PORT" "Frontend (dev):$FE_PORT" "Preview (forward):$PREVIEW_PORT"; do
    port_open "${spec##*:}" && s="HIDUP " || s="mati  "
    printf '  %s  %-22s :%s\n' "$s" "${spec%:*}" "${spec##*:}"
  done
  tunnel_up && echo "  HIDUP   Tunnel Cloudflare" || echo "  mati    Tunnel Cloudflare"
  port_open 5432 && echo "  (info) :5432 hidup: PostgreSQL lain di luar script ini, tidak dikelola di sini"
  return 0
}

run() { case "$1" in
  on) bash "$D/on.sh";;
  off) bash "$D/stop.sh";;
  status) show_status;;
  forward) bash "$D/forward.sh";;
  *) echo "Pilihan tidak dikenal: $1"; return 1;;
esac; }


if [ $# -gt 0 ]; then run "$1"; exit $?; fi

while true; do
  echo
  echo "=== Juara Kelas: menu dev ==="
  echo " 1) ON semua   (PostgreSQL, Redis, backend, frontend)"
  echo " 2) OFF semua  (wajib mati, diverifikasi)"
  echo " 3) Status"
  echo " 4) Forward publik (Cloudflare tunnel)"
  echo " 0) Keluar"
  read -r -p "Pilih: " c || exit 0
  case "$c" in
    1) run on;; 2) run off;; 3) run status;; 4) run forward;; 0) exit 0;; *) echo "Pilih 0-4.";;
  esac
done
