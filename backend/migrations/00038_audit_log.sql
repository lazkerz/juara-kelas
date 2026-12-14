-- +goose Up
-- Jejak audit panel (milik platform). Tanpa FK ke akun: jejak harus tetap ada sesudah akun dihapus.
CREATE TABLE t_audit_log (
  id_log bigserial PRIMARY KEY,
  at timestamptz NOT NULL DEFAULT now(),
  actor_id bigint,
  actor_role text NOT NULL DEFAULT '',
  actor_name text NOT NULL DEFAULT '',
  method text NOT NULL,
  path text NOT NULL,
  status int NOT NULL,
  ip text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT ''
);

-- hanya-tambah: mencegah aplikasi (termasuk bug) mengubah atau menghapus jejak. Pemilik tabel tetap bisa melepas pemicu ini.
-- +goose StatementBegin
CREATE FUNCTION t_audit_log_tolak() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'jejak audit hanya boleh ditambah';
END $$;
-- +goose StatementEnd
CREATE TRIGGER t_audit_log_hanya_tambah BEFORE UPDATE OR DELETE OR TRUNCATE ON t_audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION t_audit_log_tolak();

-- +goose Down
-- seluruh jejak ikut hilang
DROP TABLE t_audit_log;
DROP FUNCTION t_audit_log_tolak();
