package competition

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SchoolCompStat: satu baris beranda guru. Angka peserta/selesai/rata-rata HANYA dari siswa sekolahnya; tanpa soal atau kunci.
type SchoolCompStat struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	Status       string  `json:"status"`
	StartDate    string  `json:"start_date"`
	EndDate      string  `json:"end_date"`
	Participants int     `json:"participants"`
	Finished     int     `json:"finished"`
	AvgScore     float64 `json:"avg_score"`
}

// SchoolStats: challenge sekolah itu + kompetisi yang diikutinya (aturan guruAccess), dengan angka dari studentIDs (siswa sekolah itu,
// diambil lewat modul school karena modul ini tidak membaca tabel siswa).
func SchoolStats(ctx context.Context, db *pgxpool.Pool, school int64, level string, studentIDs []int64) ([]SchoolCompStat, error) {
	rows, err := db.Query(ctx, `SELECT c.id_competition, c.name, c.kind, c.status, to_char(c.start_date,'YYYY-MM-DD'), to_char(c.end_date,'YYYY-MM-DD'),
			c.education_level, c.all_schools, ARRAY(SELECT id_school FROM m_competition_schools cs WHERE cs.id_competition=c.id_competition),
			count(DISTINCT a.id_student), count(DISTINCT a.id_student) FILTER (WHERE a.status='finished'),
			coalesce(avg(a.score_total) FILTER (WHERE a.status='finished'), 0)
		FROM m_competitions c LEFT JOIN t_attempts a ON a.id_competition=c.id_competition AND a.id_student = ANY($1)
		GROUP BY c.id_competition ORDER BY c.start_date DESC, c.id_competition DESC`, studentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SchoolCompStat{}
	for rows.Next() {
		var s SchoolCompStat
		var compLevel string
		var all bool
		var schools []int64
		if err := rows.Scan(&s.ID, &s.Name, &s.Kind, &s.Status, &s.StartDate, &s.EndDate, &compLevel, &all, &schools, &s.Participants, &s.Finished, &s.AvgScore); err != nil {
			return nil, err
		}
		if own, participates := guruAccess(s.Kind, s.Status, compLevel, all, schools, school, level); own || participates {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}
