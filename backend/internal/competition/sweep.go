package competition

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunSweeper menutup percobaan yang ditinggalkan siswa tanpa menunggu siswa membuka lagi: batas waktunya (deadline + grace attempt)
// sudah lewat, atau kompetisinya sudah Selesai. Skor dihitung dari jawaban yang sudah terkunci (soal lain = tidak dijawab),
// memakai finishAttempt yang sama dengan kirim/kedaluwarsa biasa. Selama waktu masih ada, siswa tetap bisa kembali dan melanjutkan.
func RunSweeper(ctx context.Context, db *pgxpool.Pool, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n := sweepExpired(ctx, db); n > 0 {
				slog.Info("percobaan kedaluwarsa ditutup", "jumlah", n)
			}
		}
	}
}

// sweepExpired menutup percobaan kedaluwarsa batch demi batch (200 per batch, berurutan menurut id) sampai habis atau anggaran 50 dtk
// terpakai; sisanya diambil putaran berikutnya. Baris yang gagal ditutup (data rusak, sedang dipegang siswa) dilewati, bukan diambil ulang.
func sweepExpired(ctx context.Context, db *pgxpool.Pool) int {
	return sweepBatches(ctx, db, 200, 50*time.Second)
}

func sweepBatches(ctx context.Context, db *pgxpool.Pool, batch int, budget time.Duration) int {
	stop := time.Now().Add(budget)
	n, last := 0, int64(0)
	for ctx.Err() == nil && time.Now().Before(stop) {
		type key struct{ id, siswa, comp, mapel int64 }
		rows, err := db.Query(ctx, `SELECT a.id_attempt, a.id_student, a.id_competition, a.id_subject FROM t_attempts a JOIN m_competitions c USING (id_competition)
			WHERE a.status='in_progress' AND a.clock_start IS NOT NULL AND a.scoring_formula <> 'legacy' AND a.id_attempt > $2
			AND (c.status='finished' OR a.clock_start + make_interval(mins => a.duration_minutes) + make_interval(secs => a.grace_attempt_ms / 1000.0) < clock_timestamp())
			ORDER BY a.id_attempt LIMIT $1`, batch, last)
		if err != nil {
			slog.Error("sweeper: membaca percobaan gagal", "err", err)
			return n
		}
		var due []key
		for rows.Next() {
			var k key
			if rows.Scan(&k.id, &k.siswa, &k.comp, &k.mapel) == nil {
				due = append(due, k)
			}
		}
		rows.Close()
		if len(due) == 0 {
			return n
		}
		for _, k := range due {
			if closeOne(ctx, db, k.siswa, k.comp, k.mapel) {
				n++
			}
			last = k.id
		}
	}
	return n
}

func closeOne(ctx context.Context, db *pgxpool.Pool, siswa, comp, mapel int64) bool {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(ctx)
	var dipegang int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM t_attempts WHERE id_student=$1 AND id_competition=$2 AND id_subject=$3 FOR UPDATE SKIP LOCKED`, siswa, comp, mapel).Scan(&dipegang); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("sweeper: mengunci percobaan gagal", "siswa", siswa, "kompetisi", comp, "mapel", mapel, "err", err)
		}
		return false // ErrNoRows: siswa sedang memegang percobaan ini (kirim/jawab); jangan menunggu, putaran berikutnya
	}
	a, err := loadAttemptState(ctx, tx, siswa, comp, mapel) // mengunci baris attempt; bila siswa baru saja mengirim, statusnya sudah bukan in_progress
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("sweeper: memuat percobaan gagal", "siswa", siswa, "kompetisi", comp, "mapel", mapel, "err", err)
		}
		return false
	}
	if a.Legacy || a.Status != "in_progress" {
		return false
	}
	if _, err := finishAttempt(ctx, tx, a); err != nil || tx.Commit(ctx) != nil {
		slog.Error("sweeper: menutup percobaan gagal", "attempt", a.ID, "err", err)
		return false
	}
	return true
}
