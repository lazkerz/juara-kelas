package competition

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AdminRankRow struct {
	Rank      int // 0 = belum selesai
	StudentID int64
	SubjectID int64
	Status    string // in_progress | finished
	Score     int
	Seconds   int
}

type AdminRankSubject struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AdminRanking: hasil semua siswa di satu kompetisi (peringkat per mapel; kompetisi campuran = satu entri "Campuran"). Hanya skor dan
// waktu, bukan jawaban per soal. Peringkat memakai aturan yang sama dengan penilaian: skor tertinggi, lalu waktu tercepat; yang
// belum selesai tidak berperingkat. Nama siswa digabung di cmd/server (antarmodul lewat fungsi publik).
func AdminRanking(ctx context.Context, db *pgxpool.Pool, comp int64) ([]AdminRankSubject, []AdminRankRow, error) {
	rows, err := db.Query(ctx, `SELECT a.id_subject, s.name, a.id_student, a.status, a.score_total, coalesce(a.duration_seconds, 0),
		rank() OVER (PARTITION BY a.id_subject ORDER BY (a.status='finished') DESC, a.score_total DESC, coalesce(a.duration_seconds, 0))
		FROM t_attempts a JOIN m_subjects s USING (id_subject) WHERE a.id_competition=$1
		ORDER BY s.name, 1, 7, a.id_student`, comp)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	subs, seen, out := []AdminRankSubject{}, map[int64]bool{}, []AdminRankRow{}
	for rows.Next() {
		var r AdminRankRow
		var name string
		if err := rows.Scan(&r.SubjectID, &name, &r.StudentID, &r.Status, &r.Score, &r.Seconds, &r.Rank); err != nil {
			return nil, nil, err
		}
		if r.Status != "finished" {
			r.Rank = 0
		}
		if !seen[r.SubjectID] {
			seen[r.SubjectID] = true
			subs = append(subs, AdminRankSubject{ID: r.SubjectID, Name: name})
		}
		out = append(out, r)
	}
	return subs, out, rows.Err()
}
