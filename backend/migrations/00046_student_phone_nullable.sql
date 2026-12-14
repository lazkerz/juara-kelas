-- +goose Up
-- Siswa yang ditambah guru/admin boleh tanpa nomor WhatsApp (rauf 2026-12-06): NULL = belum punya nomor, wajib verifikasi WA saat masuk.
-- UNIQUE tetap berlaku untuk nomor yang terisi (NULL tidak dianggap sama).
ALTER TABLE m_students ALTER COLUMN telkomsel_number DROP NOT NULL;

-- +goose Down
-- Gagal (sengaja) selama masih ada siswa tanpa nomor: nomornya tidak boleh dikarang.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM m_students WHERE telkomsel_number IS NULL) THEN
    RAISE EXCEPTION 'masih ada siswa tanpa nomor; isi nomornya atau nonaktifkan dulu';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE m_students ALTER COLUMN telkomsel_number SET NOT NULL;
