#!/usr/bin/env bash
# Uji hak akses panel: DB scratch BARU di PostgreSQL lokal -> migrasi (naik, turun satu, naik) -> seed dummy -> server uji :8099 -> uji.py.
# Pakai dari mana saja: bash scripts/uji-akses/jalankan.sh      Kredensial tidak dicetak. DB scratch dihapus otomatis bila lulus; bila gagal dibiarkan untuk diperiksa.
set -euo pipefail
cd "$(dirname "$0")/../.."
. scripts/_common.sh
set -a; . <(tr -d '\r' < "$ENV_FILE"); set +a
case "$DATABASE_URL" in *@localhost[:/]*|*@127.0.0.1[:/]*) ;; *) echo "DITOLAK: bukan DB lokal"; exit 1;; esac
TMP=$(mktemp -d)
DB=scratch_akses_$(date +%Y%m%d_%H%M%S)
DB_ASAL=$DATABASE_URL
"$PG_BIN/psql" "$DATABASE_URL" -qc "CREATE DATABASE $DB"
echo "DB scratch: $DB"
DATABASE_URL=$(python -c 'import os,sys; from urllib.parse import urlsplit,urlunsplit; u=urlsplit(os.environ["DATABASE_URL"]); print(urlunsplit(u._replace(path="/"+sys.argv[1])))' "$DB")
export DATABASE_URL
goose() { go run github.com/pressly/goose/v3/cmd/goose@v3.28.0 -dir backend/migrations postgres "$DATABASE_URL" "$@" 2>&1 | tail -1; }
goose up
# Redis nomor 9 khusus server uji: hitungan batas dari jalan sebelumnya dikosongkan
"/c/Program Files/Memurai/memurai-cli.exe" -n 9 flushdb >/dev/null
export OTPID_WEBHOOK_SECRET="uji$(head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')"  # rahasia acak khusus server uji
export ADMIN_USERNAME=ujidev ADMIN_PASSWORD="Uji$(head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 16)"
(cd backend && go run ./cmd/seed >/dev/null)
echo "rollback satu migrasi lalu naik lagi:"; goose down; goose up
(cd backend && go build -o "$(cygpath -m "$TMP")/uji-akses.exe" ./cmd/server)
OTP_PROVIDER=stub OTP_STUB_DELAY=3s OTPID_WEBHOOK_SECRET="$OTPID_WEBHOOK_SECRET" HTTP_ADDR=127.0.0.1:8099 REDIS_URL=redis://localhost:6379/9 "$TMP/uji-akses.exe" > "$TMP/server.log" 2>&1 &
selesai() {
  local rc=$?
  taskkill //IM uji-akses.exe //F >/dev/null 2>&1 || true
  # hanya DB yang dibuat jalan ini; sisa yang menumpuk memperlambat pemulihan PostgreSQL sampai bermenit-menit
  if [ "$rc" = 0 ]; then "$PG_BIN/psql" "$DB_ASAL" -qc "DROP DATABASE $DB WITH (FORCE)" && echo "DB scratch dihapus: $DB"
  else echo "DB scratch dibiarkan untuk diperiksa: $DB"; fi
}
trap selesai EXIT
wait_port 8099 20 || { echo "server uji gagal jalan"; tail -20 "$TMP/server.log"; exit 1; }
PG_BIN="$(cygpath -m "$PG_BIN")" python -I scripts/uji-akses/uji.py || { echo "log server: $TMP/server.log"; exit 1; }
# opsional: perintah tambahan selagi server uji (127.0.0.1:8099) masih hidup, mis. uji browser ujung ke ujung
if [ -n "${SESUDAH_UJI:-}" ]; then bash -c "$SESUDAH_UJI"; fi
