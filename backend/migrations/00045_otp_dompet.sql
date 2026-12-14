-- +goose Up
-- Dompet OTP per Branch dan per Cluster (milik modul auth). Satuan = rupiah. Saklar `wallet_on` mati: perilaku daftar tidak berubah sampai dinyalakan superdev.
-- saldo = uang di dompet; tertahan = bagian saldo yang sedang dipegang transaksi OTP yang belum selesai (tersedia = saldo - tertahan).
CREATE TABLE m_otp_wallets (
  id_wallet bigserial PRIMARY KEY,
  id_branch bigint NOT NULL REFERENCES m_branches ON DELETE CASCADE,
  id_cluster bigint REFERENCES m_clusters ON DELETE CASCADE, -- NULL = dompet Branch
  saldo bigint NOT NULL DEFAULT 0 CHECK (saldo >= 0),
  tertahan bigint NOT NULL DEFAULT 0 CHECK (tertahan >= 0)
);
CREATE UNIQUE INDEX m_otp_wallets_unik ON m_otp_wallets (id_branch, coalesce(id_cluster, 0));

-- Buku kas: hanya ditambah, tidak pernah diubah atau dihapus. (tx_id, jenis) unik: potong/lepas satu transaksi tidak bisa ganda.
CREATE TABLE t_otp_ledger (
  id_ledger bigserial PRIMARY KEY,
  id_wallet bigint NOT NULL REFERENCES m_otp_wallets,
  jenis text NOT NULL CHECK (jenis IN ('isi', 'bagi_keluar', 'bagi_masuk', 'tahan', 'potong', 'lepas')),
  nilai int NOT NULL CHECK (nilai > 0),
  tx_id text,
  pelaku bigint,
  catatan text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX t_otp_ledger_tx ON t_otp_ledger (tx_id, jenis) WHERE tx_id IS NOT NULL;
CREATE INDEX t_otp_ledger_wallet ON t_otp_ledger (id_wallet);

-- Pengajuan isi saldo dari admin Branch; diputuskan admin pusat atau superdev.
CREATE TABLE t_otp_topup (
  id_topup bigserial PRIMARY KEY,
  id_branch bigint NOT NULL REFERENCES m_branches ON DELETE CASCADE,
  nilai int NOT NULL CHECK (nilai > 0),
  catatan text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'menunggu' CHECK (status IN ('menunggu', 'disetujui', 'ditolak')),
  diajukan_oleh bigint,
  diputuskan_oleh bigint,
  catatan_putusan text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz
);

ALTER TABLE m_otp_settings ADD COLUMN wallet_on boolean NOT NULL DEFAULT false;
-- dompet pembayar dan nilai tahanan tiap transaksi (NULL = dibuat saat saklar mati)
ALTER TABLE t_otp_requests ADD COLUMN id_wallet bigint REFERENCES m_otp_wallets, ADD COLUMN tahan int NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE t_otp_requests DROP COLUMN id_wallet, DROP COLUMN tahan;
ALTER TABLE m_otp_settings DROP COLUMN wallet_on;
DROP TABLE t_otp_topup;
DROP TABLE t_otp_ledger;
DROP TABLE m_otp_wallets;
