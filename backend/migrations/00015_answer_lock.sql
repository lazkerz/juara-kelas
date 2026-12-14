-- +goose Up
-- Batch 3: jawaban dikunci per soal di server. Semua kolom nullable; is_correct & point_earned sudah ada di t_answers sejak 00005.
-- clock_start kosong = percobaan sebelum Batch 3 (tidak diubah otomatis; kode menolaknya dengan 409 sampai penanganannya diputuskan).
ALTER TABLE t_attempts ADD COLUMN clock_start timestamptz;
ALTER TABLE t_answers
  ADD COLUMN locked_at timestamptz,                    -- waktu terima server saat soal dikunci
  ADD COLUMN spent_ms int CHECK (spent_ms >= 0),       -- waktu pengerjaan yang dilaporkan klien (sudah dibatasi)
  ADD COLUMN elapsed_ms int CHECK (elapsed_ms >= 0);   -- waktu efektif yang dipakai menghitung bonus

-- +goose Down
ALTER TABLE t_answers DROP COLUMN elapsed_ms, DROP COLUMN spent_ms, DROP COLUMN locked_at;
ALTER TABLE t_attempts DROP COLUMN clock_start;
