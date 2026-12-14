package competition

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Konfigurasi skor yang dikelola Admin: preset (template nilai) dan pengaturan global. Membaca: semua admin (untuk form kompetisi);
// mengubah: hanya peran yang diizinkan eksplisit (superGuard, lihat auth.RequireRoles). Perubahan hanya berlaku untuk kompetisi/attempt
// BARU: kompetisi menyimpan salinan nilai, attempt menyimpan snapshot. Plafon di bawah adalah pengaman teknis (overflow/nilai absurd),
// bukan aturan bisnis; batas bisnis berada di m_scoring_settings. Nilai di luar batas DITOLAK, tidak pernah dipotong.
const (
	maxTechPoints = 1_000_000 // skor attempt = M x jumlah soal harus muat di int 32-bit
	maxTechMS     = 600_000   // toleransi jaringan dan grace
	minSpeedTiers = 2         // tiered-v1: t_attempts_snapshot_chk mewajibkan 2..100
	maxSpeedTiers = 100
)

type presetOut struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PointsBase int    `json:"points_base"`
	PointsMax  int    `json:"points_max"`
	SpeedTiers int    `json:"speed_tiers"`
	IsDefault  bool   `json:"is_default"`
	IsArchived bool   `json:"is_archived"`
}

type settingsOut struct {
	ActiveFormula   string `json:"active_formula"`
	MinPointsBase   int    `json:"min_points_base"`
	MaxPointsMax    int    `json:"max_points_max"`
	NetworkPoolMS   int    `json:"network_pool_ms"`
	GraceQuestionMS int    `json:"grace_question_ms"`
	GraceAttemptMS  int    `json:"grace_attempt_ms"`
}

// limitsOut: batas teknis validasi yang ditentukan backend; frontend memakainya apa adanya (tidak menulis angka sendiri).
type limitsOut struct {
	MinSecPerQuestion int `json:"min_sec_per_question"`
	MaxTechPoints     int `json:"max_tech_points"`
	MaxTechMS         int `json:"max_tech_ms"`
	MinSpeedTiers     int `json:"min_speed_tiers"`
	MaxSpeedTiers     int `json:"max_speed_tiers"`
}

func loadSettings(ctx context.Context, q queryer) (s settingsOut, err error) {
	err = q.QueryRow(ctx, `SELECT active_formula, min_points_base, max_points_max, network_pool_ms, grace_question_ms, grace_attempt_ms FROM m_scoring_settings WHERE id=1`).
		Scan(&s.ActiveFormula, &s.MinPointsBase, &s.MaxPointsMax, &s.NetworkPoolMS, &s.GraceQuestionMS, &s.GraceAttemptMS)
	return
}

// GET /api/admin/skor
func (h *handler) scoringGet(w http.ResponseWriter, r *http.Request) {
	s, err := loadSettings(r.Context(), h.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT id_preset, name, points_base, points_max, speed_tiers, is_default, is_archived FROM m_scoring_presets ORDER BY is_archived, is_default DESC, points_max DESC, name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	presets := []presetOut{}
	for rows.Next() {
		var p presetOut
		if rows.Scan(&p.ID, &p.Name, &p.PointsBase, &p.PointsMax, &p.SpeedTiers, &p.IsDefault, &p.IsArchived) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		presets = append(presets, p)
	}
	names := make([]string, 0, len(formulas))
	for n := range formulas {
		names = append(names, n)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"presets": presets, "settings": s, "formulas": names,
		"limits": limitsOut{MinSecPerQuestion: minSecPerQuestion, MaxTechPoints: maxTechPoints, MaxTechMS: maxTechMS, MinSpeedTiers: minSpeedTiers, MaxSpeedTiers: maxSpeedTiers},
	})
}

// pointsRangeMsg: nil bila B dan M sah menurut pengaturan global; selain itu pesan eksplisit (nilai tidak diubah).
func pointsRangeMsg(base, mx int, s settingsOut) string {
	switch {
	case base < s.MinPointsBase:
		return fmt.Sprintf("Poin dasar minimal %d", s.MinPointsBase)
	case mx > s.MaxPointsMax:
		return fmt.Sprintf("Poin maksimal tidak boleh lebih dari %d", s.MaxPointsMax)
	case mx < base:
		return "Poin maksimal tidak boleh lebih kecil dari poin dasar"
	}
	return ""
}

// tiersMsg: pesan galat bila jumlah tingkat kecepatan di luar batas ("" = sah). Nilai tidak pernah dipotong.
func tiersMsg(n int) string {
	if n < minSpeedTiers || n > maxSpeedTiers {
		return fmt.Sprintf("Jumlah tingkat kecepatan harus %d-%d", minSpeedTiers, maxSpeedTiers)
	}
	return ""
}

// GET /api/admin/skor/pratinjau?base=&max=&tiers=&batas=(detik): tabel poin rumus tiered-v1 dari fungsi yang sama dengan penilaian attempt.
// Satu baris per tingkat: elapsed (ms) > dari_ms sampai <= sampai_ms; tingkat yang lebarnya < 1 ms dilewati. Lewat batas = 0 poin.
func (h *handler) scoringPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	base, e1 := strconv.Atoi(q.Get("base"))
	mx, e2 := strconv.Atoi(q.Get("max"))
	n, e3 := strconv.Atoi(q.Get("tiers"))
	sec, e4 := strconv.Atoi(q.Get("batas"))
	switch {
	case e1 != nil || e2 != nil || e3 != nil || e4 != nil || base < 1 || mx < base || mx > maxTechPoints:
		writeErr(w, http.StatusBadRequest, "Isi poin dasar, poin maksimal, tingkat, dan batas waktu dengan benar")
		return
	case tiersMsg(n) != "":
		writeErr(w, http.StatusBadRequest, tiersMsg(n))
		return
	case sec < 1 || sec > 300*60:
		writeErr(w, http.StatusBadRequest, "Batas waktu soal 1-18000 detik")
		return
	}
	type row struct {
		FromMS int `json:"from_ms"`
		ToMS   int `json:"to_ms"`
		Points int `json:"points"`
	}
	limit := sec * 1000
	rows := []row{}
	for t := 0; t < n; t++ {
		from, to := t*limit/n, (t+1)*limit/n // tingkat t = elapsed dalam (from, to]
		if to > from {
			if t == n-1 {
				to = limit - 1 // elapsed >= batas = terlambat (0 poin), bukan bagian tingkat terakhir
			}
			rows = append(rows, row{from, to, tieredV1(base, mx, n, limit, to)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "limit_ms": limit})
}

type presetIn struct {
	Name       string `json:"name"`
	PointsBase int    `json:"points_base"`
	PointsMax  int    `json:"points_max"`
	SpeedTiers int    `json:"speed_tiers"`
	IsDefault  bool   `json:"is_default"`
}

// POST /api/admin/skor/preset, PATCH /api/admin/skor/preset/{id}
func (h *handler) presetSave(w http.ResponseWriter, r *http.Request) {
	var in presetIn
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	ctx := r.Context()
	s, err := loadSettings(ctx, h.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	if in.Name == "" || len([]rune(in.Name)) > 60 {
		writeErr(w, http.StatusBadRequest, "Isi nama preset (maks 60 karakter)")
		return
	}
	if m := pointsRangeMsg(in.PointsBase, in.PointsMax, s); m != "" {
		writeErr(w, http.StatusBadRequest, m)
		return
	}
	if m := tiersMsg(in.SpeedTiers); m != "" {
		writeErr(w, http.StatusBadRequest, m)
		return
	}
	id, editing := pathID(r)
	tx, err := h.db.Begin(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer tx.Rollback(ctx)
	if in.IsDefault { // satu preset default: lepas yang lama dulu (indeks unik parsial)
		_, err = tx.Exec(ctx, `UPDATE m_scoring_presets SET is_default=false WHERE is_default`)
	}
	by := h.adminID(r)
	if err == nil && editing {
		var tag interface{ RowsAffected() int64 }
		tag, err = tx.Exec(ctx, `UPDATE m_scoring_presets SET name=$2, points_base=$3, points_max=$4, speed_tiers=$7, is_default=$5, updated_at=now(), updated_by=$6
			WHERE id_preset=$1 AND NOT is_archived`, id, in.Name, in.PointsBase, in.PointsMax, in.IsDefault, by, in.SpeedTiers)
		if err == nil && tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "Preset tidak ditemukan atau sudah diarsipkan")
			return
		}
	} else if err == nil {
		err = tx.QueryRow(ctx, `INSERT INTO m_scoring_presets (name, points_base, points_max, is_default, updated_by, speed_tiers) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id_preset`,
			in.Name, in.PointsBase, in.PointsMax, in.IsDefault, by, in.SpeedTiers).Scan(&id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if dbErr(w, err, "Nama preset sudah dipakai") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

// DELETE /api/admin/skor/preset/{id}: preset default tidak bisa dihapus; yang pernah dipakai kompetisi/attempt diarsipkan (jejak audit tetap),
// selain itu dihapus.
func (h *handler) presetDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	ctx := r.Context()
	if !ok {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	var isDefault, used bool
	if h.db.QueryRow(ctx, `SELECT is_default, EXISTS (SELECT 1 FROM m_competitions WHERE id_scoring_preset=$1) OR EXISTS (SELECT 1 FROM t_attempts WHERE id_scoring_preset=$1)
		FROM m_scoring_presets WHERE id_preset=$1`, id).Scan(&isDefault, &used) != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if isDefault {
		writeErr(w, http.StatusConflict, "Preset default tidak bisa dihapus; jadikan preset lain sebagai default dulu")
		return
	}
	var err error
	if used {
		_, err = h.db.Exec(ctx, `UPDATE m_scoring_presets SET is_archived=true, updated_at=now(), updated_by=$2 WHERE id_preset=$1`, id, h.adminID(r))
	} else {
		_, err = h.db.Exec(ctx, `DELETE FROM m_scoring_presets WHERE id_preset=$1`, id)
	}
	if dbErr(w, err, "") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"archived": used})
}

// PATCH /api/admin/skor/pengaturan
func (h *handler) settingsSave(w http.ResponseWriter, r *http.Request) {
	var in settingsOut
	if !readJSON(w, r, &in) {
		return
	}
	msMsg := func(label string, v int) string {
		if v < 0 || v > maxTechMS {
			return fmt.Sprintf("%s harus 0-%d ms", label, maxTechMS)
		}
		return ""
	}
	var msg string
	switch {
	case formulas[in.ActiveFormula] == nil:
		msg = "Versi rumus skor tidak dikenal"
	case in.MinPointsBase < 1:
		msg = "Batas bawah poin dasar minimal 1"
	case in.MaxPointsMax > maxTechPoints:
		msg = fmt.Sprintf("Batas atas poin maksimal tidak boleh lebih dari %d", maxTechPoints)
	case in.MaxPointsMax < in.MinPointsBase:
		msg = "Batas atas poin maksimal tidak boleh lebih kecil dari batas bawah poin dasar"
	default:
		msg = msMsg("Toleransi jaringan", in.NetworkPoolMS) + msMsg("Grace per soal", in.GraceQuestionMS) + msMsg("Grace deadline attempt", in.GraceAttemptMS)
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	_, err := h.db.Exec(r.Context(), `UPDATE m_scoring_settings SET active_formula=$1, min_points_base=$2, max_points_max=$3, network_pool_ms=$4,
		grace_question_ms=$5, grace_attempt_ms=$6, updated_at=now(), updated_by=$7 WHERE id=1`,
		in.ActiveFormula, in.MinPointsBase, in.MaxPointsMax, in.NetworkPoolMS, in.GraceQuestionMS, in.GraceAttemptMS, h.adminID(r))
	if dbErr(w, err, "") {
		return
	}
	writeJSON(w, http.StatusOK, in)
}

const standardScale = 1000 // batas maksimal nilai bawaan "Poin Standar" untuk peran admin (= SKALA di KompetisiForm.vue)

// isSamePoints: bentuk "Poin Sama" = satu poin dasar 10-100 untuk semua soal + bonus kecepatan 50% (nurul 2026-11-26).
// Bentuk ini tidak tunduk pada min_points_base global dan boleh dipilih peran admin.
func isSamePoints(base, mx int) bool { return base >= 10 && base <= 100 && mx == base+(base+1)/2 }

// score = {poin dasar, poin maksimal, jumlah tingkat}. adminScoreOK: nilai yang boleh disimpan peran admin = tidak berubah, preset default
// (Poin Standar, juga dengan maksimal 1000), atau Poin Sama. cur kosong pada kompetisi baru.
func adminScoreOK(v, cur, def [3]int) bool {
	return v == cur || v == def || v == [3]int{def[0], standardScale, def[2]} ||
		(isSamePoints(v[0], v[1]) && (v[2] == cur[2] || v[2] == def[2]))
}

// adminScoreAllowed dipanggil sesudah scoringOf (nilai di `in` sudah lengkap). Gagal membaca = ditolak.
func (h *handler) adminScoreAllowed(ctx context.Context, in compIn, id int64, editing bool) bool {
	var cur, def [3]int
	if editing && h.db.QueryRow(ctx, `SELECT points_base, points_max, speed_tiers FROM m_competitions WHERE id_competition=$1`, id).Scan(&cur[0], &cur[1], &cur[2]) != nil {
		return false
	}
	if h.db.QueryRow(ctx, `SELECT points_base, points_max, speed_tiers FROM m_scoring_presets WHERE is_default`).Scan(&def[0], &def[1], &def[2]) != nil {
		return false
	}
	return adminScoreOK([3]int{in.PointsBase, in.PointsMax, in.SpeedTiers}, cur, def)
}

// scoringOf melengkapi dan memvalidasi konfigurasi skor sebuah kompetisi terhadap pengaturan global; mengembalikan pesan galat ("" = sah).
// Tidak ada nilai dari kode: kosong (0/0/tanpa preset) = kompetisi baru memakai preset default di database, kompetisi yang diedit tetap
// memakai nilainya sekarang. Nilai yang dikirim tidak pernah dipotong; yang di luar batas ditolak dengan pesan eksplisit.
func (h *handler) scoringOf(ctx context.Context, in *compIn, id int64, editing bool) string {
	s, err := loadSettings(ctx, h.db)
	if err != nil {
		return "Pengaturan skor belum tersedia"
	}
	var cur *int64
	if editing {
		var base, mx, st int
		if h.db.QueryRow(ctx, `SELECT points_base, points_max, id_scoring_preset, speed_tiers FROM m_competitions WHERE id_competition=$1`, id).Scan(&base, &mx, &cur, &st) == nil {
			if in.PointsBase == 0 && in.PointsMax == 0 && in.ScoringPreset == nil {
				in.PointsBase, in.PointsMax, in.ScoringPreset = base, mx, cur
			}
			if in.SpeedTiers == 0 {
				in.SpeedTiers = st
			}
		}
	} else if in.PointsBase == 0 && in.PointsMax == 0 && in.ScoringPreset == nil {
		var pid int64
		var st int
		if h.db.QueryRow(ctx, `SELECT id_preset, points_base, points_max, speed_tiers FROM m_scoring_presets WHERE is_default`).Scan(&pid, &in.PointsBase, &in.PointsMax, &st) != nil {
			return "Belum ada preset skor default; hubungi admin"
		}
		in.ScoringPreset = &pid
		if in.SpeedTiers == 0 {
			in.SpeedTiers = st
		}
	}
	if m := pointsRangeMsg(in.PointsBase, in.PointsMax, s); m != "" && !isSamePoints(in.PointsBase, in.PointsMax) {
		return m
	}
	if m := tiersMsg(in.SpeedTiers); m != "" {
		return m
	}
	if in.ScoringPreset != nil { // preset hanya penanda: nilai berbeda dari preset berarti Kustom
		var pb, pm, pt int
		var archived bool
		if h.db.QueryRow(ctx, `SELECT points_base, points_max, speed_tiers, is_archived FROM m_scoring_presets WHERE id_preset=$1`, *in.ScoringPreset).Scan(&pb, &pm, &pt, &archived) != nil {
			return "Preset skor tidak ditemukan"
		}
		switch {
		case pb != in.PointsBase || pm != in.PointsMax || pt != in.SpeedTiers:
			in.ScoringPreset = nil
		case archived && (cur == nil || *cur != *in.ScoringPreset):
			return "Preset skor ini sudah diarsipkan"
		}
	}
	return ""
}
