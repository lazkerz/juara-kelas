-- +goose Up
-- Peran wilayah: admin_branch (satu branch) dan admin_cluster (satu cluster). Cakupan wajib ada dan hanya milik perannya.
ALTER TABLE m_admins ADD COLUMN id_branch bigint REFERENCES m_branches ON DELETE RESTRICT,
  ADD COLUMN id_cluster bigint REFERENCES m_clusters ON DELETE RESTRICT;
ALTER TABLE m_admins DROP CONSTRAINT m_admins_role_check;
ALTER TABLE m_admins ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin','superadmin','superdev','guru','admin_branch','admin_cluster')),
  ADD CONSTRAINT m_admins_branch_check CHECK ((role = 'admin_branch') = (id_branch IS NOT NULL)),
  ADD CONSTRAINT m_admins_cluster_check CHECK ((role = 'admin_cluster') = (id_cluster IS NOT NULL));

-- +goose Down
-- sengaja gagal bila masih ada akun wilayah (tidak menghapus akun diam-diam): hapus atau ubah dulu akunnya
ALTER TABLE m_admins DROP CONSTRAINT m_admins_role_check;
ALTER TABLE m_admins ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin','superadmin','superdev','guru'));
ALTER TABLE m_admins DROP CONSTRAINT m_admins_branch_check, DROP CONSTRAINT m_admins_cluster_check,
  DROP COLUMN id_branch, DROP COLUMN id_cluster;
