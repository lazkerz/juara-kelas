package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

const auditPage = 50

// auditRoute: jejak audit, hanya superdev (parameter role tetap menyaring jejak superdev bagi peran lain bila rutenya dibuka lagi).
func auditRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, role func(*http.Request) string) {
	mux.Handle("GET /api/admin/log", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		items, err := platform.AuditList(r.Context(), db, max(before, 0), auditPage, role(r) != "superdev")
		if err != nil {
			slog.Error("baca jejak audit gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		var next int64 // 0 = tidak ada halaman berikutnya
		if len(items) == auditPage {
			next = items[len(items)-1].ID
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"items": items, "next": next})
	})))
}
