-- +goose Up
-- Status sekolah (Negeri/Swasta). Kosong = belum diisi (data lama).
ALTER TABLE m_schools ADD COLUMN ownership text NOT NULL DEFAULT '' CHECK (ownership IN ('', 'Negeri', 'Swasta'));

-- +goose Down
ALTER TABLE m_schools DROP COLUMN ownership;
