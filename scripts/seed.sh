#!/usr/bin/env bash
# Seed data DUMMY (wilayah, mata pelajaran SMA, akun admin). Idempotent. Butuh PostgreSQL project ON dan migrasi sudah up.
# Password admin acak disimpan di ~/.juarakelas/admin.txt (di luar repo); tidak diubah bila file sudah ada.
set -euo pipefail
. "$(dirname "$0")/_common.sh"

[ -f "$ENV_FILE" ] || { echo "GAGAL: $ENV_FILE belum ada. Jalankan scripts/start.sh on dulu."; exit 1; }
port_open "$PG_PORT" || { echo "GAGAL: PostgreSQL project mati di :$PG_PORT. Jalankan scripts/start.sh on."; exit 1; }
set -a; . <(tr -d '\r' < "$ENV_FILE"); set +a
case "$DATABASE_URL" in *@localhost[:/]*|*@127.0.0.1[:/]*) ;; *) echo "DITOLAK: bukan DB lokal."; exit 1;; esac

CRED="$HOME_DIR/admin.txt"
if [ ! -f "$CRED" ]; then
  ( umask 077; printf 'username=admin\npassword=%s\n' "$(head -c 64 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 16)" > "$CRED" )
  echo "[seed] akun admin dibuat: $CRED"
fi
ADMIN_USERNAME=$(sed -n 's/^username=//p' "$CRED" | tr -d '\r'); ADMIN_PASSWORD=$(sed -n 's/^password=//p' "$CRED" | tr -d '\r')
export ADMIN_USERNAME ADMIN_PASSWORD
cd "$ROOT/backend" && go run ./cmd/seed
