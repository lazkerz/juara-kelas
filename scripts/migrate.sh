#!/usr/bin/env bash
# Migrasi DB dengan goose (SQL murni). Pakai: scripts/migrate.sh status | up | down | create <nama>
#   up      terapkan semua migrasi yang belum jalan
#   down    batalkan SATU migrasi terakhir
#   create  buat file migrasi baru di backend/migrations (tidak butuh DB)
# Hanya berjalan ke DB lokal (localhost/127.0.0.1). PostgreSQL project harus ON (scripts/start.sh on).
set -euo pipefail
. "$(dirname "$0")/_common.sh"

GOOSE="github.com/pressly/goose/v3/cmd/goose@v3.28.0"
DIR=$(cygpath -m "${MIGRATIONS_DIR:-$ROOT/backend/migrations}"); mkdir -p "$DIR"
cmd=${1:-status}

if [ "$cmd" = "create" ]; then
  [ -n "${2:-}" ] || { echo "Pakai: scripts/migrate.sh create <nama_migrasi>"; exit 1; }
  exec go run "$GOOSE" -dir "$DIR" create "$2" sql
fi
case "$cmd" in status|up|down) ;; *) echo "Perintah tidak dikenal: $cmd (status|up|down|create)"; exit 1;; esac

[ -f "$ENV_FILE" ] || { echo "GAGAL: $ENV_FILE belum ada. Jalankan scripts/start.sh on dulu."; exit 1; }
set -a; . <(tr -d '\r' < "$ENV_FILE"); set +a
case "$DATABASE_URL" in
  *@localhost[:/]*|*@127.0.0.1[:/]*) ;;
  *) echo "DITOLAK: DATABASE_URL bukan DB lokal. Migrasi ke server lain tidak lewat skrip ini."; exit 1;;
esac
port_open "$PG_PORT" || { echo "GAGAL: PostgreSQL project mati di :$PG_PORT. Jalankan scripts/start.sh on."; exit 1; }

exec go run "$GOOSE" -dir "$DIR" postgres "$DATABASE_URL" "$cmd"
