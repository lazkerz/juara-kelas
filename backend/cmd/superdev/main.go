// Membuat superdev PERTAMA (untuk stack live, yang tidak boleh di-seed). Menolak bila sudah ada superdev.
// Butuh DATABASE_URL, ADMIN_USERNAME, ADMIN_PASSWORD (min 12 karakter). Kata sandi tidak dicetak.
package main

import (
	"context"
	"log"
	"os"

	"github.com/lazkerz/juara-kelas/backend/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	user, pw := os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD")
	if user == "" || len(pw) < 12 || len(pw) > 72 {
		log.Fatal("ADMIN_USERNAME wajib dan ADMIN_PASSWORD 12-72 karakter")
	}
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	var ada bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM m_admins WHERE role='superdev')`).Scan(&ada); err != nil {
		log.Fatal(err)
	}
	if ada {
		log.Fatal("sudah ada superdev; perintah ini hanya untuk yang pertama (kelola akun lewat panel)")
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO m_admins (username, name, role, password_hash) VALUES ($1,'Developer','superdev',$2)`, user, hash); err != nil {
		log.Fatal(err)
	}
	log.Println("superdev pertama dibuat:", user)
}
