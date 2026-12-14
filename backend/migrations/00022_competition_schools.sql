-- +goose Up
-- Sekolah peserta per kompetisi: siswa hanya bisa bergabung (kode/QR) bila sekolahnya terdaftar di sini.
CREATE TABLE m_competition_schools (
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  id_school bigint NOT NULL REFERENCES m_schools ON DELETE CASCADE,
  PRIMARY KEY (id_competition, id_school)
);
-- Kompetisi yang sudah ada: semua sekolah sejenjang (perilaku lama tidak berubah).
INSERT INTO m_competition_schools (id_competition, id_school)
SELECT c.id_competition, s.id_school FROM m_competitions c JOIN m_schools s ON s.education_level = c.education_level;

-- +goose Down
DROP TABLE m_competition_schools;
