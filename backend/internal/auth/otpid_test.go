package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	otpid "github.com/otp-id/otp-id-go"
)

// Server OTP.ID tiruan: tidak ada panggilan ke layanan asli.
func TestOTPIDProvider(t *testing.T) {
	link, body := "https://wa.me/6200000000?text=UJI", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer kunci-uji" {
			t.Errorf("header kunci salah")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/request":
			b, _ := io.ReadAll(r.Body)
			body = string(b)
			io.WriteString(w, `{"success":true,"data":{"otp_id":"OTP-UJI","status":"pending","price":120,"verification":{"wa_number":"6280000000001","message":"OTPID V-UJI","wa_link":"`+link+`"}}}`)
		case r.URL.Path == "/v3/otp/OTP-UJI":
			io.WriteString(w, `{"success":true,"data":{"otp_id":"OTP-UJI","status":"verified"}}`)
		case r.URL.Path == "/v3/account":
			io.WriteString(w, `{"success":true,"data":{"saldo":1400}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	p, ctx := OTPID("kunci-uji", otpid.WithBaseURL(srv.URL)), context.Background()

	o, err := p.Request(ctx, "6281200000001")
	if err != nil || o != (OTPOrder{TxID: "OTP-UJI", Link: link, ToNumber: "6280000000001", Text: "OTPID V-UJI", Price: 120}) {
		t.Fatalf("%+v %v", o, err)
	}
	for _, want := range []string{`"channel":"whatsapp_inbound"`, `"destination":"6281200000001"`, `"ttl":300`, `"external_id":"`} {
		if !strings.Contains(body, want) {
			t.Errorf("permintaan tanpa %s: %s", want, body)
		}
	}
	body = ""
	if _, err := p.Request(ctx, ""); err == nil || body != "" {
		t.Error("tanpa nomor tujuan harus ditolak sebelum dikirim")
	}
	link = "javascript:alert(1)"
	if _, err := p.Request(ctx, "6281200000001"); err == nil {
		t.Error("tautan bukan WhatsApp harus ditolak")
	}
	if ok, err := p.Verified(ctx, "OTP-UJI"); !ok || err != nil {
		t.Error("status verified tidak terbaca", err)
	}
	if n, err := p.Balance(ctx); n != 1400 || err != nil {
		t.Error("saldo tidak terbaca", n, err)
	}
}
