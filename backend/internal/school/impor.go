package school

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
)

const (
	maxImportRows  = 1000
	maxImportBytes = 1 << 19
	// Excel membuang angka 0 di depan bila kolomnya dianggap angka.
	hintNol = " (Excel sering membuang angka 0 di depan: format kolom sebagai Teks)"
)

var importColumns = []string{"nisn", "nama", "jenis_kelamin", "kelas"} // nomor_telkomsel boleh tidak ada atau kosong

type importRow struct {
	line                                       int
	nisn, name, gender, class, phone, password string
}

// parseStudentCSV memeriksa seluruh berkas dan mengumpulkan SEMUA kesalahan per baris. Pemisah dikenali dari baris judul
// (Excel berbahasa Indonesia memakai ';'). Baris kosong dilewati.
func parseStudentCSV(text string) (rows []importRow, problems []string) {
	text = strings.TrimPrefix(text, "\ufeff")
	head, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	for _, sep := range []rune{';', '\t', '|', ','} {
		if strings.ContainsRune(head, sep) {
			r.Comma = sep
			break
		}
	}
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, []string{"Berkas kosong atau tidak terbaca"}
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, c := range importColumns {
		if _, ok := col[c]; !ok {
			return nil, []string{"Baris judul harus memuat kolom: " + strings.Join(importColumns, ", ")}
		}
	}
	seenNISN, seenPhone := map[string]int{}, map[string]int{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, append(problems, "Berkas CSV rusak: periksa tanda kutip")
		}
		line, _ := r.FieldPos(0)
		get := func(c string) string {
			if i, ok := col[c]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		if len(rows) == maxImportRows {
			return nil, []string{fmt.Sprintf("Maksimal %d siswa per berkas: pecah menjadi beberapa berkas", maxImportRows)}
		}
		row := importRow{line: line, nisn: get("nisn"), name: get("nama"), class: get("kelas"), phone: get("nomor_telkomsel"), password: get("password_sementara")}
		switch strings.ToUpper(get("jenis_kelamin")) {
		case "L", "LAKI-LAKI":
			row.gender = "L"
		case "P", "PEREMPUAN":
			row.gender = "P"
		}
		bad := func(msg string) { problems = append(problems, fmt.Sprintf("Baris %d: %s", line, msg)) }
		if !nisnRe.MatchString(row.nisn) {
			bad("NISN harus 10 angka" + hintNol)
		}
		if row.name == "" || len([]rune(row.name)) > 100 {
			bad("nama wajib diisi (maks 100 karakter)")
		}
		if row.gender == "" {
			bad("jenis_kelamin harus L atau P")
		}
		if len([]rune(row.class)) > 20 {
			bad("kelas maks 20 karakter")
		}
		if row.phone != "" { // nomor harus dibuktikan siswa sendiri lewat verifikasi WhatsApp (rauf 2026-12-12)
			bad("nomor_telkomsel harus dikosongkan: unduh templat baru (tanpa kolom nomor), siswa verifikasi WhatsApp sendiri saat masuk")
		}
		if len([]rune(row.password)) > 128 {
			bad("password_sementara maks 128 karakter")
		}
		if first, ok := seenNISN[row.nisn]; ok && row.nisn != "" {
			bad(fmt.Sprintf("NISN sama dengan baris %d", first))
		}
		if first, ok := seenPhone[row.phone]; ok && row.phone != "" {
			bad(fmt.Sprintf("nomor_telkomsel sama dengan baris %d", first))
		}
		seenNISN[row.nisn], seenPhone[row.phone] = line, line
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		problems = append(problems, "Tidak ada baris siswa di bawah judul")
	}
	return rows, problems
}

// studentImport: POST /siswa/impor {school_id, csv}. Satu berkas = satu sekolah (guru: sekolahnya sendiri).
// Semua atau tidak sama sekali: bila ada satu kesalahan, tidak ada yang disimpan dan balasannya {imported:0, errors:[...]}.
func (h *handler) studentImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SchoolID int64  `json:"school_id"`
		CSV      string `json:"csv"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		writeErr(w, http.StatusBadRequest, "Berkas terlalu besar atau tidak terbaca (maks 500 KB)")
		return
	}
	ctx := r.Context()
	level, err := Level(ctx, h.db, in.SchoolID)
	if err != nil {
		dbErr(w, err, "")
		return
	}
	if level == "" {
		writeErr(w, http.StatusBadRequest, "Pilih sekolah")
		return
	}
	if h.outside(w, r, in.SchoolID) { // admin Branch hanya sekolah di wilayahnya
		return
	}
	rows, problems := parseStudentCSV(in.CSV)
	report := func() { writeJSON(w, http.StatusOK, map[string]any{"imported": 0, "errors": problems}) }
	if len(problems) > 0 {
		report()
		return
	}
	nisns, phones := make([]string, len(rows)), make([]string, len(rows))
	for i, x := range rows {
		nisns[i], phones[i] = x.nisn, x.phone
	}
	// yang sudah terdaftar dilaporkan tanpa menyebut milik siapa atau sekolah mana
	found, err := h.db.Query(ctx, `SELECT id_student, id_school, nisn, coalesce(telkomsel_number,'') FROM m_students WHERE nisn = ANY($1) OR telkomsel_number = ANY($2)`, nisns, phones)
	if err != nil {
		dbErr(w, err, "")
		return
	}
	usedNISN, usedPhone := map[string]bool{}, map[string]bool{}
	sameSchool, ids := map[string]int64{}, []int64{} // siswa sekolah ini yang NISN-nya ada di berkas
	var id, sid int64
	var a, b string
	if _, err := pgx.ForEachRow(found, []any{&id, &sid, &a, &b}, func() error {
		usedNISN[a], usedPhone[b] = true, true
		if sid == in.SchoolID {
			sameSchool[a] = id
			ids = append(ids, id)
		}
		return nil
	}); err != nil {
		dbErr(w, err, "")
		return
	}
	// siswa sekolah ini yang sudah aktif sendiri (WA terverifikasi) dilewati, bukan kesalahan
	active := map[int64]bool{}
	if h.activated != nil && len(ids) > 0 {
		if active, err = h.activated(ctx, ids); err != nil {
			dbErr(w, err, "")
			return
		}
	}
	baru := rows[:0:0]
	for _, x := range rows {
		if id, ok := sameSchool[x.nisn]; ok && active[id] {
			continue
		}
		baru = append(baru, x)
	}
	skipped := len(rows) - len(baru)
	rows = baru
	for _, x := range rows {
		if usedNISN[x.nisn] {
			problems = append(problems, fmt.Sprintf("Baris %d: NISN sudah terdaftar", x.line))
		}
		if x.phone != "" && usedPhone[x.phone] {
			problems = append(problems, fmt.Sprintf("Baris %d: nomor_telkomsel sudah terdaftar", x.line))
		}
	}
	if len(problems) > 0 {
		report()
		return
	}
	// CopyFrom adalah satu perintah: gagal satu baris berarti tidak ada yang masuk.
	n, err := h.db.CopyFrom(ctx, pgx.Identifier{"m_students"},
		[]string{"nisn", "name", "gender", "education_level", "class", "id_school", "telkomsel_number", "status"},
		pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
			x := rows[i]
			var phone any // kosong = NULL
			if x.phone != "" {
				phone = x.phone
			}
			return []any{x.nisn, x.name, x.gender, level, x.class, in.SchoolID, phone, "active"}, nil
		}))
	if dbErr(w, err, "Ada NISN atau nomor yang baru saja didaftarkan. Unggah ulang berkasnya.") {
		return
	}
	platform.AuditNote(ctx, fmt.Sprintf("impor sekolah=%d jumlah=%d", in.SchoolID, n))
	errs := []string{}
	if err := h.importPasswords(r, rows); err != nil {
		errs = append(errs, "Siswa tersimpan, tetapi password sementara gagal dipasang. Buatkan lewat tombol password sementara di daftar siswa.")
	}
	writeJSON(w, http.StatusCreated, map[string]any{"imported": n, "skipped": skipped, "errors": errs})
}

// importPasswords memasang password_sementara baris yang mengisinya pada siswa yang baru saja disimpan.
func (h *handler) importPasswords(r *http.Request, rows []importRow) error {
	byNISN, nisns := map[string]string{}, []string{}
	for _, x := range rows {
		if x.password != "" {
			byNISN[x.nisn] = x.password
			nisns = append(nisns, x.nisn)
		}
	}
	if len(nisns) == 0 || h.setPasswords == nil {
		return nil
	}
	found, err := h.db.Query(r.Context(), `SELECT id_student, nisn FROM m_students WHERE nisn = ANY($1)`, nisns)
	if err != nil {
		return err
	}
	pw := map[int64]string{}
	var id int64
	var nisn string
	if _, err := pgx.ForEachRow(found, []any{&id, &nisn}, func() error { pw[id] = byNISN[nisn]; return nil }); err != nil {
		return err
	}
	return h.setPasswords(r, pw)
}
