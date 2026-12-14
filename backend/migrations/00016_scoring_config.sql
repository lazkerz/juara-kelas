-- +goose Up
-- Konfigurasi skor dikelola Admin (preset + pengaturan global) dan di-snapshot per attempt saat dimulai.
-- Rancangan: docs/rencana-scoring-admin.md. Skor historis (t_answers.point_earned, t_attempts.score_total, t_score_history) TIDAK disentuh.
-- Angka 1.000.000 dan 600.000 ms adalah plafon teknis pengaman overflow/nilai absurd, bukan aturan bisnis (batas bisnis ada di m_scoring_settings).

CREATE TABLE m_scoring_presets (
  id_preset bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name text NOT NULL UNIQUE,
  points_base int NOT NULL CHECK (points_base >= 1),
  points_max int NOT NULL CHECK (points_max <= 1000000),
  is_default boolean NOT NULL DEFAULT false,
  is_archived boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  updated_by bigint REFERENCES m_admins ON DELETE SET NULL,
  CONSTRAINT m_scoring_presets_range_chk CHECK (points_max >= points_base),
  CONSTRAINT m_scoring_presets_default_chk CHECK (NOT (is_default AND is_archived))
);
CREATE UNIQUE INDEX m_scoring_presets_default_uq ON m_scoring_presets (is_default) WHERE is_default;
-- Nilai awal (data, selanjutnya dikelola Admin)
INSERT INTO m_scoring_presets (name, points_base, points_max, is_default) VALUES
  ('Seimbang', 800, 1000, true),
  ('Kahoot Classic', 500, 1000, false);

CREATE TABLE m_scoring_settings (
  id smallint PRIMARY KEY CHECK (id = 1),
  active_formula text NOT NULL,
  min_points_base int NOT NULL CHECK (min_points_base >= 1),
  max_points_max int NOT NULL CHECK (max_points_max <= 1000000),
  network_pool_ms int NOT NULL CHECK (network_pool_ms BETWEEN 0 AND 600000),
  grace_question_ms int NOT NULL CHECK (grace_question_ms BETWEEN 0 AND 600000),
  grace_attempt_ms int NOT NULL CHECK (grace_attempt_ms BETWEEN 0 AND 600000),
  updated_at timestamptz NOT NULL DEFAULT now(),
  updated_by bigint REFERENCES m_admins ON DELETE SET NULL,
  CONSTRAINT m_scoring_settings_range_chk CHECK (max_points_max >= min_points_base)
);
-- Nilai awal = aturan Batch 3 (pool 30 dtk, grace 15 dtk/15 dtk)
INSERT INTO m_scoring_settings (id, active_formula, min_points_base, max_points_max, network_pool_ms, grace_question_ms, grace_attempt_ms)
VALUES (1, 'linear-v1', 100, 10000, 30000, 15000, 15000);

-- Kompetisi: nilai efektif (salinan dari preset atau kustom); preset hanya penanda audit
ALTER TABLE m_competitions
  ADD COLUMN points_base int,
  ADD COLUMN points_max int,
  ADD COLUMN id_scoring_preset bigint REFERENCES m_scoring_presets ON DELETE RESTRICT;
UPDATE m_competitions c SET points_base = p.points_base, points_max = p.points_max, id_scoring_preset = p.id_preset
  FROM m_scoring_presets p WHERE p.is_default;
ALTER TABLE m_competitions
  ALTER COLUMN points_base SET NOT NULL,
  ALTER COLUMN points_max SET NOT NULL,
  ADD CONSTRAINT m_competitions_points_chk CHECK (points_base >= 1 AND points_max <= 1000000 AND points_max >= points_base);

-- Snapshot attempt: ditulis sekali saat attempt dibuat. 'legacy' = dinilai sebelum Batch 3 (semua kolom NULL, tidak pernah dinilai ulang).
ALTER TABLE t_attempts
  ADD COLUMN scoring_formula text,
  ADD COLUMN points_base int,
  ADD COLUMN points_max int,
  ADD COLUMN duration_minutes int,
  ADD COLUMN weight_easy int,
  ADD COLUMN weight_medium int,
  ADD COLUMN weight_hard int,
  ADD COLUMN network_pool_ms int,
  ADD COLUMN grace_question_ms int,
  ADD COLUMN grace_attempt_ms int,
  ADD COLUMN id_scoring_preset bigint REFERENCES m_scoring_presets ON DELETE RESTRICT;

-- Attempt Batch 3 (clock_start terisi) hanya di-backfill bila TERBUKTI; bila tidak, migrasi dihentikan dan ditangani manual per id.
-- Bukti: tiap jawaban terkunci: benar -> 800..1000, salah/kosong -> 0, locked_at/spent_ms/elapsed_ms terisi.
-- Asal-usul nilai waktu: konstanta kode Batch 3 (pool 30.000 ms, grace 15.000/15.000 ms); durasi dan bobot dari kompetisinya (terkunci sejak attempt ada).
-- +goose StatementBegin
DO $$
DECLARE bad int;
BEGIN
  SELECT count(*) INTO bad FROM t_answers w JOIN t_attempts a USING (id_attempt)
   WHERE a.clock_start IS NOT NULL AND (w.locked_at IS NULL OR w.spent_ms IS NULL OR w.elapsed_ms IS NULL
     OR (w.is_correct AND w.point_earned NOT BETWEEN 800 AND 1000) OR (NOT w.is_correct AND w.point_earned <> 0));
  IF bad > 0 THEN
    RAISE EXCEPTION 'Migrasi dihentikan: % jawaban pada attempt ber-clock_start tidak memenuhi bukti skor v1.0; tangani manual per id', bad;
  END IF;
END $$;
-- +goose StatementEnd

UPDATE t_attempts SET scoring_formula = 'legacy' WHERE clock_start IS NULL;
UPDATE t_attempts a SET scoring_formula = 'linear-v1', points_base = 800, points_max = 1000, duration_minutes = c.duration_minutes,
    weight_easy = c.weight_easy, weight_medium = c.weight_medium, weight_hard = c.weight_hard,
    network_pool_ms = 30000, grace_question_ms = 15000, grace_attempt_ms = 15000
  FROM m_competitions c WHERE c.id_competition = a.id_competition AND a.clock_start IS NOT NULL;

ALTER TABLE t_attempts
  ALTER COLUMN scoring_formula SET NOT NULL,
  ADD CONSTRAINT t_attempts_snapshot_chk CHECK (
    (scoring_formula = 'legacy' AND points_base IS NULL AND points_max IS NULL AND duration_minutes IS NULL AND weight_easy IS NULL
       AND weight_medium IS NULL AND weight_hard IS NULL AND network_pool_ms IS NULL AND grace_question_ms IS NULL AND grace_attempt_ms IS NULL)
    OR (scoring_formula <> 'legacy' AND points_base IS NOT NULL AND points_max IS NOT NULL AND duration_minutes IS NOT NULL AND weight_easy IS NOT NULL
       AND weight_medium IS NOT NULL AND weight_hard IS NOT NULL AND network_pool_ms IS NOT NULL AND grace_question_ms IS NOT NULL AND grace_attempt_ms IS NOT NULL
       AND points_base >= 1 AND points_max >= points_base AND points_max <= 1000000 AND duration_minutes > 0
       AND weight_easy BETWEEN 1 AND 10 AND weight_medium BETWEEN 1 AND 10 AND weight_hard BETWEEN 1 AND 10
       AND network_pool_ms BETWEEN 0 AND 600000 AND grace_question_ms BETWEEN 0 AND 600000 AND grace_attempt_ms BETWEEN 0 AND 600000));

-- Batas waktu tiap soal, dibekukan bersama layout (seq). NULL = belum ada layout / attempt legacy.
ALTER TABLE t_attempt_questions ADD COLUMN limit_ms int CHECK (limit_ms > 0);

-- +goose Down
ALTER TABLE t_attempt_questions DROP COLUMN limit_ms;
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_snapshot_chk,
  DROP COLUMN id_scoring_preset, DROP COLUMN grace_attempt_ms, DROP COLUMN grace_question_ms, DROP COLUMN network_pool_ms,
  DROP COLUMN weight_hard, DROP COLUMN weight_medium, DROP COLUMN weight_easy, DROP COLUMN duration_minutes,
  DROP COLUMN points_max, DROP COLUMN points_base, DROP COLUMN scoring_formula;
ALTER TABLE m_competitions DROP CONSTRAINT m_competitions_points_chk,
  DROP COLUMN id_scoring_preset, DROP COLUMN points_max, DROP COLUMN points_base;
DROP TABLE m_scoring_settings;
DROP TABLE m_scoring_presets;
