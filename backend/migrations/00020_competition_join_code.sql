-- +goose Up
-- Kode gabung pendek (6 digit) untuk dibagikan/diketik siswa, mirip Kahoot. public_code (10 hex) tetap dipakai di URL API.
-- Hanya kompetisi yang belum selesai perlu unik; unik seluruh tabel lebih sederhana dan kolisi 6 digit tetap sangat jarang.
ALTER TABLE m_competitions ADD COLUMN join_code text;
-- +goose StatementBegin
DO $$
DECLARE r record; c text;
BEGIN
  FOR r IN SELECT id_competition FROM m_competitions LOOP
    LOOP
      c := lpad(floor(random() * 1000000)::int::text, 6, '0');
      EXIT WHEN NOT EXISTS (SELECT 1 FROM m_competitions WHERE join_code = c);
    END LOOP;
    UPDATE m_competitions SET join_code = c WHERE id_competition = r.id_competition;
  END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE m_competitions ALTER COLUMN join_code SET NOT NULL,
  ALTER COLUMN join_code SET DEFAULT lpad(floor(random() * 1000000)::int::text, 6, '0'),
  ADD CONSTRAINT m_competitions_join_code_chk CHECK (join_code ~ '^[0-9]{6}$');
CREATE UNIQUE INDEX m_competitions_join_code_idx ON m_competitions (join_code);

-- +goose Down
DROP INDEX m_competitions_join_code_idx;
ALTER TABLE m_competitions DROP COLUMN join_code;
