package main

// Seed DUMMY besar untuk skema brief: 200 siswa SMA (hanya yang aktif ikut kuis) + 40 siswa SD/SMP, 3 kompetisi, 90 soal, ~300 attempt, ~9 ribu jawaban,
// riwayat skor + ranking, ringkasan performa. Deterministik (rand seed tetap); dilewati bila m_students sudah terisi.
// Semua nama/NISN/nomor FIKTIF: nomor memakai awalan 08000 (bukan nomor seluler nyata).

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

type qinfo struct {
	id, subject int64
	point       int
	correct     string
	difficulty  string
}

type attempt struct {
	student, comp int64
	score, dur    int
	finished      bool
}

func seedBulk(ctx context.Context, db *pgxpool.Pool) {
	var n int
	check(db.QueryRow(ctx, `SELECT count(*) FROM m_students`).Scan(&n))
	if n > 0 {
		fmt.Println("[bulk] m_students sudah terisi, dilewati")
		return
	}
	rng := rand.New(rand.NewSource(20261122))
	wib := time.FixedZone("WIB", 7*3600)
	tx, err := db.Begin(ctx)
	check(err)
	defer tx.Rollback(ctx)
	copyIn := func(table string, cols []string, rows [][]any) {
		_, err := tx.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(rows))
		check(err)
	}

	// --- sekolah: 9 tambahan (SMA) + PIC; total 12 bersama 3 sekolah seed awal
	var cityIDs []int64
	rows, err := tx.Query(ctx, `SELECT id_city FROM m_cities ORDER BY id_city`)
	check(err)
	for rows.Next() {
		var id int64
		check(rows.Scan(&id))
		cityIDs = append(cityIDs, id)
	}
	rows.Close()
	for i := 4; i <= 12; i++ {
		var sid int64
		check(tx.QueryRow(ctx, `INSERT INTO m_schools (npsn, name, education_level, id_city, address) VALUES ($1,$2,'SMA',$3,$4)
			ON CONFLICT (npsn) DO UPDATE SET npsn=EXCLUDED.npsn RETURNING id_school`,
			fmt.Sprintf("%d", 90000000+i), fmt.Sprintf("SMA Dummy %d", i), cityIDs[i%len(cityIDs)], fmt.Sprintf("Jl. Dummy No. %d", i)).Scan(&sid))
		for p := 1; p <= 1+i%2; p++ {
			_, err := tx.Exec(ctx, `INSERT INTO m_school_pics (id_school, name, email, phone, document_role)
				SELECT $1,$2,$3,$4,$5 WHERE NOT EXISTS (SELECT 1 FROM m_school_pics WHERE id_school=$1 AND name=$2)`,
				sid, fmt.Sprintf("PIC Dummy %d.%d", i, p), fmt.Sprintf("pic%d.%d@example.invalid", i, p), fmt.Sprintf("08000%07d", i*10+p), "Guru")
			check(err)
		}
	}
	type school struct {
		id    int64
		level string
	}
	var schools []school
	rows, err = tx.Query(ctx, `SELECT id_school, education_level FROM m_schools ORDER BY id_school`)
	check(err)
	for rows.Next() {
		var s school
		check(rows.Scan(&s.id, &s.level))
		schools = append(schools, s)
	}
	rows.Close()

	// --- siswa: 20 per sekolah
	male := []string{"Andi", "Budi", "Dimas", "Eko", "Fajar", "Galih", "Hendra", "Irfan", "Joko", "Kevin", "Lukman", "Mario", "Naufal", "Oscar", "Putra"}
	female := []string{"Ayu", "Bunga", "Citra", "Dewi", "Elsa", "Fitri", "Gita", "Hana", "Indah", "Julia", "Kirana", "Lestari", "Maya", "Nadia", "Olivia"}
	last := []string{"Pratama", "Santoso", "Wijaya", "Kusuma", "Permana", "Saputra", "Hidayat", "Rahman", "Nugraha", "Utama", "Firmansyah", "Setiawan", "Maharani", "Anggraini", "Puspita", "Ramadhan"}
	classes := map[string][]string{
		"SD": {"4A", "5A", "6A"}, "SMP": {"VII-A", "VIII-A", "IX-A"}, "SMA": {"X-1", "XI-1", "XII-1", "X-2", "XI-2"}, "SMK": {"X-TKJ", "XI-TKJ", "XII-TKJ"},
	}
	var stRows [][]any
	for i := 0; i < len(schools)*20; i++ {
		s := schools[i%len(schools)]
		gender, first := "L", male[rng.Intn(len(male))]
		if rng.Intn(2) == 1 {
			gender, first = "P", female[rng.Intn(len(female))]
		}
		status := "active"
		if i%10 == 9 {
			status = "inactive"
		}
		cl := classes[s.level]
		stRows = append(stRows, []any{fmt.Sprintf("70%08d", i+1), first + " " + last[rng.Intn(len(last))], gender, s.level, cl[rng.Intn(len(cl))], s.id, fmt.Sprintf("628000%07d", 100000+i), status})
	}
	copyIn("m_students", []string{"nisn", "name", "gender", "education_level", "class", "id_school", "telkomsel_number", "status"}, stRows)
	var smaStudents []int64
	rows, err = tx.Query(ctx, `SELECT id_student FROM m_students WHERE education_level='SMA' AND status='active' ORDER BY id_student`)
	check(err)
	for rows.Next() {
		var id int64
		check(rows.Scan(&id))
		smaStudents = append(smaStudents, id)
	}
	rows.Close()

	// --- topik: 4 per mapel
	var subjects []int64
	var topicIDs []int64
	topicSubject := map[int64]int64{}
	rows, err = tx.Query(ctx, `SELECT id_subject FROM m_subjects WHERE education_level='SMA' ORDER BY id_subject`)
	check(err)
	for rows.Next() {
		var id int64
		check(rows.Scan(&id))
		subjects = append(subjects, id)
	}
	rows.Close()
	for _, sj := range subjects {
		for t := 1; t <= 4; t++ {
			var tid int64
			check(tx.QueryRow(ctx, `INSERT INTO m_topics (id_subject, name) VALUES ($1,$2) RETURNING id_topic`, sj, fmt.Sprintf("Topik %d", t)).Scan(&tid))
			topicIDs = append(topicIDs, tid)
			topicSubject[tid] = sj
		}
	}

	// --- kompetisi (selesai, aktif, draft), 4 sesi/hari, 30 soal masing-masing
	type comp struct {
		name, status string
		start        time.Time
		id           int64
		sessions     []int64
		sessionStart []time.Time
		questions    []qinfo
	}
	comps := []*comp{
		{name: "Juara Kelas SMA Seri 1 (Dummy)", status: "finished", start: time.Date(2026, 10, 5, 0, 0, 0, 0, wib)},
		{name: "Juara Kelas SMA Seri 2 (Dummy)", status: "active", start: time.Date(2026, 11, 16, 0, 0, 0, 0, wib)},
		{name: "Juara Kelas SMA Seri 3 (Dummy)", status: "draft", start: time.Date(2026, 12, 7, 0, 0, 0, 0, wib)},
	}
	diffs := []string{"easy", "medium", "hard"}
	points := map[string]int{"easy": 1, "medium": 2, "hard": 3}
	labels := []string{"A", "B", "C", "D"}
	var optRows [][]any
	for _, c := range comps {
		check(tx.QueryRow(ctx, `INSERT INTO m_competitions (name, description, education_level, total_question, duration_minutes, start_date, end_date, status,
				points_base, points_max, id_scoring_preset, speed_tiers)
			SELECT $1,'Kompetisi dummy untuk pengembangan','SMA',30,45,$2::date,$3::date,$4, points_base, points_max, id_preset, speed_tiers
			FROM m_scoring_presets WHERE is_default RETURNING id_competition`,
			c.name, c.start, c.start.AddDate(0, 0, 4), c.status).Scan(&c.id))
		_, err := tx.Exec(ctx, `INSERT INTO m_competition_schools (id_competition, id_school) SELECT $1, id_school FROM m_schools WHERE education_level='SMA'`, c.id)
		check(err)
		for s := 0; s < 4; s++ {
			st := c.start.Add(time.Duration(9+s*2) * time.Hour)
			var sid int64
			check(tx.QueryRow(ctx, `INSERT INTO m_sessions (id_competition, session_no, start_time, end_time, capacity) VALUES ($1,$2,$3,$4,60) RETURNING id_session`,
				c.id, s+1, st, st.Add(2*time.Hour)).Scan(&sid))
			c.sessions, c.sessionStart = append(c.sessions, sid), append(c.sessionStart, st)
		}
		for q := 0; q < 30; q++ {
			tid, d := topicIDs[(q*7+int(c.id))%len(topicIDs)], diffs[q%3]
			qi := qinfo{subject: topicSubject[tid], point: points[d], correct: labels[rng.Intn(4)], difficulty: d}
			check(tx.QueryRow(ctx, `INSERT INTO m_questions (id_competition, id_topic, difficulty, question_text, explanation, point) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id_question`,
				c.id, tid, d, fmt.Sprintf("Soal dummy nomor %d (%s).", q+1, d), "Pembahasan dummy.", qi.point).Scan(&qi.id))
			c.questions = append(c.questions, qi)
			for _, l := range labels {
				optRows = append(optRows, []any{qi.id, l, fmt.Sprintf("Pilihan %s untuk soal %d", l, q+1), l == qi.correct})
			}
		}
	}
	copyIn("m_question_options", []string{"id_question", "option_label", "option_text", "is_correct"}, optRows)

	// --- attempt + jawaban: seri 1 = 200 siswa SMA (selesai); seri 2 = 100 siswa, ~14 masih mengerjakan
	ability := map[int64]float64{}
	for _, id := range smaStudents {
		ability[id] = 0.3 + rng.Float64()*0.6
	}
	bonus := map[string]float64{"easy": 0.1, "medium": 0, "hard": -0.2}
	var ansRows [][]any
	var done []attempt
	type key struct{ stu, subj int64 }
	type agg struct{ ok, total int }
	perf := map[key]*agg{}
	for ci, c := range comps[:2] {
		for si, stu := range smaStudents {
			if ci == 1 && si%2 == 1 {
				continue
			}
			finished := !(ci == 1 && si%14 == 0)
			answered := 30
			if !finished {
				answered = 10 + rng.Intn(15)
			}
			score, correct := 0, 0
			type ans struct {
				q      qinfo
				chosen any
				ok     bool
			}
			var as []ans
			for _, q := range c.questions[:answered] {
				p := math.Min(0.97, math.Max(0.05, ability[stu]+bonus[q.difficulty]))
				a := ans{q: q}
				switch {
				case rng.Float64() < 0.03: // tidak dijawab
				case rng.Float64() < p:
					a.chosen, a.ok = q.correct, true
				default:
					for {
						if l := labels[rng.Intn(4)]; l != q.correct {
							a.chosen = l
							break
						}
					}
				}
				if a.ok {
					score, correct = score+q.point, correct+1
				}
				as = append(as, a)
				if finished {
					k := key{stu, q.subject}
					if perf[k] == nil {
						perf[k] = &agg{}
					}
					perf[k].total++
					if a.ok {
						perf[k].ok++
					}
				}
			}
			dur := 900 + rng.Intn(1700)
			status := "finished"
			if !finished {
				dur, status = 300+rng.Intn(1200), "in_progress"
			}
			slot := si % 4
			var aid int64
			shownScore, shownCorrect := score, correct
			if !finished {
				shownScore, shownCorrect = 0, 0 // dihitung saat selesai
			}
			check(tx.QueryRow(ctx, `INSERT INTO t_attempts (id_student, id_competition, id_session, start_time, duration_seconds, score_total, correct_count, status, scoring_formula)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'legacy') RETURNING id_attempt`,
				stu, c.id, c.sessions[slot], c.sessionStart[slot].Add(time.Duration(rng.Intn(15))*time.Minute), dur, shownScore, shownCorrect, status).Scan(&aid))
			for _, a := range as {
				pe := 0
				if a.ok {
					pe = a.q.point
				}
				ansRows = append(ansRows, []any{aid, a.q.id, a.chosen, a.ok, pe})
			}
			if finished {
				done = append(done, attempt{stu, c.id, score, dur, true})
			}
		}
	}
	copyIn("t_answers", []string{"id_attempt", "id_question", "chosen_option", "is_correct", "point_earned"}, ansRows)

	// --- riwayat skor + ranking per kompetisi (skor tertinggi, lalu waktu tercepat)
	var hist [][]any
	for _, c := range comps[:2] {
		var list []attempt
		for _, a := range done {
			if a.comp == c.id {
				list = append(list, a)
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].score != list[j].score {
				return list[i].score > list[j].score
			}
			return list[i].dur < list[j].dur
		})
		for r, a := range list {
			hist = append(hist, []any{a.student, a.comp, a.score, r + 1, a.dur, c.start.Add(11*time.Hour + time.Duration(a.dur)*time.Second)})
		}
	}
	copyIn("t_score_history", []string{"id_student", "id_competition", "score_total", "rank", "completion_time", "created_at"}, hist)

	// --- ringkasan performa per siswa per mapel
	var perfRows [][]any
	for k, a := range perf {
		pct := math.Round(float64(a.ok)*10000/float64(a.total)) / 100
		rec := "Pertahankan; coba soal tingkat sulit."
		switch {
		case pct < 50:
			rec = "Perlu latihan dasar dan ulang materi."
		case pct < 75:
			rec = "Cukup baik; perdalam topik yang masih salah."
		}
		perfRows = append(perfRows, []any{k.stu, k.subj, a.ok, a.total, pct, rec})
	}
	copyIn("t_performance_summary", []string{"id_student", "id_subject", "correct_count", "total_question", "percentage", "recommendation_text"}, perfRows)

	check(tx.Commit(ctx))
	fmt.Printf("[bulk] siswa=%d (SMA %d), soal=%d, jawaban=%d, riwayat=%d, ringkasan=%d\n", len(stRows), len(smaStudents), 3*30, len(ansRows), len(hist), len(perfRows))
}
