package school

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/lazkerz/juara-kelas/backend/internal/platform"
	"github.com/jackc/pgx/v5"
)

const (
	maxSchoolRows        = 5000
	maxSchoolImportBytes = 1 << 20
)

var schoolLevels = map[string]bool{"SD": true, "SMP": true, "SMA": true, "SMK": true}

// Kolom wajib; status dan alamat boleh tidak ada. Judul tidak peka huruf besar dan spasi ("Nama Sekolah" = nama_sekolah).
var schoolColumns = []string{"npsn", "nama_sekolah", "jenjang", "kota"}

type schoolRow struct {
	line                                  int
	npsn, name, level, ownership, address string
	city                                  int64
}

// parseSchoolCSV memeriksa seluruh berkas dan mengumpulkan SEMUA kesalahan per baris. Pemisah dikenali dari baris judul (Excel berbahasa Indonesia
// memakai ';'). Baris kosong dan baris berawalan # (catatan di template) dilewati. cities: nama kota (huruf kecil) -> id.
func parseSchoolCSV(text string, cities map[string][]int64) (rows []schoolRow, problems []string) {
	text = strings.TrimPrefix(text, "\ufeff")
	head := ""
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			head = t
			break
		}
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comment = '#'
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
		col[strings.ReplaceAll(strings.ToLower(strings.TrimSpace(h)), " ", "_")] = i
	}
	for _, c := range schoolColumns {
		if _, ok := col[c]; !ok {
			return nil, []string{"Baris judul harus memuat kolom: " + strings.Join(schoolColumns, ", ") + " (status dan alamat boleh ada, boleh tidak). Unduh template untuk contoh."}
		}
	}
	seen := map[string]int{}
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
		if len(rows) == maxSchoolRows {
			return nil, []string{fmt.Sprintf("Maksimal %d sekolah per berkas: pecah menjadi beberapa berkas", maxSchoolRows)}
		}
		row := schoolRow{line: line, npsn: get("npsn"), name: get("nama_sekolah"), level: strings.ToUpper(get("jenjang")), address: get("alamat")}
		bad := func(msg string) { problems = append(problems, fmt.Sprintf("Baris %d: %s", line, msg)) }
		if !npsnRe.MatchString(row.npsn) {
			bad("NPSN harus 8 angka" + hintNol)
		}
		if row.name == "" || len([]rune(row.name)) > 150 {
			bad("nama_sekolah wajib diisi (maks 150 karakter)")
		}
		if !schoolLevels[row.level] {
			bad("jenjang harus SD, SMP, SMA, atau SMK")
		}
		switch strings.ToLower(get("status")) {
		case "":
		case "negeri":
			row.ownership = "Negeri"
		case "swasta":
			row.ownership = "Swasta"
		default:
			bad("status harus Negeri atau Swasta (boleh kosong)")
		}
		if len([]rune(row.address)) > 300 {
			bad("alamat maks 300 karakter")
		}
		switch ids := cities[strings.ToLower(get("kota"))]; {
		case get("kota") == "":
			bad("kota wajib diisi")
		case len(ids) == 0:
			bad(fmt.Sprintf("kota %q tidak ada. Tulis persis seperti di menu Wilayah (lihat daftar di template)", get("kota")))
		case len(ids) > 1:
			bad(fmt.Sprintf("kota %q ada di lebih dari satu cluster; ubah salah satu namanya di menu Wilayah", get("kota")))
		default:
			row.city = ids[0]
		}
		if first, ok := seen[row.npsn]; ok && row.npsn != "" {
			bad(fmt.Sprintf("NPSN sama dengan baris %d", first))
		}
		seen[row.npsn] = line
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		problems = append(problems, "Tidak ada baris sekolah di bawah judul")
	}
	return rows, problems
}

// cityNames: nama kota (huruf kecil) -> id; nama yang sama di beberapa cluster mengumpulkan semua id-nya (dilaporkan ambigu).
func (h *handler) cityNames(r *http.Request) (map[string][]int64, error) {
	rows, err := h.db.Query(r.Context(), `SELECT id_city, name FROM m_cities`)
	if err != nil {
		return nil, err
	}
	out := map[string][]int64{}
	var id int64
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		k := strings.ToLower(strings.TrimSpace(name))
		out[k] = append(out[k], id)
		return nil
	})
	return out, err
}

// schoolImport: POST /sekolah/impor {csv}. Hanya admin pusat dan superdev. Semua atau tidak sama sekali: satu kesalahan = tidak ada yang disimpan.
// NPSN yang sudah ada dilewati (tidak ditimpa), jadi berkas yang sama aman diunggah ulang.
func (h *handler) schoolImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CSV string `json:"csv"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSchoolImportBytes)
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		writeErr(w, http.StatusBadRequest, "Berkas terlalu besar atau tidak terbaca (maks 1 MB)")
		return
	}
	cities, err := h.cityNames(r)
	if dbErr(w, err, "") {
		return
	}
	rows, problems := parseSchoolCSV(in.CSV, cities)
	if len(problems) > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"imported": 0, "skipped": 0, "errors": problems})
		return
	}
	ctx := r.Context()
	tx, err := h.db.Begin(ctx)
	if dbErr(w, err, "") {
		return
	}
	defer tx.Rollback(ctx)
	var imported int64
	for _, x := range rows {
		tag, err := tx.Exec(ctx, `INSERT INTO m_schools (npsn, name, education_level, ownership, id_city, address) VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (npsn) DO NOTHING`,
			x.npsn, x.name, x.level, x.ownership, x.city, x.address)
		if dbErr(w, err, "") {
			return
		}
		imported += tag.RowsAffected()
	}
	if dbErr(w, tx.Commit(ctx), "") {
		return
	}
	skipped := int64(len(rows)) - imported
	platform.AuditNote(ctx, fmt.Sprintf("impor sekolah jumlah=%d dilewati=%d", imported, skipped))
	status := http.StatusCreated
	if imported == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"imported": imported, "skipped": skipped, "errors": []string{}})
}

// schoolTemplate: GET /sekolah/template. Judul kolom, petunjuk (baris # diabaikan saat impor), dan daftar nama kota yang sah.
func (h *handler) schoolTemplate(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `SELECT DISTINCT name FROM m_cities ORDER BY name`)
	if dbErr(w, err, "") {
		return
	}
	var names []string
	var n string
	if _, err := pgx.ForEachRow(rows, []any{&n}, func() error { names = append(names, n); return nil }); dbErr(w, err, "") {
		return
	}
	sort.Strings(names)
	contohKota := "<nama kota>"
	if len(names) > 0 {
		contohKota = names[0]
	}
	var b strings.Builder
	b.WriteString("\ufeffnpsn;nama_sekolah;jenjang;status;kota;alamat\r\n")
	for _, l := range []string{
		"Baris berawalan # diabaikan saat impor. Hapus baris contoh sebelum mengunggah.",
		"contoh: 10000001;SDN 01 Contoh;SD;Negeri;" + contohKota + ";Jl. Contoh No. 1",
		"jenjang: SD, SMP, SMA, atau SMK. status: Negeri atau Swasta (boleh kosong). alamat boleh kosong.",
		"NPSN yang sudah ada dilewati (tidak ditimpa). Di Excel, format kolom npsn sebagai Teks agar angka 0 di depan tidak hilang, lalu Simpan sebagai CSV UTF-8.",
		"kota harus persis salah satu dari daftar berikut (sesuai menu Wilayah):",
	} {
		b.WriteString("# " + l + "\r\n")
	}
	line := "#"
	for _, name := range names {
		if len(line)+len(name)+3 > 110 {
			b.WriteString(line + "\r\n")
			line = "#"
		}
		line += " " + name + " |"
	}
	if line != "#" {
		b.WriteString(strings.TrimSuffix(line, " |") + "\r\n")
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="template-sekolah.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(b.String()))
}
