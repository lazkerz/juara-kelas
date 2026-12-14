-- +goose Up
-- Guru wajib ganti password saat pertama masuk (rauf 2026-12-09): akun massal memakai password seragam.
-- Akun guru yang sudah ada ikut ditandai; peran lain tidak.
ALTER TABLE m_admins ADD COLUMN must_change_password boolean NOT NULL DEFAULT false;
UPDATE m_admins SET must_change_password = true WHERE role = 'guru';

-- +goose Down
ALTER TABLE m_admins DROP COLUMN must_change_password;
