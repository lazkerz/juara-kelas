package auth

import (
	"net/http"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Cleanup(func() { trustedProxies = nil })
	cases := []struct {
		nama, proxies, remote, cf, real, mau string
	}{
		{"tanpa pengaturan: loopback dipercaya", "", "127.0.0.1:5000", "", "203.0.113.7", "203.0.113.7"},
		{"tanpa pengaturan: container tidak dipercaya", "", "172.30.1.2:5000", "", "203.0.113.7", "172.30.1.2"},
		{"proxy tepercaya lewat CIDR", "172.30.1.0/24", "172.30.1.2:5000", "", "203.0.113.7", "203.0.113.7"},
		{"proxy tepercaya lewat satu IP", " 10.0.0.9 , 172.30.1.2", "172.30.1.2:5000", "", "203.0.113.7", "203.0.113.7"},
		{"tetangga di luar daftar tidak dipercaya", "172.30.1.2", "172.30.1.3:5000", "", "203.0.113.7", "172.30.1.3"},
		{"orang luar memalsukan header", "172.30.1.0/24", "198.51.100.5:5000", "203.0.113.1", "203.0.113.2", "198.51.100.5"},
		{"alamat IPv4 berbungkus IPv6", "172.30.1.0/24", "[::ffff:172.30.1.2]:5000", "", "203.0.113.7", "203.0.113.7"},
		{"header bukan IP diabaikan", "172.30.1.0/24", "172.30.1.2:5000", "", "ngawur", "172.30.1.2"},
		{"CF-Connecting-IP didahulukan", "172.30.1.0/24", "172.30.1.2:5000", "203.0.113.1", "203.0.113.2", "203.0.113.1"},
	}
	for _, c := range cases {
		if err := SetTrustedProxies(c.proxies); err != nil {
			t.Fatalf("%s: %v", c.nama, err)
		}
		r := &http.Request{RemoteAddr: c.remote, Header: http.Header{}}
		if c.cf != "" {
			r.Header.Set("CF-Connecting-IP", c.cf)
		}
		if c.real != "" {
			r.Header.Set("X-Real-IP", c.real)
		}
		if got := clientIP(r); got != c.mau {
			t.Errorf("%s: dapat %s, mau %s", c.nama, got, c.mau)
		}
	}
}

func TestSetTrustedProxiesDitolak(t *testing.T) {
	t.Cleanup(func() { trustedProxies = nil })
	for _, v := range []string{"nginx", "172.30.1.0/33", "0.0.0.0/0", "::/0", "172.30.1.2,salah"} {
		if SetTrustedProxies(v) == nil {
			t.Errorf("%q seharusnya ditolak", v)
		}
	}
}
