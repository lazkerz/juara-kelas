#!/usr/bin/env bash
# Uji E2E Playwright (tampilan HP) di DB scratch: DB BARU -> migrasi -> seed dummy -> backend :8098 + Vite :5190 -> Playwright. DB dev tidak disentuh.
# Butuh PostgreSQL dan Redis menyala (scripts/on.sh). Argumen diteruskan ke Playwright, mis. bash scripts/e2e.sh admin-soal
# DB scratch dihapus otomatis bila lulus; bila gagal dibiarkan untuk diperiksa.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/_common.sh
E2E_BE=8098; E2E_FE=5190
port_open $PG_PORT && port_open $REDIS_PORT || { echo "GAGAL: PostgreSQL/Redis belum ON. Jalankan scripts/on.sh."; exit 1; }
# port harus kosong: kalau tidak, uji bisa diam-diam memakai server lain
for p in $E2E_BE $E2E_FE; do ! port_open $p || { echo "GAGAL: port $p sedang dipakai (PID $(port_pid $p))"; exit 1; }; done
set -a; . <(tr -d '\r' < "$ENV_FILE"); set +a
case "$DATABASE_URL" in *@localhost[:/]*|*@127.0.0.1[:/]*) ;; *) echo "DITOLAK: bukan DB lokal"; exit 1;; esac
TMP=$(mktemp -d)
DB=scratch_e2e_$(date +%Y%m%d_%H%M%S)
DB_ASAL=$DATABASE_URL
"$PG_BIN/psql" "$DB_ASAL" -qc "CREATE DATABASE $DB"
echo "DB scratch: $DB"
selesai() {
  local rc=$?
  taskkill //IM e2e-server.exe //F >/dev/null 2>&1 || true
  if port_open $E2E_FE; then kill_port vite-e2e $E2E_FE; fi
  if [ "$rc" = 0 ]; then "$PG_BIN/psql" "$DB_ASAL" -qc "DROP DATABASE $DB WITH (FORCE)" && echo "DB scratch dihapus: $DB"
  else echo "DB scratch dibiarkan untuk diperiksa: $DB (log server: $TMP)"; fi
}
trap selesai EXIT
DATABASE_URL=$(python -c 'import os,sys; from urllib.parse import urlsplit,urlunsplit; u=urlsplit(os.environ["DATABASE_URL"]); print(urlunsplit(u._replace(path="/"+sys.argv[1])))' "$DB")
export DATABASE_URL
go run github.com/pressly/goose/v3/cmd/goose@v3.28.0 -dir backend/migrations postgres "$DATABASE_URL" up 2>&1 | tail -1
# akun superdev acak khusus DB scratch (tidak memakai ~/.juarakelas/admin.txt)
export ADMIN_USERNAME=ujidev ADMIN_PASSWORD="Uji$(head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 16)"
(cd backend && go run ./cmd/seed >/dev/null)
(cd backend && go build -o "$(cygpath -m "$TMP")/e2e-server.exe" ./cmd/server)
# Redis nomor 8 khusus E2E: hitungan batas dari jalan sebelumnya dikosongkan
"/c/Program Files/Memurai/memurai-cli.exe" -n 8 flushdb >/dev/null
OTP_PROVIDER=stub OTP_STUB_DELAY=3s HTTP_ADDR=127.0.0.1:$E2E_BE REDIS_URL=redis://localhost:6379/8 "$TMP/e2e-server.exe" > "$TMP/server.log" 2>&1 &
wait_port $E2E_BE 20 || { echo "GAGAL: backend uji tidak naik:"; tail -20 "$TMP/server.log"; exit 1; }
(cd frontend && exec node --input-type=module -e "import {createServer} from 'vite'
const s = await createServer({ server: { port: $E2E_FE, strictPort: true, proxy: { '/api': { target: 'http://localhost:$E2E_BE' } } } })
await s.listen()") > "$TMP/vite.log" 2>&1 &
wait_port $E2E_FE 30 || { echo "GAGAL: frontend uji tidak naik:"; tail -10 "$TMP/vite.log"; exit 1; }
(cd frontend && E2E_BASE_URL=http://localhost:$E2E_FE npx playwright test "$@")
