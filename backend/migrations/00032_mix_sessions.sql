-- +goose Up
-- Sesi kompetisi Campuran: 3 gelombang (jam dinding WIB, close = batas MULAI). Tanpa baris = mengikuti tanggal acara.
-- Tabel sendiri, bukan m_sessions: m_sessions sudah berisi baris (seed/publish) yang selama ini tidak membatasi siapa pun.
CREATE TABLE m_mix_sessions (
  id_competition bigint NOT NULL REFERENCES m_competitions ON DELETE CASCADE,
  session_no smallint NOT NULL CHECK (session_no BETWEEN 1 AND 3),
  session_open timestamp NOT NULL,
  session_close timestamp NOT NULL CHECK (session_close > session_open),
  PRIMARY KEY (id_competition, session_no)
);

-- +goose Down
DROP TABLE m_mix_sessions;
