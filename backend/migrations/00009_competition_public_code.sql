-- +goose Up
-- Kode publik acak untuk URL siswa (/kuis/<kode>), supaya ID kompetisi tidak bisa ditebak.
ALTER TABLE m_competitions ADD COLUMN public_code text;
UPDATE m_competitions SET public_code = substr(replace(gen_random_uuid()::text, '-', ''), 1, 10);
ALTER TABLE m_competitions
  ALTER COLUMN public_code SET NOT NULL,
  ALTER COLUMN public_code SET DEFAULT substr(replace(gen_random_uuid()::text, '-', ''), 1, 10);
CREATE UNIQUE INDEX m_competitions_public_code_idx ON m_competitions (public_code);

-- +goose Down
DROP INDEX m_competitions_public_code_idx;
ALTER TABLE m_competitions DROP COLUMN public_code;
