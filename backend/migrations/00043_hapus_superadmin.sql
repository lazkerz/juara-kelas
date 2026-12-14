-- +goose Up
-- Peran superadmin dihapus (keputusan rauf 2026-12-01). Akun superadmin yang masih ada dijadikan admin (hak yang sama atau lebih sempit).
UPDATE m_admins SET role = 'admin' WHERE role = 'superadmin';
ALTER TABLE m_admins DROP CONSTRAINT m_admins_role_check,
  ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin', 'superdev', 'guru', 'admin_branch', 'admin_cluster'));

-- +goose Down
-- Akun yang tadinya superadmin tidak dipulihkan (sekarang admin); hanya nilai peran yang kembali diterima.
ALTER TABLE m_admins DROP CONSTRAINT m_admins_role_check,
  ADD CONSTRAINT m_admins_role_check CHECK (role IN ('admin', 'superadmin', 'superdev', 'guru', 'admin_branch', 'admin_cluster'));
