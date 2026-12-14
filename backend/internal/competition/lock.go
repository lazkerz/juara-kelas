package competition

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Penguncian jawaban di server (Batch 3). Siswa hanya maju: tiap soal dikunci SEKALI dan berurutan (POST /jawab, atau soal
// terakhir lewat POST /kirim). Server memvalidasi opsi milik soal, menghitung benar/salah dan poin sendiri (skor v1.0), dan
// tidak pernah mengirim kunci jawaban ke klien. Idempotency memakai kunci alami (attempt, soal): kirim ulang pilihan yang sama
// mengembalikan hasil tersimpan; pilihan lain pada soal terkunci ditolak.

const legacyMsg = "Percobaan ini dibuat sebelum pembaruan dan tidak bisa dilanjutkan otomatis. Hubungi pengawas"

type kunciIn struct {
	Soal          int64   `json:"soal"`
	Pilihan       *int64  `json:"pilihan"`        // null = dilewati / waktu habis (tidak dijawab); selalu null pada soal multi
	PilihanBanyak []int64 `json:"pilihan_banyak"` // multi: id terpilih; statements: +id = Benar, -id = Salah; kosong = tidak dijawab
	SpentMS       int     `json:"spent_ms"`
}

type kunciOut struct {
	Soal          int64   `json:"soal"`
	Pilihan       int64   `json:"pilihan"` // 0 = tidak dijawab (atau soal multi: lihat PilihanBanyak)
	PilihanBanyak []int64 `json:"pilihan_banyak,omitempty"`
	Benar         bool    `json:"benar"`
	Poin          int     `json:"poin"`
	Terkunci      bool    `json:"terkunci"`
}

type kirimIn struct {
	Kunci *kunciIn `json:"kunci"` // jawaban soal berikutnya yang belum terkunci (biasanya soal terakhir); boleh kosong
}

type submitOut struct {
	ScoreTotal    int `json:"score_total"`
	CorrectCount  int `json:"correct_count"`
	BonusTotal    int `json:"bonus_total"` // bagian skor yang berasal dari bonus kecepatan
	TotalQuestion int `json:"total_question"`
	Rank          int `json:"rank"`
}

type qInfo struct {
	ID      int64
	LimitMS int // dibekukan saat layout dibuat
	Base    int // poin dasar dan maksimal soal ini (per soal bila Poin Standar, selain itu milik attempt)
	Max     int
}

type lockRow struct {
	Soal, Pilihan int64
	PilihanBanyak []int64 // terurut naik; nil selain soal multi yang dijawab
	Benar         bool
	Poin          int
	At            time.Time
	SpentMS       int
	ElapsedMS     int // waktu efektif (dasar bonus dan dasar mulai soal berikutnya)
}

// attemptState: keadaan satu attempt, dimuat dengan baris t_attempts terkunci (FOR UPDATE) dan jam dari DB.
type attemptState struct {
	ID                 int64
	Siswa, Comp, Mapel int64
	Status             string
	Legacy             bool // 'legacy' atau clock_start kosong: percobaan sebelum Batch 3 (tidak pernah dinilai/dilanjutkan)
	TKA                bool // snapshot exam_mode
	Clock              time.Time
	Now                time.Time
	// Snapshot konfigurasi saat attempt dimulai (t_attempts); satu-satunya sumber aturan skor/waktu attempt ini.
	Formula        string
	Base, Max      int       // poin dasar dan maksimal
	Minutes        int       // durasi
	PoolMS         int       // toleransi jaringan kumulatif
	GraceQ, GraceA int       // grace per soal / deadline attempt (ms)
	Tiers          int       // jumlah tingkat kecepatan (snapshot; 0 selain tiered-v1)
	Qs             []qInfo   // urutan tampil (seq)
	Locks          []lockRow // soal yang sudah terkunci, berurutan sesuai Qs
}

func (a *attemptState) deadline() time.Time {
	return a.Clock.Add(time.Duration(a.Minutes) * time.Minute)
}

// deadlineGrace: batas terakhir kunci/kirim diterima (deadline + grace attempt).
func (a *attemptState) deadlineGrace() time.Time {
	return a.deadline().Add(time.Duration(a.GraceA) * time.Millisecond)
}

// startOf: kapan soal ke-n mulai menurut server = clock_start + jumlah waktu efektif soal-soal sebelumnya. Sengaja BUKAN waktu terima
// kunci sebelumnya: kunci yang terlambat karena jaringan tidak boleh memberi tambahan waktu (mis. setelah refresh) ataupun memotongnya.
func (a *attemptState) startOf(n int) time.Time {
	s := a.Clock
	for _, l := range a.Locks[:n] {
		s = s.Add(time.Duration(l.ElapsedMS) * time.Millisecond)
	}
	return s
}

func (a *attemptState) lockedOut() []kunciOut {
	out := make([]kunciOut, len(a.Locks))
	for i, l := range a.Locks {
		out[i] = kunciOut{Soal: l.Soal, Pilihan: l.Pilihan, PilihanBanyak: l.PilihanBanyak, Benar: l.Benar, Poin: l.Poin, Terkunci: true}
	}
	return out
}

// sameLock: kunci ini mengulang kunci yang sudah tersimpan (idempoten)?
func (a *attemptState) sameLock(in kunciIn) (kunciOut, bool) {
	for i, l := range a.Locks {
		if l.Soal != in.Soal {
			continue
		}
		if ((in.Pilihan == nil && l.Pilihan == 0) || (in.Pilihan != nil && *in.Pilihan == l.Pilihan)) &&
			slices.Equal(slices.Sorted(slices.Values(in.PilihanBanyak)), l.PilihanBanyak) { // urutan centang tidak berarti
			return a.lockedOut()[i], true
		}
		break
	}
	return kunciOut{}, false
}

func loadAttemptState(ctx context.Context, tx pgx.Tx, siswa, comp, mapel int64) (*attemptState, error) {
	a := &attemptState{Siswa: siswa, Comp: comp, Mapel: mapel}
	var clock *time.Time
	var base, maxPts, minutes, pool, graceQ, graceA, tiers *int // snapshot; NULL semua pada attempt 'legacy' (tiers hanya terisi pada tiered-v1)
	var perDifficulty bool
	if err := tx.QueryRow(ctx, `SELECT id_attempt, status, clock_start, scoring_formula, points_base, points_max, duration_minutes, network_pool_ms, grace_question_ms, grace_attempt_ms, speed_tiers, points_by_difficulty, exam_mode = 'tka'
		FROM t_attempts WHERE id_student=$1 AND id_competition=$2 AND id_subject=$3 FOR UPDATE`,
		siswa, comp, mapel).Scan(&a.ID, &a.Status, &clock, &a.Formula, &base, &maxPts, &minutes, &pool, &graceQ, &graceA, &tiers, &perDifficulty, &a.TKA); err != nil {
		return nil, err
	}
	if clock == nil || a.Formula == "legacy" {
		a.Legacy = true
		return a, nil
	}
	if formulas[a.Formula] == nil || base == nil || maxPts == nil || minutes == nil || pool == nil || graceQ == nil || graceA == nil || (a.Formula == "tiered-v1" && tiers == nil) {
		return nil, fmt.Errorf("snapshot skor attempt %d tidak valid (rumus %q)", a.ID, a.Formula) // gagal tertutup: tidak menilai dengan nilai tebakan
	}
	a.Clock, a.Base, a.Max, a.Minutes, a.PoolMS, a.GraceQ, a.GraceA = *clock, *base, *maxPts, *minutes, *pool, *graceQ, *graceA
	if tiers != nil {
		a.Tiers = *tiers
	}
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&a.Now); err != nil { // jam DB setelah kunci diperoleh
		return nil, err
	}

	// Batas waktu tiap soal dibaca dari yang dibekukan saat layout dibuat (t_attempt_questions.limit_ms); tidak dihitung ulang dari konfigurasi.
	rows, err := tx.Query(ctx, `SELECT id_question, limit_ms, points_base, points_max FROM t_attempt_questions WHERE id_attempt=$1 AND seq IS NOT NULL ORDER BY seq`, a.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var q qInfo
		var lim, qBase, qMax *int
		if err := rows.Scan(&q.ID, &lim, &qBase, &qMax); err != nil {
			rows.Close()
			return nil, err
		}
		if lim == nil {
			rows.Close()
			return nil, fmt.Errorf("limit_ms soal %d attempt %d belum dibekukan", q.ID, a.ID)
		}
		q.LimitMS, q.Base, q.Max = *lim, a.Base, a.Max
		if perDifficulty {
			if qBase == nil || qMax == nil {
				rows.Close()
				return nil, fmt.Errorf("poin soal %d attempt %d belum dibekukan", q.ID, a.ID)
			}
			q.Base, q.Max = *qBase, *qMax
		}
		a.Qs = append(a.Qs, q)
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	rows, err = tx.Query(ctx, `SELECT a.id_question, coalesce(a.id_option, 0), a.id_options, a.is_correct, a.point_earned, a.locked_at, coalesce(a.spent_ms, 0), coalesce(a.elapsed_ms, 0)
		FROM t_answers a JOIN t_attempt_questions aq ON aq.id_attempt=a.id_attempt AND aq.id_question=a.id_question
		WHERE a.id_attempt=$1 AND a.locked_at IS NOT NULL ORDER BY aq.seq`, a.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l lockRow
		if err := rows.Scan(&l.Soal, &l.Pilihan, &l.PilihanBanyak, &l.Benar, &l.Poin, &l.At, &l.SpentMS, &l.ElapsedMS); err != nil {
			rows.Close()
			return nil, err
		}
		a.Locks = append(a.Locks, l)
	}
	rows.Close()
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	for i, l := range a.Locks {
		if i >= len(a.Qs) || a.Qs[i].ID != l.Soal {
			return nil, errors.New("urutan soal terkunci tidak sama dengan layout")
		}
	}
	return a, nil
}

func insertLock(ctx context.Context, tx pgx.Tx, a *attemptState, qid, opt int64, label string, banyak []int64, benar bool, poin int, at time.Time, spent, elapsed int) error {
	var o, l any // NULL bila tidak dijawab
	if opt != 0 {
		o, l = opt, label
	}
	_, err := tx.Exec(ctx, `INSERT INTO t_answers (id_attempt, id_question, chosen_option, id_option, id_options, is_correct, point_earned, locked_at, spent_ms, elapsed_ms)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a.ID, qid, l, o, banyak, benar, poin, at, spent, elapsed)
	return err
}

// expireLocks mengunci otomatis (tidak dijawab) soal aktif yang sudah melewati batas + graceSoal, berantai; dipakai saat attempt dibuka ulang.
func expireLocks(ctx context.Context, tx pgx.Tx, a *attemptState) error {
	for n := len(a.Locks); n < len(a.Qs); n++ {
		lim := a.Qs[n].LimitMS
		s := a.startOf(n)
		if a.Now.Sub(s) <= time.Duration(lim+a.GraceQ)*time.Millisecond {
			break
		}
		at := s.Add(time.Duration(lim) * time.Millisecond)
		if err := insertLock(ctx, tx, a, a.Qs[n].ID, 0, "", nil, false, 0, at, lim, lim); err != nil {
			return err
		}
		a.Locks = append(a.Locks, lockRow{Soal: a.Qs[n].ID, At: at, SpentMS: lim, ElapsedMS: lim})
	}
	return nil
}

// nilaiPilihan memvalidasi pilihan terhadap soalnya dan menentukan benar/salah di server. banyak: soal multi, terurut; nil = tidak dijawab.
func nilaiPilihan(ctx context.Context, tx pgx.Tx, in kunciIn) (opt int64, label string, banyak []int64, benar bool, code int, msg string) {
	var qtype string
	if err := tx.QueryRow(ctx, `SELECT question_type FROM m_questions WHERE id_question=$1`, in.Soal).Scan(&qtype); err != nil {
		slog.Error("membaca jenis soal gagal", "soal", in.Soal, "err", err)
		return 0, "", nil, false, http.StatusInternalServerError, "gagal"
	}
	daftar := qtype == "multi" || qtype == "statements" // jenis yang jawabannya dikirim di pilihan_banyak
	switch {
	case (daftar && in.Pilihan != nil) || (!daftar && len(in.PilihanBanyak) > 0):
		return 0, "", nil, false, http.StatusBadRequest, "Pilihan tidak sesuai soal"
	case qtype == "statements" && len(in.PilihanBanyak) > 0:
		banyak = slices.Sorted(slices.Values(in.PilihanBanyak))
		var ids []int64
		var kunci []bool
		if tx.QueryRow(ctx, `SELECT array_agg(id_option), array_agg(is_correct) FROM m_question_options WHERE id_question=$1`, in.Soal).Scan(&ids, &kunci) != nil {
			return 0, "", nil, false, http.StatusInternalServerError, "gagal"
		}
		var ok bool
		if benar, ok = nilaiPernyataan(ids, kunci, banyak); !ok {
			return 0, "", nil, false, http.StatusBadRequest, "Pilihan tidak sesuai soal"
		}
	case len(in.PilihanBanyak) > 0:
		banyak = slices.Sorted(slices.Values(in.PilihanBanyak))
		var milik, kunci, kena int
		// milik < len(banyak) = ada id asing atau ganda. Benar hanya bila pilihan PERSIS sama dengan kunci (tanpa poin sebagian).
		if tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE id_option=ANY($2)), count(*) FILTER (WHERE is_correct), count(*) FILTER (WHERE is_correct AND id_option=ANY($2))
			FROM m_question_options WHERE id_question=$1`, in.Soal, banyak).Scan(&milik, &kunci, &kena) != nil || milik != len(banyak) {
			return 0, "", nil, false, http.StatusBadRequest, "Pilihan tidak sesuai soal"
		}
		benar = milik == kunci && kena == kunci
	case in.Pilihan != nil:
		opt = *in.Pilihan
		if tx.QueryRow(ctx, `SELECT option_label, is_correct FROM m_question_options WHERE id_option=$1 AND id_question=$2`, opt, in.Soal).Scan(&label, &benar) != nil {
			return 0, "", nil, false, http.StatusBadRequest, "Pilihan tidak sesuai soal"
		}
	}
	return opt, label, banyak, benar, http.StatusOK, ""
}

// nilaiPernyataan menilai jawaban soal statements: id positif = dijawab Benar, negatif = Salah. Boleh baru sebagian (ok), tetapi
// benar hanya bila SEMUA pernyataan dijawab dan cocok. Tidak ok = id asing atau satu pernyataan dijawab dua kali.
func nilaiPernyataan(ids []int64, kunci []bool, jawab []int64) (benar, ok bool) {
	harus := make(map[int64]bool, len(ids))
	for i, id := range ids {
		harus[id] = kunci[i]
	}
	cocok := 0
	for _, v := range jawab {
		id := max(v, -v)
		k, ada := harus[id]
		if !ada {
			return false, false
		}
		delete(harus, id)
		if k == (v > 0) {
			cocok++
		}
	}
	return cocok == len(ids), true
}

// applyLock menerapkan satu kunci pada attempt yang sedang berjalan. Mengembalikan (hasil, kode HTTP, pesan).
func applyLock(ctx context.Context, tx pgx.Tx, a *attemptState, in kunciIn) (kunciOut, int, string) {
	if a.TKA {
		return saveAnswer(ctx, tx, a, in)
	}
	if out, ok := a.sameLock(in); ok {
		return out, http.StatusOK, ""
	}
	idx := -1
	for i, q := range a.Qs {
		if q.ID == in.Soal {
			idx = i
		}
	}
	switch {
	case idx < 0:
		return kunciOut{}, http.StatusBadRequest, "Soal tidak sesuai"
	case idx < len(a.Locks):
		return kunciOut{}, http.StatusConflict, "Soal ini sudah terkunci"
	case idx > len(a.Locks):
		return kunciOut{}, http.StatusConflict, "Urutan soal tidak sesuai"
	}

	opt, label, banyak, benar, code, msg := nilaiPilihan(ctx, tx, in)
	if code != http.StatusOK {
		return kunciOut{}, code, msg
	}

	q := a.Qs[idx]
	spent := clampSpent(in.SpentMS, q.LimitMS, a.GraceQ)
	sumPrev, aPrev := 0, 0 // aPrev = koreksi jaringan yang sudah dibebankan (dihitung ulang dari baris terkunci)
	for _, l := range a.Locks {
		sumPrev += l.SpentMS
		aPrev += l.ElapsedMS - l.SpentMS
	}
	elapsed := elapsedEfektif(a.Clock, sumPrev, aPrev, a.Now, spent, a.PoolMS)
	poin := 0
	if benar {
		poin = formulas[a.Formula](q.Base, q.Max, a.Tiers, q.LimitMS, elapsed) // rumus menurut snapshot attempt; grace tidak ikut (linear-v1: elapsed >= batas -> poin dasar; tiered-v1: 0, tetap tercatat benar)
	}
	if err := insertLock(ctx, tx, a, in.Soal, opt, label, banyak, benar, poin, a.Now, spent, elapsed); err != nil {
		slog.Error("menyimpan kunci jawaban gagal", "attempt", a.ID, "soal", in.Soal, "err", err)
		return kunciOut{}, http.StatusInternalServerError, "gagal"
	}
	a.Locks = append(a.Locks, lockRow{Soal: in.Soal, Pilihan: opt, PilihanBanyak: banyak, Benar: benar, Poin: poin, At: a.Now, SpentMS: spent, ElapsedMS: elapsed})
	return kunciOut{Soal: in.Soal, Pilihan: opt, PilihanBanyak: banyak, Benar: benar, Poin: poin, Terkunci: true}, http.StatusOK, ""
}

// finishAttempt menyelesaikan attempt dari baris terkunci (skor = jumlah point_earned): skor, jumlah benar, peringkat, riwayat, dalam
// transaksi pemanggil. Soal yang belum terkunci dihitung tidak dijawab.
func finishAttempt(ctx context.Context, tx pgx.Tx, a *attemptState) (submitOut, error) {
	var out submitOut
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(point_earned),0), count(*) FILTER (WHERE is_correct) FROM t_answers WHERE id_attempt=$1`, a.ID).
		Scan(&out.ScoreTotal, &out.CorrectCount); err != nil {
		return out, err
	}
	out.TotalQuestion = len(a.Qs)
	if a.TKA {
		out.ScoreTotal = tkaScore(out.CorrectCount, out.TotalQuestion)
	}
	var err error
	if out.BonusTotal, err = bonusTotal(ctx, tx, a.ID); err != nil {
		return out, err
	}
	end := a.Now
	if d := a.deadline(); end.After(d) {
		end = d
	}
	duration := int(end.Sub(a.Clock).Seconds())
	tag, err := tx.Exec(ctx, `UPDATE t_attempts SET status='finished', duration_seconds=$2, score_total=$3, correct_count=$4 WHERE id_attempt=$1 AND status='in_progress'`,
		a.ID, duration, out.ScoreTotal, out.CorrectCount)
	if err != nil {
		return out, err
	}
	if tag.RowsAffected() != 1 {
		return out, errors.New("attempt sudah selesai")
	}
	// peringkat = 1 + yang lebih baik, DI MAPEL YANG SAMA: skor lebih tinggi, atau skor sama dengan waktu lebih cepat (aturan brief)
	if err := tx.QueryRow(ctx, `SELECT 1 + count(*) FROM t_attempts o JOIN t_attempts me ON me.id_attempt=$1
		WHERE o.id_competition=me.id_competition AND o.id_subject=me.id_subject AND o.status='finished' AND o.id_attempt<>me.id_attempt
		AND (o.score_total>me.score_total OR (o.score_total=me.score_total AND o.duration_seconds<me.duration_seconds))`, a.ID).Scan(&out.Rank); err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO t_score_history (id_student, id_competition, id_subject, score_total, rank, completion_time)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (id_student, id_competition, id_subject) DO UPDATE
		SET score_total=EXCLUDED.score_total, rank=EXCLUDED.rank, completion_time=EXCLUDED.completion_time, created_at=now()`,
		a.Siswa, a.Comp, a.Mapel, out.ScoreTotal, out.Rank, duration)
	return out, err
}

// bonusTotal: selisih poin di atas poin dasar tiap soal; dihitung dari baris tersimpan, tidak menilai ulang.
func bonusTotal(ctx context.Context, tx pgx.Tx, attempt int64) (n int, err error) {
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(greatest(w.point_earned - coalesce(q.points_base, a.points_base), 0)), 0)
		FROM t_answers w JOIN t_attempts a USING (id_attempt) JOIN t_attempt_questions q ON q.id_attempt=w.id_attempt AND q.id_question=w.id_question
		WHERE w.id_attempt=$1`, attempt).Scan(&n)
	return
}

// storedResult: hasil attempt yang sudah selesai (untuk kirim ulang yang idempoten).
func storedResult(ctx context.Context, tx pgx.Tx, attempt int64) (submitOut, error) {
	var out submitOut
	err := tx.QueryRow(ctx, `SELECT a.score_total, a.correct_count, (SELECT count(*) FROM t_attempt_questions WHERE id_attempt=a.id_attempt), coalesce(h.rank, 0)
		FROM t_attempts a LEFT JOIN t_score_history h ON h.id_student=a.id_student AND h.id_competition=a.id_competition AND h.id_subject=a.id_subject
		WHERE a.id_attempt=$1`, attempt).Scan(&out.ScoreTotal, &out.CorrectCount, &out.TotalQuestion, &out.Rank)
	if err == nil {
		out.BonusTotal, err = bonusTotal(ctx, tx, attempt)
	}
	return out, err
}

// target membaca kode kompetisi + mapel dari permintaan; sudah menulis respons galat bila gagal.
func (h *handler) target(w http.ResponseWriter, r *http.Request, siswa int64, level string) (comp, mapel int64, ok bool) {
	comp, ok = h.compByCode(r, siswa, level)
	if !ok {
		writeErr(w, http.StatusNotFound, "kompetisi tidak ditemukan")
		return
	}
	var err error
	if mapel, err = strconv.ParseInt(r.URL.Query().Get("mapel"), 10, 64); err != nil {
		writeErr(w, http.StatusBadRequest, "mapel tidak valid")
		return 0, 0, false
	}
	return comp, mapel, true
}

// open memuat keadaan attempt dalam transaksi baru; sudah menulis respons galat bila gagal / percobaan lama.
func (h *handler) open(w http.ResponseWriter, r *http.Request, siswa, comp, mapel int64) (pgx.Tx, *attemptState, bool) {
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return nil, nil, false
	}
	a, err := loadAttemptState(ctx, tx, siswa, comp, mapel)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, "Belum mulai mengerjakan")
	case err != nil:
		slog.Error("keadaan percobaan gagal dimuat", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
	case a.Legacy:
		writeErr(w, http.StatusConflict, legacyMsg)
	default:
		return tx, a, true
	}
	tx.Rollback(ctx)
	return nil, nil, false
}

// lockAnswer: POST /api/kuis/{kode}/jawab?mapel= {soal, pilihan|null, spent_ms}
func (h *handler) lockAnswer(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	ctx := r.Context()
	comp, mapel, ok := h.target(w, r, siswa, level)
	if !ok {
		return
	}
	var in kunciIn
	if !readJSON(w, r, &in) {
		return
	}
	tx, a, ok := h.open(w, r, siswa, comp, mapel)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)

	if a.Status != "in_progress" || a.Now.After(a.deadlineGrace()) {
		if out, same := a.sameLock(in); same { // pengulangan kunci yang sudah tersimpan tetap dijawab sama
			writeJSON(w, http.StatusOK, out)
			return
		}
		if a.Status == "in_progress" { // lewat deadline: attempt ditutup dari jawaban yang sudah terkunci
			if _, err := finishAttempt(ctx, tx, a); err != nil || tx.Commit(ctx) != nil {
				slog.Error("menutup percobaan kedaluwarsa gagal", "attempt", a.ID, "err", err)
				writeErr(w, http.StatusInternalServerError, "gagal")
				return
			}
			writeErr(w, http.StatusConflict, "Waktu pengerjaan sudah habis")
			return
		}
		writeErr(w, http.StatusConflict, "Sudah dikirim sebelumnya")
		return
	}
	out, code, msg := applyLock(ctx, tx, a, in)
	if code != http.StatusOK {
		writeErr(w, code, msg)
		return
	}
	if tx.Commit(ctx) != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// submitAttempt: POST /api/kuis/{kode}/kirim?mapel= {kunci?}. Mengunci jawaban terakhir (bila ada), lalu menyelesaikan attempt dan
// menghitung skor dalam satu transaksi. Idempoten: kirim ulang mengembalikan hasil tersimpan.
func (h *handler) submitAttempt(w http.ResponseWriter, r *http.Request, siswa int64, level string) {
	ctx := r.Context()
	comp, mapel, ok := h.target(w, r, siswa, level)
	if !ok {
		return
	}
	var in kirimIn
	if !readJSON(w, r, &in) {
		return
	}
	tx, a, ok := h.open(w, r, siswa, comp, mapel)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)

	if a.Status != "in_progress" {
		out, err := storedResult(ctx, tx, a.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if in.Kunci != nil && !a.Now.After(a.deadlineGrace()) { // setelah deadline, kunci terakhir tidak diterima
		if _, code, msg := applyLock(ctx, tx, a, *in.Kunci); code != http.StatusOK {
			writeErr(w, code, msg)
			return
		}
	}
	out, err := finishAttempt(ctx, tx, a)
	if err != nil || tx.Commit(ctx) != nil {
		slog.Error("menyelesaikan percobaan gagal", "attempt", a.ID, "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
