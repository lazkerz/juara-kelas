package school

// Penyamaran nomor WhatsApp siswa di panel (rauf 2026-11-30). Semua peran panel tetap boleh melihatnya dalam cakupannya:
// nomor tersembunyi secara bawaan dan dibuka satu per satu lewat rute yang tercatat di jejak audit. Disamarkan di server.

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
)

const dot = "•"

// mask menyisakan `head` karakter awal dan `tail` akhir; nilai yang terlalu pendek disamarkan seluruhnya.
func mask(s string, head, tail int) string {
	r := []rune(s)
	if len(r) <= head+tail {
		return strings.Repeat(dot, len(r))
	}
	return string(r[:head]) + strings.Repeat(dot, len(r)-head-tail) + string(r[len(r)-tail:])
}

func maskPhone(s string) string { return mask(s, 4, 3) }

// Redact menyamarkan satu siswa sebelum dikirim ke panel.
func Redact(s *Student) { s.TelkomselNumber = maskPhone(s.TelkomselNumber) }

// keep: isian ubah yang kosong atau masih berupa nilai tersamar berarti "tidak diubah".
func keep(in, stored, masked string) string {
	if in == "" || in == masked {
		return stored
	}
	return in
}

// studentPhone: buka nomor lengkap satu siswa (POST supaya tercatat di jejak audit).
func (h *handler) studentPhone(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	scope := h.scope(r)
	var phone string
	err = h.db.QueryRow(r.Context(), `SELECT coalesce(telkomsel_number,'') FROM m_students WHERE id_student=$1 AND `+filter("id_school", 2),
		append([]any{id}, scope.args()...)...).Scan(&phone)
	if err == pgx.ErrNoRows {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if err != nil {
		dbErr(w, err, "")
		return
	}
	platform.AuditNote(r.Context(), "buka nomor siswa")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"telkomsel_number": phone})
}
