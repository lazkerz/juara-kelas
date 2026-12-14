package auth

// Dompet OTP per Branch dan Cluster (migrasi 00045): tahan saldo saat transaksi dibuat, potong bila terverifikasi, lepas bila tidak.
// Aturan: docs/rencana-role-wilayah-dan-saldo-otp.md bagian 5. Saklar m_otp_settings.wallet_on mati = tidak ada yang berubah.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

const (
	msgDompetHabis = "Pendaftaran gagal. Coba hubungi PIC sekolahmu dan minta PIC menghubungi admin."
	maxRupiah      = 1_000_000_000
	holdGrace      = otpTTL + otpGrace // tahanan baru diperiksa dan dilepas sesudah transaksi pasti kedaluwarsa
)

var errDompetHabis = errors.New("dompet habis")

// querier: pool atau transaksi.
type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) walletOn(ctx context.Context) bool {
	var on bool
	s.db.QueryRow(ctx, `SELECT wallet_on FROM m_otp_settings`).Scan(&on) // galat = mati (perilaku lama)
	return on
}

// walletID: dompet Cluster bila sudah ada jatahnya, selain itu dompet Branch (dibuat bila belum ada).
func walletID(ctx context.Context, q querier, branch, cluster int64) (id int64, err error) {
	if cluster > 0 {
		err = q.QueryRow(ctx, `SELECT id_wallet FROM m_otp_wallets WHERE id_branch=$1 AND id_cluster=$2`, branch, cluster).Scan(&id)
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return id, err
		}
	}
	return branchWallet(ctx, q, branch)
}

func branchWallet(ctx context.Context, q querier, branch int64) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO m_otp_wallets (id_branch) VALUES ($1) ON CONFLICT (id_branch, (coalesce(id_cluster, 0))) DO UPDATE SET id_branch = EXCLUDED.id_branch RETURNING id_wallet`, branch).Scan(&id)
	return id, err
}

func clusterWallet(ctx context.Context, q querier, branch, cluster int64) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO m_otp_wallets (id_branch, id_cluster) VALUES ($1,$2) ON CONFLICT (id_branch, (coalesce(id_cluster, 0))) DO UPDATE SET id_branch = EXCLUDED.id_branch RETURNING id_wallet`, branch, cluster).Scan(&id)
	return id, err
}

// hold menahan `price` di dompet pembayar sekolah itu, atomik: serentak pun tidak menembus saldo. Sekolah tanpa wilayah tidak punya dompet: ditolak.
func (s *Service) hold(ctx context.Context, schoolID int64, price int) (int64, error) {
	branch, cluster, err := school.Lineage(ctx, s.db, school.Scope{SchoolID: schoolID})
	if err != nil {
		return 0, err
	}
	if branch == 0 {
		return 0, errDompetHabis
	}
	id, err := walletID(ctx, s.db, branch, cluster)
	if err != nil {
		return 0, err
	}
	ct, err := s.db.Exec(ctx, `UPDATE m_otp_wallets SET tertahan = tertahan + $2 WHERE id_wallet=$1 AND saldo - tertahan >= $2`, id, price)
	if err != nil {
		return 0, err
	}
	if ct.RowsAffected() == 0 {
		return 0, errDompetHabis
	}
	return id, nil
}

func (s *Service) release(ctx context.Context, wallet int64, price int) {
	if _, err := s.db.Exec(ctx, `UPDATE m_otp_wallets SET tertahan = greatest(tertahan - $2, 0) WHERE id_wallet=$1`, wallet, price); err != nil {
		slog.Error("lepas tahanan dompet gagal", "err", err, "wallet", wallet)
	}
}

// settle menutup tahanan satu transaksi: verified = potong, selain itu lepas. Aman diulang (kunci unik (tx_id, jenis); lepas tidak menyusul potong).
// Verifikasi yang baru terbukti sesudah tahanan dilepas tetap dipotong (tahanan tidak dilepas dua kali).
// shortcut: harga sebenarnya yang lebih besar dari saldo dompet dipotong sebatas saldo. Perbaiki bila selisih terlihat di dashboard pusat.
func (s *Service) settle(ctx context.Context, txID string, verified bool) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		slog.Error("tutup tahanan OTP gagal", "err", err)
		return
	}
	defer tx.Rollback(ctx)
	var wallet int64
	var hold, price int
	if err := tx.QueryRow(ctx, `SELECT id_wallet, tahan, price FROM t_otp_requests WHERE tx_id=$1 AND id_wallet IS NOT NULL FOR UPDATE`, txID).Scan(&wallet, &hold, &price); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("baca tahanan OTP gagal", "err", err)
		}
		return
	}
	verified = verified && price > 0 // harga 0 tidak ada yang dipotong: tahanan cukup dilepas
	jenis, nilai := "lepas", hold
	if verified {
		jenis, nilai = "potong", price
	}
	var released bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM t_otp_ledger WHERE tx_id=$1 AND jenis='lepas')`, txID).Scan(&released); err != nil {
		slog.Error("baca buku kas OTP gagal", "err", err)
		return
	}
	if released {
		hold = 0 // tahanan sudah dikembalikan lebih dulu
	}
	ct, err := tx.Exec(ctx, `INSERT INTO t_otp_ledger (id_wallet, jenis, nilai, tx_id) SELECT $1,$2::text,$3::int,$4
		WHERE $3::int > 0 AND NOT EXISTS (SELECT 1 FROM t_otp_ledger WHERE tx_id=$4 AND jenis IN ('potong', $2::text))`, wallet, jenis, nilai, txID)
	if err != nil {
		slog.Error("catat buku kas OTP gagal", "err", err)
		return
	}
	if ct.RowsAffected() == 0 {
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE m_otp_wallets SET saldo = saldo - CASE WHEN $2 THEN least($3::int, saldo) ELSE 0 END, tertahan = greatest(tertahan - $4::int, 0) WHERE id_wallet=$1`,
		wallet, verified, price, hold); err != nil {
		slog.Error("potong dompet OTP gagal", "err", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		slog.Error("simpan tutup tahanan OTP gagal", "err", err)
	}
}

// SweepHolds memeriksa transaksi yang tahanannya belum ditutup dan sudah lewat masa berlakunya (browser ditutup, penyedia lambat).
func (s *Service) SweepHolds(ctx context.Context) {
	if s.OTP == nil {
		return
	}
	rows, err := s.db.Query(ctx, `SELECT r.tx_id FROM t_otp_requests r WHERE r.id_wallet IS NOT NULL AND r.tahan > 0 AND r.created_at < now() - make_interval(secs => $1)
		AND NOT EXISTS (SELECT 1 FROM t_otp_ledger l WHERE l.tx_id = r.tx_id AND l.jenis IN ('potong','lepas')) ORDER BY r.created_at LIMIT 50`, holdGrace.Seconds())
	if err != nil {
		slog.Error("cari tahanan OTP gagal", "err", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		ok, err := s.OTP.Verified(ctx, id)
		if err != nil {
			continue // penyedia bermasalah: tahanan dipertahankan, dicoba lagi
		}
		if ok {
			s.markVerified(ctx, id)
		} else {
			s.settle(ctx, id, false)
		}
		select { // jauh di bawah batas 20 permintaan/detik OTP.ID
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// RunHoldSweeper: SweepHolds tiap `every` sampai ctx selesai.
func (s *Service) RunHoldSweeper(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.SweepHolds(ctx)
		}
	}
}

// ---- rute admin ----

func (s *Service) walletRoutes(mux *http.ServeMux) {
	lihat := s.RequireRoles("admin", "superdev", "admin_branch", "admin_cluster")
	pusat := s.RequireRoles("admin", "superdev")
	mux.Handle("GET /api/admin/otp/dompet", lihat(http.HandlerFunc(s.walletOverview)))
	mux.Handle("POST /api/admin/otp/dompet/isi", pusat(http.HandlerFunc(s.walletTopup)))
	mux.Handle("POST /api/admin/otp/pengajuan", s.RequireRoles("admin_branch")(http.HandlerFunc(s.walletRequest)))
	mux.Handle("POST /api/admin/otp/pengajuan/{id}", pusat(http.HandlerFunc(s.walletDecide)))
	mux.Handle("POST /api/admin/otp/bagi", s.RequireRoles("admin_branch")(http.HandlerFunc(s.walletShare)))
	mux.Handle("PUT /api/admin/otp/saklar", s.RequireRoles("superdev")(http.HandlerFunc(s.walletSwitch)))
}

type walletRow struct {
	ID       int64  `json:"id"`
	Nama     string `json:"nama"`
	Siswa    int    `json:"siswa"`
	Saldo    int    `json:"saldo"`
	Tertahan int    `json:"tertahan"`
	Terpakai int    `json:"terpakai"`
}

type topupRow struct {
	ID      int64     `json:"id"`
	Branch  int64     `json:"id_branch"`
	Nama    string    `json:"nama"`
	Nilai   int       `json:"nilai"`
	Catatan string    `json:"catatan"`
	Status  string    `json:"status"`
	Waktu   time.Time `json:"waktu"`
}

// wallets: saldo menurut kunci. branch = 0: jumlah SEMUA dompet tiap Branch (dompet Branch + jatah cluster-nya; kunci id branch); selain itu dompet satu Branch (kunci id cluster, 0 = dompet Branch).
func (s *Service) wallets(ctx context.Context, branch int64) (map[int64]walletRow, error) {
	rows, err := s.db.Query(ctx, `SELECT CASE WHEN $1::bigint = 0 THEN w.id_branch ELSE coalesce(w.id_cluster, 0) END AS k, sum(w.saldo)::bigint, sum(w.tertahan)::bigint,
		coalesce(sum((SELECT sum(l.nilai) FROM t_otp_ledger l WHERE l.id_wallet = w.id_wallet AND l.jenis = 'potong')), 0)::bigint
		FROM m_otp_wallets w WHERE $1::bigint = 0 OR w.id_branch = $1::bigint GROUP BY k`, branch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]walletRow{}
	for rows.Next() {
		var key int64
		var w walletRow
		if err := rows.Scan(&key, &w.Saldo, &w.Tertahan, &w.Terpakai); err != nil {
			return nil, err
		}
		out[key] = w
	}
	return out, rows.Err()
}

// topups: branch = 0 -> semua yang menunggu (pusat); selain itu riwayat branch itu.
func (s *Service) topups(ctx context.Context, branch int64, names map[int64]string) ([]topupRow, error) {
	rows, err := s.db.Query(ctx, `SELECT id_topup, id_branch, nilai, catatan, status, created_at FROM t_otp_topup
		WHERE ($1::bigint > 0 AND id_branch = $1::bigint) OR ($1::bigint = 0 AND status = 'menunggu') ORDER BY id_topup DESC LIMIT 20`, branch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []topupRow{}
	for rows.Next() {
		var t topupRow
		if err := rows.Scan(&t.ID, &t.Branch, &t.Nilai, &t.Catatan, &t.Status, &t.Waktu); err != nil {
			return nil, err
		}
		t.Nama = names[t.Branch]
		out = append(out, t)
	}
	return out, rows.Err()
}

// GET /api/admin/otp/dompet: isi menurut peran akun (Branch/Cluster lain tidak pernah ikut; saldo nyata OTP.ID hanya untuk pusat).
func (s *Service) walletOverview(w http.ResponseWriter, r *http.Request) {
	ctx, a := r.Context(), current(r)
	out := map[string]any{"aktif": s.walletOn(ctx), "harga": otpDefaultPrice}
	fail := func(err error) {
		slog.Error("baca dompet OTP gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
	}
	switch a.Role {
	case "admin", "superdev":
		bs, err := school.Branches(ctx, s.db)
		if err != nil {
			fail(err)
			return
		}
		ws, err := s.wallets(ctx, 0)
		if err != nil {
			fail(err)
			return
		}
		names, rows, total := map[int64]string{}, []walletRow{}, 0
		for _, b := range bs {
			names[b.ID] = b.Name
			row := ws[b.ID]
			row.ID, row.Nama = b.ID, b.Name
			total += row.Saldo
			rows = append(rows, row)
		}
		tp, err := s.topups(ctx, 0, names)
		if err != nil {
			fail(err)
			return
		}
		out["peran"], out["branches"], out["total"], out["pengajuan"], out["nyata"] = "pusat", rows, total, tp, s.realBalance(ctx)
	default:
		branch, cluster, err := school.Lineage(ctx, s.db, schoolScope(a))
		if err != nil {
			fail(err)
			return
		}
		cs, err := school.Clusters(ctx, s.db, branch)
		if err != nil {
			fail(err)
			return
		}
		ws, err := s.wallets(ctx, branch)
		if err != nil {
			fail(err)
			return
		}
		rows := []walletRow{}
		for _, c := range cs {
			if a.Role == "admin_cluster" && c.ID != cluster {
				continue
			}
			row := ws[c.ID]
			row.ID, row.Nama, row.Siswa = c.ID, c.Name, c.Students
			rows = append(rows, row)
		}
		out["clusters"] = rows
		if a.Role == "admin_cluster" {
			out["peran"] = "cluster"
			break
		}
		tp, err := s.topups(ctx, branch, nil)
		if err != nil {
			fail(err)
			return
		}
		out["peran"], out["saldo"], out["pengajuan"] = "branch", ws[0], tp
	}
	writeJSON(w, http.StatusOK, out)
}

func money(w http.ResponseWriter, v int) bool {
	if v <= 0 || v > maxRupiah {
		writeErr(w, http.StatusBadRequest, "Isi nominal rupiah 1 sampai 1.000.000.000")
		return false
	}
	return true
}

// tolak: penolakan yang pesannya diteruskan ke admin (409).
type tolak string

func (t tolak) Error() string { return string(t) }

func ribuan(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// freshBalance: saldo OTP.ID tanpa simpanan 60 detik (admin baru saja mengisi OTP.ID).
func (s *Service) freshBalance(ctx context.Context) *int {
	s.rdb.Del(ctx, "otpsaldo")
	return s.realBalance(ctx)
}

// topup: jumlah semua dompet tidak boleh melebihi saldo OTP.ID (`nyata`), supaya satu transfer tidak bisa tercatat dua kali.
func topup(ctx context.Context, tx pgx.Tx, branch int64, nilai int, who int64, note string, nyata *int) error {
	if nyata == nil {
		return tolak("Saldo OTP.ID tidak terbaca. Coba lagi sebentar.")
	}
	// satu pencatatan dalam satu waktu: dua yang serentak tidak boleh memakai sisa yang sama
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('otp_topup'))`); err != nil {
		return err
	}
	var total int
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(saldo),0)::bigint FROM m_otp_wallets`).Scan(&total); err != nil {
		return err
	}
	if sisa := *nyata - total; nilai > sisa {
		if sisa <= 0 {
			return tolak("Seluruh saldo OTP.ID sudah tercatat di dompet. Isi dulu OTP.ID.")
		}
		return tolak("Maksimal Rp" + ribuan(sisa) + " sesuai saldo OTP.ID. Isi dulu OTP.ID bila kurang.")
	}
	id, err := branchWallet(ctx, tx, branch)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE m_otp_wallets SET saldo = saldo + $2 WHERE id_wallet=$1`, id, nilai); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO t_otp_ledger (id_wallet, jenis, nilai, pelaku, catatan) VALUES ($1,'isi',$2,$3,$4)`, id, nilai, who, note)
	return err
}

// inTx menjalankan f dalam satu transaksi dan menulis 204; saldo kurang -> 409, tidak ada -> 404, lainnya (mis. wilayah tidak ada) -> 400.
func (s *Service) inTx(w http.ResponseWriter, r *http.Request, f func(context.Context, pgx.Tx) error) {
	ctx := context.WithoutCancel(r.Context())
	tx, err := s.db.Begin(ctx)
	if err == nil {
		defer tx.Rollback(ctx)
		if err = f(ctx, tx); err == nil {
			err = tx.Commit(ctx)
		}
	}
	var t tolak
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &t):
		writeErr(w, http.StatusConflict, string(t))
	case errors.Is(err, errDompetHabis):
		writeErr(w, http.StatusConflict, "Saldo tidak cukup")
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusNotFound, "tidak ditemukan")
	default:
		slog.Error("ubah dompet OTP gagal", "err", err)
		writeErr(w, http.StatusBadRequest, "Wilayah tidak ditemukan atau data tidak valid")
	}
}

// POST /api/admin/otp/dompet/isi: admin pusat/superdev mencatat isi saldo setelah mengisi OTP.ID.
func (s *Service) walletTopup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Branch  int64  `json:"id_branch"`
		Nilai   int    `json:"nilai"`
		Catatan string `json:"catatan"`
	}
	if !readJSON(w, r, &in) || !money(w, in.Nilai) {
		return
	}
	if len(in.Catatan) > 200 {
		writeErr(w, http.StatusBadRequest, "Catatan maksimal 200 huruf")
		return
	}
	nyata := s.freshBalance(r.Context()) // di luar transaksi: panggilan jaringan tidak menahan kunci
	s.inTx(w, r, func(ctx context.Context, tx pgx.Tx) error {
		return topup(ctx, tx, in.Branch, in.Nilai, current(r).ID, in.Catatan, nyata)
	})
}

// POST /api/admin/otp/pengajuan: admin Branch mengajukan isi saldo untuk branch-nya.
func (s *Service) walletRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Nilai   int    `json:"nilai"`
		Catatan string `json:"catatan"`
	}
	a := current(r)
	if !readJSON(w, r, &in) || !money(w, in.Nilai) {
		return
	}
	if a.BranchID == nil {
		writeErr(w, http.StatusForbidden, "Akun belum terhubung ke Branch")
		return
	}
	if len(in.Catatan) > 200 {
		writeErr(w, http.StatusBadRequest, "Catatan maksimal 200 huruf")
		return
	}
	var pending int
	s.db.QueryRow(r.Context(), `SELECT count(*) FROM t_otp_topup WHERE id_branch=$1 AND status='menunggu'`, *a.BranchID).Scan(&pending)
	if pending >= 3 {
		writeErr(w, http.StatusConflict, "Masih ada 3 pengajuan yang belum diputuskan")
		return
	}
	if _, err := s.db.Exec(r.Context(), `INSERT INTO t_otp_topup (id_branch, nilai, catatan, diajukan_oleh) VALUES ($1,$2,$3,$4)`, *a.BranchID, in.Nilai, in.Catatan, a.ID); err != nil {
		slog.Error("simpan pengajuan isi saldo gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/admin/otp/pengajuan/{id}: setujui (saldo masuk) atau tolak. Satu pengajuan hanya bisa diputuskan sekali.
func (s *Service) walletDecide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Setuju  bool   `json:"setuju"`
		Catatan string `json:"catatan"`
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || !readJSON(w, r, &in) || len(in.Catatan) > 200 {
		writeErr(w, http.StatusBadRequest, "permintaan tidak valid")
		return
	}
	a := current(r)
	var nyata *int
	if in.Setuju {
		nyata = s.freshBalance(r.Context())
	}
	s.inTx(w, r, func(ctx context.Context, tx pgx.Tx) error {
		status := "ditolak"
		if in.Setuju {
			status = "disetujui"
		}
		var branch int64
		var nilai int
		if err := tx.QueryRow(ctx, `UPDATE t_otp_topup SET status=$2, diputuskan_oleh=$3, catatan_putusan=$4, decided_at=now()
			WHERE id_topup=$1 AND status='menunggu' RETURNING id_branch, nilai`, id, status, a.ID, in.Catatan).Scan(&branch, &nilai); err != nil {
			return err
		}
		if !in.Setuju {
			return nil
		}
		return topup(ctx, tx, branch, nilai, a.ID, "pengajuan #"+strconv.FormatInt(id, 10)+" "+in.Catatan, nyata)
	})
}

// POST /api/admin/otp/bagi: admin Branch membagi dari dompetnya ke satu cluster miliknya (nilai positif), atau menarik kembali (negatif).
func (s *Service) walletShare(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cluster int64 `json:"id_cluster"`
		Nilai   int   `json:"nilai"`
	}
	a := current(r)
	if !readJSON(w, r, &in) || a.BranchID == nil || in.Nilai == 0 || in.Nilai > maxRupiah || in.Nilai < -maxRupiah {
		writeErr(w, http.StatusBadRequest, "Isi nominal rupiah")
		return
	}
	ok, err := school.ClusterAllowed(r.Context(), s.db, school.Scope{BranchID: *a.BranchID}, in.Cluster)
	if err != nil || !ok {
		writeErr(w, http.StatusForbidden, "Cluster bukan milik branch Anda")
		return
	}
	s.inTx(w, r, func(ctx context.Context, tx pgx.Tx) error {
		b, err := branchWallet(ctx, tx, *a.BranchID)
		if err != nil {
			return err
		}
		c, err := clusterWallet(ctx, tx, *a.BranchID, in.Cluster)
		if err != nil {
			return err
		}
		from, to, n := b, c, in.Nilai
		if n < 0 {
			from, to, n = c, b, -n
		}
		ct, err := tx.Exec(ctx, `UPDATE m_otp_wallets SET saldo = saldo - $2 WHERE id_wallet=$1 AND saldo - tertahan >= $2`, from, n)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return errDompetHabis
		}
		if _, err := tx.Exec(ctx, `UPDATE m_otp_wallets SET saldo = saldo + $2 WHERE id_wallet=$1`, to, n); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO t_otp_ledger (id_wallet, jenis, nilai, pelaku) VALUES ($1,'bagi_keluar',$3,$4), ($2,'bagi_masuk',$3,$4)`, from, to, n, a.ID)
		return err
	})
}

// PUT /api/admin/otp/saklar: superdev menyalakan/mematikan dompet. Nyala: daftar dan ganti nomor memakai dompet wilayah sekolah.
func (s *Service) walletSwitch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := s.db.Exec(r.Context(), `UPDATE m_otp_settings SET wallet_on=$1, updated_by=$2, updated_at=now()`, in.On, current(r).ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	slog.Info("saklar dompet OTP diubah", "admin", current(r).ID, "nyala", in.On)
	w.WriteHeader(http.StatusNoContent)
}
