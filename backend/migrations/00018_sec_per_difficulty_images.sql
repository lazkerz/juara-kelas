-- +goose Up
-- Detik per soal langsung per kesulitan (NULL = kompetisi/attempt lama: batas soal dari durasi total x bobot). Dibekukan di snapshot attempt.
ALTER TABLE m_competitions
  ADD COLUMN sec_easy int, ADD COLUMN sec_medium int, ADD COLUMN sec_hard int,
  ADD CONSTRAINT m_competitions_sec_chk CHECK ((sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600));
ALTER TABLE t_attempts
  ADD COLUMN sec_easy int, ADD COLUMN sec_medium int, ADD COLUMN sec_hard int,
  ADD CONSTRAINT t_attempts_sec_chk CHECK ((sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600));

-- Gambar soal (satu per soal), disimpan di DB agar ikut backup. Batas 1 MB, hanya JPG/PNG/WebP.
CREATE TABLE m_question_images (
  id_question bigint PRIMARY KEY REFERENCES m_questions ON DELETE CASCADE,
  mime text NOT NULL CHECK (mime IN ('image/jpeg', 'image/png', 'image/webp')),
  data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 1048576),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- Gagal keras bila sudah ada attempt dengan detik per kesulitan: batas soalnya tak bisa direproduksi tanpa kolom ini.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM t_attempts WHERE sec_easy IS NOT NULL) THEN
    RAISE EXCEPTION 'Down 00018 dihentikan: ada attempt dengan detik per kesulitan';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE m_question_images;
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_sec_chk, DROP COLUMN sec_hard, DROP COLUMN sec_medium, DROP COLUMN sec_easy;
ALTER TABLE m_competitions DROP CONSTRAINT m_competitions_sec_chk, DROP COLUMN sec_hard, DROP COLUMN sec_medium, DROP COLUMN sec_easy;
