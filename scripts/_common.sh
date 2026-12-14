# Dipakai start.sh / stop.sh / forward.sh (di-source, bukan dijalankan langsung).
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
RUN="$ROOT/.run"; mkdir -p "$RUN"
HOME_DIR="$HOME/.juarakelas"; mkdir -p "$HOME_DIR"          # DI LUAR repo: rahasia + data DB
ENV_FILE="${JUARAKELAS_ENV:-$HOME_DIR/juarakelas.env}"      # berisi DB_PASSWORD dan DATABASE_URL
PG_BIN=$(ls -d /c/laragon/bin/postgresql/*/bin 2>/dev/null | sort -V | tail -1)   # binary PostgreSQL Laragon terbaru
PG_DATA="$HOME_DIR/pgdata"                                   # instance PostgreSQL milik project ini (terpisah dari project lain)
CLOUDFLARED="/c/Program Files (x86)/cloudflared/cloudflared.exe"
FE_PORT=5173; PREVIEW_PORT=5174; BE_PORT=8081; PG_PORT=5433; REDIS_PORT=6379
export PATH="$PATH:/c/Program Files/Go/bin"

# PID Windows yang LISTEN di port tertentu (netstat: Vite hanya bind ke ::1, jadi /dev/tcp tidak cukup)
port_pid() { netstat -ano | tr -d '\r' | awk -v p=":$1" '$2 ~ p"$" && $4=="LISTENING" {print $5; exit}'; }
port_open() { [ -n "$(port_pid "$1")" ]; }
wait_port() { for _ in $(seq 1 "${2:-30}"); do port_open "$1" && return 0; sleep 1; done; return 1; }
# Matikan proses di port HANYA bila namanya node.exe / server.exe (jangan sentuh proses lain)
kill_port() {
  local name=$1 port=$2 pid img
  pid=$(port_pid "$port"); [ -n "$pid" ] || { echo "[$name] tidak jalan"; return; }
  img=$(tasklist //FI "PID eq $pid" //FO CSV //NH 2>/dev/null | tr -d '"\r' | cut -d, -f1)
  case "$img" in
    node.exe|server.exe) taskkill //PID "$pid" //T //F >/dev/null 2>&1 && echo "[$name] dimatikan" || echo "[$name] GAGAL dimatikan (PID $pid)";;
    *) echo "[$name] port $port dipakai proses lain ($img, PID $pid): TIDAK dimatikan";;
  esac
}
# Matikan Air milik project ini (air.exe di .run) beserta anaknya, supaya tidak restart/respawn backend
kill_air() {
  local p
  for p in $(ps -W | tr -d '\r' | awk 'tolower($NF) ~ /\.run.air(\.exe)?$/ {print $4}'); do
    taskkill //PID "$p" //T //F >/dev/null 2>&1 && echo "[air]      dimatikan" || echo "[air]      GAGAL dimatikan (PID $p)"
  done
}

# Jalankan perintah cmd sebagai admin (memunculkan UAC; setujui). Return non-0 bila UAC ditolak.
admin_run() { powershell -NoProfile -Command "try { Start-Process cmd -ArgumentList '/c $1' -Verb RunAs -Wait -WindowStyle Hidden } catch { exit 1 }"; }
wait_closed() { for _ in $(seq 1 "${2:-20}"); do port_open "$1" || return 0; sleep 1; done; return 1; }
# Matikan tunnel cloudflared yang dicatat forward.sh (hanya bila prosesnya memang cloudflared.exe)
kill_tunnel() {
  local pid img; pid=$(cat "$RUN/tunnel.pid" 2>/dev/null || true)
  [ -n "$pid" ] || { echo "[tunnel]   tidak jalan"; return; }
  img=$(tasklist //FI "PID eq $pid" //FO CSV //NH 2>/dev/null | tr -d '"\r' | cut -d, -f1)
  if [ "$img" = "cloudflared.exe" ]; then taskkill //PID "$pid" //T //F >/dev/null 2>&1 && echo "[tunnel]   dimatikan" || echo "[tunnel]   GAGAL dimatikan (PID $pid)"
  else echo "[tunnel]   tidak jalan"; fi
  rm -f "$RUN/tunnel.pid"
}
tunnel_up() { local pid; pid=$(cat "$RUN/tunnel.pid" 2>/dev/null || true); [ -n "$pid" ] && tasklist //FI "PID eq $pid" //FO CSV //NH 2>/dev/null | grep -qi cloudflared; }
