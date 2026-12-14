package competition

import (
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"
)

const maxImageBytes = 1 << 20 // sama dengan CHECK di m_question_images

// Gambar soal (satu per soal) disimpan di DB. Tipe ditentukan dari isi berkas (bukan header klien).
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// PUT /api/admin/soal/{id}/gambar: badan = byte gambar. Penguncian sama dengan ubah/hapus soal.
func (h *handler) putImage(w http.ResponseWriter, r *http.Request) {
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
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImageBytes))
	if err != nil || len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "Gambar maksimal 1 MB")
		return
	}
	mime := http.DetectContentType(data)
	if !imageTypes[mime] {
		writeErr(w, http.StatusBadRequest, "Gambar harus JPG, PNG, atau WebP")
		return
	}
	if _, err := h.db.Exec(r.Context(), `INSERT INTO m_question_images (id_question, mime, data) VALUES ($1,$2,$3)
		ON CONFLICT (id_question) DO UPDATE SET mime=EXCLUDED.mime, data=EXCLUDED.data, updated_at=now()`, id, mime, data); dbErr(w, err, "") {
		return
	}
	// gambar hasil potong otomatis saat impor: posisinya tebakan, jadi soal ditahan draf sampai Admin memeriksa lalu menyimpan
	if r.URL.Query().Get("otomatis") == "1" {
		if _, err := h.db.Exec(r.Context(), `UPDATE m_questions SET status='draft', flags=array_append(array_remove(flags,'perlu_gambar'),'perlu_gambar') WHERE id_question=$1`, id); dbErr(w, err, "") {
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// soal yang kurangnya hanya gambar menjadi lengkap
	if _, err := h.db.Exec(r.Context(), `UPDATE m_questions q SET status='published' WHERE q.id_question=$1 AND q.status='draft'
		AND cardinality(array_remove(array_remove(q.flags,'rumus'),'perlu_gambar')) = 0 AND `+completeOptions, id); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/admin/soal/{id}/gambar
func (h *handler) deleteImage(w http.ResponseWriter, r *http.Request) {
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
	if _, err := h.db.Exec(r.Context(), `DELETE FROM m_question_images WHERE id_question=$1`, id); dbErr(w, err, "") {
		return
	}
	if _, err := h.db.Exec(r.Context(), `UPDATE m_questions SET status='draft' WHERE id_question=$1 AND 'perlu_gambar' = ANY(flags)`, id); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) sendImage(w http.ResponseWriter, r *http.Request, id int64) {
	var mime string
	var data []byte
	if err := h.db.QueryRow(r.Context(), `SELECT mime, data FROM m_question_images WHERE id_question=$1`, id).Scan(&mime, &data); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
		} else {
			writeErr(w, http.StatusInternalServerError, "gagal")
		}
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// GET /api/admin/soal/{id}/gambar
func (h *handler) adminImage(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(r); ok {
		h.sendImage(w, r, id)
		return
	}
	writeErr(w, http.StatusNotFound, "tidak ditemukan")
}

// GET /api/gambar-soal/{id}: hanya untuk soal yang ada di attempt siswa itu.
func (h *handler) studentImage(w http.ResponseWriter, r *http.Request, siswa int64, _ string) {
	id, ok := pathID(r)
	var n int
	if !ok || h.db.QueryRow(r.Context(), `SELECT count(*) FROM t_attempt_questions aq JOIN t_attempts a USING (id_attempt) WHERE a.id_student=$1 AND aq.id_question=$2`, siswa, id).Scan(&n) != nil || n == 0 {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	h.sendImage(w, r, id)
}
