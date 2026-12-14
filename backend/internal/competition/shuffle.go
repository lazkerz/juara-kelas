package competition

import "math/rand"

// ExamOption/ExamQuestion: soal seperti yang dilihat siswa. Huruf pilihan (A-D) dibuat ulang setelah diacak;
// penilaian harus memakai ID pilihan, bukan huruf.
type ExamOption struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

type ExamQuestion struct {
	ID        int64        `json:"id"`
	Type      string       `json:"type"` // single | multi | truefalse | statements (kunci tidak ikut dikirim)
	Seq       int          `json:"seq"`
	PassageID int64        `json:"passage_id,omitempty"`
	Text      string       `json:"text"`
	Options   []ExamOption `json:"options"`
}

// BankQuestion: soal terbit apa adanya di bank (urut tetap: ID naik).
type BankQuestion struct {
	ID        int64
	Type      string
	PassageID int64 // 0 = tanpa bacaan
	Text      string
	Options   []ExamOption
}

// groupByPassage: soal sebacaan jadi satu kelompok, soal tanpa bacaan masing-masing satu kelompok.
func groupByPassage(qs []BankQuestion) [][]BankQuestion {
	var groups [][]BankQuestion
	at := map[int64]int{} // bacaan -> indeks kelompok
	for _, q := range qs {
		if q.PassageID == 0 {
			groups = append(groups, []BankQuestion{q})
		} else if i, ok := at[q.PassageID]; ok {
			groups[i] = append(groups[i], q)
		} else {
			at[q.PassageID] = len(groups)
			groups = append(groups, []BankQuestion{q})
		}
	}
	return groups
}

// PickQuestions memilih TEPAT n soal dari kolam (acak, deterministik dari seed). Soal sebacaan diambil utuh satu kelompok, jadi tidak
// semua n bisa dipenuhi: ok=false bila kolam kurang atau ukuran kelompok tak memungkinkan jumlah tepat. Tidak pernah mengembalikan lebih sedikit
// secara diam-diam; pemanggil wajib menolak (aktivasi kompetisi / mulai attempt). n<=0 = semua soal.
func PickQuestions(seed int64, qs []BankQuestion, n int) ([]BankQuestion, bool) {
	if n <= 0 {
		return qs, true
	}
	groups := groupByPassage(qs)
	order := rand.New(rand.NewSource(seed*31 + 7)).Perm(len(groups))
	// reach[i][s]: jumlah s dapat dicapai dengan kelompok order[i:]
	reach := make([][]bool, len(order)+1)
	for i := range reach {
		reach[i] = make([]bool, n+1)
	}
	reach[len(order)][0] = true
	for i := len(order) - 1; i >= 0; i-- {
		sz := len(groups[order[i]])
		for s := 0; s <= n; s++ {
			reach[i][s] = reach[i+1][s] || (s >= sz && reach[i+1][s-sz])
		}
	}
	if !reach[0][n] {
		return nil, false
	}
	picked, left := map[int64]bool{}, n
	for i, gi := range order {
		if sz := len(groups[gi]); sz <= left && reach[i+1][left-sz] {
			for _, q := range groups[gi] {
				picked[q.ID] = true
			}
			left -= sz
		}
	}
	var out []BankQuestion
	for _, q := range qs {
		if picked[q.ID] {
			out = append(out, q)
		}
	}
	return out, true
}

// BuildExam menyusun satu versi ujian secara deterministik dari seed (seed sama -> urutan sama, jadi aman bila halaman
// dimuat ulang). Soal sebacaan diacak sebagai satu kelompok supaya tetap berdekatan dengan bacaannya.
func BuildExam(seed int64, qs []BankQuestion, shuffleQuestions, shuffleOptions bool) []ExamQuestion {
	rng := rand.New(rand.NewSource(seed))
	groups := groupByPassage(qs)
	if shuffleQuestions {
		rng.Shuffle(len(groups), func(i, j int) { groups[i], groups[j] = groups[j], groups[i] })
	}
	var out []ExamQuestion
	for _, g := range groups {
		if shuffleQuestions {
			rng.Shuffle(len(g), func(i, j int) { g[i], g[j] = g[j], g[i] })
		}
		for _, q := range g {
			opts := append([]ExamOption(nil), q.Options...)
			if shuffleOptions && q.Type != "truefalse" && q.Type != "statements" { // Benar selalu di atas Salah; nomor pernyataan tetap
				rng.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
			}
			for i := range opts {
				opts[i].Label = string(rune('A' + i))
			}
			out = append(out, ExamQuestion{ID: q.ID, Type: q.Type, Seq: len(out) + 1, PassageID: q.PassageID, Text: q.Text, Options: opts})
		}
	}
	return out
}
