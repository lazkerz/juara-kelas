-- +goose Up
-- Mapel milik wilayah: dibuat admin Branch atau Cluster dan hanya terlihat/terpakai di wilayahnya (rauf 2026-12-01).
-- Pemilik: keduanya NULL = pusat (semua wilayah); id_branch saja = milik branch; id_branch + id_cluster = milik cluster itu (di dalam branch-nya).
-- Nama mapel tetap unik per jenjang di seluruh pemilik (UNIQUE lama tidak diubah), jadi wilayah tidak bisa membuat nama yang sudah dipakai.
ALTER TABLE m_subjects
  ADD COLUMN id_branch bigint REFERENCES m_branches ON DELETE RESTRICT,
  ADD COLUMN id_cluster bigint REFERENCES m_clusters ON DELETE RESTRICT,
  ADD CONSTRAINT m_subjects_owner_check CHECK (id_cluster IS NULL OR id_branch IS NOT NULL);

-- +goose Down
-- Gagal (sengaja) selama masih ada mapel milik wilayah: kolom pemilik tidak boleh hilang diam-diam (mapelnya akan jadi milik pusat).
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM m_subjects WHERE id_branch IS NOT NULL) THEN
    RAISE EXCEPTION 'masih ada mapel milik wilayah; hapus atau jadikan milik pusat dulu';
  END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE m_subjects DROP CONSTRAINT m_subjects_owner_check, DROP COLUMN id_cluster, DROP COLUMN id_branch;
