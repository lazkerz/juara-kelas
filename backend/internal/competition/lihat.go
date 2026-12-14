package competition

// Hanya-lihat untuk admin Branch/Cluster (rauf 2026-11-30): kompetisi yang sudah dibuka dan diikuti sekolah di wilayahnya,
// beserta soalnya TANPA kunci. Tipe respons di sini sengaja terpisah dan berisi daftar izin: kolom baru pada soal tidak
// ikut terkirim dengan sendirinya. Rute pengelola (bank.go, soal.go) tidak boleh dibuka untuk peran wilayah.

import (
	"log/slog"
	"net/http"
	"slices"
)

type lihatComp struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	EducationLevel string `json:"education_level"`
	Status         string `json:"status"`
	StartDate      string `json:"start_date"`
	EndDate        string `json:"end_date"`
}

type lihatOpt struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

type lihatSoal struct {
	ID        int64      `json:"id"`
	Subject   string     `json:"subject"`
	Type      string     `json:"type"`
	Text      string     `json:"text"`
	PassageID *int64     `json:"passage_id"`
	HasImage  bool       `json:"has_image"`
	Options   []lihatOpt `json:"options"`
}

// diikutiWilayah: sudah dibuka, dan ada sekolah wilayah yang ikut. area = jenjang tiap sekolah di wilayah akun.
func diikutiWilayah(status, compLevel string, allSchools bool, schoolIDs []int64, area map[int64]string) bool {
	if status == "draft" {
		return false
	}
	for id, level := range area {
		if allSchools && level == compLevel || slices.Contains(schoolIDs, id) {
			return true
		}
	}
	return false
}

// kompetisiWilayah: kompetisi yang boleh dilihat akun ini; only > 0 = hanya satu id.
func (h *handler) kompetisiWilayah(w http.ResponseWriter, r *http.Request, only int64) ([]lihatComp, bool) {
	fail := func(err error) ([]lihatComp, bool) {
		slog.Error("baca kompetisi wilayah gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return nil, false
	}
	area, err := h.area(r)
	if err != nil {
		return fail(err)
	}
	rows, err := h.db.Query(r.Context(), `SELECT id_competition, name, kind, education_level, status, all_schools,
		ARRAY(SELECT id_school FROM m_competition_schools cs WHERE cs.id_competition=c.id_competition),
		coalesce(start_date::text, ''), coalesce(end_date::text, '')
		FROM m_competitions c WHERE status <> 'draft' AND ($1 = 0 OR id_competition = $1) ORDER BY id_competition DESC`, only)
	if err != nil {
		return fail(err)
	}
	defer rows.Close()
	out := []lihatComp{}
	for rows.Next() {
		var c lihatComp
		var all bool
		var ids []int64
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.EducationLevel, &c.Status, &all, &ids, &c.StartDate, &c.EndDate); err != nil {
			return fail(err)
		}
		if diikutiWilayah(c.Status, c.EducationLevel, all, ids, area) {
			out = append(out, c)
		}
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	return out, true
}

// boleh: satu kompetisi yang boleh dilihat; selain itu 404 (keberadaan tidak dibocorkan).
func (h *handler) bolehLihat(w http.ResponseWriter, r *http.Request, comp int64) (lihatComp, bool) {
	if comp > 0 {
		found, ok := h.kompetisiWilayah(w, r, comp)
		if !ok {
			return lihatComp{}, false
		}
		if len(found) == 1 {
			return found[0], true
		}
	}
	writeErr(w, http.StatusNotFound, "tidak ditemukan")
	return lihatComp{}, false
}

// GET /api/admin/lihat/kompetisi
func (h *handler) lihatDaftar(w http.ResponseWriter, r *http.Request) {
	if out, ok := h.kompetisiWilayah(w, r, 0); ok {
		writeJSON(w, http.StatusOK, out)
	}
}

// GET /api/admin/lihat/kompetisi/{id}: soal terbit saja, tanpa kunci, penjelasan, poin, atau catatan pengelola.
func (h *handler) lihatSoalKompetisi(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	comp, ok := h.bolehLihat(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	fail := func(err error) {
		slog.Error("baca soal hanya-lihat gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
	rows, err := h.db.Query(ctx, `SELECT q.id_question, s.name, q.question_text, q.id_passage, EXISTS (SELECT 1 FROM m_question_images mi WHERE mi.id_question=q.id_question), q.question_type
		FROM m_questions q JOIN m_topics t USING (id_topic) JOIN m_subjects s USING (id_subject)
		WHERE q.id_competition=$1 AND q.status='published' ORDER BY q.id_question`, comp.ID)
	if err != nil {
		fail(err)
		return
	}
	qs, byID := []*lihatSoal{}, map[int64]*lihatSoal{}
	defer rows.Close()
	for rows.Next() {
		q := &lihatSoal{Options: []lihatOpt{}}
		if err := rows.Scan(&q.ID, &q.Subject, &q.Text, &q.PassageID, &q.HasImage, &q.Type); err != nil {
			fail(err)
			return
		}
		qs, byID[q.ID] = append(qs, q), q
	}
	rows.Close()
	orows, err := h.db.Query(ctx, `SELECT o.id_question, o.option_label, o.option_text FROM m_question_options o
		JOIN m_questions q USING (id_question) WHERE q.id_competition=$1 AND q.status='published' ORDER BY o.id_question, o.option_label`, comp.ID)
	if err != nil {
		fail(err)
		return
	}
	defer orows.Close()
	for orows.Next() {
		var qid int64
		var o lihatOpt
		if err := orows.Scan(&qid, &o.Label, &o.Text); err != nil {
			fail(err)
			return
		}
		if q := byID[qid]; q != nil {
			q.Options = append(q.Options, o)
		}
	}
	orows.Close()
	passages, err := h.passages(ctx, comp.ID)
	if err != nil {
		fail(err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"competition": comp, "questions": qs, "passages": passages})
}

// GET /api/admin/lihat/soal/{id}/gambar
func (h *handler) lihatGambar(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	var comp int64
	if id > 0 {
		// soal tak dikenal atau belum terbit: comp tetap 0, dijawab 404 oleh bolehLihat
		_ = h.db.QueryRow(r.Context(), `SELECT id_competition FROM m_questions WHERE id_question=$1 AND status='published'`, id).Scan(&comp)
	}
	if _, ok := h.bolehLihat(w, r, comp); ok {
		h.sendImage(w, r, id)
	}
}
