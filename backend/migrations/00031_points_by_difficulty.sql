-- +goose Up
-- Poin Standar = poin dasar menurut kesulitan (10/15/20/25) + bonus kecepatan maks 50% (nurul 2026-11-26). Rumus lama tidak diubah:
-- yang berbeda hanya B dan M yang dibekukan per soal. NULL = soal memakai B/M milik attempt (kompetisi lama, Poin Sama, kustom).
ALTER TABLE m_competitions ADD COLUMN points_by_difficulty boolean NOT NULL DEFAULT false;
ALTER TABLE t_attempts ADD COLUMN points_by_difficulty boolean NOT NULL DEFAULT false;
ALTER TABLE t_attempt_questions
  ADD COLUMN points_base int,
  ADD COLUMN points_max int,
  ADD CONSTRAINT t_attempt_questions_points_chk CHECK (
    (points_base IS NULL AND points_max IS NULL)
    OR (points_base IS NOT NULL AND points_max IS NOT NULL AND points_base >= 1 AND points_max >= points_base));

-- +goose Down
-- Gagal keras bila sudah ada attempt berpoin per kesulitan: skornya tak bisa direproduksi tanpa kolom ini.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM t_attempts WHERE points_by_difficulty) THEN
    RAISE EXCEPTION 'Down 00031 dihentikan: ada attempt dengan poin per kesulitan';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE t_attempt_questions DROP CONSTRAINT t_attempt_questions_points_chk, DROP COLUMN points_max, DROP COLUMN points_base;
ALTER TABLE t_attempts DROP COLUMN points_by_difficulty;
ALTER TABLE m_competitions DROP COLUMN points_by_difficulty;
