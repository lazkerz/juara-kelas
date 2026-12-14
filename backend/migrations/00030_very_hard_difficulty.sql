-- +goose Up
-- Tingkat kesulitan ke-4 "Sangat Sulit" (very_hard), disepakati nurul 2026-11-26 (lihat .claude/memory/keputusan_jenis_soal.md).
-- Poin dasar beda per kesulitan DITUNDA (tiered-v1 tidak diubah); perubahan ini hanya menambah kategori untuk alokasi waktu (bobot/detik) dan tampilan.
ALTER TABLE m_questions DROP CONSTRAINT m_questions_difficulty_check;
ALTER TABLE m_questions ADD CONSTRAINT m_questions_difficulty_check CHECK (difficulty IN ('easy', 'medium', 'hard', 'very_hard'));

ALTER TABLE m_competitions
  ADD COLUMN weight_very_hard int NOT NULL DEFAULT 5 CHECK (weight_very_hard BETWEEN 1 AND 10),
  ADD COLUMN sec_very_hard int;
-- Waktu standar (20/30/45) mendapat 60 detik supaya tetap dikenali sebagai standar; selain itu disamakan dengan Sulit.
UPDATE m_competitions SET sec_very_hard = CASE WHEN (sec_easy, sec_medium, sec_hard) = (20, 30, 45) THEN 60 ELSE sec_hard END WHERE sec_easy IS NOT NULL;
ALTER TABLE m_competitions DROP CONSTRAINT m_competitions_sec_chk;
ALTER TABLE m_competitions ADD CONSTRAINT m_competitions_sec_chk CHECK (
    (sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL AND sec_very_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600 AND sec_very_hard BETWEEN 10 AND 600));

ALTER TABLE t_attempts ADD COLUMN weight_very_hard int, ADD COLUMN sec_very_hard int;
UPDATE t_attempts SET weight_very_hard = weight_hard WHERE weight_easy IS NOT NULL;
UPDATE t_attempts SET sec_very_hard = sec_hard WHERE sec_easy IS NOT NULL;
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_snapshot_chk;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_snapshot_chk CHECK (
    (scoring_formula = 'legacy' AND points_base IS NULL AND points_max IS NULL AND duration_minutes IS NULL AND weight_easy IS NULL
       AND weight_medium IS NULL AND weight_hard IS NULL AND weight_very_hard IS NULL AND network_pool_ms IS NULL AND grace_question_ms IS NULL AND grace_attempt_ms IS NULL
       AND speed_tiers IS NULL)
    OR (scoring_formula <> 'legacy' AND points_base IS NOT NULL AND points_max IS NOT NULL AND duration_minutes IS NOT NULL AND weight_easy IS NOT NULL
       AND weight_medium IS NOT NULL AND weight_hard IS NOT NULL AND weight_very_hard IS NOT NULL AND network_pool_ms IS NOT NULL AND grace_question_ms IS NOT NULL AND grace_attempt_ms IS NOT NULL
       AND points_base >= 1 AND points_max >= points_base AND points_max <= 1000000 AND duration_minutes > 0
       AND weight_easy BETWEEN 1 AND 10 AND weight_medium BETWEEN 1 AND 10 AND weight_hard BETWEEN 1 AND 10 AND weight_very_hard BETWEEN 1 AND 10
       AND network_pool_ms BETWEEN 0 AND 600000 AND grace_question_ms BETWEEN 0 AND 600000 AND grace_attempt_ms BETWEEN 0 AND 600000
       AND ((scoring_formula = 'tiered-v1' AND speed_tiers IS NOT NULL AND speed_tiers BETWEEN 2 AND 100)
            OR (scoring_formula <> 'tiered-v1' AND speed_tiers IS NULL))));
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_sec_chk;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_sec_chk CHECK (
    (sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL AND sec_very_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600 AND sec_very_hard BETWEEN 10 AND 600));

-- +goose Down
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_sec_chk;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_sec_chk CHECK ((sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600));
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_snapshot_chk;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_snapshot_chk CHECK (
    (scoring_formula = 'legacy' AND points_base IS NULL AND points_max IS NULL AND duration_minutes IS NULL AND weight_easy IS NULL
       AND weight_medium IS NULL AND weight_hard IS NULL AND network_pool_ms IS NULL AND grace_question_ms IS NULL AND grace_attempt_ms IS NULL
       AND speed_tiers IS NULL)
    OR (scoring_formula <> 'legacy' AND points_base IS NOT NULL AND points_max IS NOT NULL AND duration_minutes IS NOT NULL AND weight_easy IS NOT NULL
       AND weight_medium IS NOT NULL AND weight_hard IS NOT NULL AND network_pool_ms IS NOT NULL AND grace_question_ms IS NOT NULL AND grace_attempt_ms IS NOT NULL
       AND points_base >= 1 AND points_max >= points_base AND points_max <= 1000000 AND duration_minutes > 0
       AND weight_easy BETWEEN 1 AND 10 AND weight_medium BETWEEN 1 AND 10 AND weight_hard BETWEEN 1 AND 10
       AND network_pool_ms BETWEEN 0 AND 600000 AND grace_question_ms BETWEEN 0 AND 600000 AND grace_attempt_ms BETWEEN 0 AND 600000
       AND ((scoring_formula = 'tiered-v1' AND speed_tiers IS NOT NULL AND speed_tiers BETWEEN 2 AND 100)
            OR (scoring_formula <> 'tiered-v1' AND speed_tiers IS NULL))));
ALTER TABLE t_attempts DROP COLUMN sec_very_hard, DROP COLUMN weight_very_hard;

ALTER TABLE m_competitions DROP CONSTRAINT m_competitions_sec_chk;
ALTER TABLE m_competitions ADD CONSTRAINT m_competitions_sec_chk CHECK ((sec_easy IS NULL AND sec_medium IS NULL AND sec_hard IS NULL)
    OR (sec_easy BETWEEN 10 AND 600 AND sec_medium BETWEEN 10 AND 600 AND sec_hard BETWEEN 10 AND 600));
ALTER TABLE m_competitions DROP COLUMN sec_very_hard, DROP COLUMN weight_very_hard;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM m_questions WHERE difficulty = 'very_hard') THEN
    RAISE EXCEPTION 'Down 00030 dihentikan: ada soal dengan kesulitan very_hard';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE m_questions DROP CONSTRAINT m_questions_difficulty_check;
ALTER TABLE m_questions ADD CONSTRAINT m_questions_difficulty_check CHECK (difficulty IN ('easy', 'medium', 'hard'));
