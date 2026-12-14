-- +goose Up
-- Slot 'admin': gambar branding di Dashboard panel, hanya superdev yang boleh mengubah.
ALTER TABLE m_home_banners DROP CONSTRAINT m_home_banners_slot_check,
  ADD CONSTRAINT m_home_banners_slot_check CHECK (slot IN ('header', 'promo1', 'promo2', 'promo3', 'admin'));

-- +goose Down
-- Gambar Dashboard ikut hilang: slot lama tidak menerimanya.
DELETE FROM m_home_banners WHERE slot = 'admin';
ALTER TABLE m_home_banners DROP CONSTRAINT m_home_banners_slot_check,
  ADD CONSTRAINT m_home_banners_slot_check CHECK (slot IN ('header', 'promo1', 'promo2', 'promo3'));
