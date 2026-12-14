-- +goose Up
CREATE TABLE m_schools (
  id_school bigserial PRIMARY KEY,
  npsn text NOT NULL UNIQUE,
  name text NOT NULL,
  education_level text NOT NULL CHECK (education_level IN ('SD', 'SMP', 'SMA', 'SMK')),
  id_city bigint NOT NULL REFERENCES m_cities ON DELETE RESTRICT,
  address text NOT NULL DEFAULT ''
);
CREATE TABLE m_school_pics (
  id_pic bigserial PRIMARY KEY,
  id_school bigint NOT NULL REFERENCES m_schools ON DELETE CASCADE,
  name text NOT NULL,
  email text NOT NULL DEFAULT '',
  phone text NOT NULL,
  document_role text NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE m_school_pics;
DROP TABLE m_schools;
