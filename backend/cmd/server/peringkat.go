package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/auth"
	"github.com/lazkerz/juara-kelas/backend/internal/competition"
	"github.com/lazkerz/juara-kelas/backend/internal/school"
	"github.com/jackc/pgx/v5/pgxpool"
)

// namaSingkat: "Budi Santoso Putra" -> "Budi P." (nama siswa lain tidak ditampilkan penuh).
func namaSingkat(n string) string {
	p := strings.Fields(n)
	if len(p) < 2 {
		return n
	}
	return p[0] + " " + string([]rune(p[len(p)-1])[0]) + "."
}

// peringkatRoute: papan peringkat per mapel untuk siswa; skor dari modul competition, nama dari modul school (lewat fungsi publik).
func peringkatRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, who func(*http.Request) (int64, string)) {
	mux.Handle("GET /api/kuis/{id}/peringkat", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		me, level := who(r)
		mapel, err := strconv.ParseInt(r.URL.Query().Get("mapel"), 10, 64)
		if err != nil {
			http.Error(w, `{"error":"mapel tidak valid"}`, http.StatusBadRequest)
			return
		}
		selesai, err := competition.Finished(r.Context(), db, level, r.PathValue("id"))
		if err != nil {
			slog.Error("peringkat: status kompetisi gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		if !selesai {
			http.Error(w, `{"error":"Peringkat dibuka setelah kompetisi selesai. Terus kerjakan, lalu cek lagi nanti ya!"}`, http.StatusConflict)
			return
		}
		rows, err := competition.Leaderboard(r.Context(), db, level, r.PathValue("id"), mapel, me, 2)
		if err != nil {
			slog.Error("peringkat gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		type item struct {
			Rank       int    `json:"rank"`
			Name       string `json:"name"`
			Score      int    `json:"score"`
			Me         bool   `json:"me"`
			SchoolRank int    `json:"school_rank,omitempty"` // hanya di baris sendiri: peringkat di antara siswa sesekolah
		}
		out := make([]item, 0, len(rows))
		for _, x := range rows {
			s, err := school.GetStudent(r.Context(), db, x.StudentID)
			if err != nil || s == nil {
				continue
			}
			it := item{Rank: x.Rank, Name: namaSingkat(s.Name), Score: x.Score, Me: x.StudentID == me}
			if it.Me {
				teman, err := school.Schoolmates(r.Context(), db, s.SchoolID)
				if err == nil {
					it.SchoolRank, err = competition.RankAmong(r.Context(), db, level, r.PathValue("id"), mapel, me, teman)
				}
				if err != nil {
					slog.Error("peringkat sekolah gagal", "err", err)
					http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
					return
				}
			}
			out = append(out, it)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})))
}

// adminPeringkatRoute: hasil dan peringkat satu kompetisi untuk panel Admin (skor/waktu dari competition, nama+sekolah dari school).
// Akun terbatas (guru, admin Branch/Cluster) hanya untuk kompetisi miliknya atau yang diikuti sekolahnya, dan hanya baris
// siswa sekolahnya (nomor peringkat tetap peringkat asli).
func adminPeringkatRoute(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler) {
	mux.Handle("GET /api/admin/kompetisi/{id}/peringkat", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, `{"error":"tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		role := auth.AdminRole(r)
		limited := !competition.Central(role)
		var area map[int64]string
		if limited {
			area, err = school.Levels(r.Context(), db, auth.SchoolScope(r))
			var own, participates bool
			if err == nil {
				own, participates, err = competition.AccessOf(r.Context(), db, id, role, auth.AdminSchool(r), area)
			}
			if err != nil {
				slog.Error("peringkat: periksa akses gagal", "err", err)
				http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
				return
			}
			if !own && !participates {
				http.Error(w, `{"error":"tidak ditemukan"}`, http.StatusNotFound)
				return
			}
		}
		subs, rows, err := competition.AdminRanking(r.Context(), db, id)
		if err != nil {
			slog.Error("peringkat admin gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		ids := make([]int64, 0, len(rows))
		for _, x := range rows {
			ids = append(ids, x.StudentID)
		}
		names, err := school.Briefs(r.Context(), db, ids)
		if err != nil {
			slog.Error("peringkat admin: nama siswa gagal", "err", err)
			http.Error(w, `{"error":"gagal"}`, http.StatusInternalServerError)
			return
		}
		type item struct {
			Rank     int    `json:"rank"`
			Subject  int64  `json:"subject_id"`
			Name     string `json:"name"`
			Class    string `json:"class"`
			SchoolID int64  `json:"school_id"`
			School   string `json:"school"`
			Status   string `json:"status"`
			Score    int    `json:"score"`
			Seconds  int    `json:"seconds"`
		}
		items := make([]item, 0, len(rows))
		shown := map[int64]bool{}
		for _, x := range rows {
			b := names[x.StudentID]
			if _, ok := area[b.SchoolID]; limited && !ok {
				continue
			}
			shown[x.SubjectID] = true
			items = append(items, item{x.Rank, x.SubjectID, b.Name, b.Class, b.SchoolID, b.SchoolName, x.Status, x.Score, x.Seconds})
		}
		if limited { // tab mapel yang tidak punya siswa sekolah ini disembunyikan
			subs = slices.DeleteFunc(subs, func(s competition.AdminRankSubject) bool { return !shown[s.ID] })
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"subjects": subs, "rows": items})
	})))
}
