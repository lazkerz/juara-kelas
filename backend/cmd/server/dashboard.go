package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/lazkerz/juara-kelas/backend/internal/auth"
	"github.com/lazkerz/juara-kelas/backend/internal/competition"
	"github.com/lazkerz/juara-kelas/backend/internal/school"
	"github.com/jackc/pgx/v5/pgxpool"
)

// studentRoute: detail siswa (modul school) + hasil kompetisinya (modul competition).
func studentRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, scope func(*http.Request) school.Scope) {
	mux.Handle("GET /api/admin/siswa/{id}", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, `{"error":"tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		s, err1 := school.GetStudent(r.Context(), db, id)
		inside := false
		if err1 == nil && s != nil {
			inside, err1 = school.Allowed(r.Context(), db, scope(r), s.SchoolID)
		}
		if err1 == nil && !inside { // siswa di luar cakupan = tidak ada
			http.Error(w, `{"error":"tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		res, err2 := competition.StudentResults(r.Context(), db, id)
		if err1 != nil || err2 != nil {
			slog.Error("detail siswa gagal", "school", err1, "competition", err2)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"student": s, "results": res})
	})))
}

// guruDashboardRoute: beranda guru, hanya sekolahnya (guard hanya meloloskan guru).
func guruDashboardRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, ownSchool func(*http.Request) int64) {
	mux.Handle("GET /api/admin/beranda-sekolah", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		only := ownSchool(r)
		sum, err := school.SchoolSummary(r.Context(), db, only)
		var comps []competition.SchoolCompStat
		if err == nil {
			comps, err = competition.SchoolStats(r.Context(), db, only, sum.EducationLevel, sum.StudentIDs)
		}
		if err != nil {
			slog.Error("beranda guru gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"school": sum, "competitions": comps})
	})))
}

// dashboardRoute menggabungkan ringkasan dua modul lewat fungsi publik masing-masing (bukan baca tabel modul lain).
// Semua peran panel memakai rute ini; isinya dibatasi cakupan akun.
func dashboardRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, scope func(*http.Request) school.Scope) {
	mux.Handle("GET /api/admin/dashboard", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sc := scope(r)
		s, err1 := school.Stats(r.Context(), db, sc)
		view := competition.StatsView{All: sc.All, Role: auth.AdminRole(r), School: sc.SchoolID, Students: s.StudentIDs}
		var err3 error
		if !sc.All {
			view.Area, err3 = school.Levels(r.Context(), db, sc)
		}
		var c competition.StatsResult
		var err2 error
		if err1 == nil && err3 == nil {
			c, err2 = competition.Stats(r.Context(), db, view)
		}
		if err1 != nil || err2 != nil || err3 != nil {
			slog.Error("dashboard gagal", "school", err1, "competition", err2, "cakupan", err3)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"school": s, "competition": c})
	})))
}
