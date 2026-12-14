-- +goose Up
-- Tingkat Area di atas m_territories (di layar disebut "Region"): Area > Region > Branch > Cluster > Kota.
CREATE TABLE m_areas (
  id_area bigserial PRIMARY KEY,
  name text NOT NULL UNIQUE
);
ALTER TABLE m_territories ADD COLUMN id_area bigint REFERENCES m_areas ON DELETE RESTRICT;
-- data lama (bila ada) ditampung dulu; ganti nama atau pindahkan sesudahnya
INSERT INTO m_areas (name) SELECT 'Belum dipetakan' WHERE EXISTS (SELECT 1 FROM m_territories);
UPDATE m_territories SET id_area = (SELECT id_area FROM m_areas WHERE name = 'Belum dipetakan');
ALTER TABLE m_territories ALTER COLUMN id_area SET NOT NULL;

-- +goose Down
-- nama dan pembagian Area ikut hilang; Region ke bawah utuh
ALTER TABLE m_territories DROP COLUMN id_area;
DROP TABLE m_areas;
