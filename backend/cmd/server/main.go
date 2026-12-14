package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lazkerz/juara-kelas/backend/internal/auth"
	"github.com/lazkerz/juara-kelas/backend/internal/competition"
	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

func main() {
	logs := platform.NewLogHandler(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(slog.New(logs))
	if err := run(logs); err != nil {
		slog.Error("server berhenti", "err", err)
		os.Exit(1)
	}
}

// setupOTP: Daftar mandiri mati kecuali diminta. "stub" (tanpa verifikasi sungguhan) hanya boleh saat server mendengar di loopback.
// "otpid" memakai OTP.ID sungguhan (berbayar): OTPID_API_KEY wajib, OTPID_WEBHOOK_SECRET opsional; keduanya dari env di luar repo.
func setupOTP(s *auth.Service, addr string) error {
	switch v := os.Getenv("OTP_PROVIDER"); v {
	case "":
		return nil
	case "stub":
		host, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			return errors.New("OTP_PROVIDER=stub hanya untuk lokal: HTTP_ADDR harus 127.0.0.1")
		}
		delay := 10 * time.Second
		if d, err := time.ParseDuration(os.Getenv("OTP_STUB_DELAY")); err == nil {
			delay = d
		}
		s.OTP = auth.StubOTP(delay)
		slog.Warn("OTP tiruan aktif: Daftar mandiri tidak diverifikasi sungguhan")
		s.OTPMode, s.WebhookSecret = v, os.Getenv("OTPID_WEBHOOK_SECRET")
		return nil
	case "otpid":
		key := os.Getenv("OTPID_API_KEY")
		if key == "" {
			return errors.New("OTPID_API_KEY wajib untuk OTP_PROVIDER=otpid")
		}
		s.OTP, s.OTPMode, s.WebhookSecret = auth.OTPID(key), v, os.Getenv("OTPID_WEBHOOK_SECRET")
		slog.Info("OTP.ID aktif: setiap Daftar bisa memotong saldo", "webhook", s.WebhookSecret != "")
		return nil
	default:
		return errors.New("OTP_PROVIDER tidak dikenal: " + v)
	}
}

func run(logs *platform.LogHandler) error {
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}
	// proxy di luar mesin ini (container Nginx saat deploy) yang header IP-nya dipercaya
	if err := auth.SetTrustedProxies(os.Getenv("TRUSTED_PROXIES")); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	deps, err := platform.Open(openCtx, cfg)
	cancel()
	if err != nil {
		return err
	}
	defer deps.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		pc, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := deps.Ping(pc); err != nil {
			slog.Error("health gagal", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	authSvc := auth.New(deps.DB, deps.Redis, func(ctx context.Context, id int64) (string, error) {
		st, err := school.GetStudent(ctx, deps.DB, id)
		if st == nil || st.Status != "active" {
			return "", err
		}
		return st.EducationLevel, nil
	})
	if err := setupOTP(authSvc, cfg.HTTPAddr); err != nil {
		return err
	}
	authSvc.Routes(mux)
	school.SearchRoute(mux, deps.DB, authSvc.LimitIP("carisekolah", 300, time.Minute)) // satu Wi-Fi sekolah dipakai banyak siswa
	school.Routes(mux, deps.DB, school.Guards{Staff: authSvc.RequireAdmin, Region: authSvc.RequireRegion, RegionPanel: authSvc.RequireRegionPanel, Dev: authSvc.RequireRoles("superdev"),
		Students: authSvc.RequireRoles("admin", "superdev", "admin_branch", "admin_cluster", "guru"), Activated: authSvc.Activated, SetPasswords: authSvc.SetImportPasswords}, auth.SchoolScope)
	school.PublicRoutes(mux, deps.DB, authSvc.RequireStudent, auth.Student)
	schoolLevel := func(ctx context.Context, id int64) (string, error) { return school.Level(ctx, deps.DB, id) }
	competition.Routes(mux, deps.DB, competition.Access{
		Staff: authSvc.RequireAdmin, Super: authSvc.RequireRoles("admin", "superdev"), Panel: authSvc.RequireRegionPanel,
		ID: auth.AdminID, Role: auth.AdminRole, School: auth.AdminSchool, SchoolLevel: schoolLevel,
		Region: authSvc.RequireRegion, Area: func(r *http.Request) (map[int64]string, error) {
			return school.Levels(r.Context(), deps.DB, auth.SchoolScope(r))
		},
		GambarEditor: authSvc.RequireRoles("admin", "superdev", "admin_branch"),
		Lineage: func(r *http.Request) (int64, int64, error) {
			return school.Lineage(r.Context(), deps.DB, auth.SchoolScope(r))
		},
	})
	go competition.RunSweeper(ctx, deps.DB, time.Minute)
	go authSvc.RunHoldSweeper(ctx, time.Minute)
	competition.StudentRoutes(mux, deps.DB, authSvc.RequireStudent, auth.Student, func(ctx context.Context, id int64) (int64, error) {
		st, err := school.GetStudent(ctx, deps.DB, id)
		if st == nil {
			return 0, err
		}
		return st.SchoolID, err
	}, func(ctx context.Context, schoolID int64) (int64, error) {
		return school.BranchOf(ctx, deps.DB, school.Scope{SchoolID: schoolID})
	})
	peringkatRoute(mux, deps.DB, authSvc.RequireStudent, auth.Student)
	adminPeringkatRoute(mux, deps.DB, authSvc.RequireRegionPanel) // akun non-pusat dibatasi di dalam rute
	dashboardRoute(mux, deps.DB, authSvc.RequireRegionPanel, auth.SchoolScope)
	guruDashboardRoute(mux, deps.DB, authSvc.RequireRoles("guru"), auth.AdminSchool)
	monitorRoute(mux, deps, logs, authSvc.RequireRoles("superdev"))
	studentRoute(mux, deps.DB, authSvc.RequireRegionPanel, auth.SchoolScope)

	auditRoute(mux, deps.DB, authSvc.RequireRoles("superdev"), auth.AdminRole)

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: platform.Audit(deps.DB, auth.ClientIP, mux)}
	go func() {
		<-ctx.Done()
		sc, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(sc)
	}()
	slog.Info("listen", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
