-- +goose Up
-- Peran: admin < superadmin < superdev (superdev = hanya tim developer; tidak terlihat oleh peran lain).
ALTER TABLE m_admins
  ADD COLUMN role text NOT NULL DEFAULT 'admin' CHECK (role IN ('admin', 'superadmin', 'superdev')),
  ADD COLUMN name text NOT NULL DEFAULT '',
  ADD COLUMN is_active boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE m_admins DROP COLUMN is_active, DROP COLUMN name, DROP COLUMN role;
