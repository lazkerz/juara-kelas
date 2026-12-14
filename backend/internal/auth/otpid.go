package auth

// OTP.ID (kanal whatsapp_inbound): siswa mengirim pesan yang sudah terisi dari nomornya, tanpa mengetik kode.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	otpid "github.com/otp-id/otp-id-go"
)

type otpidProvider struct{ c *otpid.Client }

// OTPID membuat penyedia sungguhan. Setiap transaksi bisa memotong saldo.
func OTPID(apiKey string, opts ...otpid.Option) OTPProvider {
	opts = append([]otpid.Option{otpid.WithHTTPClient(&http.Client{Timeout: 15 * time.Second})}, opts...)
	return otpidProvider{otpid.NewClient(apiKey, opts...)}
}

func (p otpidProvider) Request(ctx context.Context, phone string) (OTPOrder, error) {
	// tanpa destination, nomor WhatsApp mana pun bisa memverifikasi
	if phone == "" {
		return OTPOrder{}, errors.New("nomor tujuan kosong")
	}
	ref, err := randomToken()
	if err != nil {
		return OTPOrder{}, err
	}
	res, err := p.c.RequestOTP(ctx, otpid.OrderParams{Channel: otpid.ChannelWhatsAppInbound, Destination: phone,
		Brand: "Juara Kelas", TTL: int(otpTTL.Seconds()), ExternalID: ref})
	if err != nil {
		return OTPOrder{}, err
	}
	// tautan dipasang sebagai href di browser, jadi hanya alamat WhatsApp yang diterima
	if res.OtpID == "" || res.Verification == nil || !strings.HasPrefix(res.Verification.WaLink, "https://wa.me/") {
		return OTPOrder{}, errors.New("jawaban OTP.ID tidak memuat tautan WhatsApp")
	}
	return OTPOrder{TxID: res.OtpID, Link: res.Verification.WaLink, ToNumber: res.Verification.WaNumber, Text: res.Verification.Message, Price: res.Price}, nil
}

func (p otpidProvider) Verified(ctx context.Context, txID string) (bool, error) {
	res, err := p.c.OTPStatus(ctx, txID)
	if err != nil {
		return false, err
	}
	return res.Status == "verified", nil
}

func (p otpidProvider) Balance(ctx context.Context) (int, error) {
	a, err := p.c.Account(ctx)
	if err != nil {
		return 0, err
	}
	return a.Saldo, nil
}

// webhook otp.verified: hanya penanda "sudah terkirim" supaya tidak menunggu pengecekan berkala; akun tetap dibuat oleh
// browser yang memulai. Tanda tangan HMAC dan umur pesan diperiksa SDK.
func (s *Service) otpWebhook(w http.ResponseWriter, r *http.Request) {
	if s.WebhookSecret == "" {
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<13))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "body tidak valid")
		return
	}
	ev, err := otpid.ParseVerifiedEvent(s.WebhookSecret, r.Header.Get("X-OTPID-Timestamp"), r.Header.Get("X-OTPID-Signature"), body)
	if err != nil {
		slog.Warn("webhook OTP ditolak", "err", err)
		writeErr(w, http.StatusUnauthorized, "tanda tangan tidak sah")
		return
	}
	if ev.Channel != otpid.ChannelWhatsAppInbound || ev.OtpID == "" || len(ev.OtpID) > 100 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.rdb.Set(r.Context(), "otpok:"+ev.OtpID, ev.Number, 2*otpTTL).Err(); err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk) // bukan 2xx: OTP.ID mengirim ulang
		return
	}
	s.markVerified(r.Context(), ev.OtpID)
	w.WriteHeader(http.StatusNoContent)
}
