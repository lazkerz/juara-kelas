package auth

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("rahasia")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("rahasia", h) || verifyPassword("salah", h) || verifyPassword("rahasia", "rusak") {
		t.Fatal("verifyPassword keliru")
	}
}

// Hash lama (PBKDF2, dibuat seperti HashPassword versi sebelumnya) harus tetap terverifikasi dan ditandai perlu rehash.
func TestPasswordLamaPBKDF2(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key, err := pbkdf2.Key(sha256.New, "rahasia", salt, 600_000, 32)
	if err != nil {
		t.Fatal(err)
	}
	lama := fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", 600_000, b64(salt), b64(key))
	if !verifyPassword("rahasia", lama) || verifyPassword("salah", lama) {
		t.Fatal("hash PBKDF2 lama tidak terverifikasi")
	}
	if !needsRehash(lama) {
		t.Fatal("hash PBKDF2 harus perlu rehash")
	}
}

func TestPasswordArgon2id(t *testing.T) {
	h, err := HashPassword("rahasia")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("format hash: %s", h)
	}
	if needsRehash(h) {
		t.Fatal("hash baru tidak boleh perlu rehash")
	}
	h2, _ := HashPassword("rahasia")
	if h == h2 {
		t.Fatal("garam harus acak")
	}
	if needsRehash(strings.Replace(h, "m=19456", "m=9216", 1)) == false {
		t.Fatal("parameter lama harus perlu rehash")
	}
}

// Nilai gila atau rusak di kolom hash tidak boleh membuat server mengalokasikan memori besar atau panik.
func TestPasswordArgon2idRusak(t *testing.T) {
	h, _ := HashPassword("rahasia")
	for _, rusak := range []string{
		"$argon2id$v=19$m=4194304,t=2,p=1$AAAA$AAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=19456,t=0,p=1$AAAA$AAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=18$m=19456,t=2,p=1$AAAA$AAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=19456,t=2,p=1$%%%$%%%",
		"$argon2id$v=19$m=19456,t=2,p=1$AAAA",
		"$argon2id$",
		h[:len(h)-4],
	} {
		if verifyPassword("rahasia", rusak) {
			t.Errorf("hash rusak diterima: %q", rusak)
		}
	}
}
