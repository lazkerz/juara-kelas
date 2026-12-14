package school

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// StatsResult: ringkasan data sekolah/siswa untuk dashboard admin (antarmodul hanya lewat fungsi ini).
type StatsResult struct {
	Schools        int     `json:"schools"`
	Students       int     `json:"students"`
	ActiveStudents int     `json:"active_students"`
	ByTerritory    []Count `json:"by_territory"` // rincian satu tingkat di bawah cakupan; nama tingkatnya di GroupBy
	GroupBy        string  `json:"group_by"`
	ScopeName      string  `json:"scope_name"` // jalur wilayah akun; kosong untuk pusat
	StudentIDs     []int64 `json:"-"`          // hanya diisi untuk cakupan terbatas, dipakai menyaring statistik kompetisi
}

// rincian: nama tingkat, jalur wilayah akun ($1 = id cakupan), dan baris (nama, jumlah siswa).
func (s Scope) rincian() (level, path, rows string, id []any) {
	const down = ` LEFT JOIN m_schools sc ON sc.id_city = ci.id_city LEFT JOIN m_students st ON st.id_school = sc.id_school `
	switch {
	case s.All:
		return "Region", "", `SELECT t.name, count(st.id_student) AS n FROM m_territories t LEFT JOIN m_branches b ON b.id_territory = t.id_territory
			LEFT JOIN m_clusters cl ON cl.id_branch = b.id_branch LEFT JOIN m_cities ci ON ci.id_cluster = cl.id_cluster` + down + `GROUP BY t.id_territory ORDER BY n DESC, t.name`, nil
	case s.BranchID > 0:
		return "Cluster", `SELECT concat_ws(' · ', a.name, t.name, b.name) FROM m_branches b JOIN m_territories t USING (id_territory) JOIN m_areas a USING (id_area) WHERE b.id_branch = $1`,
			`SELECT cl.name, count(st.id_student) AS n FROM m_clusters cl LEFT JOIN m_cities ci ON ci.id_cluster = cl.id_cluster` + down + `WHERE cl.id_branch = $1 GROUP BY cl.id_cluster ORDER BY n DESC, cl.name`, []any{s.BranchID}
	case s.ClusterID > 0:
		return "Kota", `SELECT concat_ws(' · ', a.name, t.name, b.name, k.name) FROM m_clusters k JOIN m_branches b USING (id_branch) JOIN m_territories t USING (id_territory) JOIN m_areas a USING (id_area) WHERE k.id_cluster = $1`,
			`SELECT ci.name, count(st.id_student) AS n FROM m_cities ci` + down + `WHERE ci.id_cluster = $1 GROUP BY ci.id_city ORDER BY n DESC, ci.name`, []any{s.ClusterID}
	}
	return "Sekolah", `SELECT concat_ws(' · ', a.name, t.name, b.name, k.name, sc.name) FROM m_schools sc JOIN m_cities c USING (id_city) JOIN m_clusters k USING (id_cluster) JOIN m_branches b USING (id_branch) JOIN m_territories t USING (id_territory) JOIN m_areas a USING (id_area) WHERE sc.id_school = $1`,
		`SELECT sc.name, count(st.id_student) AS n FROM m_schools sc LEFT JOIN m_students st ON st.id_school = sc.id_school WHERE sc.id_school = $1 GROUP BY sc.id_school`, []any{s.SchoolID}
}

func Stats(ctx context.Context, db *pgxpool.Pool, s Scope) (StatsResult, error) {
	out := StatsResult{ByTerritory: []Count{}, StudentIDs: []int64{}}
	err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM m_schools sc WHERE `+filter("sc.id_school", 1)+`),
			count(*), count(*) FILTER (WHERE st.status='active'),
			coalesce(array_agg(st.id_student) FILTER (WHERE NOT $1::bool), '{}')
		FROM m_students st WHERE `+filter("st.id_school", 1), s.args()...).
		Scan(&out.Schools, &out.Students, &out.ActiveStudents, &out.StudentIDs)
	if err != nil {
		return out, err
	}
	level, path, list, id := s.rincian()
	out.GroupBy = level
	if path != "" {
		if err := db.QueryRow(ctx, `SELECT coalesce((`+path+`), '')`, id...).Scan(&out.ScopeName); err != nil {
			return out, err
		}
	}
	rows, err := db.Query(ctx, list, id...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Name, &c.Count); err != nil {
			return out, err
		}
		out.ByTerritory = append(out.ByTerritory, c)
	}
	return out, rows.Err()
}
