// Seed data DUMMY (wilayah, mata pelajaran SMA, akun admin). Idempotent. Butuh DATABASE_URL, ADMIN_USERNAME, ADMIN_PASSWORD.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/lazkerz/juara-kelas/backend/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}

	// 1 area x 2 region x 2 branch x 2 cluster x 2 city, nama fiktif.
	var aid int64
	must(db.QueryRow(ctx, `INSERT INTO m_areas (name) VALUES ('Area Dummy') ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING id_area`).Scan(&aid))
	for t := 1; t <= 2; t++ {
		var tid int64
		must(db.QueryRow(ctx, `INSERT INTO m_territories (name, id_area) VALUES ($1,$2) ON CONFLICT (name) DO UPDATE SET name=EXCLUDED.name RETURNING id_territory`, fmt.Sprintf("Territory Dummy %d", t), aid).Scan(&tid))
		for b := 1; b <= 2; b++ {
			var bid int64
			must(db.QueryRow(ctx, `INSERT INTO m_branches (id_territory, name) VALUES ($1,$2) ON CONFLICT (id_territory, name) DO UPDATE SET name=EXCLUDED.name RETURNING id_branch`, tid, fmt.Sprintf("Branch Dummy %d.%d", t, b)).Scan(&bid))
			for c := 1; c <= 2; c++ {
				var cid int64
				must(db.QueryRow(ctx, `INSERT INTO m_clusters (id_branch, name) VALUES ($1,$2) ON CONFLICT (id_branch, name) DO UPDATE SET name=EXCLUDED.name RETURNING id_cluster`, bid, fmt.Sprintf("Cluster Dummy %d.%d.%d", t, b, c)).Scan(&cid))
				for k := 1; k <= 2; k++ {
					_, err := db.Exec(ctx, `INSERT INTO m_cities (id_cluster, name) VALUES ($1,$2) ON CONFLICT DO NOTHING`, cid, fmt.Sprintf("Kota Dummy %d.%d.%d.%d", t, b, c, k))
					must(err)
				}
			}
		}
	}

	for _, s := range []string{"Matematika", "Fisika", "Kimia", "Biologi", "Bahasa Indonesia", "Bahasa Inggris", "Sejarah", "Geografi", "Ekonomi", "Sosiologi"} {
		_, err := db.Exec(ctx, `INSERT INTO m_subjects (name, education_level) VALUES ($1, 'SMA') ON CONFLICT DO NOTHING`, s)
		must(err)
	}

	// 3 sekolah dummy di kota pertama; NPSN fiktif, PIC fiktif (idempotent via NPSN).
	var cityID int64
	must(db.QueryRow(ctx, `SELECT id_city FROM m_cities ORDER BY id_city LIMIT 1`).Scan(&cityID))
	for i, lv := range []string{"SD", "SMP", "SMA"} {
		var sid int64
		must(db.QueryRow(ctx, `INSERT INTO m_schools (npsn, name, education_level, id_city, address) VALUES ($1,$2,$3,$4,'Jl. Dummy No. 1')
			ON CONFLICT (npsn) DO UPDATE SET npsn=EXCLUDED.npsn RETURNING id_school`, fmt.Sprintf("9000000%d", i+1), fmt.Sprintf("%s Dummy %d", lv, i+1), lv, cityID).Scan(&sid))
		_, err := db.Exec(ctx, `INSERT INTO m_school_pics (id_school, name, email, phone, document_role)
			SELECT $1, $2, $3, '0800000000', 'Guru' WHERE NOT EXISTS (SELECT 1 FROM m_school_pics WHERE id_school=$1)`, sid, fmt.Sprintf("PIC Dummy %d", i+1), fmt.Sprintf("pic%d@example.invalid", i+1))
		must(err)
	}

	user, pw := os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD")
	if user == "" || pw == "" {
		log.Fatal("ADMIN_USERNAME dan ADMIN_PASSWORD wajib")
	}
	hash, err := auth.HashPassword(pw)
	must(err)
	// Akun seed = superdev (hanya developer). Dummy admin memakai password yang sama (lokal saja); tidak menimpa bila sudah ada.
	_, err = db.Exec(ctx, `INSERT INTO m_admins (username, name, role, password_hash) VALUES ($1,'Developer (dummy)','superdev',$2)
		ON CONFLICT (username) DO UPDATE SET password_hash=EXCLUDED.password_hash, role='superdev', is_active=true`, user, hash)
	must(err)
	for _, d := range [][2]string{{"admin1", "admin"}, {"admin2", "admin"}} {
		_, err = db.Exec(ctx, `INSERT INTO m_admins (username, name, role, password_hash) VALUES ($1,$2,$3,$4) ON CONFLICT (username) DO NOTHING`,
			d[0], "Dummy "+d[0], d[1], hash)
		must(err)
	}
	seedBulk(ctx, db)
	fmt.Println("seed selesai")
}
