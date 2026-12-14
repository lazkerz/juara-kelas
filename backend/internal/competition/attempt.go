package competition

import (
	"context"
	"log/slog"
	"math/rand"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StudentRoutes memasang endpoint siswa di belakang guard sesi siswa (cookie). who membaca id+jenjang siswa dari sesi;
// URL memakai kode publik kompetisi (public_code), bukan ID berurutan.
func StudentRoutes(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, who func(*http.Request) (int64, string), schoolOf, schoolBranch func(context.Context, int64) (int64, error)) {
	h := &handler{db: db, schoolOf: schoolOf, schoolBranch: schoolBranch}
	bind := func(f func(http.ResponseWriter, *http.Request, int64, string)) http.Handler {
		return guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, level := who(r)
			f(w, r, id, level)
		}))
	}
	mux.Handle("GET /api/beranda/banner", bind(h.berandaBanners)) // gambar Beranda: branch sekolah siswa, selain itu pusat
	mux.Handle("GET /api/beranda/banner/{slot}", bind(h.berandaBannerImage))
	mux.Handle("GET /api/kuis", bind(h.kompetisiAktif))
	mux.Handle("GET /api/kuis/{id}/mapel", bind(h.mapelList))
	mux.Handle("GET /api/kuis/{id}/soal", bind(h.startAttempt))
	mux.Handle("POST /api/kuis/{id}/jawab", bind(h.lockAnswer))
	mux.Handle("POST /api/kuis/{id}/kirim", bind(h.submitAttempt))
	mux.Handle("GET /api/kuis/hasil", bind(h.hasilSiswa))
	mux.Handle("GET /api/gambar-soal/{id}", bind(h.studentImage))
	mux.Handle("GET /api/kode-kuis/{kode}", bind(h.byJoinCode))
}

// terbukaUntuk: kompetisi c terbuka bagi siswa $2 dari sekolah $3. Kompetisi: otomatis untuk sekolah peserta setelah dibuka (tanpa kode).
// Challenge: hanya setelah memasukkan kode/QR. Percobaan yang sudah ada selalu bisa dibuka lagi.
const terbukaUntuk = `(EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_competition=c.id_competition AND a.id_student=$2)
	OR (c.kind='challenge' AND EXISTS (SELECT 1 FROM t_competition_joins j WHERE j.id_competition=c.id_competition AND j.id_student=$2))
	OR (c.kind='kompetisi' AND c.status<>'draft' AND (c.all_schools OR EXISTS (SELECT 1 FROM m_competition_schools cs WHERE cs.id_competition=c.id_competition AND cs.id_school=$3))))`

// compByCode: kode publik -> id kompetisi, hanya untuk jenjang siswa itu dan hanya bila terbuka baginya (terbukaUntuk).
func (h *handler) compByCode(r *http.Request, siswa int64, level string) (id int64, ok bool) {
	sekolah, err := h.schoolOf(r.Context(), siswa)
	if err != nil {
		slog.Error("sekolah siswa gagal dimuat", "err", err)
		return 0, false
	}
	ok = h.db.QueryRow(r.Context(), `SELECT c.id_competition FROM m_competitions c WHERE c.public_code=$1 AND c.education_level=$4 AND `+terbukaUntuk,
		r.PathValue("id"), siswa, sekolah, level).Scan(&id) == nil
	return
}

// kompetisiAktif: daftar kompetisi aktif untuk jenjang siswa (kode publik, bukan ID).
func (h *handler) kompetisiAktif(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	sekolah, err := h.schoolOf(r.Context(), siswa)
	if err != nil {
		slog.Error("sekolah siswa gagal dimuat", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	// yang sedang dalam jadwal didahulukan (Beranda memakai baris pertama), lalu yang baru dimasuki lewat kode, lalu yang terbaru
	rows, err := h.db.Query(r.Context(), `SELECT c.public_code, c.name, c.kind, c.total_question, c.duration_minutes FROM m_competitions c
		WHERE c.status='active' AND c.education_level=$1 AND `+terbukaUntuk+`
		ORDER BY (`+hariIniWIB+` BETWEEN c.start_date AND c.end_date) DESC, coalesce((SELECT max(j.joined_at) FROM t_competition_joins j WHERE j.id_competition=c.id_competition AND j.id_student=$2), '-infinity') DESC, c.id_competition DESC`, level, siswa, sekolah)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	type item struct {
		Code            string `json:"code"`
		Name            string `json:"name"`
		Kind            string `json:"kind"`
		TotalQuestion   int    `json:"total_question"`
		DurationMinutes int    `json:"duration_minutes"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if rows.Scan(&it.Code, &it.Name, &it.Kind, &it.TotalQuestion, &it.DurationMinutes) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, out)
}

// mapelList: daftar mapel dalam satu kompetisi + status pengerjaan siswa ini per mapel (belum/in_progress/finished).
func (h *handler) mapelList(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	comp, ok := h.compByCode(r, siswa, level)
	if !ok {
		writeErr(w, http.StatusNotFound, "kompetisi tidak ditemukan")
		return
	}
	var mix bool
	h.db.QueryRow(r.Context(), `SELECT mix FROM m_competitions WHERE id_competition=$1`, comp).Scan(&mix)
	if mix { // satu entri "Campuran": jumlah soal = jumlah kuota mapel aktif (dibatasi soal terbit yang ada)
		var it mapelItem
		if h.db.QueryRow(r.Context(), `SELECT s.id_subject, s.name,
			coalesce((SELECT sum(least(cs.question_count, (SELECT count(*) FROM m_questions q JOIN m_topics t USING (id_topic) WHERE q.id_competition=cs.id_competition AND t.id_subject=cs.id_subject AND q.status='published')))
				FROM m_competition_subjects cs WHERE cs.id_competition=$1 AND cs.is_active), 0),
			coalesce(a.status, 'belum'), coalesce(a.score_total, 0)
			FROM m_subjects s LEFT JOIN t_attempts a ON a.id_student=$2 AND a.id_competition=$1 AND a.id_subject=s.id_subject
			WHERE s.is_mix AND s.education_level=$3`, comp, siswa, level).Scan(&it.IDSubject, &it.Subject, &it.TotalQuestion, &it.Status, &it.ScoreTotal) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		h.tulisMapel(w, r, comp, siswa, []mapelItem{it})
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT s.id_subject, s.name,
		least(count(q.id_question), coalesce((SELECT cs.question_count FROM m_competition_subjects cs WHERE cs.id_competition=$1 AND cs.id_subject=s.id_subject), count(q.id_question))),
		coalesce(a.status, 'belum'), coalesce(a.score_total, 0)
		FROM m_subjects s JOIN m_topics t USING (id_subject) JOIN m_questions q USING (id_topic)
		LEFT JOIN t_attempts a ON a.id_student=$2 AND a.id_competition=$1 AND a.id_subject=s.id_subject
		WHERE q.id_competition=$1 AND q.status='published'
		AND coalesce((SELECT cs.is_active FROM m_competition_subjects cs WHERE cs.id_competition=$1 AND cs.id_subject=s.id_subject), true)
		GROUP BY s.id_subject, s.name, a.status, a.score_total ORDER BY s.name`, comp, siswa)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	out := []mapelItem{}
	for rows.Next() {
		var it mapelItem
		if rows.Scan(&it.IDSubject, &it.Subject, &it.TotalQuestion, &it.Status, &it.ScoreTotal) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out = append(out, it)
	}
	rows.Close()
	h.tulisMapel(w, r, comp, siswa, out)
}

func (h *handler) tulisMapel(w http.ResponseWriter, r *http.Request, comp, siswa int64, out []mapelItem) {
	if err := h.isiWaktu(r.Context(), comp, siswa, out); err != nil {
		slog.Error("waktu mapel gagal dimuat", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) hasilSiswa(w http.ResponseWriter, r *http.Request, siswa int64, _ string) {
	res, err := StudentResults(r.Context(), h.db, siswa)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type siswaQuestion struct {
	ExamQuestion
	Subject    string `json:"subject"`
	Difficulty string `json:"difficulty"`
	HasImage   bool   `json:"has_image"`
	LimitMS    int    `json:"limit_ms"` // jatah waktu soal ini (dihitung server); kunci jawaban TIDAK pernah dikirim ke siswa
	PointsBase int    `json:"points_base"` // poin soal ini bila benar (hanya untuk tampilan)
	PointsMax  int    `json:"points_max"`  // termasuk bonus kecepatan penuh
}

// limitsOf: batas waktu (ms) tiap soal attempt = durasi total dibagi menurut bobot kesulitan (jumlah batas semua soal = durasi total).
// Durasi dan bobot berasal dari snapshot attempt (bukan dari kompetisi). Dipanggil SEKALI saat layout dibuat; hasilnya dibekukan di
// t_attempt_questions.limit_ms dan menjadi sumber kebenaran. Rumus skor: scoring.go.
func limitsOf(minutes int, weight, sec map[string]int, diff map[int64]string, ids []int64) map[int64]int {
	if sec["easy"] > 0 { // detik langsung per kesulitan (snapshot); selain itu rumus durasi x bobot di bawah
		out := make(map[int64]int, len(ids))
		for _, id := range ids {
			s := sec[diff[id]]
			if s <= 0 {
				s = sec["medium"]
			}
			out[id] = s * 1000
		}
		return out
	}
	w := func(d string) int {
		if b := weight[d]; b > 0 {
			return b
		}
		return weight["medium"]
	}
	sum := 0
	for _, id := range ids {
		sum += w(diff[id])
	}
	out := make(map[int64]int, len(ids))
	for _, id := range ids {
		out[id] = timeLimit(minutes*60, w(diff[id]), sum) * 1000
	}
	return out
}

// examOut: soal + keadaan attempt dari server. Locked = soal yang sudah terkunci (hasilnya sudah diketahui siswa), Current = indeks soal
// aktif (= jumlah terkunci), RemainingMS = sisa waktu soal aktif menurut server (refresh tidak me-reset timer).
type examOut struct {
	AttemptID          int64           `json:"attempt_id"`
	DurationMinutes    int             `json:"duration_minutes"`
	PointsBase         int             `json:"points_base"` // snapshot attempt: hanya untuk tampilan (klien tidak punya rumus skor)
	PointsMax          int             `json:"points_max"`
	AttemptRemainingMS int             `json:"attempt_remaining_ms"`
	Current            int             `json:"current"`
	RemainingMS        int             `json:"remaining_ms"`
	Questions          []siswaQuestion `json:"questions"`
	Locked             []kunciOut      `json:"locked"`
	ExamMode           string          `json:"exam_mode"` // quiz | tka
	Answers            []jawabanTKA    `json:"answers"`   // hanya TKA: pilihan yang sudah tersimpan

	Passages map[int64]passageOut `json:"passages"` // bacaan yang dipakai soal percobaan ini (kunci = passage_id)
}

// gerbangMulai membatasi pembuatan percobaan BARU yang berjalan bersamaan: jam soal 1 dimulai saat INSERT, sedangkan sisa
// startAttempt (±20 query) masih berjalan. Tanpa gerbang, saat mulai serentak waktu antre ikut memakan waktu siswa.
// shortcut: 8 tetap (≈ 2x vCPU), ukur ulang di rauf; naikkan bila CPU api masih longgar saat mulai serentak.
var gerbangMulai = make(chan struct{}, 8)

// gerbangBaru: percobaan yang sudah ada (muat ulang) lolos tanpa menunggu; yang baru menunggu giliran maksimal 8 dtk, lalu 503.
// Mengembalikan pelepas gerbang; ok=false bila jawabannya sudah ditulis.
func (h *handler) gerbangBaru(w http.ResponseWriter, r *http.Request, siswa, comp, mapel int64) (lepas func(), ok bool) {
	var punya bool
	if h.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM t_attempts WHERE id_student=$1 AND id_competition=$2 AND id_subject=$3)`, siswa, comp, mapel).Scan(&punya) == nil && punya {
		return func() {}, true
	}
	select {
	case gerbangMulai <- struct{}{}:
		return func() { <-gerbangMulai }, true
	case <-time.After(8 * time.Second):
		w.Header().Set("Retry-After", "3")
		writeErr(w, http.StatusServiceUnavailable, "Banyak siswa sedang memulai. Coba lagi sebentar.")
	case <-r.Context().Done():
	}
	return nil, false
}

func (h *handler) startAttempt(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	ctx := r.Context()
	comp, ok := h.compByCode(r, siswa, level)
	if !ok {
		writeErr(w, http.StatusNotFound, "kompetisi tidak ditemukan")
		return
	}
	mapel, merr := strconv.ParseInt(r.URL.Query().Get("mapel"), 10, 64)
	if merr != nil {
		writeErr(w, http.StatusBadRequest, "mapel tidak valid")
		return
	}

	var shuffleQ, shuffleO bool
	var status, today, startDate, endDate string
	var mix, mapelMix bool
	if h.db.QueryRow(ctx, `SELECT shuffle_questions, shuffle_options, status, mix, to_char(`+hariIniWIB+`,'YYYY-MM-DD'), to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD')
		FROM m_competitions WHERE id_competition=$1`, comp).Scan(&shuffleQ, &shuffleO, &status, &mix, &today, &startDate, &endDate) != nil {
		writeErr(w, http.StatusNotFound, "kompetisi tidak ditemukan")
		return
	}
	// kompetisi campuran hanya dikerjakan lewat "mapel" Campuran jenjangnya; kompetisi per mapel tidak boleh memakainya
	if h.db.QueryRow(ctx, `SELECT is_mix FROM m_subjects WHERE id_subject=$1 AND education_level=$2`, mapel, level).Scan(&mapelMix) != nil || mapelMix != mix {
		writeErr(w, http.StatusBadRequest, "mapel tidak valid")
		return
	}
	if status != "active" {
		writeErr(w, http.StatusConflict, "Kompetisi belum aktif")
		return
	}

	var off bool
	if h.db.QueryRow(ctx, `SELECT NOT is_active FROM m_competition_subjects WHERE id_competition=$1 AND id_subject=$2`, comp, mapel).Scan(&off) == nil && off {
		writeErr(w, http.StatusConflict, "Mapel ini belum dibuka")
		return
	}

	// Jadwal hanya menahan percobaan BARU; yang sudah dimulai boleh diselesaikan (dibatasi timernya sendiri).
	msg := jadwalMsg(today, startDate, endDate)
	if msg == "" {
		var err error
		if msg, err = h.sesiMsg(ctx, comp, mapel); err != nil {
			slog.Error("periksa sesi mapel gagal", "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
	}
	if msg != "" {
		var punya bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t_attempts WHERE id_student=$1 AND id_competition=$2 AND id_subject=$3)`, siswa, comp, mapel).Scan(&punya); err != nil {
			slog.Error("periksa percobaan gagal", "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if !punya {
			writeErr(w, http.StatusConflict, msg)
			return
		}
	}

	var session int64
	if h.db.QueryRow(ctx, `SELECT id_session FROM m_sessions WHERE id_competition=$1 ORDER BY session_no LIMIT 1`, comp).Scan(&session) != nil {
		writeErr(w, http.StatusConflict, "Sesi kompetisi belum diatur")
		return
	}

	lepas, ok := h.gerbangBaru(w, r, siswa, comp, mapel)
	if !ok {
		return
	}
	defer lepas()
	newSeed := rand.New(rand.NewSource(time.Now().UnixNano())).Int63n(1 << 31)
	var attemptID, seed int64
	var attemptStatus string
	// Snapshot seluruh konfigurasi skor/waktu ditulis SEKALI di sini, dari satu pembacaan kompetisi (dikunci FOR SHARE agar Admin tak mengubahnya di tengah)
	// dan pengaturan global. Setelah ini attempt tidak pernah membaca konfigurasi lagi.
	err := h.db.QueryRow(ctx, `INSERT INTO t_attempts (id_student, id_competition, id_subject, id_session, start_time, clock_start, seed,
			scoring_formula, points_base, points_max, duration_minutes, weight_easy, weight_medium, weight_hard, weight_very_hard,
			network_pool_ms, grace_question_ms, grace_attempt_ms, id_scoring_preset, speed_tiers, sec_easy, sec_medium, sec_hard, sec_very_hard, points_by_difficulty, exam_mode)
		SELECT $1,$2,$3,$4, now(), now(), $5, s.active_formula, c.points_base, c.points_max, c.duration_minutes, c.weight_easy, c.weight_medium, c.weight_hard, c.weight_very_hard,
			s.network_pool_ms, s.grace_question_ms, s.grace_attempt_ms, c.id_scoring_preset, CASE WHEN s.active_formula = 'tiered-v1' THEN c.speed_tiers END,
			c.sec_easy, c.sec_medium, c.sec_hard, c.sec_very_hard, c.points_by_difficulty AND c.exam_mode <> 'tka', c.exam_mode
		FROM m_competitions c CROSS JOIN m_scoring_settings s WHERE c.id_competition=$2 FOR SHARE OF c
		ON CONFLICT (id_student, id_competition, id_subject) DO NOTHING RETURNING id_attempt, status, seed`,
		siswa, comp, mapel, session, newSeed).
		Scan(&attemptID, &attemptStatus, &seed)
	created := err == nil // attempt dibuat oleh request ini (bukan ditemukan yang sudah ada)
	if err != nil {
		if h.db.QueryRow(ctx, `SELECT id_attempt, status, coalesce(seed, 0) FROM t_attempts WHERE id_student=$1 AND id_competition=$2 AND id_subject=$3`, siswa, comp, mapel).
			Scan(&attemptID, &attemptStatus, &seed) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
	}
	if attemptStatus == "finished" {
		writeErr(w, http.StatusConflict, "Sudah pernah mengerjakan mapel ini")
		return
	}
	// attempt sebelum Batch 3 (clock_start kosong): tidak ada penulisan apa pun sampai penanganannya diputuskan (lihat docs/rencana-batch3.md)
	var clockStart *time.Time
	var formula string
	var minutes, wEasy, wMedium, wHard, wVeryHard *int // snapshot attempt; NULL hanya pada 'legacy'
	var sEasy, sMedium, sHard, sVeryHard int           // detik per kesulitan; 0 = attempt memakai durasi total x bobot
	var perDifficulty bool
	if h.db.QueryRow(ctx, `SELECT clock_start, scoring_formula, duration_minutes, weight_easy, weight_medium, weight_hard, weight_very_hard, coalesce(sec_easy,0), coalesce(sec_medium,0), coalesce(sec_hard,0), coalesce(sec_very_hard,0), points_by_difficulty FROM t_attempts WHERE id_attempt=$1`, attemptID).
		Scan(&clockStart, &formula, &minutes, &wEasy, &wMedium, &wHard, &wVeryHard, &sEasy, &sMedium, &sHard, &sVeryHard, &perDifficulty) != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if clockStart == nil || formula == "legacy" {
		writeErr(w, http.StatusConflict, legacyMsg)
		return
	}
	if minutes == nil || wEasy == nil || wMedium == nil || wHard == nil || wVeryHard == nil {
		slog.Error("snapshot waktu attempt tidak lengkap", "attempt", attemptID)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}

	snap :=map[int64]bool{} // soal yang sudah dilayani ke percobaan ini (tetap sama walau bank soal berubah)
	if sr, err := h.db.Query(ctx, `SELECT id_question FROM t_attempt_questions WHERE id_attempt=$1`, attemptID); err == nil {
		for sr.Next() {
			var qid int64
			if sr.Scan(&qid) == nil {
				snap[qid] = true
			}
		}
		sr.Close()
	}

	// Kolam: satu mapel; pada kompetisi campuran semua mapel yang aktif di kompetisi (soal yang sudah ada di attempt ini tetap ikut walau mapelnya dimatikan)
	rows, err := h.db.Query(ctx, `SELECT q.id_question, coalesce(q.id_passage,0), q.question_text, s.name, q.difficulty, o.id_option, o.option_text, EXISTS (SELECT 1 FROM m_question_images mi WHERE mi.id_question=q.id_question), s.id_subject, q.question_type
		FROM m_questions q JOIN m_topics t USING (id_topic) JOIN m_subjects s USING (id_subject)
		JOIN m_question_options o USING (id_question)
		WHERE q.id_competition=$1 AND (q.status='published' OR q.id_question IN (SELECT id_question FROM t_attempt_questions WHERE id_attempt=$3))
		AND ($5 = false OR q.id_question IN (SELECT id_question FROM t_attempt_questions WHERE id_attempt=$3))
		AND (($4 AND (q.id_question IN (SELECT id_question FROM t_attempt_questions WHERE id_attempt=$3)
			OR EXISTS (SELECT 1 FROM m_competition_subjects cs WHERE cs.id_competition=$1 AND cs.id_subject=s.id_subject AND cs.is_active)))
			OR (NOT $4 AND s.id_subject=$2))
		ORDER BY q.id_question, o.option_label`, comp, mapel, attemptID, mix, len(snap) > 0)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	var bank []BankQuestion
	subjectByID := map[int64]string{}
	difficultyByID := map[int64]string{}
	imageByID := map[int64]bool{}
	subjectIDByQ := map[int64]int64{}
	for rows.Next() {
		var qid, pid, oid int64
		var qt, subj, diff, ot, qtype string
		var hasImg bool
		var sid int64
		if rows.Scan(&qid, &pid, &qt, &subj, &diff, &oid, &ot, &hasImg, &sid, &qtype) != nil {
			rows.Close()
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if n := len(bank); n == 0 || bank[n-1].ID != qid {
			bank = append(bank, BankQuestion{ID: qid, Type: qtype, PassageID: pid, Text: qt})
			subjectByID[qid] = subj
			difficultyByID[qid] = diff
			imageByID[qid] = hasImg
			subjectIDByQ[qid] = sid
		}
		b :=&bank[len(bank)-1]
		b.Options = append(b.Options, ExamOption{ID: oid, Text: ot})
	}
	rows.Close()
	if rows.Err() != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}

	// seed disimpan di t_attempts: urutan soal/pilihan tetap sama walau halaman dimuat ulang di tengah ujian.
	if len(snap) > 0 {
		kept := bank[:0:0]
		for _, q := range bank {
			if snap[q.ID] {
				kept = append(kept, q)
			}
		}
		bank = kept
	} else {
		// pertama kali: jumlah soal = kuota mapel di Pengaturan, diambil acak dari kolam soal terbit (tanpa baris kuota = semua), lalu disimpan
		var quota int
		var picked []BankQuestion
		var ok bool
		if mix { // kuota tiap mapel diambil terpisah lalu digabung; BuildExam mengacak urutannya
			quotas, bySubject := map[int64]int{}, map[int64][]BankQuestion{}
			if qr, err := h.db.Query(ctx, `SELECT id_subject, question_count FROM m_competition_subjects WHERE id_competition=$1 AND is_active ORDER BY id_subject`, comp); err == nil {
				for qr.Next() {
					var sid int64
					var n int
					if qr.Scan(&sid, &n) == nil {
						quotas[sid] = n
					}
				}
				qr.Close()
			}
			for _, q := range bank {
				bySubject[subjectIDByQ[q.ID]] = append(bySubject[subjectIDByQ[q.ID]], q)
			}
			ok = len(quotas) > 0
			for sid, n := range quotas {
				p, good := PickQuestions(seed, bySubject[sid], n)
				ok = ok && good
				picked = append(picked, p...)
				quota += n
			}
			sort.Slice(picked, func(i, j int) bool { return picked[i].ID < picked[j].ID }) // map acak urutannya: samakan dulu supaya hasil deterministik dari seed
		} else {
			h.db.QueryRow(ctx, `SELECT question_count FROM m_competition_subjects WHERE id_competition=$1 AND id_subject=$2`, comp, mapel).Scan(&quota)
			picked, ok = PickQuestions(seed, bank, quota)
		}
		if !ok { // kuota Admin tak dapat dipenuhi: tolak, jangan diam-diam memberi soal lebih sedikit; attempt yang baru dibuat dibatalkan
			slog.Error("kuota soal tidak terpenuhi", "kompetisi", comp, "mapel", mapel, "kuota", quota, "tersedia", len(bank))
			if created {
				h.db.Exec(ctx, `DELETE FROM t_attempts WHERE id_attempt=$1 AND NOT EXISTS (SELECT 1 FROM t_attempt_questions WHERE id_attempt=$1)`, attemptID)
			}
			writeErr(w, http.StatusConflict, "Jumlah soal belum mencukupi, hubungi pengawas")
			return
		}
		bank = picked
		ids := make([]int64, len(bank))
		for i, q := range bank {
			ids[i] = q.ID
		}
		if _, err := h.db.Exec(ctx, `INSERT INTO t_attempt_questions (id_attempt, id_question) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, attemptID, ids); err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
	}
	// Layout (urutan soal + opsi) disimpan permanen di percobaan; hanya dibuat dari seed bila belum pernah disimpan, lalu dibaca ulang dari DB.
	lay, err := loadLayout(ctx, h.db, attemptID)
	if err == nil && len(lay) == 0 {
		newLay := LayoutOf(BuildExam(seed, bank, shuffleQ, shuffleO))
		ids := make([]int64, 0, len(newLay))
		for id := range newLay {
			ids = append(ids, id)
		}
		limit := limitsOf(*minutes, map[string]int{"easy": *wEasy, "medium": *wMedium, "hard": *wHard, "very_hard": *wVeryHard}, map[string]int{"easy": sEasy, "medium": sMedium, "hard": sHard, "very_hard": sVeryHard}, difficultyByID, ids)
		var points map[int64][2]int
		if perDifficulty {
			points = make(map[int64][2]int, len(ids))
			for _, id := range ids {
				b, m := difficultyPoints(difficultyByID[id])
				points[id] = [2]int{b, m}
			}
		}
		if err = saveLayout(ctx, h.db, attemptID, newLay, limit, points); err == nil {
			lay, err = loadLayout(ctx, h.db, attemptID)
		}
	}
	if err != nil {
		slog.Error("layout percobaan gagal dimuat", "attempt", attemptID, "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	exam, err := ApplyLayout(bank, lay)
	if err != nil {
		slog.Error("layout percobaan tidak konsisten", "attempt", attemptID, "err", err)
		writeErr(w, http.StatusInternalServerError, "Susunan soal tidak konsisten, hubungi pengawas")
		return
	}

	passages, err := h.examPassages(ctx, comp, exam) // dibaca sebelum jam soal dihitung
	if err != nil {
		slog.Error("bacaan gagal dimuat", "attempt", attemptID, "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}

	// Keadaan jam dari server: lewat deadline -> attempt diselesaikan dari jawaban terkunci; soal yang kedaluwarsa dikunci otomatis (tidak dijawab).
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	a, err := loadAttemptState(ctx, tx, siswa, comp, mapel)
	if err != nil || a.Legacy || len(a.Qs) != len(exam) {
		slog.Error("keadaan percobaan gagal dimuat", "attempt", attemptID, "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if a.Status != "in_progress" {
		writeErr(w, http.StatusConflict, "Sudah pernah mengerjakan mapel ini")
		return
	}
	if a.Now.After(a.deadlineGrace()) {
		if _, err := finishAttempt(ctx, tx, a); err != nil || tx.Commit(ctx) != nil {
			slog.Error("menutup percobaan kedaluwarsa gagal", "attempt", attemptID, "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		writeErr(w, http.StatusConflict, "Waktu pengerjaan sudah habis")
		return
	}
	if created { // jeda antara jam mulai (INSERT) dan keadaan jam yang dikirim ke siswa: ukur kehilangan waktu soal 1 saat mulai serentak
		slog.Info("percobaan dibuat", "attempt", attemptID, "jeda_mulai_ms", ms(a.Now.Sub(a.Clock)))
	}
	mode, answers := "quiz", []jawabanTKA{}
	if a.TKA { // tanpa batas per soal: tidak ada soal yang dikunci otomatis
		mode = "tka"
		answers, err = savedAnswers(ctx, tx, a.ID)
	} else {
		err = expireLocks(ctx, tx, a)
	}
	if err != nil || tx.Commit(ctx) != nil {
		slog.Error("menyiapkan keadaan percobaan gagal", "attempt", attemptID, "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}

	res := examOut{Passages: passages, ExamMode: mode, Answers: answers, AttemptID: attemptID, DurationMinutes: a.Minutes, PointsBase: a.Base, PointsMax: a.Max, Current: len(a.Locks), Locked: a.lockedOut(),
		AttemptRemainingMS: max(ms(a.deadline().Sub(a.Now)), 0), Questions: make([]siswaQuestion, len(exam))}
	if res.Current < len(a.Qs) {
		res.RemainingMS = min(max(a.Qs[res.Current].LimitMS-ms(a.Now.Sub(a.startOf(res.Current))), 0), a.Qs[res.Current].LimitMS)
	}
	for i, q := range exam {
		if a.Qs[i].ID != q.ID {
			slog.Error("urutan layout tidak sama dengan snapshot", "attempt", attemptID, "seq", i+1)
			writeErr(w, http.StatusInternalServerError, "Susunan soal tidak konsisten, hubungi pengawas")
			return
		}
		res.Questions[i] = siswaQuestion{ExamQuestion: q, Subject: subjectByID[q.ID], Difficulty: difficultyByID[q.ID], HasImage: imageByID[q.ID], LimitMS: a.Qs[i].LimitMS, PointsBase: a.Qs[i].Base, PointsMax: a.Qs[i].Max}
	}
	writeJSON(w, http.StatusOK, res)
}


// mapelItem: satu baris daftar mapel siswa (pada kompetisi campuran hanya satu: "Campuran").
type mapelItem struct {
	IDSubject     int64  `json:"id_subject"`
	Subject       string `json:"subject"`
	TotalQuestion int    `json:"total_question"`
	Status        string `json:"status"`
	ScoreTotal    int    `json:"score_total"`
	Bisa          bool   `json:"bisa"` // boleh dibuka sekarang
	Ket           string `json:"ket"`  // jadwal sesi atau sisa waktu
}

// byJoinCode: kode gabung 6 digit (dibagikan Admin lewat teks/QR) -> membuka kompetisi aktif di jenjang siswa (dicatat di t_competition_joins).
func (h *handler) byJoinCode(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	var id int64
	var code, name, status, lv string
	if h.db.QueryRow(r.Context(), `SELECT id_competition, public_code, name, status, education_level FROM m_competitions WHERE join_code=$1 AND kind='challenge'`, r.PathValue("kode")).Scan(&id, &code, &name, &status, &lv) != nil {
		writeErr(w, http.StatusNotFound, "Kode tidak ditemukan. Periksa lagi 6 digitnya.")
		return
	}
	switch {
	case lv != level:
		writeErr(w, http.StatusForbidden, "Challenge ini untuk jenjang lain.")
		return
	case status == "draft":
		writeErr(w, http.StatusConflict, "Challenge ini belum dibuka. Tunggu pengawas memulainya.")
		return
	case status != "active":
		writeErr(w, http.StatusConflict, "Challenge ini sudah selesai.")
		return
	}
	sekolah, err := h.schoolOf(r.Context(), siswa)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	var terdaftar bool
	if h.db.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM m_competition_schools WHERE id_competition=$1 AND id_school=$2)`, id, sekolah).Scan(&terdaftar) != nil || !terdaftar {
		writeErr(w, http.StatusForbidden, "Sekolahmu tidak terdaftar di challenge ini.")
		return
	}
	if _, err := h.db.Exec(r.Context(), `INSERT INTO t_competition_joins (id_student, id_competition) VALUES ($1,$2) ON CONFLICT (id_student, id_competition) DO UPDATE SET joined_at=now()`, siswa, id); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": code, "name": name})
}
