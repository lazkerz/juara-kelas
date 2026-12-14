package competition

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type optOut struct {
	ID        int64  `json:"id"`
	Label     string `json:"label"`
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

type qOut struct {
	ID          int64    `json:"id"`
	Type        string   `json:"type"`
	SourceNo    *int     `json:"source_no"`
	SubjectID   int64    `json:"subject_id"`
	Subject     string   `json:"subject"`
	Difficulty  string   `json:"difficulty"`
	Text        string   `json:"text"`
	Explanation string   `json:"explanation"`
	Point       int      `json:"point"`
	Status      string   `json:"status"`
	Source      string   `json:"source"`
	Flags       []string `json:"flags"`
	PassageID   *int64   `json:"passage_id"`
	HasImage    bool     `json:"has_image"`
	Options     []optOut `json:"options"`
}

type passageOut struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// listQuestions: semua soal kompetisi beserta pilihan dan bacaan. status: published = siap, draft = belum lengkap.
func (h *handler) listQuestions(w http.ResponseWriter, r *http.Request) {
	comp, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx := r.Context()
	rows, err := h.db.Query(ctx, `SELECT q.id_question, q.source_no, t.id_subject, s.name, q.difficulty, q.question_text, q.explanation, q.point, q.status, q.source, q.flags, q.id_passage, EXISTS (SELECT 1 FROM m_question_images mi WHERE mi.id_question=q.id_question), q.question_type
		FROM m_questions q JOIN m_topics t USING (id_topic) JOIN m_subjects s USING (id_subject)
		WHERE q.id_competition=$1 ORDER BY q.id_question`, comp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	qs, byID := []*qOut{}, map[int64]*qOut{}
	for rows.Next() {
		q := &qOut{Options: []optOut{}}
		if rows.Scan(&q.ID, &q.SourceNo, &q.SubjectID, &q.Subject, &q.Difficulty, &q.Text, &q.Explanation, &q.Point, &q.Status, &q.Source, &q.Flags, &q.PassageID, &q.HasImage, &q.Type) != nil {
			rows.Close()
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		qs, byID[q.ID] = append(qs, q), q
	}
	rows.Close()
	orows, err := h.db.Query(ctx, `SELECT o.id_question, o.id_option, o.option_label, o.option_text, o.is_correct FROM m_question_options o
		JOIN m_questions q USING (id_question) WHERE q.id_competition=$1 ORDER BY o.id_question, o.option_label`, comp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	for orows.Next() {
		var qid int64
		var o optOut
		if orows.Scan(&qid, &o.ID, &o.Label, &o.Text, &o.IsCorrect) != nil {
			orows.Close()
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if q := byID[qid]; q != nil {
			q.Options = append(q.Options, o)
		}
	}
	orows.Close()
	passages, err := h.passages(ctx, comp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	batches, err := h.batches(ctx, comp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": qs, "passages": passages, "batches": batches})
}

func (h *handler) passages(ctx context.Context, comp int64) ([]passageOut, error) {
	rows, err := h.db.Query(ctx, `SELECT id_passage, title, body FROM m_passages WHERE id_competition=$1 ORDER BY id_passage`, comp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []passageOut{}
	for rows.Next() {
		var p passageOut
		if err := rows.Scan(&p.ID, &p.Title, &p.Body); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// examPassages: hanya bacaan yang dipakai soal di ujian itu, berkunci ID bacaan.
func (h *handler) examPassages(ctx context.Context, comp int64, exam []ExamQuestion) (map[int64]passageOut, error) {
	all, err := h.passages(ctx, comp)
	if err != nil {
		return nil, err
	}
	used := map[int64]bool{}
	for _, q := range exam {
		used[q.PassageID] = true
	}
	ps := map[int64]passageOut{}
	for _, p := range all {
		if used[p.ID] {
			ps[p.ID] = p
		}
	}
	return ps, nil
}

type batchOut struct {
	ID       int64  `json:"id"`
	Filename string `json:"filename"`
	Total    int    `json:"total"`
	Count    int    `json:"count"` // soal dari unggahan ini yang masih ada
}

func (h *handler) batches(ctx context.Context, comp int64) ([]batchOut, error) {
	rows, err := h.db.Query(ctx, `SELECT b.id_batch, b.filename, b.total, count(q.id_question)
		FROM m_import_batches b LEFT JOIN m_questions q USING (id_batch) WHERE b.id_competition=$1 GROUP BY b.id_batch ORDER BY b.id_batch`, comp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []batchOut{}
	for rows.Next() {
		var b batchOut
		if err := rows.Scan(&b.ID, &b.Filename, &b.Total, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type qIn struct {
	Type        string `json:"type"` // kosong = single; Correct = huruf kunci urut tanpa pemisah ("C", atau "AC" pada multi)
	SubjectID   int64  `json:"subject_id"`
	Difficulty  string `json:"difficulty"`
	Text        string `json:"text"`
	Explanation string `json:"explanation"`
	Point       int    `json:"point"`
	PassageID   int64  `json:"passage_id"`
	NewPassage  *struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"new_passage"`
	Options []DraftOption `json:"options"`
	Correct string        `json:"correct"`
}

var defaultPoint = map[string]int{"easy": 1, "medium": 2, "hard": 3, "very_hard": 4}

// saveQuestion: POST /kompetisi/{id}/soal = soal baru; PATCH /soal/{id} = ubah. Hasilnya selalu lengkap (sudah divalidasi),
// dan tanda "perlu dicek" dihapus karena sudah diperiksa manusia.
func (h *handler) saveQuestion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	editing := r.Method == http.MethodPatch
	comp := id
	if editing {
		if h.db.QueryRow(ctx, `SELECT id_competition FROM m_questions WHERE id_question=$1`, id).Scan(&comp) != nil {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
	}
	var in qIn
	if !readJSON(w, r, &in) {
		return
	}
	in.Text, in.Explanation = strings.TrimSpace(in.Text), strings.TrimSpace(in.Explanation)
	if in.Point == 0 {
		in.Point = defaultPoint[in.Difficulty]
	}
	if msg := validateQuestion(&in); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if !editing && notDraft(ctx, h.db, comp) {
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	}
	if editing && questionLocked(ctx, h.db, id) {
		writeErr(w, http.StatusConflict, lockedMsg)
		return
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)

	// mapel harus sejenjang dengan kompetisi
	var topic int64
	var okSubject bool
	tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_subjects s JOIN m_competitions c ON c.education_level=s.education_level WHERE s.id_subject=$1 AND c.id_competition=$2)`, in.SubjectID, comp).Scan(&okSubject)
	if !okSubject {
		writeErr(w, http.StatusBadRequest, "Pilih mapel yang sesuai jenjang kompetisi")
		return
	}
	if topic, err = topicFor(ctx, tx, in.SubjectID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	var passage any // NULL bila tanpa bacaan
	switch {
	case in.NewPassage != nil && strings.TrimSpace(in.NewPassage.Body) != "":
		var pid int64
		err = tx.QueryRow(ctx, `INSERT INTO m_passages (id_competition, title, body) VALUES ($1,$2,$3) RETURNING id_passage`, comp, strings.TrimSpace(in.NewPassage.Title), strings.TrimSpace(in.NewPassage.Body)).Scan(&pid)
		passage = pid
	case in.PassageID > 0:
		var n int
		tx.QueryRow(ctx, `SELECT count(*) FROM m_passages WHERE id_passage=$1 AND id_competition=$2`, in.PassageID, comp).Scan(&n)
		if n == 0 {
			writeErr(w, http.StatusBadRequest, "Bacaan tidak ditemukan di kompetisi ini")
			return
		}
		passage = in.PassageID
	}
	if err == nil {
		if editing {
			_, err = tx.Exec(ctx, `UPDATE m_questions SET id_topic=$2, difficulty=$3, question_text=$4, explanation=$5, point=$6, id_passage=$7, question_type=$8, flags='{}', status='published' WHERE id_question=$1`,
				id, topic, in.Difficulty, in.Text, in.Explanation, in.Point, passage, in.Type)
			if err == nil {
				_, err = tx.Exec(ctx, `DELETE FROM m_question_options WHERE id_question=$1`, id)
			}
		} else {
			err = tx.QueryRow(ctx, `INSERT INTO m_questions (id_competition, id_topic, difficulty, question_text, explanation, point, id_passage, question_type, status, source)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'published','manual') RETURNING id_question`, comp, topic, in.Difficulty, in.Text, in.Explanation, in.Point, passage, in.Type).Scan(&id)
		}
	}
	for i := 0; err == nil && i < len(in.Options); i++ {
		o := in.Options[i]
		_, err = tx.Exec(ctx, `INSERT INTO m_question_options (id_question, option_label, option_text, is_correct) VALUES ($1,$2,$3,$4)`, id, o.Label, strings.TrimSpace(o.Text), strings.Contains(in.Correct, o.Label))
	}
	if err == nil && !editing { // kompetisi campuran: mapel soal baru otomatis jadi mapel kompetisi (kuota awal 1, ikut naik; lihat autoAddSubject)
		err = autoAddSubject(ctx, tx, comp, in.SubjectID, 1, locked(ctx, h.db, comp), true)
	}
	if err == nil {
		// bacaan yatim (tidak dipakai soal mana pun) dibuang supaya daftar bacaan tetap bersih
		_, err = tx.Exec(ctx, `DELETE FROM m_passages p WHERE p.id_competition=$1 AND NOT EXISTS (SELECT 1 FROM m_questions q WHERE q.id_passage=p.id_passage)`, comp)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if dbErr(w, err, "Data sudah ada") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

// validateQuestion juga mengisi jenis bawaan (single) bila tidak dikirim.
func validateQuestion(in *qIn) string {
	if in.Type == "" {
		in.Type = "single"
	}
	nOpt := 4
	if in.Type == "truefalse" {
		nOpt = 2
	}
	tabel := in.Type == "statements"
	if tabel { // 2-4 pernyataan
		nOpt = min(max(len(in.Options), 2), 4)
	}
	switch {
	case in.Type != "single" && in.Type != "multi" && in.Type != "truefalse" && !tabel:
		return "Pilih jenis soal"
	case in.Text == "" || len([]rune(in.Text)) > 2000:
		return "Isi teks soal (maks 2000 karakter)"
	case defaultPoint[in.Difficulty] == 0:
		return "Pilih tingkat kesulitan"
	case in.Point < 1 || in.Point > 10:
		return "Poin 1-10"
	case len([]rune(in.Explanation)) > 2000:
		return "Pembahasan maks 2000 karakter"
	case in.Type == "truefalse" && (len(in.Options) != 2 || in.Options[0].Text != "Benar" || in.Options[1].Text != "Salah"):
		return "Pilihan soal Benar/Salah harus Benar lalu Salah"
	case tabel && len(in.Options) != nOpt:
		return "Tabel Benar/Salah berisi 2 sampai 4 pernyataan"
	case len(in.Options) != nOpt:
		return "Soal harus punya 4 pilihan (A-D)"
	case in.Type == "multi" && !validKeys(in.Correct, 'D', 2, 3):
		return "Tandai 2 atau 3 jawaban yang benar"
	case tabel && !validKeys(in.Correct, byte('A'+nOpt-1), 0, nOpt): // kosong = semua pernyataan Salah
		return "Kunci pernyataan tidak sah"
	case !tabel && in.Type != "multi" && !validKeys(in.Correct, byte('A'+nOpt-1), 1, 1):
		return "Tandai satu jawaban yang benar"
	case in.NewPassage != nil && len([]rune(in.NewPassage.Body)) > 5000:
		return "Bacaan maks 5000 karakter"
	}
	for i, o := range in.Options {
		if o.Label != string(rune('A'+i)) || strings.TrimSpace(o.Text) == "" || len([]rune(o.Text)) > 500 {
			return "Isi semua pilihan (maks 500 karakter) dan jaga urutan A-D"
		}
	}
	return ""
}

func (h *handler) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	var comp int64
	if !ok || h.db.QueryRow(r.Context(), `SELECT id_competition FROM m_questions WHERE id_question=$1`, id).Scan(&comp) != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if questionLocked(r.Context(), h.db, id) {
		writeErr(w, http.StatusConflict, lockedMsg)
		return
	}
	if _, err := h.db.Exec(r.Context(), `DELETE FROM m_questions WHERE id_question=$1`, id); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// validKeys: min..max huruf kunci, A..last, urut naik tanpa ganda.
func validKeys(s string, last byte, min, max int) bool {
	if len(s) < min || len(s) > max {
		return false
	}
	for i := range len(s) {
		if s[i] < 'A' || s[i] > last || (i > 0 && s[i] <= s[i-1]) {
			return false
		}
	}
	return true
}

// completeOptions: syarat pilihan soal lengkap menurut jenisnya, untuk baris m_questions q.
// statements: 2-4 pernyataan, berapa pun yang kuncinya Benar (boleh nol). Kunci yang belum diisi ditahan oleh penanda tanpa_kunci.
const completeOptions = `(SELECT count(*) FROM m_question_options o WHERE o.id_question=q.id_question)
		BETWEEN CASE q.question_type WHEN 'truefalse' THEN 2 WHEN 'statements' THEN 2 ELSE 4 END AND CASE q.question_type WHEN 'truefalse' THEN 2 ELSE 4 END
	AND (SELECT count(*) FROM m_question_options o WHERE o.id_question=q.id_question AND o.is_correct)
		BETWEEN CASE q.question_type WHEN 'multi' THEN 2 WHEN 'statements' THEN 0 ELSE 1 END AND CASE q.question_type WHEN 'multi' THEN 3 WHEN 'statements' THEN 4 ELSE 1 END`

// importPDF: multipart {file, subject_id}. Soal lengkap langsung siap, yang tidak lengkap berstatus draft; berkas yang sama (sha256) tidak diproses dua kali.
func (h *handler) importPDF(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	comp, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if notDraft(ctx, h.db, comp) {
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2*maxPDFBytes+(1<<20)) // berkas soal + berkas kunci
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "Berkas terlalu besar atau tidak terbaca (maks 10 MB)")
		return
	}
	subj, _ := strconv.ParseInt(r.FormValue("subject_id"), 10, 64)
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Pilih berkas PDF")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxPDFBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Berkas tidak terbaca")
		return
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	var batch int64
	var total, flagged int
	if h.db.QueryRow(ctx, `SELECT id_batch, total, flagged FROM m_import_batches WHERE id_competition=$1 AND sha256=$2`, comp, hash).Scan(&batch, &total, &flagged) == nil {
		writeJSON(w, http.StatusOK, map[string]any{"batch_id": batch, "total": total, "flagged": flagged, "duplicate": true, "warnings": []string{}})
		return
	}
	var okSubject bool
	h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_subjects s JOIN m_competitions c ON c.education_level=s.education_level WHERE s.id_subject=$1 AND c.id_competition=$2)`, subj, comp).Scan(&okSubject)
	if !okSubject {
		writeErr(w, http.StatusBadRequest, "Pilih mapel yang sesuai jenjang kompetisi")
		return
	}
	lines, err := ExtractLines(data)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if lines, err = withSeparateKey(r, lines); err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	parsed := ParseQuestions(lines)
	if len(parsed.Questions) == 0 || len(parsed.Questions) > 200 {
		writeErr(w, http.StatusUnprocessableEntity, parsed.Warnings[0])
		return
	}
	for _, q := range parsed.Questions {
		if HardFlags(q.Flags) > 0 {
			flagged++
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	name := hdr.Filename
	if len(name) > 200 {
		name = name[:200]
	}
	err = tx.QueryRow(ctx, `INSERT INTO m_import_batches (id_competition, filename, sha256, total, flagged) VALUES ($1,$2,$3,$4,$5) RETURNING id_batch`,
		comp, name, hash, len(parsed.Questions), flagged).Scan(&batch)
	var topic int64
	if err == nil {
		topic, err = topicFor(ctx, tx, subj)
	}
	if err == nil { // kompetisi campuran tanpa mapel: mapel unggahan ini otomatis jadi mapel kompetisi (kuota = jumlah soal terbaca; Admin bisa menyesuaikan)
		err = autoAddSubject(ctx, tx, comp, subj, len(parsed.Questions), locked(ctx, h.db, comp), false)
	}
	pids := make([]int64, len(parsed.Passages)+1) // indeks 0 = tanpa bacaan
	for i := 0; err == nil && i < len(parsed.Passages); i++ {
		err = tx.QueryRow(ctx, `INSERT INTO m_passages (id_competition, title, body) VALUES ($1,$2,$3) RETURNING id_passage`, comp, parsed.Passages[i].Title, parsed.Passages[i].Body).Scan(&pids[i+1])
	}
	ids := make(map[int]int64, len(parsed.Questions)) // nomor di PDF -> id soal, untuk memasang gambar dari browser
	for i := 0; err == nil && i < len(parsed.Questions); i++ {
		q := parsed.Questions[i]
		var passage any
		if q.Passage > 0 {
			passage = pids[q.Passage]
		}
		diff := "medium"
		var qid int64
		err = tx.QueryRow(ctx, `INSERT INTO m_questions (id_competition, id_topic, difficulty, question_text, explanation, point, id_passage, id_batch, status, source, source_no, flags, question_type)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'draft','pdf',$9,$10,$11) RETURNING id_question`,
			comp, topic, diff, q.Text, q.Explanation, defaultPoint[diff], passage, batch, q.No, q.Flags, q.Type).Scan(&qid)
		ids[q.No] = qid
		for j := 0; err == nil && j < len(q.Options); j++ {
			o := q.Options[j]
			_, err = tx.Exec(ctx, `INSERT INTO m_question_options (id_question, option_label, option_text, is_correct) VALUES ($1,$2,$3,$4)`, qid, o.Label, o.Text, strings.Contains(q.Correct, o.Label))
		}
	}
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE m_questions q SET status='published' WHERE q.id_batch=$1 AND cardinality(array_remove(q.flags,'rumus')) = 0 AND `+completeOptions, batch)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if dbErr(w, err, "Berkas ini sudah pernah diunggah") {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"batch_id": batch, "total": len(parsed.Questions), "flagged": flagged, "duplicate": false, "warnings": parsed.Warnings, "subject_guess": parsed.Subject, "ids": ids})
}

// withSeparateKey menambahkan kunci terpisah (isian key_file atau key_text); tanpa keduanya baris soal tidak berubah.
// Kunci sengaja tidak ikut hash unggahan: berkas soal yang sama tidak boleh masuk dua kali (soal jadi dobel).
func withSeparateKey(r *http.Request, lines []string) ([]string, error) {
	if file, _, err := r.FormFile("key_file"); err == nil {
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxPDFBytes+1))
		if err != nil {
			return nil, errors.New("Berkas kunci tidak terbaca")
		}
		kunci, err := extractLines(data, 1)
		if err != nil {
			return nil, fmt.Errorf("Berkas kunci: %w", err)
		}
		return GabungKunci(lines, kunci)
	}
	if text := strings.TrimSpace(r.FormValue("key_text")); text != "" {
		kunci, err := KunciKetik(text)
		if err != nil {
			return nil, err
		}
		return GabungKunci(lines, kunci)
	}
	return lines, nil
}

// undoImport: batalkan satu unggahan = hapus soalnya (sesudah ada siswa yang mengerjakan, hanya yang belum lengkap).
// Berkas yang sama bisa diunggah lagi.
func (h *handler) undoImport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r)
	var comp int64
	if !ok || h.db.QueryRow(ctx, `SELECT id_competition FROM m_import_batches WHERE id_batch=$1`, id).Scan(&comp) != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if notDraft(ctx, h.db, comp) {
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	}
	tx, err := h.db.Begin(ctx)
	if err == nil {
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `DELETE FROM m_questions q WHERE q.id_batch=$1 AND (q.status='draft' OR NOT EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_competition=q.id_competition))`, id); err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM m_passages p WHERE p.id_competition=$1 AND NOT EXISTS (SELECT 1 FROM m_questions q WHERE q.id_passage=p.id_passage)`, comp)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM m_import_batches WHERE id_batch=$1`, id)
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
	}
	if dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// preview: satu versi ujian (soal lengkap saja) seperti yang akan dilihat siswa. ?seed= mengulang versi yang sama.
func (h *handler) preview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	comp, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	var shuffleQ, shuffleO bool
	var minutes, total int
	if h.db.QueryRow(ctx, `SELECT shuffle_questions, shuffle_options, duration_minutes, total_question FROM m_competitions WHERE id_competition=$1`, comp).Scan(&shuffleQ, &shuffleO, &minutes, &total) != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	seed, err := strconv.ParseInt(r.URL.Query().Get("seed"), 10, 64)
	if err != nil || seed <= 0 {
		seed = rand.New(rand.NewSource(time.Now().UnixNano())).Int63n(1 << 31)
	}
	mapel, _ := strconv.ParseInt(r.URL.Query().Get("mapel"), 10, 64) // 0 = semua mapel (tanpa filter)
	rows, err := h.db.Query(ctx, `SELECT q.id_question, coalesce(q.id_passage,0), q.question_text, o.id_option, o.option_text, q.question_type, EXISTS (SELECT 1 FROM m_question_images mi WHERE mi.id_question=q.id_question)
		FROM m_questions q JOIN m_question_options o USING (id_question)
		WHERE q.id_competition=$1 AND q.status='published' AND ($2=0 OR q.id_topic IN (SELECT id_topic FROM m_topics WHERE id_subject=$2))
		ORDER BY q.id_question, o.option_label`, comp, mapel)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	var bank []BankQuestion
	imageByID := map[int64]bool{}
	for rows.Next() {
		var qid, pid, oid int64
		var qt, ot, qtype string
		var hasImg bool
		if rows.Scan(&qid, &pid, &qt, &oid, &ot, &qtype, &hasImg) != nil {
			rows.Close()
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if n := len(bank); n == 0 || bank[n-1].ID != qid {
			bank = append(bank, BankQuestion{ID: qid, Type: qtype, PassageID: pid, Text: qt})
		}
		b := &bank[len(bank)-1]
		b.Options = append(b.Options, ExamOption{ID: oid, Text: ot})
		imageByID[qid] = hasImg
	}
	rows.Close()
	if rows.Err() != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	exam := BuildExam(seed, bank, shuffleQ, shuffleO)
	type previewQuestion struct {
		ExamQuestion
		HasImage bool `json:"has_image"`
	}
	questions := make([]previewQuestion, len(exam))
	for i, q := range exam {
		questions[i] = previewQuestion{q, imageByID[q.ID]}
	}
	ps, err := h.examPassages(ctx, comp, exam)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"seed": seed, "code": strings.ToUpper(strconv.FormatInt(seed, 36)), "duration_minutes": minutes, "total_question": total,
		"questions": questions, "passages": ps,
	})
}

// autoAddSubject: pada kompetisi campuran, menambahkan mapel yang belum ada (di kompetisi berjalan mulai Off), lalu menghitung ulang total
// soal dan, bila waktu diatur per detik, durasi total (sama dengan aturan saat Pengaturan disimpan). Mapel yang sudah ada tak diubah, kecuali
// grow (soal manual, sudah tersimpan di tx): kuota yang tadinya mencakup semua soal mapel itu ikut naik 1; tidak di kompetisi terkunci.
func autoAddSubject(ctx context.Context, tx pgx.Tx, comp, subj int64, n int, live, grow bool) error {
	tag, err := tx.Exec(ctx, `INSERT INTO m_competition_subjects (id_competition, id_subject, question_count, is_active)
		SELECT $1, $2, $3, NOT $4 FROM m_competitions WHERE id_competition=$1 AND mix ON CONFLICT DO NOTHING`, comp, subj, n, live)
	if err == nil && tag.RowsAffected() == 0 && grow && !live {
		tag, err = tx.Exec(ctx, `UPDATE m_competition_subjects cs SET question_count=cs.question_count+1
			FROM m_competitions c WHERE c.id_competition=cs.id_competition AND c.mix AND cs.id_competition=$1 AND cs.id_subject=$2
			AND cs.question_count = (SELECT count(*)-1 FROM m_questions q JOIN m_topics t USING (id_topic) WHERE q.id_competition=$1 AND t.id_subject=$2)`, comp, subj)
	}
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE m_competitions SET total_question=t.n,
		duration_minutes=CASE WHEN sec_easy IS NOT NULL THEN (t.n*greatest(sec_easy, sec_medium, sec_hard, sec_very_hard)+59)/60 ELSE duration_minutes END
		FROM (SELECT sum(question_count)::int AS n FROM m_competition_subjects WHERE id_competition=$1) t WHERE id_competition=$1`, comp)
	return err
}
