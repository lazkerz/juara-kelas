-- +goose Up
-- Sisa tabel skema brief (hal. 4). Kolom mengikuti gambar; constraint UNIQUE pada t_* = dasar submit idempotent.
CREATE TABLE m_students (
  id_student bigserial PRIMARY KEY,
  nisn text NOT NULL UNIQUE,
  name text NOT NULL,
  gender text NOT NULL CHECK (gender IN ('L', 'P')),
  education_level text NOT NULL CHECK (education_level IN ('SD', 'SMP', 'SMA', 'SMK')),
  class text NOT NULL,
  id_school bigint NOT NULL REFERENCES m_schools ON DELETE RESTRICT,
  telkomsel_number text NOT NULL UNIQUE,
  status text NOT NULL DEFAULT 'inactive' CHECK (status IN ('active', 'inactive'))
);
CREATE INDEX m_students_school_idx ON m_students (id_school);

CREATE TABLE m_topics (
  id_topic bigserial PRIMARY KEY,
  id_subject bigint NOT NULL REFERENCES m_subjects ON DELETE RESTRICT,
  name text NOT NULL,
  UNIQUE (id_subject, name)
);

CREATE TABLE m_competitions (
  id_competition bigserial PRIMARY KEY,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  education_level text NOT NULL CHECK (education_level IN ('SD', 'SMP', 'SMA', 'SMK')),
  total_question int NOT NULL CHECK (total_question > 0),
  duration_minutes int NOT NULL CHECK (duration_minutes > 0),
  start_date date NOT NULL,
  end_date date NOT NULL CHECK (end_date >= start_date),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'finished'))
);

CREATE TABLE m_sessions (
  id_session bigserial PRIMARY KEY,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  session_no int NOT NULL,
  start_time timestamptz NOT NULL,
  end_time timestamptz NOT NULL CHECK (end_time > start_time),
  capacity int NOT NULL CHECK (capacity > 0),
  UNIQUE (id_competition, session_no)
);

CREATE TABLE m_questions (
  id_question bigserial PRIMARY KEY,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  id_topic bigint NOT NULL REFERENCES m_topics ON DELETE RESTRICT,
  difficulty text NOT NULL CHECK (difficulty IN ('easy', 'medium', 'hard')),
  question_text text NOT NULL,
  explanation text NOT NULL DEFAULT '',
  point int NOT NULL DEFAULT 1 CHECK (point > 0)
);
CREATE INDEX m_questions_competition_idx ON m_questions (id_competition);

CREATE TABLE m_question_options (
  id_option bigserial PRIMARY KEY,
  id_question bigint NOT NULL REFERENCES m_questions ON DELETE CASCADE,
  option_label text NOT NULL CHECK (option_label IN ('A', 'B', 'C', 'D')),
  option_text text NOT NULL,
  is_correct boolean NOT NULL DEFAULT false,
  UNIQUE (id_question, option_label)
);

CREATE TABLE t_attempts (
  id_attempt bigserial PRIMARY KEY,
  id_student bigint NOT NULL REFERENCES m_students ON DELETE RESTRICT,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE RESTRICT,
  id_session bigint NOT NULL REFERENCES m_sessions ON DELETE RESTRICT,
  start_time timestamptz NOT NULL,
  duration_seconds int NOT NULL DEFAULT 0,
  score_total int NOT NULL DEFAULT 0,
  correct_count int NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'finished')),
  UNIQUE (id_student, id_competition)
);
CREATE INDEX t_attempts_competition_idx ON t_attempts (id_competition);

CREATE TABLE t_answers (
  id_answer bigserial PRIMARY KEY,
  id_attempt bigint NOT NULL REFERENCES t_attempts ON DELETE CASCADE,
  id_question bigint NOT NULL REFERENCES m_questions ON DELETE RESTRICT,
  chosen_option text CHECK (chosen_option IN ('A', 'B', 'C', 'D')),
  is_correct boolean NOT NULL DEFAULT false,
  point_earned int NOT NULL DEFAULT 0,
  UNIQUE (id_attempt, id_question)
);

CREATE TABLE t_score_history (
  id_history bigserial PRIMARY KEY,
  id_student bigint NOT NULL REFERENCES m_students ON DELETE RESTRICT,
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE RESTRICT,
  score_total int NOT NULL,
  rank int NOT NULL,
  completion_time int NOT NULL, -- detik
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id_student, id_competition)
);

CREATE TABLE t_performance_summary (
  id_summary bigserial PRIMARY KEY,
  id_student bigint NOT NULL REFERENCES m_students ON DELETE RESTRICT,
  id_subject bigint NOT NULL REFERENCES m_subjects ON DELETE RESTRICT,
  correct_count int NOT NULL,
  total_question int NOT NULL,
  percentage numeric(5, 2) NOT NULL,
  recommendation_text text NOT NULL DEFAULT '',
  UNIQUE (id_student, id_subject)
);

-- +goose Down
DROP TABLE t_performance_summary;
DROP TABLE t_score_history;
DROP TABLE t_answers;
DROP TABLE t_attempts;
DROP TABLE m_question_options;
DROP TABLE m_questions;
DROP TABLE m_sessions;
DROP TABLE m_competitions;
DROP TABLE m_topics;
DROP TABLE m_students;
