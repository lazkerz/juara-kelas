-- +goose Up
-- Pengaturan skor kecepatan per kompetisi: bonus maks (% dari poin soal) dan bobot jatah waktu per tingkat kesulitan
-- (jatah per soal = durasi total dibagi menurut bobot). Nilai awal = perilaku sebelumnya (50%, 2:3:4).
ALTER TABLE m_competitions
  ADD COLUMN bonus_max_pct int NOT NULL DEFAULT 50 CHECK (bonus_max_pct BETWEEN 0 AND 100),
  ADD COLUMN weight_easy int NOT NULL DEFAULT 2 CHECK (weight_easy BETWEEN 1 AND 10),
  ADD COLUMN weight_medium int NOT NULL DEFAULT 3 CHECK (weight_medium BETWEEN 1 AND 10),
  ADD COLUMN weight_hard int NOT NULL DEFAULT 4 CHECK (weight_hard BETWEEN 1 AND 10);

-- +goose Down
ALTER TABLE m_competitions DROP COLUMN bonus_max_pct, DROP COLUMN weight_easy, DROP COLUMN weight_medium, DROP COLUMN weight_hard;
