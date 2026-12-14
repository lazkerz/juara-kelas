-- +goose Up
-- Kuis dipecah per mapel: 1 mapel = 1 attempt/skor sendiri (bukan 1 attempt untuk seluruh kompetisi).
-- id_subject nullable: baris lama (sebelum pemisahan ini) tetap ada, tidak dibackfill (mustahil dibagi per mapel
-- karena sudah tercampur), dianggap riwayat lama dan tidak dipakai alur baru.
ALTER TABLE t_attempts ADD COLUMN id_subject bigint REFERENCES m_subjects ON DELETE RESTRICT;
ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_id_student_id_competition_key;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_id_student_id_competition_id_subject_key UNIQUE (id_student, id_competition, id_subject);

ALTER TABLE t_score_history ADD COLUMN id_subject bigint REFERENCES m_subjects ON DELETE RESTRICT;
ALTER TABLE t_score_history DROP CONSTRAINT t_score_history_id_student_id_competition_key;
ALTER TABLE t_score_history ADD CONSTRAINT t_score_history_id_student_id_competition_id_subject_key UNIQUE (id_student, id_competition, id_subject);

-- +goose Down
ALTER TABLE t_score_history DROP CONSTRAINT t_score_history_id_student_id_competition_id_subject_key;
ALTER TABLE t_score_history ADD CONSTRAINT t_score_history_id_student_id_competition_key UNIQUE (id_student, id_competition);
ALTER TABLE t_score_history DROP COLUMN id_subject;

ALTER TABLE t_attempts DROP CONSTRAINT t_attempts_id_student_id_competition_id_subject_key;
ALTER TABLE t_attempts ADD CONSTRAINT t_attempts_id_student_id_competition_key UNIQUE (id_student, id_competition);
ALTER TABLE t_attempts DROP COLUMN id_subject;
