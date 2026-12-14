-- +goose Up
CREATE TABLE m_subjects (
  id_subject bigserial PRIMARY KEY,
  name text NOT NULL,
  education_level text NOT NULL CHECK (education_level IN ('SD', 'SMP', 'SMA', 'SMK')),
  UNIQUE (education_level, name)
);

-- +goose Down
DROP TABLE m_subjects;
