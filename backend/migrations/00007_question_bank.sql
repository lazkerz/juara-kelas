-- +goose Up
-- Bank soal: pengaturan kompetisi (mapel + jatah, acak), bacaan bersama, draf hasil impor PDF.
ALTER TABLE m_competitions
  ADD COLUMN shuffle_questions boolean NOT NULL DEFAULT true,
  ADD COLUMN shuffle_options boolean NOT NULL DEFAULT true;

CREATE TABLE m_competition_subjects (
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  id_subject bigint NOT NULL REFERENCES m_subjects ON DELETE RESTRICT,
  question_count int NOT NULL CHECK (question_count > 0),
  PRIMARY KEY (id_competition, id_subject)
);

-- Bacaan (teks/paragraf/puisi) yang dipakai bersama beberapa soal.
CREATE TABLE m_passages (
  id_passage bigserial PRIMARY KEY,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  title text NOT NULL DEFAULT '',
  body text NOT NULL
);

-- Satu berkas PDF yang diunggah ke satu kompetisi; sha256 mencegah unggahan ganda.
CREATE TABLE m_import_batches (
  id_batch bigserial PRIMARY KEY,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  filename text NOT NULL,
  sha256 text NOT NULL,
  total int NOT NULL,
  flagged int NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id_competition, sha256)
);

ALTER TABLE m_questions
  ADD COLUMN id_passage bigint REFERENCES m_passages ON DELETE SET NULL,
  ADD COLUMN id_batch bigint REFERENCES m_import_batches ON DELETE SET NULL,
  ADD COLUMN status text NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'published')),
  ADD COLUMN source text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'pdf')),
  ADD COLUMN source_no int,
  ADD COLUMN flags text[] NOT NULL DEFAULT '{}';
CREATE INDEX m_questions_batch_idx ON m_questions (id_batch);

-- +goose Down
ALTER TABLE m_questions DROP COLUMN flags, DROP COLUMN source_no, DROP COLUMN source, DROP COLUMN status, DROP COLUMN id_batch, DROP COLUMN id_passage;
DROP TABLE m_import_batches;
DROP TABLE m_passages;
DROP TABLE m_competition_subjects;
ALTER TABLE m_competitions DROP COLUMN shuffle_options, DROP COLUMN shuffle_questions;
