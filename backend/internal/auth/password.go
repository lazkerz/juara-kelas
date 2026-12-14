package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Hash baru memakai Argon2id (parameter minimum OWASP, p=1 supaya satu hash = satu core dan hashSlot tetap mewakili core).
// Hash PBKDF2 lama tetap diterima dan diganti saat login berhasil (needsRehash). Parameter disimpan di dalam hash (format PHC).
const (
	argonMemKiB = 19 * 1024
	argonTime   = 2
	argonThread = 1
	argonKeyLen = 32
)

// HashPassword menghasilkan "$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>" (base64 tanpa padding).
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemKiB, argonThread, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemKiB, argonTime, argonThread, b64(salt), b64(key)), nil
}

func verifyPassword(pw, enc string) bool {
	if strings.HasPrefix(enc, "$argon2id$") {
		return verifyArgon2id(pw, enc)
	}
	return verifyPBKDF2(pw, enc)
}

// needsRehash: hash belum Argon2id dengan parameter sekarang (PBKDF2 lama atau parameter lama).
func needsRehash(enc string) bool {
	_, m, t, p, ok := parseArgon2id(enc)
	return !ok || m != argonMemKiB || t != argonTime || p != argonThread
}

// parseArgon2id: bagian-bagian hash PHC; ok=false bila bukan Argon2id yang utuh. Batas memori melindungi dari nilai gila di DB.
func parseArgon2id(enc string) (parts []string, m, t uint32, p uint8, ok bool) {
	parts = strings.Split(enc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return nil, 0, 0, 0, false
	}
	var th uint32
	if n, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &th); err != nil || n != 3 || m < 8 || m > 256*1024 || t < 1 || t > 10 || th < 1 || th > 8 {
		return nil, 0, 0, 0, false
	}
	return parts, m, t, uint8(th), true
}

func verifyArgon2id(pw, enc string) bool {
	parts, m, t, p, ok := parseArgon2id(enc)
	if !ok {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) < 16 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// verifyPBKDF2: hash lama "pbkdf2-sha256$iter$salt$hash", hanya untuk akun yang belum di-rehash.
func verifyPBKDF2(pw, enc string) bool {
	p := strings.Split(enc, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(p[1])
	if err != nil || iter < 1 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(p[2])
	want, err2 := base64.RawStdEncoding.DecodeString(p[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func b64(b []byte) string { return base64.RawStdEncoding.EncodeToString(b) }
