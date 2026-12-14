-- +goose Up
-- all_schools: semua sekolah sejenjang ikut, termasuk yang ditambahkan nanti (m_competition_schools dikosongkan). Hanya kompetisi:
-- challenge selalu tepat satu sekolah. created_by: akun panel pembuat (NULL untuk data lama atau akunnya sudah dihapus).
ALTER TABLE m_competitions
  ADD COLUMN all_schools boolean NOT NULL DEFAULT false,
  ADD COLUMN created_by bigint REFERENCES m_admins ON DELETE SET NULL,
  ADD CONSTRAINT m_competitions_all_schools_chk CHECK (NOT (all_schools AND kind = 'challenge'));

-- +goose Down
-- Gagal (sengaja) selama ada kompetisi "semua sekolah": tanpa penanda itu pesertanya akan hilang diam-diam.
ALTER TABLE m_competitions ADD CONSTRAINT m_competitions_rollback_chk CHECK (NOT all_schools);
ALTER TABLE m_competitions
  DROP CONSTRAINT m_competitions_rollback_chk,
  DROP CONSTRAINT m_competitions_all_schools_chk,
  DROP COLUMN created_by,
  DROP COLUMN all_schools;
