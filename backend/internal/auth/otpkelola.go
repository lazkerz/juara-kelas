package auth

// Biaya dan jatah OTP untuk superdev: saldo, pemakaian, batas bulanan, buka jatah satu nomor.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

const (
	otpDailyAll     = 9000 // permintaan/hari seluruh sistem; ±62% jadi terverifikasi (Des 2026), jadi cukup untuk ±5.500 verifikasi/hari
	otpDefaultPrice = 120 // perkiraan sebelum ada transaksi tercatat
	msgOTPTutup     = "Verifikasi WhatsApp sedang ditutup sementara. Hubungi guru atau admin sekolahmu."
)

func monthStart() time.Time {
	n := time.Now().In(wib)
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, wib)
}

type otpUsage struct {
	MonthSpend    int `json:"month_spend"`
	MonthCount    int `json:"month_count"`
	MonthVerified int `json:"month_verified"`
	MonthlyCap    int `json:"monthly_cap"`
	LowBalance    int `json:"low_balance"`
	lastPrice     int
}

// usage: semua transaksi yang DIBUAT dihitung, walau tidak diselesaikan (sengaja pesimis: waktu penagihan OTP.ID belum pasti).
func (s *Service) usage(ctx context.Context) (u otpUsage, err error) {
	err = s.db.QueryRow(ctx, `SELECT coalesce(sum(r.price),0), count(r.id_request), count(r.verified_at), c.monthly_cap, c.low_balance,
		coalesce((SELECT price FROM t_otp_requests ORDER BY id_request DESC LIMIT 1), $2)
		FROM m_otp_settings c LEFT JOIN t_otp_requests r ON r.created_at >= $1 GROUP BY c.singleton`, monthStart(), otpDefaultPrice).
		Scan(&u.MonthSpend, &u.MonthCount, &u.MonthVerified, &u.MonthlyCap, &u.LowBalance, &u.lastPrice)
	return u, err
}

func (u otpUsage) full() bool { return u.MonthlyCap > 0 && u.MonthSpend+u.lastPrice > u.MonthlyCap }

// recordOTP mencatat transaksi; wallet > 0 = dompet yang menahan `hold` untuk transaksi ini (buku kas ikut dicatat).
func (s *Service) recordOTP(ctx context.Context, o OTPOrder, wallet int64, hold int) error {
	if wallet == 0 {
		_, err := s.db.Exec(ctx, `INSERT INTO t_otp_requests (tx_id, price) VALUES ($1,$2) ON CONFLICT (tx_id) DO NOTHING`, o.TxID, o.Price)
		return err
	}
	ct, err := s.db.Exec(ctx, `WITH r AS (INSERT INTO t_otp_requests (tx_id, price, id_wallet, tahan) VALUES ($1,$2,$3,$4) ON CONFLICT (tx_id) DO NOTHING RETURNING tx_id)
		INSERT INTO t_otp_ledger (id_wallet, jenis, nilai, tx_id) SELECT $3,'tahan',$4,tx_id FROM r`, o.TxID, o.Price, wallet, hold)
	if err == nil && ct.RowsAffected() == 0 {
		err = errors.New("transaksi sudah tercatat")
	}
	return err
}

func (s *Service) markVerified(ctx context.Context, txID string) {
	if _, err := s.db.Exec(ctx, `UPDATE t_otp_requests SET verified_at=now() WHERE tx_id=$1 AND verified_at IS NULL`, txID); err != nil {
		slog.Error("catat verifikasi OTP gagal", "err", err)
	}
	s.settle(ctx, txID, true)
}

func (s *Service) otpAdminRoutes(mux *http.ServeMux) {
	super := s.RequireRoles("superdev")
	mux.Handle("GET /api/admin/otp", super(http.HandlerFunc(s.otpOverview)))
	mux.Handle("PUT /api/admin/otp", super(http.HandlerFunc(s.otpSettings)))
	mux.Handle("POST /api/admin/otp/buka-nomor", super(http.HandlerFunc(s.otpUnlock)))
	s.walletRoutes(mux)
}

func (s *Service) otpOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, err := s.usage(ctx)
	if err != nil {
		slog.Error("baca pemakaian OTP gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	today, _ := s.rdb.Get(ctx, "otpq:all:"+time.Now().In(wib).Format("20060102")).Int()
	balance := s.realBalance(ctx)
	writeJSON(w, http.StatusOK, struct {
		otpUsage
		Mode       string `json:"mode"` // "" (mati) | stub | otpid
		Balance    *int   `json:"balance"`
		Webhook    bool   `json:"webhook"`
		Today      int    `json:"today_count"`
		TodayLimit int    `json:"today_limit"`
		Price      int    `json:"price"`
	}{u, s.OTPMode, balance, s.WebhookSecret != "", today, otpDailyAll, u.lastPrice})
}

// realBalance: saldo OTP.ID, disimpan 60 detik supaya membuka dashboard tidak membebani jatah permintaan ke OTP.ID. nil = tidak terbaca.
func (s *Service) realBalance(ctx context.Context) *int {
	if s.OTP == nil {
		return nil
	}
	if n, err := s.rdb.Get(ctx, "otpsaldo").Int(); err == nil {
		return &n
	}
	n, err := s.OTP.Balance(ctx)
	if err != nil {
		slog.Error("baca saldo OTP gagal", "err", err)
		return nil
	}
	s.rdb.Set(ctx, "otpsaldo", n, time.Minute)
	return &n
}

func (s *Service) otpSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MonthlyCap *int `json:"monthly_cap"`
		LowBalance *int `json:"low_balance"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	valid := func(v *int) bool { return v != nil && *v >= 0 && *v <= 1_000_000_000 }
	if !valid(in.MonthlyCap) || !valid(in.LowBalance) {
		writeErr(w, http.StatusBadRequest, "Isi angka 0 sampai 1.000.000.000")
		return
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE m_otp_settings SET monthly_cap=$1, low_balance=$2, updated_by=$3, updated_at=now()`,
		*in.MonthlyCap, *in.LowBalance, current(r).ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	slog.Info("batas OTP diubah", "admin", current(r).ID, "monthly_cap", *in.MonthlyCap, "low_balance", *in.LowBalance)
	w.WriteHeader(http.StatusNoContent)
}

// otpUnlock membuka jeda dan jatah satu NOMOR. Batas per browser, per IP, dan seluruh sistem tidak diubah.
func (s *Service) otpUnlock(w http.ResponseWriter, r *http.Request) {
	var in struct{ Phone string }
	if !readJSON(w, r, &in) {
		return
	}
	phone, ok := school.NormalizePhone(in.Phone)
	if !ok {
		writeErr(w, http.StatusBadRequest, school.MsgPhone)
		return
	}
	n, err := s.rdb.Del(r.Context(), "otpcool:n:"+phone, "otpq:n:hour:"+phone,
		"otpq:n:day:"+time.Now().In(wib).Format("20060102")+":"+phone).Result()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, msgSibuk)
		return
	}
	slog.Info("jatah OTP satu nomor dibuka", "admin", current(r).ID, "nomor_akhiran", phone[len(phone)-4:], "kunci", strconv.FormatInt(n, 10))
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": n > 0})
}
