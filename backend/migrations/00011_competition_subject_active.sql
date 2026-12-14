-- +goose Up
-- Saklar On/Off mapel per kompetisi: siswa hanya melihat mapel yang On. Default On (kompetisi lama tidak berubah).
ALTER TABLE m_competition_subjects ADD COLUMN is_active boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE m_competition_subjects DROP COLUMN is_active;
