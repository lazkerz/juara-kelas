-- +goose Up
-- Gambar Beranda siswa yang diunggah admin: satu header dan maksimal 3 promo.
CREATE TABLE m_home_banners (
  slot text PRIMARY KEY CHECK (slot IN ('header', 'promo1', 'promo2', 'promo3')),
  mime text NOT NULL CHECK (mime IN ('image/jpeg', 'image/png', 'image/webp')),
  data bytea NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 1048576),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE m_home_banners;
