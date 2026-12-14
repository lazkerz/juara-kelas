package auth

// Pembatas permintaan di Redis (jendela tetap). Redis mati = permintaan ditolak, bukan diloloskan.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type quota struct {
	key    string
	max    int64
	window time.Duration
}

// take menghitung satu pemakaian di semua kuota. Bila salah satu penuh, tidak ada yang terpakai dan sisa waktunya dikembalikan.
func (s *Service) take(ctx context.Context, quotas ...quota) (wait time.Duration, err error) {
	for i, q := range quotas {
		n, err := s.rdb.Incr(ctx, q.key).Result()
		if err != nil {
			return 0, err
		}
		ttl, err := s.rdb.TTL(ctx, q.key).Result()
		if err != nil {
			return 0, err
		}
		if ttl < 0 { // baru dibuat, atau kedaluwarsanya belum sempat dipasang
			if err := s.rdb.Expire(ctx, q.key, q.window).Err(); err != nil {
				return 0, err
			}
			ttl = q.window
		}
		if n > q.max {
			s.refund(ctx, quotas[:i+1]...)
			return max(ttl, time.Second), nil
		}
	}
	return 0, nil
}

func (s *Service) refund(ctx context.Context, quotas ...quota) {
	for _, q := range quotas {
		s.rdb.Decr(ctx, q.key)
	}
}

// failIPBlocked: kuota percobaan GAGAL per IP (failIPHit mencatat satu kegagalan). Hanya yang gagal yang dihitung (login yang sedang antre atau berhasil tidak), supaya
// Wi-Fi sekolah dan CGNAT yang satu IP tidak terkunci oleh login sah yang serentak.
func (s *Service) failIPBlocked(ctx context.Context, q quota) (wait time.Duration, err error) {
	n, err := s.rdb.Get(ctx, q.key).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil || n < q.max {
		return 0, err
	}
	ttl, err := s.rdb.TTL(ctx, q.key).Result()
	return max(ttl, time.Second), err
}

func (s *Service) failIPHit(ctx context.Context, q quota) {
	if n, err := s.rdb.Incr(ctx, q.key).Result(); err == nil && n == 1 {
		s.rdb.Expire(ctx, q.key, q.window)
	}
}

// allow memakai kuota; bila penuh atau Redis bermasalah, jawabannya sudah ditulis.
func (s *Service) allow(w http.ResponseWriter, r *http.Request, msg string, quotas ...quota) bool {
	wait, err := s.take(r.Context(), quotas...)
	switch {
	case err != nil:
		slog.Error("pembatas permintaan gagal", "err", err)
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
	case wait > 0:
		tooMany(w, wait, msg)
	default:
		return true
	}
	return false
}

func tooMany(w http.ResponseWriter, wait time.Duration, msg string) {
	sec := int(math.Ceil(wait.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(sec))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": msg, "retry_after": sec})
}

// LimitIP membatasi satu rute publik per alamat IP.
func (s *Service) LimitIP(name string, n int64, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.allow(w, r, "Terlalu banyak permintaan. Coba lagi sebentar.", quota{"ip:" + name + ":" + clientIP(r), n, window}) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// ClientIP: alamat klien untuk jejak audit; aturan kepercayaannya sama dengan pembatas.
func ClientIP(r *http.Request) string { return clientIP(r) }

// trustedProxies: proxy di mesin/jaringan lain (mis. container Nginx) yang header IP-nya dipercaya, selain loopback.
var trustedProxies []netip.Prefix

// SetTrustedProxies membaca daftar IP atau CIDR dipisah koma (env TRUSTED_PROXIES). Kosong = hanya loopback. Dipanggil sekali saat start.
func SetTrustedProxies(list string) error {
	var out []netip.Prefix
	for _, v := range strings.Split(list, ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		p, err := netip.ParsePrefix(v)
		if err != nil {
			a, aerr := netip.ParseAddr(v)
			if aerr != nil {
				return fmt.Errorf("TRUSTED_PROXIES tidak valid: %q", v)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if p.Bits() == 0 {
			return fmt.Errorf("TRUSTED_PROXIES %q mempercayai semua alamat", v)
		}
		out = append(out, p.Masked())
	}
	trustedProxies = out
	return nil
}

func fromProxy(host string) bool {
	a, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	a = a.Unmap()
	if a.IsLoopback() {
		return true
	}
	for _, p := range trustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientIP: header IP hanya dipercaya bila koneksi datang dari proxy di mesin yang sama atau dari TRUSTED_PROXIES.
// shortcut: Nginx saat deploy WAJIB menimpa X-Real-IP dan menghapus CF-Connecting-IP kiriman klien (kecuali memang di belakang Cloudflare).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if fromProxy(host) {
		for _, h := range []string{"CF-Connecting-IP", "X-Real-IP"} {
			if v := net.ParseIP(r.Header.Get(h)); v != nil {
				return v.String()
			}
		}
	}
	return host
}
