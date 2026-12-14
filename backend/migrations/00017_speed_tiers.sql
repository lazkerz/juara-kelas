-- +goose Up
-- Rumus tiered-v1: jumlah tingkat kecepatan per preset/kompetisi, dibekukan di snapshot attempt. Rancangan: docs/rancangan-migrasi-00017.md.
-- Tidak ada UPDATE/backfill: attempt lama (legacy/linear-v1) tetap speed_tiers NULL. min_points_base TIDAK diubah di sini (langkah konfigurasi Admin).
ALTER TABLE m_scoring_presets ADD COLUMN speed_tiers int NOT NULL DEFAULT 6 CHECK (speed_tiers BETWEEN 1 AND 100);
ALTER TABLE m_competitions ADD COLUMN speed_tiers int NOT NULL DEFAULT 6 CHECK (speed_tiers BETWEEN 1 AND 100);
ALTER TABLE t_attempts ADD COLUMN speed_tiers int;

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

-- +goose Down
-- Gagal keras bila sudah ada attempt tiered-v1: menghapus kolom membuat skornya tak bisa direproduksi.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM t_attempts WHERE scoring_formula = 'tiered-v1') THEN
    RAISE EXCEPTION 'Down 00017 dihentikan: ada attempt tiered-v1';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_snapshot_chk;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_snapshot_chk CHECK (
    (scoring_formula = 'legacy' AND points_base IS NULL AND points_max IS NULL AND duration_minutes IS NULL AND weight_easy IS NULL
       AND weight_medium IS NULL AND weight_hard IS NULL AND network_pool_ms IS NULL AND grace_question_ms IS NULL AND grace_attempt_ms IS NULL)
    OR (scoring_formula <> 'legacy' AND points_base IS NOT NULL AND points_max IS NOT NULL AND duration_minutes IS NOT NULL AND weight_easy IS NOT NULL
       AND weight_medium IS NOT NULL AND weight_hard IS NOT NULL AND network_pool_ms IS NOT NULL AND grace_question_ms IS NOT NULL AND grace_attempt_ms IS NOT NULL
       AND points_base >= 1 AND points_max >= points_base AND points_max <= 1000000 AND duration_minutes > 0
       AND weight_easy BETWEEN 1 AND 10 AND weight_medium BETWEEN 1 AND 10 AND weight_hard BETWEEN 1 AND 10
       AND network_pool_ms BETWEEN 0 AND 600000 AND grace_question_ms BETWEEN 0 AND 600000 AND grace_attempt_ms BETWEEN 0 AND 600000));
ALTER TABLE t_attempts DROP COLUMN speed_tiers;
ALTER TABLE m_competitions DROP COLUMN speed_tiers;
ALTER TABLE m_scoring_presets DROP COLUMN speed_tiers;
