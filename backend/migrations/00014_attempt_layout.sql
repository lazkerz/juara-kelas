-- +goose Up
-- Layout ujian per percobaan disimpan permanen (urutan soal + urutan opsi), tidak dihitung ulang dari seed.
-- Kolom nullable: percobaan lama dibuatkan layout-nya saat dibuka lagi (sekali, tidak pernah ditimpa).
ALTER TABLE t_attempt_questions
  ADD COLUMN seq int CHECK (seq > 0),
  ADD COLUMN option_order bigint[],
  ADD CONSTRAINT t_attempt_questions_layout_chk CHECK ((seq IS NULL) = (option_order IS NULL));
CREATE UNIQUE INDEX t_attempt_questions_seq_uq ON t_attempt_questions (id_attempt, seq) WHERE seq IS NOT NULL;

-- Identitas jawaban = id opsi (chosen_option huruf tetap diisi demi data lama).
ALTER TABLE t_answers ADD COLUMN id_option bigint REFERENCES m_question_options ON DELETE RESTRICT;

-- Backfill: (id_question, option_label) unik di m_question_options, jadi pencocokan tidak ambigu; yang tak cocok dibiarkan NULL.
UPDATE t_answers a SET id_option = o.id_option
FROM m_question_options o WHERE o.id_question = a.id_question AND o.option_label = a.chosen_option;

-- +goose StatementBegin
DO $$
DECLARE total int; filled int; kosong int; gagal int;
BEGIN
  SELECT count(*), count(id_option), count(*) FILTER (WHERE chosen_option IS NULL),
         count(*) FILTER (WHERE chosen_option IS NOT NULL AND id_option IS NULL)
    INTO total, filled, kosong, gagal FROM t_answers;
  RAISE NOTICE 'backfill t_answers.id_option: total=%, terisi=%, chosen_option kosong=%, GAGAL dicocokkan=%', total, filled, kosong, gagal;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE t_answers DROP COLUMN id_option;
DROP INDEX t_attempt_questions_seq_uq;
ALTER TABLE t_attempt_questions DROP CONSTRAINT t_attempt_questions_layout_chk, DROP COLUMN option_order, DROP COLUMN seq;
