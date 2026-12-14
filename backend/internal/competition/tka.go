package competition

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Mode TKA: satu durasi untuk seluruh attempt, siswa bebas pindah soal dan mengganti jawaban sampai kirim atau waktu habis.
// Jawaban disimpan di t_answers dengan locked_at NULL (tidak ikut aturan kunci berurutan mode quiz).

// tkaScore: nilai SEMENTARA 0-100 dari jumlah benar (dibulatkan).
// shortcut: semua soal berbobot sama; diganti penaksiran IRT setelah modelnya diputuskan.
func tkaScore(benar, total int) int {
	if total <= 0 {
		return 0
	}
	return (200*benar + total) / (2 * total)
}

// saveAnswer menyimpan/mengganti jawaban satu soal. Balasan sengaja tidak memuat benar/salah maupun poin.
func saveAnswer(ctx context.Context, tx pgx.Tx, a *attemptState, in kunciIn) (kunciOut, int, string) {
	found := false
	for _, q := range a.Qs {
		found = found || q.ID == in.Soal
	}
	if !found {
		return kunciOut{}, http.StatusBadRequest, "Soal tidak sesuai"
	}
	opt, label, banyak, benar, code, msg := nilaiPilihan(ctx, tx, in)
	if code != http.StatusOK {
		return kunciOut{}, code, msg
	}
	var o, l any // NULL bila tidak dijawab
	if opt != 0 {
		o, l = opt, label
	}
	if _, err := tx.Exec(ctx, `INSERT INTO t_answers (id_attempt, id_question, chosen_option, id_option, id_options, is_correct) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id_attempt, id_question) DO UPDATE SET chosen_option=EXCLUDED.chosen_option, id_option=EXCLUDED.id_option, id_options=EXCLUDED.id_options, is_correct=EXCLUDED.is_correct`,
		a.ID, in.Soal, l, o, banyak, benar); err != nil {
		slog.Error("menyimpan jawaban TKA gagal", "attempt", a.ID, "soal", in.Soal, "err", err)
		return kunciOut{}, http.StatusInternalServerError, "gagal"
	}
	return kunciOut{Soal: in.Soal, Pilihan: opt, PilihanBanyak: banyak}, http.StatusOK, ""
}

type jawabanTKA struct {
	Soal          int64   `json:"soal"`
	Pilihan       int64   `json:"pilihan"`
	PilihanBanyak []int64 `json:"pilihan_banyak,omitempty"`
}

// savedAnswers: pilihan tersimpan, untuk memulihkan layar setelah refresh.
func savedAnswers(ctx context.Context, tx pgx.Tx, attempt int64) ([]jawabanTKA, error) {
	rows, err := tx.Query(ctx, `SELECT id_question, coalesce(id_option, 0), id_options FROM t_answers WHERE id_attempt=$1`, attempt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []jawabanTKA{}
	for rows.Next() {
		var j jawabanTKA
		if err := rows.Scan(&j.Soal, &j.Pilihan, &j.PilihanBanyak); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
