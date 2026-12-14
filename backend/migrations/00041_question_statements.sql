-- +goose Up
-- Jenis soal statements: tabel pernyataan Benar/Salah dalam satu soal. Tiap pernyataan = satu baris m_question_options (2-4),
-- is_correct = kuncinya Benar. Jawaban di t_answers.id_options: id positif = siswa memilih Benar, negatif = Salah.
ALTER TABLE m_questions DROP CONSTRAINT m_questions_question_type_check;
ALTER TABLE m_questions ADD CONSTRAINT m_questions_question_type_check CHECK (question_type IN ('single', 'multi', 'truefalse', 'statements'));

-- +goose Down
-- Gagal (sengaja) selama masih ada soal statements.
ALTER TABLE m_questions DROP CONSTRAINT m_questions_question_type_check;
ALTER TABLE m_questions ADD CONSTRAINT m_questions_question_type_check CHECK (question_type IN ('single', 'multi', 'truefalse'));
