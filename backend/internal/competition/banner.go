package competition

import (
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Gambar Beranda siswa tingkat pusat (header + 3 promo): dibaca tanpa login, diubah admin pusat dan superdev. Gambar Dashboard (slot "admin" dan
// "superdev") dan gambar per branch ada di banner_wilayah.go.
var bannerSlots = map[string]bool{"header": true, "promo1": true, "promo2": true, "promo3": true}

// GET /api/banner: slot yang terisi -> versi (dipakai sebagai ?v= supaya gambar baru langsung terambil).
func (h *handler) listBanners(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `SELECT slot, (extract(epoch FROM updated_at) * 1000)::bigint FROM m_home_banners`)
	if dbErr(w, err, "") {
		return
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var slot string
		var v int64
		if err := rows.Scan(&slot, &v); dbErr(w, err, "") {
			return
		}
		out[slot] = v
	}
	if dbErr(w, rows.Err(), "") {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/banner/{slot}
func (h *handler) bannerImage(w http.ResponseWriter, r *http.Request) {
	var mime string
	var data []byte
	if err := h.db.QueryRow(r.Context(), `SELECT mime, data FROM m_home_banners WHERE slot=$1`, r.PathValue("slot")).Scan(&mime, &data); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
		} else {
			writeErr(w, http.StatusInternalServerError, "gagal")
		}
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// PUT /api/admin/banner/{slot}: badan = byte gambar; tipe ditentukan dari isi berkas.
func (h *handler) putBanner(w http.ResponseWriter, r *http.Request) {
	slot := r.PathValue("slot")
	if !bannerSlots[slot] {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	mime, data, ok := bacaGambar(w, r)
	if !ok {
		return
	}
	if _, err := h.db.Exec(r.Context(), `INSERT INTO m_home_banners (slot, mime, data) VALUES ($1,$2,$3)
		ON CONFLICT (slot) DO UPDATE SET mime=EXCLUDED.mime, data=EXCLUDED.data, updated_at=now()`, slot, mime, data); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// bacaGambar: badan permintaan = byte gambar; tipe ditentukan dari isi berkas. Menulis galat 400 sendiri.
func bacaGambar(w http.ResponseWriter, r *http.Request) (mime string, data []byte, ok bool) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxImageBytes))
	if err != nil || len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "Gambar maksimal 1 MB")
		return "", nil, false
	}
	mime = http.DetectContentType(data)
	if !imageTypes[mime] {
		writeErr(w, http.StatusBadRequest, "Gambar harus JPG, PNG, atau WebP")
		return "", nil, false
	}
	return mime, data, true
}

// DELETE /api/admin/banner/{slot}
func (h *handler) deleteBanner(w http.ResponseWriter, r *http.Request) {
	if !bannerSlots[r.PathValue("slot")] {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	if _, err := h.db.Exec(r.Context(), `DELETE FROM m_home_banners WHERE slot=$1`, r.PathValue("slot")); dbErr(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
