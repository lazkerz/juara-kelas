-- +goose Up
-- Model soal: 'quiz' (timer per soal, jawaban dikunci berurutan) atau 'tka' (satu durasi, bebas pindah soal). Disalin ke attempt saat mulai.
ALTER TABLE m_competitions ADD COLUMN exam_mode text NOT NULL DEFAULT 'quiz' CHECK (exam_mode IN ('quiz', 'tka'));
ALTER TABLE t_attempts ADD COLUMN exam_mode text NOT NULL DEFAULT 'quiz' CHECK (exam_mode IN ('quiz', 'tka'));

-- +goose Down
ALTER TABLE t_attempts DROP COLUMN exam_mode;
ALTER TABLE m_competitions DROP COLUMN exam_mode;
