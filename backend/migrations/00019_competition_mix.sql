-- +goose Up
-- Kompetisi campuran: satu kuis berisi soal acak dari beberapa mapel (kuota per mapel tetap dari m_competition_subjects).
-- Attempt/skor/peringkat memakai satu "mapel" khusus bernama Campuran per jenjang, jadi kunci (siswa, kompetisi, mapel) dan peringkat tidak berubah.
ALTER TABLE m_competitions ADD COLUMN mix boolean NOT NULL DEFAULT false;
ALTER TABLE m_subjects ADD COLUMN is_mix boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX m_subjects_mix_uq ON m_subjects (education_level) WHERE is_mix;
INSERT INTO m_subjects (name, education_level, is_mix) SELECT 'Campuran', l, true FROM unnest(ARRAY['SD', 'SMP', 'SMA', 'SMK']) AS l;

-- +goose Down
-- Gagal keras bila sudah ada kompetisi campuran atau attempt campuran (datanya tak bisa dipetakan balik ke satu mapel).
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM m_competitions WHERE mix) OR EXISTS (SELECT 1 FROM t_attempts a JOIN m_subjects s USING (id_subject) WHERE s.is_mix) THEN
    RAISE EXCEPTION 'Down 00019 dihentikan: ada kompetisi/attempt campuran';
  END IF;
END $$;
-- +goose StatementEnd
DELETE FROM m_subjects WHERE is_mix;
DROP INDEX m_subjects_mix_uq;
ALTER TABLE m_subjects DROP COLUMN is_mix;
ALTER TABLE m_competitions DROP COLUMN mix;
