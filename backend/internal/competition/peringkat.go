package competition

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RankRow struct {
	Rank      int
	StudentID int64
	Score     int
}

// Finished: peringkat siswa baru dibuka sesudah kompetisi Selesai. Selama berlangsung peringkat berubah tiap kiriman dan mahal dihitung ulang
// untuk ribuan siswa. Kode yang tidak ditemukan dianggap belum selesai (Leaderboard-nya kosong).
func Finished(ctx context.Context, db *pgxpool.Pool, level, code string) (bool, error) {
	var status string
	err := db.QueryRow(ctx, `SELECT status FROM m_competitions WHERE public_code=$1 AND education_level=$2`, code, level).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return status == "finished", err
}

// Leaderboard: peringkat satu mapel di kompetisi (kode publik, jenjang siswa), skor tertinggi dulu lalu waktu tercepat
// (sama dengan submitAttempt). Mengembalikan `limit` teratas plus baris milik `me` bila di luar itu. Nama siswa digabung di cmd/server.
func Leaderboard(ctx context.Context, db *pgxpool.Pool, level, code string, mapel, me int64, limit int) ([]RankRow, error) {
	rows, err := db.Query(ctx, `SELECT rk, id_student, score_total FROM (
		SELECT a.id_student, a.score_total, rank() OVER (ORDER BY a.score_total DESC, a.duration_seconds) AS rk
		FROM t_attempts a JOIN m_competitions c USING (id_competition)
		WHERE c.public_code=$1 AND c.education_level=$2 AND a.id_subject=$3 AND a.status='finished') t
		WHERE rk<=$4 OR id_student=$5 ORDER BY rk, id_student`, code, level, mapel, limit, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RankRow{}
	for rows.Next() {
		var r RankRow
		if err := rows.Scan(&r.Rank, &r.StudentID, &r.Score); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RankAmong: peringkat `me` di antara siswa `ids` saja (dipakai untuk peringkat sekolah). 0 = belum selesai.
func RankAmong(ctx context.Context, db *pgxpool.Pool, level, code string, mapel, me int64, ids []int64) (int, error) {
	var rk int
	err := db.QueryRow(ctx, `SELECT rk FROM (
		SELECT a.id_student, rank() OVER (ORDER BY a.score_total DESC, a.duration_seconds) AS rk
		FROM t_attempts a JOIN m_competitions c USING (id_competition)
		WHERE c.public_code=$1 AND c.education_level=$2 AND a.id_subject=$3 AND a.status='finished' AND a.id_student=ANY($4)) t
		WHERE id_student=$5`, code, level, mapel, ids, me).Scan(&rk)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return rk, err
}
