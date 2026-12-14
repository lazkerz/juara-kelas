package competition

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Hasil baca PDF soal. Semua berstatus "draf": manusia wajib memeriksa sebelum diterbitkan.

type DraftOption struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

type DraftQuestion struct {
	No          int           `json:"no"`
	Passage     int           `json:"passage"` // 1-based indeks ke Parsed.Passages; 0 = tanpa bacaan
	Text        string        `json:"text"`
	Options     []DraftOption `json:"options"`
	Correct     string        `json:"correct"` // satu huruf, atau 2-3 huruf untuk PG kompleks ("AB")
	Type        string        `json:"type"`    // single | multi | statements (pilihan = pernyataan, Correct = yang Benar, boleh kosong)
	Explanation string        `json:"explanation"`
	Flags       []string      `json:"flags"`
}

type DraftPassage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Nos   []int  `json:"nos"`
}

type Parsed struct {
	Subject   string          `json:"subject"` // tebakan dari judul ("LATIHAN SOAL <MAPEL>")
	Passages  []DraftPassage  `json:"passages"`
	Questions []DraftQuestion `json:"questions"`
	Warnings  []string        `json:"warnings"`
}

// Penanda "perlu dicek". "rumus" hanya info (ada pangkat/indeks hasil tebakan), tidak dihitung sebagai masalah.
const (
	FlagFewOptions = "opsi_kurang"
	FlagNoKey      = "tanpa_kunci"
	FlagBadKey     = "kunci_tidak_cocok"
	FlagEmpty      = "soal_kosong"
	FlagFormula    = "rumus"
	FlagImage      = "perlu_gambar" // soal menyebut gambar/grafik/tabel; PDF hanya terbaca teksnya, jadi Admin menambah gambar manual
)

var (
	reFooter   = regexp.MustCompile(`^.{0,60}·.*Halaman\s+\d+$`)
	reTitle    = regexp.MustCompile(`(?i)^LATIHAN SOAL\s+(.+)$`)
	reKey      = regexp.MustCompile(`(?i)^KUNCI JAWABAN`)
	reExplain  = regexp.MustCompile(`(?i)^Pembahasan`)
	rePassage  = regexp.MustCompile(`(?i)^((?:Teks\s*\d*|Paragraf|Puisi|Bacaan|Wacana|Cerita|Dialog|Gambar|Tabel|Grafik)[^(]*)\(untuk soal nomor\s+([^)]*)\)`)
	reQuestion = regexp.MustCompile(`^(\d{1,3})\s?[.)]\s+(.+)$` /* spasi sebelum titik: nomor tebal dari Word */)
	reOption   = regexp.MustCompile(`^([a-dA-D])\s?[.)]\s+(.*)$`)
	// judul bacaan gaya TKA: "Cermatilah ... berikut!" berlaku untuk soal sesudahnya sampai judul bacaan berikutnya
	reHeading = regexp.MustCompile(`(?i)^(?:Cermatilah|Bacalah|Perhatikan)\b.*!$`)
	// judul bagian: bukan isi soal maupun bacaan
	reSection = regexp.MustCompile(`(?i)^(?:Pilihan\s+Ganda\b|Pilihlah\s+salah\s+satu\s+jawaban\b)`)
	// kotak centang di depan pilihan = PG kompleks (boleh lebih dari satu jawaban)
	reCheckbox = regexp.MustCompile(`^[\x{2610}-\x{2612}\x{25A1}\x{25A2}\x{F06F}\x{F0A8}]\s*`)
	// kunci berisi lebih dari satu huruf: "19. A, B" (PG kompleks) atau "25. B, S, S, B" (Benar/Salah per pernyataan)
	reKeyMulti = regexp.MustCompile(`(\d{1,3})\s*[.)]\s*[A-Da-dSs](?:\s*(?:[,;/&+]|dan\b)\s*[A-Da-dSs]\b)+`)
	reKeySplit = regexp.MustCompile(`(?i)\s*(?:[,;/&+]|\bdan\b)\s*|\s+`)
	// baris tabel kunci tanpa titik: "1 B", "4 A, C,"; atau Benar/Salah "5 1-Benar; 2-Salah"
	reKeyRow   = regexp.MustCompile(`^(\d{1,3})\s+((?:[A-D]\b[\s,;]*)+)$`)
	reKeyRowBS = regexp.MustCompile(`(?i)^(\d{1,3})\s*[.)]?\s+(\d\s*[-.:=]\s*(?:Benar|Salah)\b.*)$`)
	reBSItem   = regexp.MustCompile(`(?i)(\d)\s*[-.:=]\s*(Benar|Salah)\b`)
	// jawaban ditandai langsung pada pilihan: "*B.", kotak tercentang, atau tanda centang
	reMark       = regexp.MustCompile(`^[*\x{2611}\x{2612}\x{25A0}\x{2713}\x{2714}]\s*`)
	reKeyHeading = regexp.MustCompile(`(?i)kunci\s+jawaban\s*:?`)
	reKeyPair    = regexp.MustCompile(`(\d{1,3})\s*[.)]\s*([A-Da-d])\b`)
	reRange      = regexp.MustCompile(`^(\d+)\s*[–—-]\s*(\d+)$`)
	reSplitNos   = regexp.MustCompile(`\s*(?:,|;|\bdan\b|&)\s*`)
	reImage      = regexp.MustCompile(`(?i)\b(gambar|grafik|diagram|tabel|peta|denah)\b`)
	reScript     = regexp.MustCompile(`[\^_][{A-Za-z0-9]`)
)

var (
	reKeyTyped = regexp.MustCompile(`(\d{1,3})\s*[.):=-]?\s*([A-DSa-ds](?:\s*[,&+/]\s*[A-DSa-ds]\b)*)`) // S: Salah, mis. "25. B,S,S,B"
	reKeyFill  = regexp.MustCompile(`^[\s,;.|/]*$`)
)

// KunciKetik mengubah kunci yang diketik/ditempel ("1.B 2C 3 = a") menjadi baris "1. B". Ketat: teks yang tidak dikenali,
// mis. "1-5 BBCAD", ditolak seluruhnya, supaya kunci tidak terpasang ke nomor yang salah.
func KunciKetik(text string) ([]string, error) {
	var out []string
	seen := map[int]string{}
	var sisa strings.Builder
	end := 0
	text = reKeyHeading.ReplaceAllString(text, " ")
	for _, m := range reKeyTyped.FindAllStringSubmatchIndex(text, -1) {
		sisa.WriteString(text[end:m[0]] + " ")
		end = m[1]
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		huruf := strings.ToUpper(text[m[4]:m[5]])
		if huruf == "S" { // satu S bukan kunci apa pun: Salah hanya bermakna dalam daftar per pernyataan
			return nil, fmt.Errorf("Nomor %d: S hanya dipakai untuk soal Benar/Salah per pernyataan, mis. %d. B,S,S,B", n, n)
		}
		if lama, ada := seen[n]; ada && lama != huruf {
			return nil, fmt.Errorf("Nomor %d diberi dua kunci berbeda (%s dan %s)", n, lama, huruf)
		}
		seen[n] = huruf
		out = append(out, fmt.Sprintf("%d. %s", n, huruf))
	}
	sisa.WriteString(text[end:])
	if len(out) == 0 || !reKeyFill.MatchString(sisa.String()) {
		return nil, errors.New("Format kunci tidak dikenali. Tulis nomor lalu huruf A-D, mis. 1.B 2.C 3.A")
	}
	return out, nil
}

// GabungKunci menempelkan kunci dari sumber terpisah di akhir baris soal, sehingga dibaca ParseQuestions seperti kunci
// bawaan. Untuk nomor yang sama, kunci terpisah menang.
func GabungKunci(soal, kunci []string) ([]string, error) {
	for _, ln := range kunci {
		if t := strings.TrimSpace(ln); reKeyPair.MatchString(t) || reKeyRow.MatchString(t) {
			return append(append(soal, "KUNCI JAWABAN"), kunci...), nil
		}
	}
	return nil, errors.New("Kunci jawaban tidak terbaca dari berkas kunci. Pakai format 1. B, atau pilih ketik/tempel")
}

// multiKey mengambil jawaban PG kompleks dari "19. A, B": 2-3 huruf A-D berbeda, diurutkan. Lainnya (Benar/Salah) = "".
func multiKey(entry string) string {
	_, rest, _ := strings.Cut(strings.ReplaceAll(entry, ")", "."), ".")
	var out []string
	for _, tok := range reKeySplit.Split(strings.ToUpper(strings.TrimSpace(rest)), -1) {
		if tok == "" {
			continue
		}
		if len(tok) != 1 || tok < "A" || tok > "D" || slices.Contains(out, tok) {
			return ""
		}
		out = append(out, tok)
	}
	if len(out) < 2 || len(out) > 3 {
		return ""
	}
	slices.Sort(out)
	return strings.Join(out, "")
}

// bsList mengambil kunci per pernyataan dari "25. B, S, S, B": semuanya B atau S. Lainnya = nil.
func bsList(entry string) []bool {
	_, rest, _ := strings.Cut(strings.ReplaceAll(entry, ")", "."), ".")
	var out []bool
	for _, tok := range reKeySplit.Split(strings.ToUpper(strings.TrimSpace(rest)), -1) {
		switch tok {
		case "":
		case "B", "S":
			out = append(out, tok == "B")
		default:
			return nil
		}
	}
	return out
}

// ParseQuestions mengubah baris teks PDF menjadi draf soal pilihan ganda (aturan, tanpa AI).
// Format yang dikenali: soal "1.", pilihan "a."-"d.", bacaan "Teks 1 (untuk soal nomor 1-4 dan 19)",
// "KUNCI JAWABAN" berisi "1. B 2. C ...", dan "Pembahasan" bernomor. Baris header/footer halaman dibuang.
func ParseQuestions(lines []string) Parsed {
	p := Parsed{Passages: []DraftPassage{}, Questions: []DraftQuestion{}, Warnings: []string{}}
	const (
		none = iota
		inPassage
		inQuestion
		inOption
		inKey
		inExplain
	)
	mode, keys, expl := none, map[int]string{}, map[int]string{}
	lastExpl := 0
	curPassage := 0                   // 1-based; bacaan gaya TKA yang sedang berlaku
	ganda := map[int]bool{}           // nomor berkunci majemuk yang tak didukung: tidak dipasang, daripada tersimpan sebagian
	marks := map[int]string{}         // jawaban yang ditandai di soal; bagian KUNCI JAWABAN menang
	perPernyataan := map[int][]bool{} // kunci Benar/Salah per pernyataan (true = Benar)
	lebih := map[int]bool{}           // tabel pernyataan yang tak bisa dipakai utuh
	var q *DraftQuestion
	var ps *DraftPassage
	appendTo := func(dst *string, sep, add string) {
		if *dst == "" {
			*dst = add
		} else {
			*dst += sep + add
		}
	}

	for _, raw := range lines {
		ln := strings.TrimSpace(raw)
		if ln == "" || reFooter.MatchString(ln) {
			continue
		}
		if m := reTitle.FindStringSubmatch(ln); m != nil && p.Subject == "" && len(p.Questions) == 0 {
			p.Subject = strings.TrimSpace(m[1])
			continue
		}
		switch {
		case reKey.MatchString(ln):
			mode = inKey
			continue
		case mode >= inKey && reExplain.MatchString(ln):
			mode = inExplain
			continue
		}

		switch mode {
		case inKey:
			if m := reKeyRowBS.FindStringSubmatch(ln); m != nil {
				n, _ := strconv.Atoi(m[1])
				var daftar []bool
				for i, it := range reBSItem.FindAllStringSubmatch(m[2], -1) {
					if it[1] != strconv.Itoa(i+1) { // nomor pernyataan harus urut, kalau tidak jangan ditebak
						daftar = nil
						break
					}
					daftar = append(daftar, strings.EqualFold(it[2], "Benar"))
				}
				ganda[n], perPernyataan[n] = true, daftar
				continue
			}
			ln = reKeyRow.ReplaceAllString(ln, "$1. $2")
			for _, m := range reKeyMulti.FindAllStringSubmatch(ln, -1) {
				n, _ := strconv.Atoi(m[1])
				perPernyataan[n] = bsList(m[0])
				if huruf := multiKey(m[0]); huruf != "" {
					keys[n] = huruf
					delete(ganda, n)
				} else {
					ganda[n] = true
				}
			}
			for _, m := range reKeyPair.FindAllStringSubmatch(reKeyMulti.ReplaceAllString(ln, " "), -1) {
				n, _ := strconv.Atoi(m[1])
				keys[n] = strings.ToUpper(m[2])
				delete(ganda, n) // sumber yang dibaca belakangan menang
				delete(perPernyataan, n)
			}
			continue
		case inExplain:
			if m := reQuestion.FindStringSubmatch(ln); m != nil {
				lastExpl, _ = strconv.Atoi(m[1])
				expl[lastExpl] = m[2]
			} else if lastExpl > 0 {
				expl[lastExpl] += " " + ln
			}
			continue
		}

		if teks, baris := strings.CutPrefix(ln, rowMark); baris {
			switch {
			case q == nil:
			case len(q.Options) < 4 && (len(q.Options) == 0 || q.Type == "statements"):
				q.Type, mode = "statements", inQuestion
				q.Options = append(q.Options, DraftOption{Label: string(rune('A' + len(q.Options))), Text: teks})
			default: // lebih dari 4 pernyataan, atau soal sudah punya pilihan: ditahan untuk diperiksa
				lebih[q.No] = true
				q.Text += " " + teks
			}
			continue
		}

		if reSection.MatchString(ln) {
			ps, q, mode = nil, nil, none
			continue
		}
		if reHeading.MatchString(ln) {
			if mode == inPassage && ps != nil { // sub-judul di dalam bacaan yang belum punya soal
				appendTo(&ps.Body, "\n", ln)
				continue
			}
			next := DraftPassage{Title: ln}
			if curPassage > 0 && strings.Contains(strings.ToLower(ln), "di atas") { // membandingkan: bacaan sebelumnya ikut dibawa
				next.Body = p.Passages[curPassage-1].Body
			}
			p.Passages = append(p.Passages, next)
			curPassage = len(p.Passages)
			ps, q, mode = &p.Passages[curPassage-1], nil, inPassage
			continue
		}
		if m := rePassage.FindStringSubmatch(ln); m != nil {
			p.Passages = append(p.Passages, DraftPassage{Title: strings.TrimSpace(m[1]), Nos: parseNos(m[2])})
			ps, q, mode = &p.Passages[len(p.Passages)-1], nil, inPassage
			curPassage = 0 // format ini menyebut nomor soalnya sendiri
			continue
		}
		if m := reQuestion.FindStringSubmatch(ln); m != nil {
			n, _ := strconv.Atoi(m[1])
			// nomor 1 muncul lagi dan belum ada pilihan sama sekali: daftar sebelumnya petunjuk pengerjaan, bukan soal
			if n == 1 && len(p.Questions) > 0 && !slices.ContainsFunc(p.Questions, func(d DraftQuestion) bool { return len(d.Options) > 0 }) {
				p.Questions, marks = p.Questions[:0], map[int]string{}
			}
			if n == len(p.Questions)+1 {
				p.Questions = append(p.Questions, DraftQuestion{No: n, Text: m[2], Passage: curPassage, Type: "single", Options: []DraftOption{}, Flags: []string{}})
				q, ps, mode = &p.Questions[len(p.Questions)-1], nil, inQuestion
				continue
			}
		}
		tanda := reMark.FindString(ln)
		opsi := reCheckbox.ReplaceAllString(ln[len(tanda):], "")
		if m := reOption.FindStringSubmatch(opsi); m != nil && q != nil && strings.ToUpper(m[1]) == string(rune('A'+len(q.Options))) {
			if opsi != ln[len(tanda):] || strings.ContainsAny(tanda, "☑☒■") {
				q.Type = "multi"
			}
			if tanda != "" {
				marks[q.No] += strings.ToUpper(m[1])
			}
			q.Options = append(q.Options, DraftOption{Label: strings.ToUpper(m[1]), Text: m[2]})
			mode = inOption
			continue
		}
		// baris lanjutan
		switch mode {
		case inPassage:
			sep := " "
			switch { // tanda dari markBreaks
			case strings.HasPrefix(raw, "\t\t"):
				sep = "\n\n"
			case strings.HasPrefix(raw, "\t") || strings.Contains(strings.ToLower(ps.Title), "puisi"):
				sep = "\n"
			}
			appendTo(&ps.Body, sep, ln)
		case inQuestion:
			q.Text += " " + ln
		case inOption:
			q.Options[len(q.Options)-1].Text += " " + ln
		}
	}
	// Slice p.Passages/p.Questions bisa dialokasi ulang saat append; pointer ps/q hanya dipakai selagi masih valid di atas.

	for n, huruf := range marks {
		if keys[n] == "" && !ganda[n] {
			keys[n] = huruf
		}
	}

	for i := range p.Passages {
		for _, n := range p.Passages[i].Nos {
			if n >= 1 && n <= len(p.Questions) {
				p.Questions[n-1].Passage = i + 1
			}
		}
	}
	dipakai := map[int]bool{} // soal statements yang kuncinya terpasang
	for i := range p.Questions {
		d := &p.Questions[i]
		d.Explanation = expl[d.No]
		terkunci := false // soal statements: kunci lengkap (boleh semuanya Salah)
		if d.Type == "statements" {
			if daftar := perPernyataan[d.No]; len(daftar) == len(d.Options) {
				terkunci = true
				for j, benar := range daftar {
					if benar {
						d.Correct += d.Options[j].Label
					}
				}
			}
			dipakai[d.No] = terkunci
		} else if !ganda[d.No] {
			d.Correct = keys[d.No]
		}
		if d.Type != "statements" && len(d.Correct) > 1 {
			d.Type = "multi"
		}
		if strings.TrimSpace(d.Text) == "" || slices.ContainsFunc(d.Options, func(o DraftOption) bool { return d.Type == "statements" && o.Text == "" }) {
			d.Flags = append(d.Flags, FlagEmpty)
		}
		if (d.Type != "statements" && len(d.Options) != 4) || len(d.Options) < 2 || lebih[d.No] {
			d.Flags = append(d.Flags, FlagFewOptions)
		}
		switch {
		case d.Type == "statements":
			if !terkunci {
				d.Flags = append(d.Flags, FlagNoKey)
			}
		case d.Correct == "":
			d.Flags = append(d.Flags, FlagNoKey)
		case int(d.Correct[len(d.Correct)-1]-'A') >= len(d.Options) || (d.Type == "multi" && len(d.Correct) < 2):
			d.Flags = append(d.Flags, FlagBadKey)
		}
		if reImage.MatchString(d.Text) || (d.Passage > 0 && reImage.MatchString(p.Passages[d.Passage-1].Title)) {
			d.Flags = append(d.Flags, FlagImage)
		}
		all := d.Text
		for _, o := range d.Options {
			all += " " + o.Text
		}
		if reScript.MatchString(all) {
			d.Flags = append(d.Flags, FlagFormula)
		}
	}

	var majemuk []string
	for _, d := range p.Questions {
		if ganda[d.No] && !dipakai[d.No] {
			majemuk = append(majemuk, strconv.Itoa(d.No))
		}
	}
	if len(majemuk) > 0 {
		p.Warnings = append(p.Warnings, "Kunci nomor "+strings.Join(majemuk, ", ")+" tidak bisa dipasang otomatis (jumlah Benar/Salah tidak sama dengan jumlah pernyataan, atau lebih dari 3 jawaban). Lengkapi lewat Edit soal.")
	}

	switch {
	case len(p.Questions) == 0:
		p.Warnings = append(p.Warnings, "Tidak ada soal yang terbaca. Pastikan soal bernomor (1., 2., ...) dengan pilihan a.-d.")
	case len(keys) == 0 && len(perPernyataan) == 0:
		p.Warnings = append(p.Warnings, "Kunci jawaban tidak ditemukan. Tandai jawaban benar di tiap soal.")
	default:
		maxKey := 0
		for n := range keys {
			if n > maxKey {
				maxKey = n
			}
		}
		var tanpa []string
		for _, d := range p.Questions {
			if d.Correct == "" && !ganda[d.No] && !dipakai[d.No] {
				tanpa = append(tanpa, strconv.Itoa(d.No))
			}
		}
		if len(tanpa) > 0 {
			p.Warnings = append(p.Warnings, "Soal tanpa kunci: nomor "+strings.Join(tanpa, ", ")+".")
		}
		if maxKey > len(p.Questions) {
			p.Warnings = append(p.Warnings, "Kunci jawaban sampai nomor "+strconv.Itoa(maxKey)+", tetapi hanya "+strconv.Itoa(len(p.Questions))+" soal yang terbaca.")
		}
	}
	return p
}

// HardFlags: jumlah penanda yang membuat soal harus diperiksa (tanpa "rumus").
func HardFlags(flags []string) int {
	n := 0
	for _, f := range flags {
		if f != FlagFormula {
			n++
		}
	}
	return n
}

func parseNos(s string) []int {
	var out []int
	for _, tok := range reSplitNos.Split(strings.TrimSpace(s), -1) {
		tok = strings.TrimSpace(tok)
		if m := reRange.FindStringSubmatch(tok); m != nil {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			for n := a; n <= b && n-a < 200; n++ {
				out = append(out, n)
			}
		} else if n, err := strconv.Atoi(tok); err == nil {
			out = append(out, n)
		}
	}
	return out
}
