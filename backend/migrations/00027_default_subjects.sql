-- +goose Up
-- Mapel dasar jenjang SD, SMP, SMK (sebelumnya hanya SMA yang terisi, lewat seed). Mapel yang sudah ada tidak diubah.
INSERT INTO m_subjects (name, education_level)
SELECT n, l FROM unnest(ARRAY['SD', 'SMP', 'SMK']) AS l, unnest(ARRAY['Matematika', 'Bahasa Indonesia', 'Bahasa Inggris', 'PPKn']) AS n
UNION ALL
SELECT n, l FROM unnest(ARRAY['SD', 'SMP']) AS l, unnest(ARRAY['IPA', 'IPS']) AS n
ON CONFLICT (education_level, name) DO NOTHING;

-- +goose Down
-- Sengaja kosong: sebagian mapel mungkin sudah ada sebelumnya atau sudah dipakai soal.
SELECT 1;
