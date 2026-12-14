package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/lazkerz/juara-kelas/backend/internal/competition"
	"github.com/lazkerz/juara-kelas/backend/internal/platform"
)

// monitorRoute: keadaan server untuk kebutuhan dev (guard hanya meloloskan superdev).
func monitorRoute(mux *http.ServeMux, deps *platform.Deps, logs *platform.LogHandler, guard func(http.Handler) http.Handler) {
	mux.Handle("GET /api/admin/monitor", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		out := map[string]any{"server": deps.Snapshot(ctx), "logs": logs.Recent(), "exams": nil}
		if attempts, students, err := competition.ActiveExams(ctx, deps.DB); err == nil {
			out["exams"] = map[string]int{"attempts": attempts, "students": students}
		} else {
			slog.Error("monitor: hitung ujian berjalan gagal", "err", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(out)
	})))
}
