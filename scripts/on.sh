#!/usr/bin/env bash
# ON semua: PostgreSQL (instance project), Redis (Memurai), backend (Go), frontend (Vite). Lokal, tanpa Docker.
# Pertama kali: otomatis membuat password acak, ~/.juarakelas/juarakelas.env, data DB, dan database `juarakelas`.
set -euo pipefail
. "$(dirname "$0")/_common.sh"
[ -n "$PG_BIN" ] || { echo "GAGAL: PostgreSQL Laragon tidak ditemukan di /c/laragon/bin/postgresql"; exit 1; }

# 0. Env file (rahasia acak, di luar repo)
if [ ! -f "$ENV_FILE" ]; then
  PW=$(head -c 64 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24)
  ( umask 077; printf 'DB_PASSWORD=%s\nDATABASE_URL=postgres://juarakelas:%s@localhost:%s/juarakelas?sslmode=disable\n' "$PW" "$PW" "$PG_PORT" > "$ENV_FILE" )
  echo "[env]      dibuat: $ENV_FILE"
fi
set -a; . <(tr -d '\r' < "$ENV_FILE"); set +a

# 1. PostgreSQL
if [ ! -f "$PG_DATA/PG_VERSION" ]; then
  [ -n "${DB_PASSWORD:-}" ] || { echo "GAGAL: DB_PASSWORD tidak ada di $ENV_FILE (perlu untuk membuat data DB baru)"; exit 1; }
  ( umask 077; printf '%s' "$DB_PASSWORD" > "$RUN/pwfile" )
  "$PG_BIN/initdb.exe" -D "$(cygpath -w "$PG_DATA")" -U juarakelas -E UTF8 --auth=scram-sha-256 --pwfile="$(cygpath -w "$RUN/pwfile")" >"$RUN/initdb.log" 2>&1 \
    || { rm -f "$RUN/pwfile"; echo "GAGAL initdb:"; tail -5 "$RUN/initdb.log"; exit 1; }
  rm -f "$RUN/pwfile"; echo "[db]       data baru dibuat: $PG_DATA"
fi
if port_open $PG_PORT; then echo "[db]       sudah jalan (:$PG_PORT)"
else
  "$PG_BIN/pg_ctl.exe" -D "$(cygpath -w "$PG_DATA")" -l "$(cygpath -w "$HOME_DIR/postgres.log")" -o "-p $PG_PORT" -w -t 30 start >/dev/null 2>&1 </dev/null || true
  wait_port $PG_PORT 20 || { echo "GAGAL: PostgreSQL tidak naik (cek $HOME_DIR/postgres.log)"; exit 1; }
  echo "[db]       dinyalakan (:$PG_PORT)"
fi
# Port terbuka belum berarti siap: sesudah mati mendadak, PostgreSQL menolak koneksi selama pemulihan (bisa beberapa menit).
db_siap() { "$PG_BIN/pg_isready.exe" -h localhost -p $PG_PORT -q; }
for i in $(seq 1 150); do
  db_siap && break
  [ "$i" = 3 ] && echo "[db]       menunggu database siap (pemulihan sesudah mati mendadak, maks 5 menit)..."
  sleep 2
done
db_siap || { echo "GAGAL: PostgreSQL belum menerima koneksi (cek $HOME_DIR/postgres.log)"; exit 1; }
if [ -n "${DB_PASSWORD:-}" ]; then
  export PGPASSWORD="$DB_PASSWORD"
  has=$("$PG_BIN/psql.exe" -h localhost -p $PG_PORT -U juarakelas -d postgres -tAc "select 1 from pg_database where datname='juarakelas'" 2>/dev/null || true)
  [ "$has" = "1" ] || { "$PG_BIN/createdb.exe" -h localhost -p $PG_PORT -U juarakelas juarakelas && echo "[db]       database juarakelas dibuat"; }
  unset PGPASSWORD
fi

# 2. Redis (Memurai = service Windows; menyalakannya butuh admin -> UAC muncul)
if ! port_open $REDIS_PORT; then
  echo "[redis]    menyalakan Memurai (UAC akan muncul, setujui)..."
  admin_run "sc config Memurai start= demand & net start Memurai" || true
  wait_port $REDIS_PORT 20 || { echo "GAGAL: Memurai tidak naik (UAC ditolak?). Manual: net start Memurai (admin)"; exit 1; }
fi
echo "[redis]    jalan"

# 3. Backend
if port_open $BE_PORT; then echo "[backend]  sudah jalan"
else
  export HTTP_ADDR="127.0.0.1:$BE_PORT"  # hanya lokal: tidak terbuka ke LAN, tanpa dialog Firewall
  export OTP_PROVIDER="${OTP_PROVIDER-stub}"  # dev: Daftar mandiri pakai verifikasi TIRUAN (lolos sendiri sesudah 10 detik)
  # OTP_PROVIDER=otpid = OTP.ID sungguhan (berbayar); kunci dibaca dari file di LUAR repo
  if [ "$OTP_PROVIDER" = "otpid" ]; then
    [ -f "$HOME_DIR/otp.env" ] || { echo "GAGAL: $HOME_DIR/otp.env belum ada"; exit 1; }
    set -a; . <(tr -d '\r' < "$HOME_DIR/otp.env"); set +a
  fi
  # Air = live reload: simpan file .go -> build ulang + restart otomatis (tanpa off/on, tanpa UAC)
  [ -f "$RUN/air.exe" ] || GOBIN="$(cygpath -w "$RUN")" go install github.com/air-verse/air@v1.67.4 \
    || { echo "GAGAL: install air"; exit 1; }
  kill_air  # port mati belum berarti Air mati (sedang build / server gagal start); tanpa ini bisa jadi dua Air berebut port
  (cd "$ROOT/backend" && "$RUN/air.exe" -c .air.toml >"$RUN/backend.log" 2>&1 </dev/null &)
  wait_port $BE_PORT 60 || { echo "GAGAL: backend tidak naik:"; tail -8 "$RUN/backend.log"; exit 1; }
  echo "[backend]  jalan (live reload)  http://localhost:$BE_PORT/api/health"
fi

# 4. Frontend
if port_open $FE_PORT; then echo "[frontend] sudah jalan"
else
  (cd "$ROOT/frontend" && npm run dev -- --port $FE_PORT --strictPort >"$RUN/frontend.log" 2>&1 </dev/null &)
  wait_port $FE_PORT 30 || { echo "GAGAL: frontend tidak naik:"; tail -5 "$RUN/frontend.log"; exit 1; }
  echo "[frontend] jalan  http://localhost:$FE_PORT"
fi
echo "Selesai. Matikan: scripts/stop.sh | Bagikan lewat internet: scripts/forward.sh"
