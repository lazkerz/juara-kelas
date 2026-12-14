package school

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Student struct {
	ID              int64  `json:"id"`
	NISN            string `json:"nisn"`
	Name            string `json:"name"`
	Gender          string `json:"gender"`
	EducationLevel  string `json:"education_level"`
	Class           string `json:"class"`
	SchoolID        int64  `json:"school_id"`
	SchoolName      string `json:"school_name"`
	TelkomselNumber string `json:"telkomsel_number"`
	Status          string `json:"status"`
}

// GetStudent dipakai lintas modul (detail siswa digabung dengan hasil kompetisi di cmd/server).
func GetStudent(ctx context.Context, db *pgxpool.Pool, id int64) (*Student, error) {
	var s Student
	err := db.QueryRow(ctx, `SELECT st.id_student, st.nisn, st.name, st.gender, st.education_level, st.class, st.id_school, sc.name, coalesce(st.telkomsel_number,''), st.status
		FROM m_students st JOIN m_schools sc USING (id_school) WHERE st.id_student=$1`, id).
		Scan(&s.ID, &s.NISN, &s.Name, &s.Gender, &s.EducationLevel, &s.Class, &s.SchoolID, &s.SchoolName, &s.TelkomselNumber, &s.Status)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &s, err
}

var (
	nisnRe  = regexp.MustCompile(`^\d{10}$`)
	phoneRe = regexp.MustCompile(`^\d{8,15}$`)
)

// PublicRoutes memasang profil siswa sendiri (GET /api/siswa/me), di belakang guard sesi siswa (cookie, auth.RequireStudent).
// Dipakai BerandaView untuk personalisasi nama/jenjang/kelas/sekolah.
func PublicRoutes(mux *http.ServeMux, db *pgxpool.Pool, guard func(http.Handler) http.Handler, who func(*http.Request) (int64, string)) {
	h := &handler{db: db}
	mux.Handle("GET /api/siswa/me", guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := who(r)
		s, err := GetStudent(r.Context(), h.db, id)
		if err != nil || s == nil {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
		writeJSON(w, http.StatusOK, s)
	})))
}

// studentSave: POST /siswa = tambah, PATCH /siswa/{id} = ubah (termasuk mengaktifkan/menonaktifkan; siswa tidak dihapus).
// Guru (scope != 0) hanya untuk sekolahnya: siswa sekolah lain dijawab 404 dan siswa tidak bisa dipindahkan keluar.
func (h *handler) studentSave(w http.ResponseWriter, r *http.Request) {
	creating := r.Method == http.MethodPost
	var id int64
	if !creating {
		var err error
		if id, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
	}
	var storedPhone string
	var in Student
	if !readJSON(w, r, &in) {
		return
	}
	scope := h.scope(r)
	if !scope.All {
		if creating && in.SchoolID == 0 {
			in.SchoolID = scope.SchoolID
		}
		// sekolah tujuan di isian juga diperiksa: siswa tidak bisa dipindahkan keluar cakupan
		ok, err := Allowed(r.Context(), h.db, scope, in.SchoolID)
		if err != nil {
			dbErr(w, err, "")
			return
		}
		if !ok {
			msg := "Anda hanya bisa mengelola siswa sekolah Anda sendiri."
			if scope.Regional() {
				msg = "Anda hanya bisa mengelola siswa di wilayah Anda."
			}
			writeErr(w, http.StatusForbidden, msg)
			return
		}
	}
	if !creating {
		var phone string
		err := h.db.QueryRow(r.Context(), `SELECT coalesce(telkomsel_number,'') FROM m_students WHERE id_student=$1 AND `+filter("id_school", 2),
			append([]any{id}, scope.args()...)...).Scan(&phone)
		if err == pgx.ErrNoRows { // di luar cakupan = tidak ada
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
		if err != nil {
			dbErr(w, err, "")
			return
		}
		in.TelkomselNumber = keep(strings.TrimSpace(in.TelkomselNumber), phone, maskPhone(phone))
		storedPhone = phone
	}
	in.NISN, in.Name, in.Class, in.TelkomselNumber = strings.TrimSpace(in.NISN), strings.TrimSpace(in.Name), strings.TrimSpace(in.Class), strings.TrimSpace(in.TelkomselNumber)
	switch {
	case !nisnRe.MatchString(in.NISN):
		writeErr(w, http.StatusBadRequest, "NISN harus 10 angka")
	case in.Name == "" || len([]rune(in.Name)) > 100:
		writeErr(w, http.StatusBadRequest, "Isi nama (maks 100 karakter)")
	case in.Gender != "L" && in.Gender != "P":
		writeErr(w, http.StatusBadRequest, "Pilih jenis kelamin")
	case !map[string]bool{"SD": true, "SMP": true, "SMA": true, "SMK": true}[in.EducationLevel]:
		writeErr(w, http.StatusBadRequest, "Pilih jenjang SD, SMP, SMA, atau SMK")
	case len([]rune(in.Class)) > 20:
		writeErr(w, http.StatusBadRequest, "Kelas maks 20 karakter")
	case in.SchoolID == 0:
		writeErr(w, http.StatusBadRequest, "Pilih sekolah")
	case in.Status != "active" && in.Status != "inactive":
		writeErr(w, http.StatusBadRequest, "Status tidak valid")
	default:
		// jenjang menentukan kompetisi yang terlihat siswa, jadi harus sama dengan sekolahnya
		level, err := Level(r.Context(), h.db, in.SchoolID)
		switch {
		case err != nil:
			dbErr(w, err, "")
			return
		case level == "":
			writeErr(w, http.StatusBadRequest, "Sekolah tidak ditemukan. Muat ulang halaman lalu pilih lagi.")
			return
		case level != in.EducationLevel:
			writeErr(w, http.StatusBadRequest, "Jenjang siswa harus sama dengan jenjang sekolahnya ("+level+").")
			return
		}
		// guru dan admin Cluster tidak boleh mengisi/mengubah nomor: nomor harus dibuktikan siswa lewat OTP (rauf 2026-12-12)
		if p, ok := NormalizePhone(in.TelkomselNumber); (scope.SchoolID > 0 || scope.ClusterID > 0) && in.TelkomselNumber != "" && in.TelkomselNumber != storedPhone && !(ok && p == storedPhone) {
			writeErr(w, http.StatusForbidden, "Nomor WhatsApp diisi siswa sendiri lewat verifikasi saat masuk. Kosongkan kolom nomor.")
			return
		}
		// awalan Telkomsel/by.U diwajibkan untuk nomor baru; nomor lama yang tidak diubah tetap boleh disimpan
		// (kalau tidak, siswa bernomor lama tidak bisa lagi dinonaktifkan)
		// nomor boleh kosong (rauf 2026-12-06): siswa wajib verifikasi WhatsApp sendiri saat masuk
		if in.TelkomselNumber == "" {
			// tetap kosong
		} else if phone, ok := NormalizePhone(in.TelkomselNumber); ok {
			in.TelkomselNumber = phone
		} else {
			stored := storedPhone // kosong saat membuat baru
			if stored == "" || stored != in.TelkomselNumber && stored != phone {
				writeErr(w, http.StatusBadRequest, MsgPhone)
				return
			}
			in.TelkomselNumber = stored
		}
		// pesan ganda sengaja tidak menyebut milik siapa atau sekolah mana
		const dup = "NISN atau nomor Telkomsel sudah terdaftar. Periksa lagi; bila siswa pindah sekolah, minta admin memindahkannya."
		if creating {
			err = h.db.QueryRow(r.Context(), `INSERT INTO m_students (nisn, name, gender, education_level, class, id_school, telkomsel_number, status)
				VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),$8) RETURNING id_student`, in.NISN, in.Name, in.Gender, in.EducationLevel, in.Class, in.SchoolID, in.TelkomselNumber, in.Status).Scan(&id)
			if dbErr(w, err, dup) {
				return
			}
			platform.AuditNote(r.Context(), fmt.Sprintf("siswa=%d sekolah=%d status=%s", id, in.SchoolID, in.Status))
			writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
			return
		}
		tag, err := h.db.Exec(r.Context(), `UPDATE m_students SET nisn=$1, name=$2, gender=$3, education_level=$4, class=$5, id_school=$6, telkomsel_number=NULLIF($7,''), status=$8
			WHERE id_student=$9 AND `+filter("id_school", 10),
			append([]any{in.NISN, in.Name, in.Gender, in.EducationLevel, in.Class, in.SchoolID, in.TelkomselNumber, in.Status, id}, scope.args()...)...)
		if dbErr(w, err, dup) {
			return
		}
		if tag.RowsAffected() == 0 {
			writeErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
		platform.AuditNote(r.Context(), fmt.Sprintf("sekolah=%d status=%s", in.SchoolID, in.Status))
		writeJSON(w, http.StatusOK, map[string]int64{"id": id})
	}
}

// studentList: ?q= (nama / awalan NISN), school_id, cluster_id, level, status, page, size (maks 50). Nomor telepon tidak dikirim di daftar.
func (h *handler) studentList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 50 {
		size = 20
	}
	where, args, _ := h.studentFilter(r)

	var total int
	if err := h.db.QueryRow(r.Context(), "SELECT count(*) FROM m_students st "+where, args...).Scan(&total); err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT st.id_student, st.nisn, st.name, st.gender, st.education_level, st.class, st.id_school, sc.name, st.status, coalesce(st.telkomsel_number,'')
		FROM m_students st JOIN m_schools sc USING (id_school) `+where+` ORDER BY st.name, st.id_student LIMIT $13 OFFSET $14`,
		append(args, size, (page-1)*size)...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	items := []Student{}
	for rows.Next() {
		var s Student
		if rows.Scan(&s.ID, &s.NISN, &s.Name, &s.Gender, &s.EducationLevel, &s.Class, &s.SchoolID, &s.SchoolName, &s.Status, &s.TelkomselNumber) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		items = append(items, s)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "size": size})
}

// studentFilter: WHERE + argumen ($1-$12) untuk daftar dan ekspor siswa, sudah dibatasi cakupan akun.
func (h *handler) studentFilter(r *http.Request) (string, []any, Scope) {
	q := r.URL.Query()
	schoolID, _ := strconv.ParseInt(q.Get("school_id"), 10, 64)
	scope := h.scope(r)
	if scope.SchoolID > 0 {
		schoolID = 0 // guru: saringan sekolah dari URL diabaikan, cakupan yang menentukan
	}
	clusterID, _ := strconv.ParseInt(q.Get("cluster_id"), 10, 64)
	where := `WHERE ($1='' OR st.name ILIKE '%'||$1||'%' OR st.nisn LIKE $1||'%') AND ($2=0 OR st.id_school=$2)
		AND ($3='' OR st.education_level=$3) AND ($4='' OR st.status=$4) AND ` + filter("st.id_school", 5) + ` AND ` + filter("st.id_school", 9)
	args := append([]any{strings.TrimSpace(q.Get("q")), schoolID, q.Get("level"), q.Get("status")}, scope.args()...)
	// saringan cluster hanya mempersempit: di-AND-kan dengan cakupan akun di atas
	args = append(args, Scope{All: clusterID == 0, ClusterID: clusterID}.args()...)
	return where, args, scope
}

// csvSel: sel CSV aman untuk Excel. Awalan = + - @ (tab/CR) dinetralkan agar tidak dibaca sebagai rumus.
func csvSel(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// studentExport: semua siswa hasil saringan yang sama dengan daftar, sebagai CSV (titik koma, BOM) yang langsung terbuka di Excel.
// Admin pusat/superdev: semua; Branch, Cluster, guru: hanya cakupannya (rauf 2026-12-09, dibuka ke Cluster dan guru 2026-12-11). NISN/nomor ditulis ="..." supaya angka 0 di depan tidak hilang.
// shortcut: CSV, bukan .xlsx asli (tanpa dependensi baru); ganti ke excelize bila perlu format/lebar kolom.
func (h *handler) studentExport(w http.ResponseWriter, r *http.Request) {
	where, args, scope := h.studentFilter(r)
	if !scope.All && scope.BranchID == 0 && scope.ClusterID == 0 && scope.SchoolID == 0 {
		writeErr(w, http.StatusForbidden, "tidak punya akses")
		return
	}
	rows, err := h.db.Query(r.Context(), `SELECT st.nisn, st.name, st.gender, st.education_level, st.class, sc.name, st.status, coalesce(st.telkomsel_number,'')
		FROM m_students st JOIN m_schools sc USING (id_school) `+where+` ORDER BY sc.name, st.name, st.id_student`, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteString("\ufeffNISN;Nama;Jenis kelamin;Jenjang;Kelas;Sekolah;Status;Nomor HP\r\n")
	n := 0
	for rows.Next() {
		var nisn, name, gender, level, class, school, status, phone string
		if rows.Scan(&nisn, &name, &gender, &level, &class, &school, &status, &phone) != nil {
			writeErr(w, http.StatusInternalServerError, "gagal")
			return
		}
		for i, v := range []string{`="` + nisn + `"`, csvSel(name), csvSel(gender), csvSel(level), csvSel(class), csvSel(school), csvSel(status), `="` + phone + `"`} {
			if i > 0 {
				b.WriteByte(';')
			}
			b.WriteString(`"` + strings.ReplaceAll(v, `"`, `""`) + `"`)
		}
		b.WriteString("\r\n")
		n++
	}
	if rows.Err() != nil {
		writeErr(w, http.StatusInternalServerError, "gagal")
		return
	}
	platform.AuditNote(r.Context(), fmt.Sprintf("ekspor siswa baris=%d", n))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="data-siswa.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(b.String()))
}

// StudentBrief: nama, kelas, sekolah satu siswa (untuk menggabungkan hasil kompetisi di cmd/server).
type StudentBrief struct {
	Name, Class, SchoolName string
	SchoolID                int64
}

// Level: jenjang satu sekolah ("" bila tidak ada); dipakai modul lain tanpa membaca tabel sekolah langsung.
func Level(ctx context.Context, db *pgxpool.Pool, id int64) (string, error) {
	var level string
	err := db.QueryRow(ctx, `SELECT education_level FROM m_schools WHERE id_school=$1`, id).Scan(&level)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return level, err
}

// Summary: nama, jenjang, dan siswa satu sekolah (untuk beranda guru; modul lain menerima id siswa, bukan membaca tabelnya).
type Summary struct {
	Name           string  `json:"name"`
	EducationLevel string  `json:"education_level"`
	Students       int     `json:"students"`
	ActiveStudents int     `json:"active_students"`
	StudentIDs     []int64 `json:"-"`
}

func SchoolSummary(ctx context.Context, db *pgxpool.Pool, id int64) (Summary, error) {
	var s Summary
	err := db.QueryRow(ctx, `SELECT sc.name, sc.education_level, count(st.id_student), count(st.id_student) FILTER (WHERE st.status='active'),
		coalesce(array_agg(st.id_student) FILTER (WHERE st.id_student IS NOT NULL), '{}')
		FROM m_schools sc LEFT JOIN m_students st USING (id_school) WHERE sc.id_school=$1 GROUP BY sc.id_school`, id).
		Scan(&s.Name, &s.EducationLevel, &s.Students, &s.ActiveStudents, &s.StudentIDs)
	return s, err
}

// Briefs membaca banyak siswa sekaligus; id yang tidak ada tidak muncul di hasil.
// Schoolmates: id semua siswa satu sekolah (untuk peringkat di dalam sekolah).
func Schoolmates(ctx context.Context, db *pgxpool.Pool, schoolID int64) ([]int64, error) {
	rows, err := db.Query(ctx, `SELECT id_student FROM m_students WHERE id_school=$1`, schoolID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func Briefs(ctx context.Context, db *pgxpool.Pool, ids []int64) (map[int64]StudentBrief, error) {
	rows, err := db.Query(ctx, `SELECT st.id_student, st.name, st.class, sc.name, st.id_school FROM m_students st JOIN m_schools sc USING (id_school) WHERE st.id_student = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]StudentBrief{}
	for rows.Next() {
		var id int64
		var b StudentBrief
		if err := rows.Scan(&id, &b.Name, &b.Class, &b.SchoolName, &b.SchoolID); err != nil {
			return nil, err
		}
		out[id] = b
	}
	return out, rows.Err()
}
