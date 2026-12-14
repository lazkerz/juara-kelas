package competition

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ledongthuc/pdf"
)

const (
	maxPDFBytes = 10 << 20
	maxPDFPages = 40
)

// ExtractLines membaca PDF teks (bukan hasil scan) menjadi baris-baris, atas ke bawah per halaman.
// Pangkat/indeks dipulihkan dari ukuran huruf yang lebih kecil dan posisi naik/turun: x^2, x_1, 2^{n+1}.
// Parser PDF adalah permukaan serangan: ukuran, jumlah halaman, panik, dan waktu dibatasi.
func ExtractLines(data []byte) ([]string, error) { return extractLines(data, 20) }

// extractLines: minChars = teks paling sedikit supaya tidak dianggap hasil scan (berkas kunci boleh sangat pendek).
func extractLines(data []byte, minChars int) ([]string, error) {
	if len(data) > maxPDFBytes {
		return nil, errors.New("Ukuran PDF maksimal 10 MB")
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, errors.New("Berkas bukan PDF")
	}
	type result struct {
		lines []string
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- result{nil, fmt.Errorf("PDF tidak bisa dibaca")}
			}
		}()
		l, e := extract(data, minChars)
		ch <- result{l, e}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	select {
	case r := <-ch:
		return r.lines, r.err
	case <-ctx.Done():
		return nil, errors.New("PDF terlalu lama dibaca")
	}
}

type run struct {
	s      string
	x, y   float64
	w, fs  float64
	script byte    // 0 = teks biasa, '^' pangkat, '_' indeks
	kx     float64 // posisi untuk mengurutkan dalam satu baris
}

func extract(data []byte, minChars int) ([]string, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("PDF tidak bisa dibaca (terenkripsi atau rusak)")
	}
	if r.NumPage() > maxPDFPages {
		return nil, fmt.Errorf("PDF maksimal %d halaman", maxPDFPages)
	}
	var out []string
	for pn := 1; pn <= r.NumPage(); pn++ {
		var runs []run
		for _, t := range r.Page(pn).Content().Text {
			runs = append(runs, run{s: t.S, x: t.X, y: t.Y, w: t.W, fs: t.FontSize})
		}
		out = append(out, pageLines(runs)...)
	}
	if len(strings.TrimSpace(strings.Join(out, ""))) < minChars {
		return nil, errors.New("PDF tidak berisi teks (mungkin hasil scan). Gunakan PDF teks atau tulis soal sendiri")
	}
	return out, nil
}

// pageLines: tandai huruf kecil yang menempel pada huruf biasa sebagai pangkat/indeks, kelompokkan per baris, urut kiri-kanan.
func pageLines(runs []run) []string {
	// "\n" semu disisipkan pustaka di tiap sambungan potongan teks; dibiarkan, "201" terbaca "2 01"
	runs = slices.DeleteFunc(runs, func(r run) bool { return r.s == "\n" })
	// Font tertentu (mis. dari Word untuk tanda kutip dan "…") dilaporkan berlebar 0: seluruh potongannya menumpuk di satu
	// posisi dan teracak bila diurutkan per huruf. Potongan begitu memakai posisi huruf pertamanya, urutan aliran dipertahankan.
	for i := range runs {
		runs[i].kx = runs[i].x
		if i > 0 && runs[i].w == 0 && runs[i-1].w == 0 && math.Abs(runs[i].y-runs[i-1].y) < 2 {
			runs[i].kx = runs[i-1].kx
		}
	}
	var base *run
	for i := range runs {
		r := &runs[i]
		if base != nil && r.fs <= base.fs*0.88 && r.s != " " {
			if dy := r.y - base.y; dy > 1 && dy < 8 {
				r.script = '^'
			} else if dy < -1 && dy > -8 {
				r.script = '_'
			}
		}
		if r.script != 0 {
			r.y = base.y // ikut baris induknya
		} else {
			base = r
		}
	}
	// kelompokkan per baris (toleransi 2 pt), atas ke bawah; urutan aliran dipertahankan untuk y yang sama
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].y > runs[j].y })
	var lines []string
	var rows []rowBox
	for i := 0; i < len(runs); {
		j := i
		for j < len(runs) && runs[i].y-runs[j].y < 2 && runs[i].y-runs[j].y > -2 {
			j++
		}
		row := runs[i:j]
		sort.SliceStable(row, func(a, b int) bool { return row[a].kx+0.5 < row[b].kx })
		if s := joinRow(row); s != "" {
			lines, rows = append(lines, s), append(rows, boxOf(row))
		}
		i = j
	}
	return markBreaks(joinTables(lines, rows))
}

// rowMark mengawali satu pernyataan utuh dari tabel Benar/Salah (karakter kontrol: tidak dipangkas TrimSpace).
const rowMark = "\x1e"

var (
	reTableHead = regexp.MustCompile(`(?i)^No\.?\s+Pernyataan\s+Benar\s+Salah$`)
	reTableNo   = regexp.MustCompile(`^(\d)(?:\s+|$)`)
	reBoxes     = regexp.MustCompile(`[\x{2610}-\x{2612}\x{25A1}\x{25A2}\x{F06F}\x{F0A8}]`)
)

// joinTables menyatukan tiap baris tabel "No | Pernyataan | Benar | Salah" menjadi satu baris bertanda rowMark. Teks sel yang
// lebih dari satu baris berada di atas dan di bawah nomornya (nomor rata tengah), jadi tiap potongan ikut nomor terdekat.
func joinTables(lines []string, rows []rowBox) ([]string, []rowBox) {
	var outL []string
	var outR []rowBox
	for i := 0; i < len(lines); i++ {
		if !reTableHead.MatchString(lines[i]) {
			outL, outR = append(outL, lines[i]), append(outR, rows[i])
			continue
		}
		noX := rows[i].x
		var nums []int // indeks baris yang memuat nomor 1, 2, 3, ...
		end := i + 1
		for ; end < len(lines) && rows[end].x >= noX-3; end++ {
			inNo := rows[end].x < noX+15 // kolom "No"; selain itu harus di kolom pernyataan atau kotak
			if m := reTableNo.FindStringSubmatch(lines[end]); inNo && m != nil && m[1] == strconv.Itoa(len(nums)+1) {
				nums = append(nums, end)
			} else if inNo {
				break
			}
		}
		if len(nums) == 0 {
			outL, outR = append(outL, lines[i]), append(outR, rows[i])
			continue
		}
		cells := make([][]string, len(nums))
		j := i + 1
		for ; j < end; j++ {
			near := 0
			for k := range nums {
				if math.Abs(rows[nums[k]].y-rows[j].y) < math.Abs(rows[nums[near]].y-rows[j].y) {
					near = k
				}
			}
			if math.Abs(rows[nums[near]].y-rows[j].y) > rows[j].fs*2.2 { // terlalu jauh: sudah di luar tabel
				break
			}
			s := lines[j]
			if j == nums[near] {
				s = reTableNo.ReplaceAllString(s, "")
			}
			cells[near] = append(cells[near], strings.Fields(reBoxes.ReplaceAllString(s, ""))...)
		}
		for k, c := range cells {
			box := rows[nums[k]]
			box.end = math.Inf(1)
			outL, outR = append(outL, rowMark+strings.Join(c, " ")), append(outR, box)
		}
		i = j - 1
	}
	return outL, outR
}

// rowBox: letak satu baris di halaman, untuk membedakan ganti baris sungguhan dari lipatan teks.
type rowBox struct{ x, end, y, fs, word float64 } // word = lebar kata pertama

func boxOf(row []run) rowBox {
	b := rowBox{x: math.MaxFloat64, y: row[0].y}
	started, wordDone := false, false
	unknownEnd := false
	for _, r := range row {
		if strings.TrimSpace(r.s) == "" {
			wordDone = started
			continue
		}
		started = true
		unknownEnd = unknownEnd || r.w == 0
		b.x, b.end, b.fs = min(b.x, r.x), max(b.end, r.x+r.w), max(b.fs, r.fs)
		if !wordDone {
			b.word = max(b.word, r.x+r.w-b.x)
		}
	}
	if unknownEnd { // huruf berlebar 0: ujung baris tak diketahui, jangan dianggap baris pendek
		b.end = math.Inf(1)
	}
	return b
}

// markBreaks mengawali baris dengan "\t" (baris/paragraf baru) atau "\t\t" (didahului jarak kosong, mis. antarbait).
// Ganti baris sungguhan: kata pertamanya masih muat di baris sebelumnya, atau menjorok seperti awal paragraf.
func markBreaks(lines []string, rows []rowBox) []string {
	left, right := math.MaxFloat64, 0.0
	for _, r := range rows {
		left = min(left, r.x)
		if !math.IsInf(r.end, 1) {
			right = max(right, r.end)
		}
	}
	out := slices.Clone(lines)
	for i, r := range rows {
		first := []rune(lines[i])[0]
		// lanjutan butir bernomor juga menjorok, tetapi diawali huruf kecil
		indent := r.x-left > r.fs*2 && (unicode.IsUpper(first) || first == '“') &&
			i+1 < len(rows) && rows[i+1].x-left < r.fs*0.5
		switch {
		case i > 0 && rows[i-1].y-r.y > r.fs*1.8:
			out[i] = "\t\t" + lines[i]
		case indent || i > 0 && rows[i-1].end+r.fs*0.25+r.word < right-1:
			out[i] = "\t" + lines[i]
		}
	}
	return out
}

func joinRow(row []run) string {
	var b strings.Builder
	var prevEnd float64
	for i := 0; i < len(row); {
		r := row[i]
		if r.script != 0 { // gabungkan pangkat/indeks beruntun yang sejenis
			k, txt := i, ""
			for k < len(row) && row[k].script == r.script {
				txt += row[k].s
				k++
			}
			b.WriteByte(r.script)
			if len([]rune(txt)) == 1 && isAlnum(txt) {
				b.WriteString(txt)
			} else {
				b.WriteString("{" + txt + "}")
			}
			prevEnd = row[k-1].x + row[k-1].w
			i = k
			continue
		}
		if i > 0 && r.s != " " && row[i-1].w > 0 && r.x-prevEnd > r.fs*0.25 && // lebar 0 = ujungnya tak diketahui, jangan menebak spasi
			!strings.HasSuffix(b.String(), " ") {
			b.WriteByte(' ')
		}
		b.WriteString(r.s)
		prevEnd = r.x + r.w
		i++
	}
	// U+FFFD = glyph tanpa padanan teks (sisa font di atas), bukan isi soal
	return strings.Join(strings.Fields(strings.ReplaceAll(b.String(), "\uFFFD", "")), " ")
}

func isAlnum(s string) bool {
	c := s[0]
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
