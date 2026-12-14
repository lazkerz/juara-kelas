package competition

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CompStat struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	Participants int     `json:"participants"`
	Finished     int     `json:"finished"`
	AvgScore     float64 `json:"avg_score"`
	MaxScore     int     `json:"max_score"`
}

type Bucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type SubjectStat struct {
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

// StatsResult: ringkasan kompetisi untuk dashboard admin (antarmodul hanya lewat fungsi ini).
type StatsResult struct {
	Competitions   int           `json:"competitions"`
	Attempts       int           `json:"attempts"`
	List           []CompStat    `json:"list"`
	DistributionOf string        `json:"distribution_of"` // nama kompetisi terbaru yang sudah ada hasilnya
	Distribution   []Bucket      `json:"distribution"`    // sebaran nilai dalam persen dari skor maksimum
	LegacyCount    int           `json:"legacy_count"`    // attempt dalam histogram yang dinilai aturan lama (penyebutnya ESTIMASI)
	Unscorable     int           `json:"unscorable"`      // attempt selesai yang penyebutnya tak dapat dihitung (tidak masuk kelompok mana pun)
	OverEstimate   int           `json:"over_estimate"`   // skor melebihi penyebut (masuk kelompok teratas)
	Subjects       []SubjectStat `json:"subjects"`
}

// StatsView: batas data dashboard. Nilai kosong = tidak ada satu pun (default tolak).
type StatsView struct {
	All      bool
	Role     string
	School   int64            // sekolah akun guru
	Area     map[int64]string // sekolah dalam cakupan -> jenjang
	Students []int64          // siswa dalam cakupan (dari modul school); angka hanya dihitung dari mereka
}

func (v StatsView) sees(kind, status, level string, allSchools bool, schools []int64) bool {
	if v.All {
		return true
	}
	own, participates := areaAccess(v.Role, v.School, v.Area, kind, status, level, allSchools, schools)
	return own || participates
}

func Stats(ctx context.Context, db *pgxpool.Pool, v StatsView) (StatsResult, error) {
	out := StatsResult{List: []CompStat{}, Distribution: []Bucket{}, Subjects: []SubjectStat{}}
	rows, err := db.Query(ctx, `SELECT c.id_competition, c.name, c.status, count(DISTINCT a.id_student),
			count(DISTINCT a.id_student) FILTER (WHERE a.status='finished'),
			coalesce(avg(a.score_total) FILTER (WHERE a.status='finished'), 0),
			coalesce(max(a.score_total) FILTER (WHERE a.status='finished'), 0),
			c.kind, c.education_level, c.all_schools, ARRAY(SELECT id_school FROM m_competition_schools cs WHERE cs.id_competition=c.id_competition)
		FROM m_competitions c LEFT JOIN t_attempts a ON a.id_competition=c.id_competition AND ($1::bool OR a.id_student = ANY($2))
		GROUP BY c.id_competition ORDER BY c.start_date, c.id_competition`, v.All, v.Students)
	if err != nil {
		return out, err
	}
	var latest *CompStat
	for rows.Next() {
		var c CompStat
		var kind, level string
		var all bool
		var schools []int64
		if err := rows.Scan(&c.ID, &c.Name, &c.Status, &c.Participants, &c.Finished, &c.AvgScore, &c.MaxScore, &kind, &level, &all, &schools); err != nil {
			rows.Close()
			return out, err
		}
		if !v.sees(kind, c.Status, level, all, schools) {
			continue
		}
		out.List = append(out.List, c)
		out.Attempts += c.Participants
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Competitions = len(out.List)
	for i := range out.List {
		if out.List[i].Finished > 0 {
			latest = &out.List[i]
		}
	}

	if latest != nil {
		out.DistributionOf = latest.Name
		counts := make([]int, 5)
		// Skor maksimum dihitung PER ATTEMPT dari soal yang benar-benar dikerjakan attempt itu (bukan semua soal bank), menurut scoring_formula:
		//   linear-v1, tiered-v1: jumlah poin maksimal tiap soal attempt (per soal bila ada, selain itu points_max attempt);
		//   legacy   : ESTIMASI sum(m_questions.point) x (100 + bonus_max_pct)/100 atas soal attempt (t_attempt_questions bila ada, selain itu soal pada t_answers).
		// Hanya SELECT (statistik tampilan): skor tersimpan tidak dihitung ulang. Penyebut kosong/NULL/<=0 -> bucket NULL = tak dapat dihitung,
		// tidak pernah dijadikan persentase. Nama rumus tak dikenal juga tak dapat dihitung.
		rows, err = db.Query(ctx, `WITH att AS (
				SELECT a.id_attempt, a.score_total, a.scoring_formula, a.points_max, c.bonus_max_pct, a.exam_mode
				FROM t_attempts a JOIN m_competitions c USING (id_competition) WHERE a.id_competition=$1 AND a.status='finished'
					AND ($2::bool OR a.id_student = ANY($3))
			), den AS (
				SELECT att.id_attempt, att.score_total, att.scoring_formula = 'legacy' AS legacy,
					CASE CASE WHEN att.exam_mode = 'tka' THEN 'tka' ELSE att.scoring_formula END
						WHEN 'tka' THEN 100::numeric
						WHEN 'linear-v1' THEN (SELECT sum(coalesce(aq.points_max, att.points_max)) FROM t_attempt_questions aq WHERE aq.id_attempt=att.id_attempt AND aq.seq IS NOT NULL)::numeric
						WHEN 'tiered-v1' THEN (SELECT sum(coalesce(aq.points_max, att.points_max)) FROM t_attempt_questions aq WHERE aq.id_attempt=att.id_attempt AND aq.seq IS NOT NULL)::numeric
						WHEN 'legacy' THEN CASE WHEN EXISTS (SELECT 1 FROM t_attempt_questions x WHERE x.id_attempt=att.id_attempt)
								THEN (SELECT sum(q.point) FROM t_attempt_questions x JOIN m_questions q USING (id_question) WHERE x.id_attempt=att.id_attempt)
								ELSE (SELECT sum(q.point) FROM t_answers w JOIN m_questions q USING (id_question) WHERE w.id_attempt=att.id_attempt) END
							* (100 + att.bonus_max_pct) / 100.0
					END AS den
				FROM att
			)
			SELECT CASE WHEN den > 0 THEN least(4, floor(score_total * 5 / den))::int END AS b, count(*), count(*) FILTER (WHERE legacy),
				count(*) FILTER (WHERE den > 0 AND score_total > den)
			FROM den GROUP BY 1`, latest.ID, v.All, v.Students)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var b *int
			var n, legacy, over int
			if err := rows.Scan(&b, &n, &legacy, &over); err != nil {
				rows.Close()
				return out, err
			}
			if b == nil {
				out.Unscorable += n
			} else {
				counts[*b] = n
			}
			out.LegacyCount += legacy
			out.OverEstimate += over
		}
		rows.Close()
		for i, n := range counts {
			out.Distribution = append(out.Distribution, Bucket{fmt.Sprintf("%d-%d%%", i*20, (i+1)*20), n})
		}
	}

	rows, err = db.Query(ctx, `SELECT s.name, round(avg(p.percentage), 1) FROM t_performance_summary p
		JOIN m_subjects s USING (id_subject) WHERE $1::bool OR p.id_student = ANY($2)
		GROUP BY s.id_subject ORDER BY 2 DESC, s.name`, v.All, v.Students)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var s SubjectStat
		if err := rows.Scan(&s.Name, &s.Pct); err != nil {
			return out, err
		}
		out.Subjects = append(out.Subjects, s)
	}
	return out, rows.Err()
}
