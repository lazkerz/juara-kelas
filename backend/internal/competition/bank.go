// Package competition: kompetisi, bank soal (manual + impor PDF), pengaturan, dan penyusunan versi ujian.
package competition

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type handler struct {
	area         func(*http.Request) (map[int64]string, error)          // hanya-lihat: sekolah wilayah akun
	lineage      func(*http.Request) (branch, cluster int64, err error) // branch dan cluster akun (gambar Dashboard, mapel wilayah)
	schoolBranch func(context.Context, int64) (int64, error)            // branch sebuah sekolah (modul school); nil pada rute admin
	db           *pgxpool.Pool
	schoolOf     func(context.Context, int64) (int64, error)  // id sekolah siswa (lewat interface modul school); nil pada rute admin
	adminID      func(*http.Request) int64                    // id akun admin pelaku (jejak audit); nil pada rute siswa
	adminRole    func(*http.Request) string                   // peran akun admin pelaku; nil pada rute siswa
	school       func(*http.Request) int64                    // sekolah akun guru; nil pada rute siswa
	schoolLevel  func(context.Context, int64) (string, error) // jenjang sekolah (modul school); nil pada rute siswa
}

// Routes memasang endpoint panel. Default: admin ke atas (r). Rute yang juga untuk guru (g) wajib menyebut cara menemukan kompetisinya
// supaya dibatasi ke challenge sekolahnya, atau membatasi sendiri di handler (own = false).
func Routes(mux *http.ServeMux, db *pgxpool.Pool, acc Access) {
	h := &handler{db: db, adminID: acc.ID, adminRole: acc.Role, school: acc.School, schoolLevel: acc.SchoolLevel, area: acc.Area, lineage: acc.Lineage}
	sr := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, acc.Super(f)) }
	g := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, acc.Panel(f)) }
	own := func(pattern, lookup string, f http.HandlerFunc) { g(pattern, h.ownOnly(lookup, f)) }
	mux.HandleFunc("GET /api/banner", h.listBanners) // publik
	mux.HandleFunc("GET /api/banner/{slot}", h.bannerImage)
	view := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, acc.Region(f)) }
	view("GET /api/admin/lihat/kompetisi", h.lihatDaftar)
	view("GET /api/admin/lihat/kompetisi/{id}", h.lihatSoalKompetisi)
	view("GET /api/admin/lihat/soal/{id}/gambar", h.lihatGambar)
	ge := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, acc.GambarEditor(f)) }
	g("GET /api/admin/dashboard/gambar", h.dashGambarInfo)
	g("GET /api/admin/dashboard/gambar/berkas", h.dashGambarBerkas)
	ge("PUT /api/admin/dashboard/gambar", h.putDashGambar)
	ge("DELETE /api/admin/dashboard/gambar", h.deleteDashGambar)
	ge("GET /api/admin/branch/{id}/gambar", h.branchGambarList)
	ge("GET /api/admin/branch/{id}/gambar/{slot}", h.branchGambarBerkas)
	ge("PUT /api/admin/branch/{id}/gambar/{slot}", h.putBranchGambar)
	ge("DELETE /api/admin/branch/{id}/gambar/{slot}", h.deleteBranchGambar)
	sr("PUT /api/admin/banner/{slot}", h.putBanner)
	sr("DELETE /api/admin/banner/{slot}", h.deleteBanner)
	g("GET /api/admin/skor", h.scoringGet)
	sr("POST /api/admin/skor/preset", h.presetSave)
	sr("PATCH /api/admin/skor/preset/{id}", h.presetSave)
	sr("DELETE /api/admin/skor/preset/{id}", h.presetDelete)
	sr("PATCH /api/admin/skor/pengaturan", h.settingsSave)
	g("GET /api/admin/skor/pratinjau", h.scoringPreview)
	g("GET /api/admin/mapel", h.subjects)
	view("POST /api/admin/mapel", h.createSubject)    // mapel baru: pusat (semua wilayah) atau admin Branch/Cluster (hanya wilayahnya)
	g("GET /api/admin/kompetisi", h.listCompetitions) // guru: disaring di handler
	g("POST /api/admin/kompetisi", h.saveCompetition) // guru: hanya challenge sekolahnya (diperiksa di handler)
	own("PATCH /api/admin/kompetisi/{id}", compFromPath, h.saveCompetition)
	own("DELETE /api/admin/kompetisi/{id}", compFromPath, h.deleteCompetition)
	own("PATCH /api/admin/kompetisi/{id}/mapel/{sid}", compFromPath, h.setSubjectActive)
	own("PUT /api/admin/kompetisi/{id}/sesi", compFromPath, h.setSessions)
	own("PATCH /api/admin/kompetisi/{id}/status", compFromPath, h.setStatus)
	own("GET /api/admin/kompetisi/{id}/soal", compFromPath, h.listQuestions)
	own("POST /api/admin/kompetisi/{id}/soal", compFromPath, h.saveQuestion)
	own("PATCH /api/admin/soal/{id}", compFromQuestion, h.saveQuestion)
	own("DELETE /api/admin/soal/{id}", compFromQuestion, h.deleteQuestion)
	own("GET /api/admin/soal/{id}/gambar", compFromQuestion, h.adminImage)
	own("PUT /api/admin/soal/{id}/gambar", compFromQuestion, h.putImage)
	own("DELETE /api/admin/soal/{id}/gambar", compFromQuestion, h.deleteImage)
	own("POST /api/admin/kompetisi/{id}/impor", compFromPath, h.importPDF)
	own("DELETE /api/admin/impor/{id}", compFromBatch, h.undoImport)
	own("GET /api/admin/kompetisi/{id}/pratinjau", compFromPath, h.preview)
}

var levels = map[string]bool{"SD": true, "SMP": true, "SMA": true, "SMK": true}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

// locked: kompetisi tidak Draf atau sudah ada siswa yang mengerjakan.
func locked(ctx context.Context, q queryer, comp int64) bool {
	var b bool
	q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t_attempts WHERE id_competition=$1) OR EXISTS (SELECT 1 FROM m_competitions WHERE id_competition=$1 AND status IN ('active','finished'))`, comp).Scan(&b)
	return b
}

const draftOnlyMsg = "Perubahan hanya bisa dilakukan dalam mode Draf"

// notDraft: soal, pengaturan, dan penghapusan kompetisi hanya boleh saat Draf (kompetisi yang tidak ada = false, agar tetap 404).
func notDraft(ctx context.Context, q queryer, comp int64) bool {
	var b bool
	q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_competitions WHERE id_competition=$1 AND status<>'draft')`, comp).Scan(&b)
	return b
}

// questionLocked: soal yang ada hanya boleh diubah/dihapus saat Draf. Setelah ada siswa yang mengerjakan, hanya soal belum lengkap
// (tidak pernah disajikan) yang boleh, supaya penilaian tidak rusak.
func questionLocked(ctx context.Context, q queryer, question int64) bool {
	var b bool
	err := q.QueryRow(ctx, `SELECT c.status<>'draft' OR (m.status='published' AND EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_competition=c.id_competition))
		FROM m_questions m JOIN m_competitions c USING (id_competition) WHERE m.id_question=$1`, question).Scan(&b)
	return err != nil || b
}

const liveMsg = "Sudah ada siswa yang mengerjakan: jenjang, model soal, skor, jenis (per mapel/Campuran), dan daftar mapel yang ada tidak bisa diubah atau dikurangi"

// nilaiTetap: sesudah ada siswa yang mengerjakan, di Draf waktu, pengacakan, dan jumlah soal boleh diubah (nurul 2026-11-26; percobaan lama
// memakai snapshot-nya sendiri). Jenjang, skor, jenis per mapel/Campuran, dan keberadaan mapel lama tetap terkunci.
func nilaiTetap(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, comp int64, in compIn) bool {
	var level string
	var pb, pm, st int
	var mix, byDiff bool
	var preset *int64
	var exam string
	if q.QueryRow(ctx, `SELECT education_level, points_base, points_max, id_scoring_preset, speed_tiers, mix, points_by_difficulty, exam_mode FROM m_competitions WHERE id_competition=$1`, comp).
		Scan(&level, &pb, &pm, &preset, &st, &mix, &byDiff, &exam) != nil ||
		(in.ExamMode != "" && in.ExamMode != exam) ||
		(in.PointsByDifficulty != nil && *in.PointsByDifficulty != byDiff) ||
		level != in.EducationLevel || mix != in.Mix || pb != in.PointsBase || pm != in.PointsMax || st != in.SpeedTiers ||
		(preset == nil) != (in.ScoringPreset == nil) || (preset != nil && *preset != *in.ScoringPreset) {
		return false
	}
	want := map[int64]bool{}
	for _, s := range in.Subjects {
		want[s.SubjectID] = true
	}
	rows, err := q.Query(ctx, `SELECT id_subject FROM m_competition_subjects WHERE id_competition=$1`, comp)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) != nil || !want[id] {
			return false
		}
	}
	return rows.Err() == nil
}

const lockedMsg = "Soal terkunci: hanya bisa diubah dalam mode Draf, dan tidak bisa diubah setelah ada siswa yang mengerjakan"

func topicFor(ctx context.Context, q queryer, subject int64) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO m_topics (id_subject, name) VALUES ($1, 'Umum') ON CONFLICT (id_subject, name) DO UPDATE SET name=EXCLUDED.name RETURNING id_topic`, subject).Scan(&id)
	return
}

// ---------- mapel ----------

type subject struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	EducationLevel string `json:"education_level"`
	Owner          string `json:"owner"` // pusat | branch | cluster
}

// subjectVisible: mapel yang boleh dilihat dan dipakai akun (alias m_subjects = s; $1 pusat, $2 branch, $3 cluster akun):
// pusat dan mapel tanpa pemilik; selain itu mapel di dalam branch akun, dan khusus akun cluster/guru (cluster > 0) hanya milik branch itu tanpa cluster atau cluster-nya sendiri.
const subjectVisible = `($1::bool OR s.id_branch IS NULL OR (s.id_branch = $2 AND (s.id_cluster IS NULL OR $3 = 0 OR s.id_cluster = $3)))`

// subjectScope: argumen subjectVisible untuk akun ini.
func (h *handler) subjectScope(r *http.Request) (args []any, err error) {
	if Central(h.adminRole(r)) {
		return []any{true, int64(0), int64(0)}, nil
	}
	b, c, err := h.lineage(r)
	return []any{false, b, c}, err
}

func (h *handler) subjects(w http.ResponseWriter, r *http.Request) {
	scope, err := h.subjectScope(r)
	var rows pgx.Rows
	if err == nil {
		rows, err = h.db.Query(r.Context(), `SELECT s.id_subject, s.name, s.education_level, CASE WHEN s.id_cluster IS NOT NULL THEN 'cluster' WHEN s.id_branch IS NOT NULL THEN 'branch' ELSE 'pusat' END
			FROM m_subjects s WHERE NOT s.is_mix AND `+subjectVisible+` ORDER BY s.education_level, s.name`, scope...)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	out := []subject{}
	for rows.Next() {
		var s subject
		if rows.Scan(&s.ID, &s.Name, &s.EducationLevel, &s.Owner) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out = append(out, s)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) createSubject(w http.ResponseWriter, r *http.Request) {
	var in subject
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 100 || !levels[in.EducationLevel] {
		writeErr(w, http.StatusBadRequest, "Isi nama mapel (maks 100 karakter) dan pilih jenjang")
		return
	}
	// pemilik: pusat (admin pusat, superdev) atau wilayah akun (admin Branch/Cluster); akun wilayah tanpa wilayah ditolak
	var branch, cluster any
	if role := h.adminRole(r); role == "admin_branch" || role == "admin_cluster" {
		b, c, err := h.lineage(r)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if b == 0 {
			writeErr(w, http.StatusForbidden, "tidak punya akses")
			return
		}
		branch = b
		if role == "admin_cluster" {
			cluster = c
		}
	}
	tx, err := h.db.Begin(r.Context())
	if err == nil {
		defer tx.Rollback(r.Context())
		err = tx.QueryRow(r.Context(), `INSERT INTO m_subjects (name, education_level, id_branch, id_cluster) VALUES ($1,$2,$3,$4) RETURNING id_subject`, in.Name, in.EducationLevel, branch, cluster).Scan(&in.ID)
		if err == nil {
			_, err = topicFor(r.Context(), tx, in.ID)
		}
		if err == nil {
			err = tx.Commit(r.Context())
		}
	}
	if dbErr(w, err, "Mapel itu sudah ada untuk jenjang ini") {
		return
	}
	writeJSON(w, http.StatusCreated, in)
}

// ---------- kompetisi + pengaturan ----------

type quota struct {
	SubjectID int64  `json:"subject_id"`
	Name      string `json:"name,omitempty"`
	Count     int    `json:"count"`
	Have      int    `json:"have"` // soal yang sudah ada untuk mapel ini
	Active    bool   `json:"active"`
	Open      string `json:"session_open"` // jam: "2006-01-02T15:04", hari: "2006-01-02"; kosong = tanpa sesi
	Close     string `json:"session_close"`
}

type waktuSesi struct {
	Open  string `json:"session_open"`
	Close string `json:"session_close"`
}

type compOut struct {
	ID                 int64       `json:"id"`
	Name               string      `json:"name"`
	Description        string      `json:"description"`
	EducationLevel     string      `json:"education_level"`
	TotalQuestion      int         `json:"total_question"`
	DurationMinutes    int         `json:"duration_minutes"`
	StartDate          string      `json:"start_date"`
	EndDate            string      `json:"end_date"`
	Status             string      `json:"status"`
	ShuffleQuestions   bool        `json:"shuffle_questions"`
	ShuffleOptions     bool        `json:"shuffle_options"`
	WeightEasy         int         `json:"weight_easy"`
	WeightMedium       int         `json:"weight_medium"`
	WeightHard         int         `json:"weight_hard"`
	WeightVeryHard     int         `json:"weight_very_hard"`
	SessionByDay       bool        `json:"session_by_day"`
	ExamMode           string      `json:"exam_mode"` // quiz | tka
	Mix                bool        `json:"mix"`       // kompetisi campuran: satu kuis, soal semua mapel diacak
	JoinCode           string      `json:"join_code"` // kode 6 digit untuk dibagikan ke siswa
	SecEasy            int         `json:"sec_easy"`  // detik per soal per kesulitan; 0 = kompetisi lama (pakai durasi total x bobot)
	SecMedium          int         `json:"sec_medium"`
	SecHard            int         `json:"sec_hard"`
	SecVeryHard        int         `json:"sec_very_hard"`
	PointsByDifficulty bool        `json:"points_by_difficulty"`
	Questions          int         `json:"questions"`
	Published          int         `json:"published"`
	Drafts             int         `json:"drafts"`
	Flagged            int         `json:"flagged"`
	Locked             bool        `json:"locked"`
	Started            bool        `json:"started"` // sudah ada siswa yang mengerjakan: jenis kompetisi (mapel/campuran) tak bisa diganti
	PointsBase         int         `json:"points_base"`
	PointsMax          int         `json:"points_max"`
	ScoringPreset      *int64      `json:"id_scoring_preset"`
	SpeedTiers         int         `json:"speed_tiers"`
	Subjects           []quota     `json:"subjects"`
	MixSessions        []waktuSesi `json:"mix_sessions"` // Campuran: kosong atau 3 gelombang
	SchoolIDs          []int64     `json:"school_ids"`   // sekolah peserta
	Kind               string      `json:"kind"`         // kompetisi | challenge (challenge = tepat satu sekolah)
	AllSchools         bool        `json:"all_schools"`  // semua sekolah sejenjang (hanya kompetisi); school_ids kosong
	ViewOnly           bool        `json:"view_only"`    // akun terbatas: hanya diikuti sekolahnya, tidak bisa dikelola
}

func (h *handler) listCompetitions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `SELECT c.id_competition, c.name, c.description, c.education_level, c.total_question, c.duration_minutes,
		to_char(c.start_date,'YYYY-MM-DD'), to_char(c.end_date,'YYYY-MM-DD'), c.status, c.shuffle_questions, c.shuffle_options, c.weight_easy, c.weight_medium, c.weight_hard, c.weight_very_hard, c.points_base, c.points_max, c.id_scoring_preset, c.speed_tiers, coalesce(c.sec_easy,0), coalesce(c.sec_medium,0), coalesce(c.sec_hard,0), coalesce(c.sec_very_hard,0), c.mix, c.points_by_difficulty, CASE WHEN c.kind='challenge' THEN c.join_code ELSE '' END, c.kind, c.all_schools, c.session_by_day, c.exam_mode,
		count(q.id_question), count(q.id_question) FILTER (WHERE q.status='published'), count(q.id_question) FILTER (WHERE q.status='draft'),
		count(q.id_question) FILTER (WHERE cardinality(array_remove(q.flags,'rumus')) > 0),
		(EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_competition=c.id_competition) OR c.status IN ('active','finished')),
		EXISTS (SELECT 1 FROM t_attempts a WHERE a.id_competition=c.id_competition)
		FROM m_competitions c LEFT JOIN m_questions q USING (id_competition)
		GROUP BY c.id_competition ORDER BY c.start_date DESC, c.id_competition DESC`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	out, byID := []*compOut{}, map[int64]*compOut{}
	for rows.Next() {
		c := &compOut{Subjects: []quota{}, SchoolIDs: []int64{}, MixSessions: []waktuSesi{}}
		if rows.Scan(&c.ID, &c.Name, &c.Description, &c.EducationLevel, &c.TotalQuestion, &c.DurationMinutes, &c.StartDate, &c.EndDate, &c.Status,
			&c.ShuffleQuestions, &c.ShuffleOptions, &c.WeightEasy, &c.WeightMedium, &c.WeightHard, &c.WeightVeryHard, &c.PointsBase, &c.PointsMax, &c.ScoringPreset, &c.SpeedTiers, &c.SecEasy, &c.SecMedium, &c.SecHard, &c.SecVeryHard, &c.Mix, &c.PointsByDifficulty, &c.JoinCode, &c.Kind, &c.AllSchools, &c.SessionByDay, &c.ExamMode, &c.Questions, &c.Published, &c.Drafts, &c.Flagged, &c.Locked, &c.Started) != nil {
			rows.Close()
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out, byID[c.ID] = append(out, c), c
	}
	rows.Close()
	qrows, err := h.db.Query(r.Context(), `SELECT cs.id_competition, cs.id_subject, s.name, cs.question_count, cs.is_active,
		(SELECT count(*) FROM m_questions q JOIN m_topics t USING (id_topic) WHERE q.id_competition=cs.id_competition AND t.id_subject=cs.id_subject)
		, cs.session_open, cs.session_close FROM m_competition_subjects cs JOIN m_subjects s USING (id_subject) ORDER BY s.name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer qrows.Close()
	for qrows.Next() {
		var cid int64
		var q quota
		var open, close *time.Time
		if qrows.Scan(&cid, &q.SubjectID, &q.Name, &q.Count, &q.Active, &q.Have, &open, &close) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if c := byID[cid]; c != nil {
			if open != nil && close != nil {
				layout := fmtJam
				if c.SessionByDay {
					layout = fmtHari
				}
				q.Open, q.Close = open.Format(layout), close.Format(layout)
			}
			c.Subjects = append(c.Subjects, q)
		}
	}
	qrows.Close()
	grows, err := h.db.Query(r.Context(), `SELECT g.id_competition, g.session_open, g.session_close FROM m_mix_sessions g JOIN m_competitions c USING (id_competition)
		WHERE c.mix ORDER BY g.id_competition, g.session_no`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer grows.Close()
	for grows.Next() {
		var cid int64
		var open, close time.Time
		if grows.Scan(&cid, &open, &close) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if c := byID[cid]; c != nil {
			c.MixSessions = append(c.MixSessions, waktuSesi{open.Format(fmtJam), close.Format(fmtJam)})
		}
	}
	grows.Close()
	srows, err := h.db.Query(r.Context(), `SELECT id_competition, id_school FROM m_competition_schools ORDER BY id_school`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer srows.Close()
	for srows.Next() {
		var cid, sid int64
		if srows.Scan(&cid, &sid) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if c := byID[cid]; c != nil {
			c.SchoolIDs = append(c.SchoolIDs, sid)
		}
	}
	if role := h.adminRole(r); !Central(role) {
		area, err := h.area(r)
		if err != nil {
			slog.Error("cakupan sekolah gagal dimuat", "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		out = forLimited(out, role, h.school(r), area)
	}
	writeJSON(w, http.StatusOK, out)
}

// forLimited: milik sendiri utuh; kompetisi yang hanya diikuti: nama, jenjang, jadwal, dan status (tanpa soal, skor, atau sekolah lain).
func forLimited(all []*compOut, role string, school int64, area map[int64]string) []*compOut {
	out := []*compOut{}
	for _, c := range all {
		own, participates := areaAccess(role, school, area, c.Kind, c.Status, c.EducationLevel, c.AllSchools, c.SchoolIDs)
		switch {
		case own:
			out = append(out, c)
		case participates:
			out = append(out, &compOut{ID: c.ID, Name: c.Name, EducationLevel: c.EducationLevel, StartDate: c.StartDate, EndDate: c.EndDate,
				Status: c.Status, Kind: c.Kind, ViewOnly: true, Subjects: []quota{}, SchoolIDs: []int64{}, MixSessions: []waktuSesi{}})
		}
	}
	return out
}

type compIn struct {
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	EducationLevel     string  `json:"education_level"`
	TotalQuestion      int     `json:"total_question"`
	DurationMinutes    int     `json:"duration_minutes"`
	StartDate          string  `json:"start_date"`
	EndDate            string  `json:"end_date"`
	ShuffleQuestions   bool    `json:"shuffle_questions"`
	ShuffleOptions     bool    `json:"shuffle_options"`
	WeightEasy         int     `json:"weight_easy"`
	WeightMedium       int     `json:"weight_medium"`
	WeightHard         int     `json:"weight_hard"`
	WeightVeryHard     int     `json:"weight_very_hard"`
	ExamMode           string  `json:"exam_mode"` // kosong = tidak diubah (baru: quiz)
	Mix                bool    `json:"mix"`
	SecEasy            int     `json:"sec_easy"` // 0/0/0/0 = pakai durasi total x bobot; terisi = detik per soal, durasi total dihitung server
	SecMedium          int     `json:"sec_medium"`
	SecHard            int     `json:"sec_hard"`
	SecVeryHard        int     `json:"sec_very_hard"`
	PointsBase         int     `json:"points_base"` // kosong (0/0/tanpa preset) = preset default (baru) / nilai sekarang (ubah)
	PointsMax          int     `json:"points_max"`
	ScoringPreset      *int64  `json:"id_scoring_preset"`    // hanya penanda preset yang dipilih; nilai berbeda dari preset = Kustom
	SpeedTiers         int     `json:"speed_tiers"`          // 0 = ikut preset default (baru) / nilai sekarang (ubah); hanya dipakai rumus tiered-v1
	PointsByDifficulty *bool   `json:"points_by_difficulty"` // Poin Standar 10/15/20/25; nil = tidak diubah (baru: false)
	Subjects           []quota `json:"subjects"`
	SchoolIDs          []int64 `json:"school_ids"`  // nil = tidak diubah
	AllSchools         *bool   `json:"all_schools"` // nil = tidak diubah (baru: false)
	Kind               string  `json:"kind"`        // hanya dibaca saat membuat; kosong = kompetisi
}

// saveCompetition: POST = buat baru (draf), PATCH /{id} = ubah pengaturan (ditolak bila sudah ada yang mengerjakan).
func (h *handler) saveCompetition(w http.ResponseWriter, r *http.Request) {
	var in compIn
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	start, e1 := time.Parse("2006-01-02", in.StartDate)
	end, e2 := time.Parse("2006-01-02", in.EndDate)
	sum, bad, seen, ids := 0, false, map[int64]bool{}, []int64{}
	maxQuota := in.TotalQuestion // tiap mapel dikerjakan dalam durasi penuh; tanpa mapel, total soal
	if len(in.Subjects) > 0 {
		maxQuota = 0
	}
	for _, s := range in.Subjects {
		maxQuota = max(maxQuota, s.Count)
		sum += s.Count
		bad = bad || s.Count < 1 || seen[s.SubjectID]
		seen[s.SubjectID] = true
		ids = append(ids, s.SubjectID)
	}
	if in.Mix && sum > 0 { // satu kuis memuat semua soal: waktu total harus cukup untuk jumlah soal seluruh mapel
		maxQuota = sum
	}
	id, editing := pathID(r)
	if in.ExamMode == "" {
		in.ExamMode = "quiz"
		if editing {
			h.db.QueryRow(r.Context(), `SELECT exam_mode FROM m_competitions WHERE id_competition=$1`, id).Scan(&in.ExamMode)
		}
	}
	if in.ExamMode == "tka" { // TKA hanya mengenal satu durasi
		in.SecEasy, in.SecMedium, in.SecHard, in.SecVeryHard = 0, 0, 0, 0
	}
	secMode := in.SecEasy+in.SecMedium+in.SecHard+in.SecVeryHard > 0
	secOK := secOKf(in.SecEasy) && secOKf(in.SecMedium) && secOKf(in.SecHard) && secOKf(in.SecVeryHard)
	if secMode && secOK { // durasi total = batas atas (semua soal terpanjang); batas efektif tetap per soal
		in.DurationMinutes = (maxQuota*max(in.SecEasy, in.SecMedium, in.SecHard, in.SecVeryHard) + 59) / 60
	}
	if editing { // jenis tidak bisa diganti setelah dibuat
		if h.db.QueryRow(r.Context(), `SELECT kind FROM m_competitions WHERE id_competition=$1`, id).Scan(&in.Kind) != nil {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
	} else {
		if in.Kind == "" {
			in.Kind = "kompetisi"
		}
	}
	if role := h.adminRole(r); !Central(role) {
		limit := h.limitToArea
		if role == guruRole {
			limit = h.limitToGuru
		}
		if status, msg := limit(r, &in, editing); msg != "" {
			writeErr(w, status, msg)
			return
		}
	}
	scoringMsg := h.scoringOf(r.Context(), &in, id, editing) // melengkapi/memvalidasi B, M, preset terhadap pengaturan global
	if scoringMsg == "" && !slices.Contains([]string{"admin", "superdev"}, h.adminRole(r)) && !h.adminScoreAllowed(r.Context(), in, id, editing) {
		writeErr(w, http.StatusForbidden, "Skor kustom hanya untuk admin pusat. Pilih Poin Standar atau Poin Sama.")
		return
	}
	switch {
	case in.ExamMode != "quiz" && in.ExamMode != "tka":
		writeErr(w, http.StatusBadRequest, "Model soal harus Game atau TKA")
	case in.Kind != "kompetisi" && in.Kind != "challenge":
		writeErr(w, http.StatusBadRequest, "Jenis harus kompetisi atau challenge")
	case in.Kind == "challenge" && in.AllSchools != nil && *in.AllSchools:
		writeErr(w, http.StatusBadRequest, "Challenge hanya untuk satu sekolah")
	case in.Kind == "challenge" && len(in.SchoolIDs) > 1:
		writeErr(w, http.StatusBadRequest, "Challenge hanya untuk satu sekolah")
	case in.Name == "" || len([]rune(in.Name)) > 150:
		writeErr(w, http.StatusBadRequest, "Isi nama kompetisi (maks 150 karakter)")
	case len([]rune(in.Description)) > 500:
		writeErr(w, http.StatusBadRequest, "Deskripsi maks 500 karakter")
	case !levels[in.EducationLevel]:
		writeErr(w, http.StatusBadRequest, "Pilih jenjang")
	case in.TotalQuestion < 1 || in.TotalQuestion > 200:
		writeErr(w, http.StatusBadRequest, "Jumlah soal 1-200")
	case secMode && !secOK:
		writeErr(w, http.StatusBadRequest, "Detik per soal untuk Mudah, Sedang, Sulit, dan Sangat Sulit harus 10-600")
	case in.DurationMinutes < 1 || in.DurationMinutes > 300:
		writeErr(w, http.StatusBadRequest, "Waktu pengerjaan 1-300 menit")
	case in.DurationMinutes*60 < minSecPerQuestion*maxQuota:
		writeErr(w, http.StatusBadRequest, "Waktu terlalu singkat: rata-rata minimal "+strconv.Itoa(minSecPerQuestion)+" detik per soal (mapel terbanyak "+strconv.Itoa(maxQuota)+" soal, butuh minimal "+strconv.Itoa((minSecPerQuestion*maxQuota+59)/60)+" menit)")
	case !bobotOK(in.WeightEasy) || !bobotOK(in.WeightMedium) || !bobotOK(in.WeightHard) || !bobotOK(in.WeightVeryHard):
		writeErr(w, http.StatusBadRequest, "Bobot waktu per tingkat kesulitan 1-10")
	case e1 != nil || e2 != nil || end.Before(start):
		writeErr(w, http.StatusBadRequest, "Tanggal mulai/selesai tidak valid (selesai tidak boleh sebelum mulai)")
	case bad:
		writeErr(w, http.StatusBadRequest, "Jatah soal tiap mapel minimal 1 dan satu mapel tidak boleh dipilih dua kali")
	case len(in.Subjects) > 0 && sum != in.TotalQuestion:
		writeErr(w, http.StatusBadRequest, "Jumlah soal per mapel ("+strconv.Itoa(sum)+") harus sama dengan jumlah soal total ("+strconv.Itoa(in.TotalQuestion)+")")
	case scoringMsg != "":
		writeErr(w, http.StatusBadRequest, scoringMsg)
	default:
		h.persistCompetition(w, r, in, ids)
	}
}

// limitToGuru: guru hanya membuat/mengubah challenge untuk sekolahnya sendiri, dengan jenjang sekolah itu.
// Kepemilikan saat mengubah sudah diperiksa ownOnly. Mengembalikan pesan kosong bila boleh.
func (h *handler) limitToGuru(r *http.Request, in *compIn, editing bool) (int, string) {
	school := h.school(r)
	if in.Kind != "challenge" {
		return http.StatusForbidden, "Guru hanya bisa membuat challenge."
	}
	if !editing && len(in.SchoolIDs) == 0 {
		in.SchoolIDs = []int64{school}
	}
	if in.SchoolIDs != nil && !slices.Equal(in.SchoolIDs, []int64{school}) {
		return http.StatusForbidden, "Challenge guru hanya untuk sekolah Anda sendiri."
	}
	level, err := h.schoolLevel(r.Context(), school)
	if err != nil {
		slog.Error("jenjang sekolah guru gagal dimuat", "err", err)
		return http.StatusInternalServerError, "gagal"
	}
	if in.EducationLevel != level {
		return http.StatusBadRequest, "Jenjang challenge harus sama dengan jenjang sekolah Anda (" + level + ")."
	}
	return 0, ""
}

// limitToArea: admin Branch/Cluster hanya membuat/mengubah yang dampaknya di sekolah wilayahnya. Kepemilikan saat
// mengubah sudah diperiksa ownOnly. Mengembalikan pesan kosong bila boleh.
func (h *handler) limitToArea(r *http.Request, in *compIn, editing bool) (int, string) {
	if role := h.adminRole(r); role != "admin_branch" && role != "admin_cluster" {
		return http.StatusForbidden, "tidak punya akses"
	}
	if in.AllSchools != nil && *in.AllSchools {
		return http.StatusForbidden, "Pilih sekolah di wilayah Anda satu per satu; \"semua sekolah\" hanya untuk pusat."
	}
	if (!editing || in.SchoolIDs != nil) && len(in.SchoolIDs) == 0 {
		return http.StatusBadRequest, "Pilih minimal satu sekolah di wilayah Anda."
	}
	area, err := h.area(r)
	if err != nil {
		slog.Error("cakupan sekolah gagal dimuat", "err", err)
		return http.StatusInternalServerError, "gagal"
	}
	for _, id := range in.SchoolIDs {
		level, ok := area[id]
		if !ok {
			return http.StatusForbidden, "Ada sekolah di luar wilayah Anda."
		}
		if level != in.EducationLevel {
			return http.StatusBadRequest, "Jenjang sekolah peserta harus sama dengan jenjang kompetisi."
		}
	}
	return 0, ""
}

const minSecPerQuestion = 10

func bobotOK(n int) bool { return n >= 1 && n <= 10 }

func secOKf(n int) bool { return n >= minSecPerQuestion && n <= 600 }

func (h *handler) persistCompetition(w http.ResponseWriter, r *http.Request, in compIn, subjectIDs []int64) {
	ctx := r.Context()
	id, editing := pathID(r)
	if r.Method == http.MethodPatch && !editing {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if editing && notDraft(ctx, h.db, id) {
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	}
	// Draf yang sudah pernah dikerjakan siswa: pengaturan penilaian tetap terkunci.
	var started bool
	if editing {
		h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t_attempts WHERE id_competition=$1)`, id).Scan(&started)
	}
	live := editing && started
	if live && !nilaiTetap(ctx, h.db, id, in) {
		writeErr(w, http.StatusConflict, liveMsg)
		return
	}
	if len(subjectIDs) > 0 {
		var n int
		scope, err := h.subjectScope(r)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		h.db.QueryRow(ctx, `SELECT count(*) FROM m_subjects s WHERE s.id_subject = ANY($4) AND s.education_level=$5 AND `+subjectVisible, append(scope, subjectIDs, in.EducationLevel)...).Scan(&n)
		if n != len(subjectIDs) {
			writeErr(w, http.StatusBadRequest, "Ada mapel yang tidak sesuai jenjang kompetisi atau di luar wilayah Anda")
			return
		}
	}
	if in.AllSchools != nil && *in.AllSchools {
		in.SchoolIDs = []int64{} // daftar per sekolah tidak dipakai selama "semua sekolah"
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	if editing {
		var tag pgconn.CommandTag
		tag, err = tx.Exec(ctx, `UPDATE m_competitions SET name=$2, description=$3, education_level=$4, total_question=$5, duration_minutes=$6, start_date=$7, end_date=$8,
			shuffle_questions=$9, shuffle_options=$10, weight_easy=$11, weight_medium=$12, weight_hard=$13, weight_very_hard=$14, points_base=$15, points_max=$16, id_scoring_preset=$17, speed_tiers=$18,
			sec_easy=NULLIF($19::int,0), sec_medium=NULLIF($20::int,0), sec_hard=NULLIF($21::int,0), sec_very_hard=NULLIF($22::int,0), mix=$23, all_schools=coalesce($24, all_schools), points_by_difficulty=coalesce($25, points_by_difficulty), exam_mode=$26 WHERE id_competition=$1`, id, in.Name, in.Description, in.EducationLevel, in.TotalQuestion, in.DurationMinutes, in.StartDate, in.EndDate, in.ShuffleQuestions, in.ShuffleOptions, in.WeightEasy, in.WeightMedium, in.WeightHard, in.WeightVeryHard, in.PointsBase, in.PointsMax, in.ScoringPreset, in.SpeedTiers, in.SecEasy, in.SecMedium, in.SecHard, in.SecVeryHard, in.Mix, in.AllSchools, in.PointsByDifficulty, in.ExamMode)
		if err == nil && tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO m_competitions (name, description, education_level, total_question, duration_minutes, start_date, end_date, shuffle_questions, shuffle_options, weight_easy, weight_medium, weight_hard, weight_very_hard, points_base, points_max, id_scoring_preset, speed_tiers, sec_easy, sec_medium, sec_hard, sec_very_hard, mix, kind, all_schools, created_by, points_by_difficulty, exam_mode)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,NULLIF($18::int,0),NULLIF($19::int,0),NULLIF($20::int,0),NULLIF($21::int,0),$22,$23,coalesce($24,false),$25,coalesce($26,false),$27) RETURNING id_competition`, in.Name, in.Description, in.EducationLevel, in.TotalQuestion, in.DurationMinutes, in.StartDate, in.EndDate, in.ShuffleQuestions, in.ShuffleOptions, in.WeightEasy, in.WeightMedium, in.WeightHard, in.WeightVeryHard, in.PointsBase, in.PointsMax, in.ScoringPreset, in.SpeedTiers, in.SecEasy, in.SecMedium, in.SecHard, in.SecVeryHard, in.Mix, in.Kind, in.AllSchools, h.adminID(r), in.PointsByDifficulty, in.ExamMode).Scan(&id)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `DELETE FROM m_competition_subjects WHERE id_competition=$1 AND id_subject <> ALL($2)`, id, append([]int64{}, subjectIDs...))
	}
	for i := 0; err == nil && i < len(in.Subjects); i++ {
		// upsert: saklar On/Off mapel yang sudah ada tidak berubah; mapel baru di tengah kompetisi mulai dalam keadaan Off
		_, err = tx.Exec(ctx, `INSERT INTO m_competition_subjects (id_competition, id_subject, question_count, is_active) VALUES ($1,$2,$3,$4)
			ON CONFLICT (id_competition, id_subject) DO UPDATE SET question_count=EXCLUDED.question_count`, id, in.Subjects[i].SubjectID, in.Subjects[i].Count, !live)
	}
	if err == nil && in.SchoolIDs != nil {
		if _, err = tx.Exec(ctx, `DELETE FROM m_competition_schools WHERE id_competition=$1 AND id_school <> ALL($2)`, id, in.SchoolIDs); err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO m_competition_schools (id_competition, id_school) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, in.SchoolIDs)
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if dbErr(w, err, "Data sudah ada") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (h *handler) deleteCompetition(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if notDraft(r.Context(), h.db, id) {
		writeErr(w, http.StatusConflict, draftOnlyMsg)
		return
	}
	tag, err := h.db.Exec(r.Context(), `DELETE FROM m_competitions WHERE id_competition=$1`, id)
	if dbErr(w, err, "") {
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- util ----------

func readJSON(w http.ResponseWriter, r *http.Request, in any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<18)
	if json.NewDecoder(r.Body).Decode(in) != nil {
		writeErr(w, http.StatusBadRequest, "body tidak valid")
		return false
	}
	return true
}

// dbErr: 23505 = duplikat, 23503 = masih dipakai data lain / induk tidak ada.
func dbErr(w http.ResponseWriter, err error, dupMsg string) bool {
	if err == nil {
		return false
	}
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &pe) && pe.Code == "23505":
		writeErr(w, http.StatusConflict, dupMsg)
	case errors.As(err, &pe) && pe.Code == "23503":
		writeErr(w, http.StatusConflict, "Data masih dipakai (mis. sudah ada siswa yang mengerjakan) atau induknya tidak ada")
	default:
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// setSubjectActive: saklar On/Off mapel. Tidak ikut terkunci (tidak mengubah soal).
func (h *handler) setSubjectActive(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	sid, err := strconv.ParseInt(r.PathValue("sid"), 10, 64)
	var in struct {
		Active bool `json:"active"`
	}
	if !ok || err != nil || json.NewDecoder(r.Body).Decode(&in) != nil {
		writeErr(w, http.StatusBadRequest, "data tidak valid")
		return
	}
	if in.Active { // membuka mapel: kuota harus dapat dipenuhi (tidak diam-diam dikurangi)
		if m := h.quotaShortfall(r.Context(), id, sid); m != "" {
			writeErr(w, http.StatusConflict, m)
			return
		}
	}
	tag, err := h.db.Exec(r.Context(), `UPDATE m_competition_subjects SET is_active=$3 WHERE id_competition=$1 AND id_subject=$2`, id, sid, in.Active)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "mapel tidak ada di kompetisi ini")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setStatus: draft / active (Berlangsung) / finished. Mengaktifkan butuh semua soal lengkap; sesi dibuat otomatis bila belum ada
// (siswa tidak bisa mulai tanpa sesi). shortcut: 1 sesi seluruh periode, kapasitas 1000; jadwal 4 sesi per hari menyusul.
func (h *handler) setStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	var in struct {
		Status string `json:"status"`
	}
	if !ok || json.NewDecoder(r.Body).Decode(&in) != nil || (in.Status != "draft" && in.Status != "active" && in.Status != "finished") {
		writeErr(w, http.StatusBadRequest, "status tidak valid")
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	if in.Status == "active" {
		var kurang int
		if tx.QueryRow(ctx, `SELECT count(*) FROM m_questions WHERE id_competition=$1 AND status='draft'`, id).Scan(&kurang) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if kurang > 0 {
			writeErr(w, http.StatusConflict, fmt.Sprintf("%d soal belum lengkap: perbaiki atau hapus dulu, lalu publish lagi", kurang))
			return
		}
		if m := h.quotaShortfall(ctx, id, 0); m != "" {
			writeErr(w, http.StatusConflict, m)
			return
		}
		var schools int
		var kind string
		var all, lewat bool
		scanErr := tx.QueryRow(ctx, `SELECT kind, all_schools, (SELECT count(*) FROM m_competition_schools WHERE id_competition=$1), end_date < `+hariIniWIB+` FROM m_competitions WHERE id_competition=$1`, id).Scan(&kind, &all, &schools, &lewat)
		if scanErr == nil && lewat {
			writeErr(w, http.StatusConflict, "Tanggal selesai sudah lewat. Ubah tanggal di Pengaturan, lalu publish lagi.")
			return
		}
		if scanErr != nil || schools == 0 && !all {
			writeErr(w, http.StatusConflict, "Pilih minimal satu sekolah peserta")
			return
		}
		if kind == "challenge" && schools != 1 {
			writeErr(w, http.StatusConflict, "Challenge harus tepat satu sekolah")
			return
		}
		// diperiksa lagi: tanggal, durasi, atau daftar mapel bisa berubah sesudah sesi disimpan
		j, err := loadJadwalSesi(ctx, tx, id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		if m := j.cek(); m != "" {
			writeErr(w, http.StatusConflict, m)
			return
		}
		var published int
		if tx.QueryRow(ctx, `SELECT count(*) FROM m_questions WHERE id_competition=$1 AND status='published'`, id).Scan(&published) != nil || published == 0 {
			writeErr(w, http.StatusConflict, "Belum ada soal")
			return
		}
		if _, err := tx.Exec(ctx, `INSERT INTO m_sessions (id_competition, session_no, start_time, end_time, capacity)
			SELECT id_competition, 1, start_date, end_date + 1, 1000 FROM m_competitions WHERE id_competition=$1
			AND NOT EXISTS (SELECT 1 FROM m_sessions WHERE id_competition=$1)`, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE m_competitions SET status=$2 WHERE id_competition=$1`, id, in.Status)
	if err != nil || tag.RowsAffected() == 0 || tx.Commit(ctx) != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// quotaShortfall: "" bila kuota soal tiap mapel aktif (subject=0: semua mapel aktif; selain itu hanya mapel itu) dapat dipenuhi oleh soal terbit
// (status published = soal lengkap; termasuk batas soal berwacana), selain itu pesan rinci. Dipakai saat mengaktifkan kompetisi/mapel: kuota Admin tidak boleh diam-diam dikurangi.
func (h *handler) quotaShortfall(ctx context.Context, comp, subject int64) string {
	rows, err := h.db.Query(ctx, `SELECT cs.id_subject, s.name, cs.question_count FROM m_competition_subjects cs JOIN m_subjects s USING (id_subject)
		WHERE cs.id_competition=$1 AND cs.question_count > 0 AND ($2 = 0 OR cs.id_subject = $2) AND ($2 <> 0 OR cs.is_active) ORDER BY s.name`, comp, subject)
	if err != nil {
		return "Kuota soal belum dapat diperiksa"
	}
	type need struct {
		id    int64
		name  string
		count int
	}
	var needs []need
	for rows.Next() {
		var n need
		if rows.Scan(&n.id, &n.name, &n.count) != nil {
			rows.Close()
			return "Kuota soal belum dapat diperiksa"
		}
		needs = append(needs, n)
	}
	rows.Close()
	var msgs []string
	for _, n := range needs {
		qr, err := h.db.Query(ctx, `SELECT q.id_question, coalesce(q.id_passage,0) FROM m_questions q JOIN m_topics t USING (id_topic)
			WHERE q.id_competition=$1 AND t.id_subject=$2 AND q.status='published' ORDER BY q.id_question`, comp, n.id)
		if err != nil {
			return "Kuota soal belum dapat diperiksa"
		}
		var pool []BankQuestion
		for qr.Next() {
			var q BankQuestion
			if qr.Scan(&q.ID, &q.PassageID) != nil {
				qr.Close()
				return "Kuota soal belum dapat diperiksa"
			}
			pool = append(pool, q)
		}
		qr.Close()
		if _, ok := PickQuestions(0, pool, n.count); !ok {
			why := ""
			if len(pool) >= n.count {
				why = " (jumlah tepat tidak dapat dibentuk karena soal berwacana tidak dapat dipisah)"
			}
			msgs = append(msgs, fmt.Sprintf("%s: kuota %d soal, soal siap %d%s", n.name, n.count, len(pool), why))
		}
	}
	if len(msgs) > 0 {
		return "Soal belum mencukupi kuota: " + strings.Join(msgs, "; ")
	}
	return ""
}
