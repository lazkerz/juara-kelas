-- +goose Up
-- Jenis soal: single = PG biasa (semua soal lama), multi = PG kompleks (2-3 kunci), truefalse = Benar/Salah (pilihan A=Benar, B=Salah).
-- t_answers.id_options hanya diisi untuk jawaban soal multi (id opsi terurut); soal lain tetap memakai id_option + chosen_option.
ALTER TABLE m_questions ADD COLUMN question_type text NOT NULL DEFAULT 'single' CHECK (question_type IN ('single', 'multi', 'truefalse'));
ALTER TABLE t_answers ADD COLUMN id_options bigint[];

-- +goose Down
-- Gagal (sengaja) selama ada soal jenis baru: tanpa penanda jenis, kuncinya akan dinilai salah diam-diam.
ALTER TABLE m_questions ADD CONSTRAINT m_questions_rollback_chk CHECK (question_type = 'single');
ALTER TABLE m_questions DROP CONSTRAINT m_questions_rollback_chk, DROP COLUMN question_type;
ALTER TABLE t_answers DROP COLUMN id_options;
