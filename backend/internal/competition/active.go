package competition

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ActiveExams: percobaan yang masih berjalan dan belum lewat durasinya, serta jumlah siswanya (untuk monitoring superdev).
func ActiveExams(ctx context.Context, db *pgxpool.Pool) (attempts, students int, err error) {
	err = db.QueryRow(ctx, `SELECT count(*), count(DISTINCT id_student) FROM t_attempts
		WHERE status='in_progress' AND clock_start IS NOT NULL AND clock_start + make_interval(mins => duration_minutes) > now()`).Scan(&attempts, &students)
	return
}
