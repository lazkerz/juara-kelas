-- +goose Up
-- Catatan transaksi OTP (milik modul auth) untuk batas biaya bulanan; tanpa nomor atau data siswa.
CREATE TABLE t_otp_requests (
  id_request bigserial PRIMARY KEY,
  tx_id text NOT NULL UNIQUE,
  price int NOT NULL CHECK (price >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  verified_at timestamptz
);
CREATE INDEX t_otp_requests_created_idx ON t_otp_requests (created_at);
-- Satuan = kredit OTP.ID (rupiah). monthly_cap 0 = tanpa batas.
CREATE TABLE m_otp_settings (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  monthly_cap int NOT NULL DEFAULT 100000 CHECK (monthly_cap >= 0),
  low_balance int NOT NULL DEFAULT 12000 CHECK (low_balance >= 0),
  updated_by bigint,
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO m_otp_settings DEFAULT VALUES;

-- +goose Down
DROP TABLE m_otp_settings;
DROP TABLE t_otp_requests;
