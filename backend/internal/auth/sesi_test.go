package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis tak terjangkau harus 503 (antrean jawaban klien mengulang), bukan 401 (antrean dibuang).
func TestStudentSessionRedisMati(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { rdb.Close() })
	s := &Service{rdb: rdb}
	h := s.studentSession(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("tidak boleh lolos") }))
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: studentCookie, Value: "token"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("Redis mati: dapat %d, mau 503", w.Code)
	}
}

func redisLokal(t *testing.T) *redis.Client {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379", DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { rdb.Close() })
	if rdb.Ping(t.Context()).Err() != nil {
		t.Skip("Redis lokal tidak berjalan")
	}
	return rdb
}

// Sesi yang tidak ada tetap 401 (bukan 503): hanya galat Redis yang berubah.
func TestStudentSessionTidakAda(t *testing.T) {
	s := &Service{rdb: redisLokal(t)}
	h := s.studentSession(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("tidak boleh lolos") }))
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: studentCookie, Value: "token-tak-dikenal-uji"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("sesi tak ada: dapat %d, mau 401", w.Code)
	}
}

// Kuota IP hanya menghitung kegagalan: tidak terblokir sebelum penuh, terblokir tepat saat penuh.
func TestFailIPKuota(t *testing.T) {
	s := &Service{rdb: redisLokal(t)}
	q := quota{"uji:siswafail:ip:" + time.Now().Format("150405.000000"), 3, time.Minute}
	t.Cleanup(func() { s.rdb.Del(t.Context(), q.key) })
	for i := 0; i < 3; i++ {
		if w, err := s.failIPBlocked(t.Context(), q); err != nil || w > 0 {
			t.Fatalf("gagal ke-%d: terblokir terlalu awal (%v, %v)", i, w, err)
		}
		s.failIPHit(t.Context(), q)
	}
	if w, err := s.failIPBlocked(t.Context(), q); err != nil || w <= 0 {
		t.Fatalf("setelah 3 gagal harus terblokir (%v, %v)", w, err)
	}
	if ttl := s.rdb.TTL(t.Context(), q.key).Val(); ttl <= 0 {
		t.Fatalf("kuota harus punya masa berlaku, dapat %v", ttl)
	}
}
