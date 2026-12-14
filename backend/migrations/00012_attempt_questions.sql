-- +goose Up
-- Daftar soal yang dilayani ke satu percobaan (snapshot saat mulai): admin boleh menambah soal/mapel di tengah kompetisi
-- tanpa mengubah ujian siswa yang sedang mengerjakan. Percobaan lama tanpa baris di sini dibuat snapshot-nya saat dibuka lagi.
CREATE TABLE t_attempt_questions (
  id_attempt bigint NOT NULL REFERENCES t_attempts ON DELETE CASCADE,
  id_question bigint NOT NULL REFERENCES m_questions ON DELETE RESTRICT,
  PRIMARY KEY (id_attempt, id_question)
);

-- +goose Down
DROP TABLE t_attempt_questions;
