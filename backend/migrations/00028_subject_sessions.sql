-- +goose Up
-- Sesi per mapel (jam dinding WIB). Kosong = mapel mengikuti tanggal acara.
-- Menurut jam: session_close = batas MULAI. Menurut hari: close = hari terakhir 23.59, batas mulai = close dikurangi durasi.
ALTER TABLE m_competitions ADD COLUMN session_by_day boolean NOT NULL DEFAULT false;
ALTER TABLE m_competition_subjects
  ADD COLUMN session_open timestamp,
  ADD COLUMN session_close timestamp,
  ADD CONSTRAINT m_competition_subjects_session_check CHECK ((session_open IS NULL) = (session_close IS NULL) AND session_close > session_open);

-- +goose Down
ALTER TABLE m_competition_subjects DROP CONSTRAINT m_competition_subjects_session_check, DROP COLUMN session_open, DROP COLUMN session_close;
ALTER TABLE m_competitions DROP COLUMN session_by_day;
