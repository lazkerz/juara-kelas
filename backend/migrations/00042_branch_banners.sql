-- +goose Up
-- Gambar per Branch: Dashboard (untuk admin Branch, admin Cluster, dan guru di bawahnya) dan Beranda siswa (header + 3 promo siswa di branch itu).
-- Diubah admin Branch itu sendiri, admin pusat, dan superdev. Tanpa gambar branch, Beranda siswa memakai gambar pusat (m_home_banners).
CREATE TABLE m_branch_banners (
  id_branch bigint NOT NULL REFERENCES m_branches ON DELETE CASCADE,
  slot text NOT NULL CHECK (slot IN ('dashboard', 'header', 'promo1', 'promo2', 'promo3')),
  mime text NOT NULL CHECK (mime IN ('image/jpeg', 'image/png', 'image/webp')),
  data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 1048576),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (id_branch, slot)
);
-- Slot 'admin' kini gambar Dashboard milik admin pusat, 'superdev' milik superdev; masing-masing hanya diubah pemiliknya.
-- Gambar 'admin' yang sudah ada (diunggah superdev) disalin dulu jadi milik superdev.
ALTER TABLE m_home_banners DROP CONSTRAINT m_home_banners_slot_check,
  ADD CONSTRAINT m_home_banners_slot_check CHECK (slot IN ('header', 'promo1', 'promo2', 'promo3', 'admin', 'superdev'));
INSERT INTO m_home_banners (slot, mime, data) SELECT 'superdev', mime, data FROM m_home_banners WHERE slot = 'admin';

-- +goose Down
-- Gambar per Branch dan gambar Dashboard superdev ikut hilang; gambar pusat tidak disentuh.
DELETE FROM m_home_banners WHERE slot = 'superdev';
ALTER TABLE m_home_banners DROP CONSTRAINT m_home_banners_slot_check,
  ADD CONSTRAINT m_home_banners_slot_check CHECK (slot IN ('header', 'promo1', 'promo2', 'promo3', 'admin'));
DROP TABLE m_branch_banners;
