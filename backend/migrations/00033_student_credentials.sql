-- +goose Up
-- Password siswa (milik modul auth). Tanpa baris = belum punya password (minta ke guru/admin).
-- temp_expires_at terisi = password sementara dari guru/admin: wajib diganti, berlaku sampai waktu itu.
CREATE TABLE m_student_credentials (
  id_student bigint PRIMARY KEY REFERENCES m_students ON DELETE CASCADE,
  password_hash text NOT NULL,
  temp_expires_at timestamptz,
  wa_verified_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now()
);
-- Jejak siapa membuat password sementara (tanpa passwordnya). Tanpa FK ke akun/siswa: jejak tetap ada walau akun dihapus.
CREATE TABLE t_password_resets (
  id_reset bigserial PRIMARY KEY,
  id_student bigint NOT NULL,
  id_admin bigint NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
-- Nomor diseragamkan ke 628... supaya 08.. dan 628.. yang sama tidak bisa terdaftar dua kali.
-- Bila data lama sudah berisi keduanya, UNIQUE membuat migrasi GAGAL utuh: bereskan manual dulu. Down tidak mengembalikan bentuk lama.
UPDATE m_students SET telkomsel_number = '62' || substr(telkomsel_number, 2) WHERE telkomsel_number LIKE '0%';

-- +goose Down
DROP TABLE t_password_resets;
DROP TABLE m_student_credentials;
