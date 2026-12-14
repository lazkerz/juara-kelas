-- +goose Up
-- Challenge = kompetisi lingkup satu sekolah (tepat satu baris di m_competition_schools); kompetisi biasa tetap 'kompetisi'.
ALTER TABLE m_competitions ADD COLUMN kind text NOT NULL DEFAULT 'kompetisi' CHECK (kind IN ('kompetisi', 'challenge'));

-- +goose Down
ALTER TABLE m_competitions DROP COLUMN kind;
