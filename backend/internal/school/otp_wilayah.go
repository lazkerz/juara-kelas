package school

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Unit: satu Branch atau Cluster beserta jumlah siswanya (0 untuk Branch). Dipakai modul auth untuk dompet OTP tanpa membaca tabel wilayah.
type Unit struct {
	ID       int64  `json:"id"`
	Name     string `json:"nama"`
	Students int    `json:"siswa"`
}

func units(ctx context.Context, db *pgxpool.Pool, q string, args ...any) ([]Unit, error) {
	rows, err := db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Unit{}
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.Name, &u.Students); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Branches: semua Branch.
func Branches(ctx context.Context, db *pgxpool.Pool) ([]Unit, error) {
	return units(ctx, db, `SELECT id_branch, name, 0 FROM m_branches ORDER BY name`)
}

// Clusters: Cluster dalam satu Branch, dengan jumlah siswa.
func Clusters(ctx context.Context, db *pgxpool.Pool, branch int64) ([]Unit, error) {
	return units(ctx, db, `SELECT cl.id_cluster, cl.name, count(st.id_student)::int FROM m_clusters cl
		LEFT JOIN m_cities ci ON ci.id_cluster = cl.id_cluster LEFT JOIN m_schools sc ON sc.id_city = ci.id_city
		LEFT JOIN m_students st ON st.id_school = sc.id_school WHERE cl.id_branch = $1 GROUP BY cl.id_cluster ORDER BY cl.name`, branch)
}
