-- +goose Up
-- Siswa harus memasukkan kode gabung (atau memindai QR) untuk membuka kompetisi. Siswa yang sudah punya attempt dianggap sudah bergabung.
CREATE TABLE t_competition_joins (
  id_student bigint NOT NULL REFERENCES m_students ON DELETE CASCADE,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  joined_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (id_student, id_competition)
);

-- +goose Down
DROP TABLE t_competition_joins;
