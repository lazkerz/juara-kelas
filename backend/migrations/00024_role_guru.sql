-- +goose Up
-- Peran guru (PIC sekolah login sebagai guru): terikat tepat satu sekolah; peran lain tidak punya sekolah.
-- Sekolah yang masih punya akun guru tidak bisa dihapus (FK tanpa cascade).
ALTER TABLE m_admins
  DROP CONSTRAINT m_admins_role_check,
  ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin', 'superadmin', 'superdev', 'guru')),
  ADD COLUMN id_school bigint REFERENCES m_schools,
  ADD CONSTRAINT m_admins_guru_school_check CHECK ((role = 'guru') = (id_school IS NOT NULL));

-- +goose Down
-- Gagal (sengaja) selama masih ada akun guru: rollback tidak menghapus atau menaikkan akun diam-diam.
ALTER TABLE m_admins
  DROP CONSTRAINT m_admins_guru_school_check,
  DROP COLUMN id_school,
  DROP CONSTRAINT m_admins_role_check,
  ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin', 'superadmin', 'superdev'));
