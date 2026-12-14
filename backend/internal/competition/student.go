package competition

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type HistoryItem struct {
	Competition    string    `json:"competition"`
	Subject        string    `json:"subject"` // kosong untuk riwayat lama sebelum kuis dipecah per mapel
	Score          int       `json:"score"`
	Rank           int       `json:"rank"`
	CompletionTime int       `json:"completion_time"` // detik
	At             time.Time `json:"at"`
	Code           string    `json:"code"`                 // kode publik acara (dua acara bisa bernama sama)
	Kind           string    `json:"kind"`                 // kompetisi | challenge
	Ended          bool      `json:"ended"`                // acara sudah Selesai
	Complete       bool      `json:"complete"`             // semua mapel yang dibuka sudah diselesaikan siswa ini
	PoinStandar    bool      `json:"points_by_difficulty"` // skor dihitung dengan Poin Standar; hanya ini yang masuk total di Beranda
}

type SubjectResult struct {
	Kind           string  `json:"kind"`
	Subject        string  `json:"subject"`
	Correct        int     `json:"correct"`
	Total          int     `json:"total"`
	Pct            float64 `json:"pct"`
	Recommendation string  `json:"recommendation"`
}

// Emblem: dihitung saat dibuka, tidak disimpan (docs/rancangan-emblem-leaderboard.md). Diraih bila Have >= Need.
type Emblem struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
	Have int    `json:"have"`
	Need int    `json:"need"`
}

type StudentResult struct {
	History  []HistoryItem   `json:"history"`
	Subjects []SubjectResult `json:"subjects"`
	Emblems  []Emblem        `json:"emblems"`
}

// studentEmblems: Pemburu Poin mengikuti total "Poin" (Poin Standar, termasuk Challenge); emblem lain dari Kompetisi saja.
// Hasil mapel = soal satu mapel dalam satu attempt selesai, minimal 10 soal, benar >= 80% (tak dijawab = salah).
// shortcut: kelompok mapel dicocokkan dari nama; bila Admin memakai nama lain, tambahkan kolom kelompok di m_subjects.
func studentEmblems(ctx context.Context, db *pgxpool.Pool, studentID int64, history []HistoryItem) ([]Emblem, error) {
	var mtk, sains, literasi, sulit, mapel, sempurna, poin int
	err := db.QueryRow(ctx, `WITH jawaban AS (
			SELECT a.id_attempt, s.name, q.difficulty, coalesce(ans.is_correct, false) AS ok
			FROM t_attempts a JOIN m_competitions c ON c.id_competition=a.id_competition AND c.status<>'draft' AND c.kind='kompetisi'
			JOIN t_attempt_questions aq ON aq.id_attempt=a.id_attempt
			JOIN m_questions q ON q.id_question=aq.id_question JOIN m_topics tp ON tp.id_topic=q.id_topic JOIN m_subjects s ON s.id_subject=tp.id_subject
			LEFT JOIN t_answers ans ON ans.id_attempt=a.id_attempt AND ans.id_question=aq.id_question
			WHERE a.id_student=$1 AND a.status='finished'),
		per_mapel AS (SELECT name, count(*) AS soal, count(*) FILTER (WHERE ok) AS benar FROM jawaban GROUP BY id_attempt, name)
		SELECT count(*) FILTER (WHERE soal >= 10 AND benar * 5 >= soal * 4 AND name='Matematika'),
			count(*) FILTER (WHERE soal >= 10 AND benar * 5 >= soal * 4 AND name IN ('IPA','Biologi','Fisika','Kimia')),
			count(*) FILTER (WHERE soal >= 10 AND benar * 5 >= soal * 4 AND name IN ('Bahasa Indonesia','Bahasa Inggris')),
			(SELECT count(*) FROM jawaban WHERE ok AND difficulty IN ('hard','very_hard')),
			count(DISTINCT name),
			count(*) FILTER (WHERE soal >= 10 AND benar = soal)
		FROM per_mapel`, studentID).Scan(&mtk, &sains, &literasi, &sulit, &mapel, &sempurna)
	for _, h := range history {
		if h.PoinStandar {
			poin += h.Score
		}
	}
	return []Emblem{
		{"Penjelajah Mapel", "Selesaikan kuis di 3 mapel berbeda", mapel, 3},
		{"Tepat Sasaran", "Semua benar di 1 hasil mapel (min. 10 soal)", sempurna, 1},
		{"Pemburu Poin", "1.000 poin dari Poin Standar", poin, 1000},
		{"Math Master", "3 hasil Matematika, benar min. 80%", mtk, 3},
		{"Science Explorer", "3 hasil IPA/Biologi/Fisika/Kimia, benar min. 80%", sains, 3},
		{"Literasi Hebat", "3 hasil Bahasa Indonesia/Inggris, benar min. 80%", literasi, 3},
		{"Problem Solver", "20 soal Sulit/Sangat Sulit benar", sulit, 20},
	}, err
}

// StudentResults: riwayat skor + ringkasan per mapel milik satu siswa (antarmodul hanya lewat fungsi ini).
func StudentResults(ctx context.Context, db *pgxpool.Pool, studentID int64) (StudentResult, error) {
	out := StudentResult{History: []HistoryItem{}, Subjects: []SubjectResult{}}
	// peringkat dihitung ulang dengan aturan yang sama dengan Leaderboard (t_score_history.rank hanya keadaan saat dikirim,
	// dipakai bila tidak ada percobaannya, mis. riwayat lama)
	rows, err := db.Query(ctx, `WITH peringkat AS (SELECT id_student, id_competition, id_subject,
			rank() OVER (PARTITION BY id_competition, id_subject ORDER BY score_total DESC, duration_seconds) AS rk FROM t_attempts
			WHERE status='finished' AND id_competition IN (SELECT h2.id_competition FROM t_score_history h2 JOIN m_competitions c2 USING (id_competition) WHERE h2.id_student=$1 AND c2.status='finished'))
		SELECT c.name, coalesce(s.name, ''), h.score_total, coalesce(p.rk, h.rank), h.completion_time, h.created_at,
			c.public_code, c.kind, c.status='finished',
			c.mix OR NOT EXISTS (SELECT 1 FROM m_competition_subjects cs WHERE cs.id_competition=c.id_competition AND cs.is_active
				AND NOT EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_student=$1 AND a.id_competition=cs.id_competition AND a.id_subject=cs.id_subject AND a.status='finished')),
			coalesce(pa.points_by_difficulty, false)
		FROM t_score_history h JOIN m_competitions c ON c.id_competition=h.id_competition LEFT JOIN m_subjects s ON s.id_subject=h.id_subject
		LEFT JOIN peringkat p ON p.id_student=h.id_student AND p.id_competition=h.id_competition AND p.id_subject=h.id_subject
		LEFT JOIN t_attempts pa ON pa.id_student=h.id_student AND pa.id_competition=h.id_competition AND pa.id_subject=h.id_subject AND pa.status='finished'
		WHERE h.id_student=$1 AND c.status<>'draft' ORDER BY c.start_date, h.id_history`, studentID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var h HistoryItem
		if err := rows.Scan(&h.Competition, &h.Subject, &h.Score, &h.Rank, &h.CompletionTime, &h.At, &h.Code, &h.Kind, &h.Ended, &h.Complete, &h.PoinStandar); err != nil {
			rows.Close()
			return out, err
		}
		out.History = append(out.History, h)
	}
	rows.Close()
	if out.Emblems, err = studentEmblems(ctx, db, studentID, out.History); err != nil {
		return out, err
	}

	// ringkasan per mapel (dipisah Kompetisi dan Challenge) dihitung dari jawaban siswa di acara Berlangsung dan Selesai (Draf tidak ikut) (bukan t_performance_summary hasil seed).
	// Dikelompokkan menurut mapel TIAP SOAL (bukan mapel attempt), supaya kompetisi Campuran tetap terurai per mapel.
	// Attempt lama tanpa t_attempt_questions memakai jalur lama (mapel attempt, jumlah dari kuota).
	rows, err = db.Query(ctx, `SELECT kind, name, sum(ok)::int, sum(n)::int FROM (
		SELECT c.kind, s.name, count(*) FILTER (WHERE ans.is_correct) AS ok, count(*) AS n
		FROM t_attempts a JOIN m_competitions c ON c.id_competition=a.id_competition AND c.status<>'draft'
		JOIN t_attempt_questions aq ON aq.id_attempt=a.id_attempt
		JOIN m_questions q ON q.id_question=aq.id_question JOIN m_topics tp ON tp.id_topic=q.id_topic JOIN m_subjects s ON s.id_subject=tp.id_subject
		LEFT JOIN t_answers ans ON ans.id_attempt=a.id_attempt AND ans.id_question=aq.id_question
		WHERE a.id_student=$1 AND a.status='finished' GROUP BY c.kind, s.id_subject, s.name
		UNION ALL
		SELECT c.kind, s.name, coalesce(sum(r.ok), 0), coalesce(sum(t.n), 0)
		FROM t_attempts a JOIN m_competitions c ON c.id_competition=a.id_competition AND c.status<>'draft'
		JOIN m_subjects s ON s.id_subject=a.id_subject
		CROSS JOIN LATERAL (SELECT count(*) FILTER (WHERE is_correct) AS ok FROM t_answers WHERE id_attempt=a.id_attempt) r
		CROSS JOIN LATERAL (SELECT least(count(*), coalesce((SELECT cs.question_count FROM m_competition_subjects cs WHERE cs.id_competition=a.id_competition AND cs.id_subject=a.id_subject), count(*))) AS n FROM m_questions q JOIN m_topics tp USING (id_topic)
			WHERE q.id_competition=a.id_competition AND tp.id_subject=a.id_subject AND q.status='published') t
		WHERE a.id_student=$1 AND a.status='finished' AND NOT s.is_mix AND NOT EXISTS (SELECT 1 FROM t_attempt_questions x WHERE x.id_attempt=a.id_attempt)
		GROUP BY c.kind, s.id_subject, s.name) u
		GROUP BY kind, name ORDER BY kind DESC, sum(ok)::float / nullif(sum(n), 0) DESC NULLS LAST, name`, studentID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var s SubjectResult
		if err := rows.Scan(&s.Kind, &s.Subject, &s.Correct, &s.Total); err != nil {
			return out, err
		}
		if s.Total > 0 {
			s.Pct = float64(s.Correct) * 100 / float64(s.Total)
		}
		switch {
		case s.Pct >= 80:
			s.Recommendation = "Pertahankan, kamu sudah kuat di " + s.Subject + "."
		case s.Pct >= 60:
			s.Recommendation = "Sedikit lagi. Ulangi soal " + s.Subject + " yang masih salah."
		default:
			s.Recommendation = "Perlu latihan lebih banyak di " + s.Subject + "."
		}
		out.Subjects = append(out.Subjects, s)
	}
	return out, rows.Err()
}
