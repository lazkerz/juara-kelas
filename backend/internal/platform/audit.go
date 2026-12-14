package platform

// Jejak audit panel: setiap permintaan pengubah data ke /api/admin/* dicatat di satu tempat, jadi rute baru otomatis ikut.
// Isi permintaan TIDAK pernah disimpan (password, nomor, nama siswa tidak bisa masuk).

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const auditLoginPath = "/api/admin/login"

type AuditEntry struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	ActorID   int64     `json:"actor_id"` // 0 = tidak dikenal (login dengan nama pengguna yang tidak ada)
	ActorRole string    `json:"actor_role"`
	ActorName string    `json:"actor_name"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Status    int       `json:"status"`
	IP        string    `json:"ip"`
	Note      string    `json:"note"`
}

type auditKey struct{}

// SetAuditActor dipanggil modul auth begitu akun pelaku diketahui.
func SetAuditActor(ctx context.Context, id int64, role, username string) {
	if e, ok := ctx.Value(auditKey{}).(*AuditEntry); ok {
		e.ActorID, e.ActorRole, e.ActorName = id, role, username
	}
}

// AuditNote menambah keterangan yang tidak terlihat dari alamat (mis. id data baru). Hanya id, peran, status, jumlah: tanpa data pribadi.
func AuditNote(ctx context.Context, note string) {
	if e, ok := ctx.Value(auditKey{}).(*AuditEntry); ok {
		e.Note = note
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// auditable: yang dicatat = semua permintaan pelaku yang dikenal (berhasil maupun ditolak), plus percobaan login (200/401).
// Permintaan anonim lain dan login yang sudah ditahan pembatas (429) tidak dicatat supaya tabel tidak bisa dibanjiri.
func auditable(e *AuditEntry) bool {
	if e.Path == auditLoginPath {
		return e.Status == http.StatusOK || e.Status == http.StatusUnauthorized
	}
	return e.ActorID != 0
}

// Audit membungkus seluruh server. shortcut: dicatat sesudah aksi selesai; bila penyimpanan gagal, aksi tetap berlaku dan
// hanya muncul di log server. Aksi bernilai uang (saldo OTP) wajib punya mutasi sendiri dalam transaksinya.
func Audit(db *pgxpool.Pool, clientIP func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || !strings.HasPrefix(r.URL.Path, "/api/admin/") {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if len(path) > 200 {
			path = path[:200]
		}
		e := &AuditEntry{Method: r.Method, Path: path, IP: clientIP(r)}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), auditKey{}, e)))
		if e.Status = sw.status; e.Status == 0 {
			e.Status = http.StatusOK
		}
		if !auditable(e) {
			return
		}
		// tidak ikut batal bila browser memutus koneksi
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer cancel()
		if _, err := db.Exec(ctx, `INSERT INTO t_audit_log (actor_id, actor_role, actor_name, method, path, status, ip, note)
			VALUES (NULLIF($1,0),$2,$3,$4,$5,$6,$7,$8)`, e.ActorID, e.ActorRole, e.ActorName, e.Method, strings.ToValidUTF8(e.Path, "?"), e.Status, e.IP, e.Note); err != nil {
			slog.Error("simpan jejak audit gagal", "err", err, "path", e.Path, "status", e.Status, "admin", e.ActorID)
		}
	})
}

// AuditList: terbaru dulu; before = id batas halaman sebelumnya (0 = awal). hideDev menyembunyikan jejak akun superdev.
func AuditList(ctx context.Context, db *pgxpool.Pool, before int64, limit int, hideDev bool) ([]AuditEntry, error) {
	rows, err := db.Query(ctx, `SELECT id_log, at, coalesce(actor_id,0), actor_role, actor_name, method, path, status, ip, note
		FROM t_audit_log WHERE ($1 = 0 OR id_log < $1) AND (NOT $3 OR actor_role <> 'superdev') ORDER BY id_log DESC LIMIT $2`, before, limit, hideDev)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}
