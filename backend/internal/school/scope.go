package school

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Scope: sekolah mana yang boleh disentuh sebuah akun panel. Nilai kosong = TIDAK ADA satu pun (default tolak).
// Hanya satu bidang yang terisi (ditentukan modul auth dari DB, tidak pernah dari isian browser).
type Scope struct {
	All       bool
	SchoolID  int64 // guru
	BranchID  int64 // admin Branch
	ClusterID int64 // admin Cluster
}

// Regional: admin Branch atau admin Cluster.
func (s Scope) Regional() bool { return !s.All && (s.BranchID > 0 || s.ClusterID > 0) }

// filter: syarat SQL untuk kolom id sekolah `col`, memakai parameter $n..$n+3 (isinya dari args()).
// id 0 tidak pernah cocok, jadi cakupan kosong tidak menghasilkan apa pun.
func filter(col string, n int) string {
	return fmt.Sprintf(`($%d::bool OR %s IN (SELECT fs.id_school FROM m_schools fs JOIN m_cities fc USING (id_city) JOIN m_clusters fk USING (id_cluster)
		WHERE fs.id_school = $%d::bigint OR fk.id_branch = $%d::bigint OR fk.id_cluster = $%d::bigint))`, n, col, n+1, n+2, n+3)
}

func (s Scope) args() []any { return []any{s.All, s.SchoolID, s.BranchID, s.ClusterID} }

// Allowed: sekolah itu ada dan berada dalam cakupan.
func Allowed(ctx context.Context, db *pgxpool.Pool, s Scope, schoolID int64) (ok bool, err error) {
	err = db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_schools s WHERE s.id_school = $1 AND `+filter("s.id_school", 2)+`)`,
		append([]any{schoolID}, s.args()...)...).Scan(&ok)
	return ok, err
}

// SchoolIDs: semua sekolah dalam cakupan (untuk modul lain yang tidak boleh membaca tabel sekolah).
func SchoolIDs(ctx context.Context, db *pgxpool.Pool, s Scope) (ids []int64, err error) {
	err = db.QueryRow(ctx, `SELECT coalesce(array_agg(s.id_school), '{}') FROM m_schools s WHERE `+filter("s.id_school", 1), s.args()...).Scan(&ids)
	return ids, err
}

// Levels: jenjang tiap sekolah dalam cakupan.
func Levels(ctx context.Context, db *pgxpool.Pool, s Scope) (map[int64]string, error) {
	rows, err := db.Query(ctx, `SELECT s.id_school, s.education_level FROM m_schools s WHERE `+filter("s.id_school", 1), s.args()...)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	var id int64
	var level string
	_, err = pgx.ForEachRow(rows, []any{&id, &level}, func() error {
		out[id] = level
		return nil
	})
	return out, err
}

// ClusterAllowed: cluster dalam cakupan (pusat: semua, id yang tidak ada ditolak DB; admin Branch: cluster di branch-nya; lainnya: tidak).
func ClusterAllowed(ctx context.Context, db *pgxpool.Pool, s Scope, clusterID int64) (ok bool, err error) {
	if s.All {
		return true, nil
	}
	err = db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_clusters WHERE id_cluster = $1 AND id_branch = $2)`, clusterID, s.BranchID).Scan(&ok)
	return ok, err
}

// ClusterIDs: cluster dalam cakupan admin Branch (untuk daftar akun admin Cluster); kosong untuk cakupan lain.
func ClusterIDs(ctx context.Context, db *pgxpool.Pool, s Scope) (ids []int64, err error) {
	err = db.QueryRow(ctx, `SELECT coalesce(array_agg(id_cluster), '{}') FROM m_clusters WHERE id_branch = $1`, s.BranchID).Scan(&ids)
	return ids, err
}

// Lineage: branch dan cluster tempat cakupan akun berada. Admin Branch: (branch, 0); admin Cluster dan guru: branch dan cluster-nya. 0 = tidak ada (pusat atau
// cakupan kosong).
func Lineage(ctx context.Context, db *pgxpool.Pool, s Scope) (branch, cluster int64, err error) {
	err = db.QueryRow(ctx, `SELECT id_branch, id_cluster FROM (
		SELECT id_branch, 0::bigint AS id_cluster FROM m_branches WHERE id_branch = $1
		UNION ALL SELECT id_branch, id_cluster FROM m_clusters WHERE id_cluster = $2
		UNION ALL SELECT k.id_branch, k.id_cluster FROM m_schools s JOIN m_cities c USING (id_city) JOIN m_clusters k USING (id_cluster) WHERE s.id_school = $3) x LIMIT 1`,
		s.BranchID, s.ClusterID, s.SchoolID).Scan(&branch, &cluster)
	if err == pgx.ErrNoRows {
		return 0, 0, nil
	}
	return branch, cluster, err
}

// BranchOf: branch tempat cakupan akun berada (lihat Lineage).
func BranchOf(ctx context.Context, db *pgxpool.Pool, s Scope) (int64, error) {
	b, _, err := Lineage(ctx, db, s)
	return b, err
}

// cityAllowed: kota boleh dipakai untuk sekolah baru (pusat: semua; admin wilayah: kota di wilayahnya; lainnya: tidak).
func cityAllowed(ctx context.Context, db *pgxpool.Pool, s Scope, cityID int64) (ok bool, err error) {
	if s.All {
		return true, nil
	}
	err = db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_cities c JOIN m_clusters k USING (id_cluster)
		WHERE c.id_city = $1 AND (k.id_branch = $2 OR k.id_cluster = $3))`, cityID, s.BranchID, s.ClusterID).Scan(&ok)
	return ok, err
}

// pruneTree: sisakan hanya jalur ke wilayah akun. level node: 0 area, 1 region, 2 branch, 3 cluster, 4 kota.
func pruneTree(nodes []*node, level int, s Scope) []*node {
	out := []*node{}
	for _, n := range nodes {
		switch {
		case level == 2 && n.ID == s.BranchID, level == 3 && n.ID == s.ClusterID:
			out = append(out, n)
		case level < 3:
			if kids := pruneTree(n.Children, level+1, s); len(kids) > 0 {
				out = append(out, &node{ID: n.ID, Name: n.Name, Children: kids})
			}
		}
	}
	return out
}
