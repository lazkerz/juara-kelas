package competition

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Layout: susunan satu soal di satu percobaan, disimpan permanen di t_attempt_questions (seq, option_order).
// Setelah tersimpan, urutan tidak pernah dihitung ulang dari seed (perubahan kode acak/bank tidak boleh mengubah ujian yang berjalan).
type Layout struct {
	Seq     int
	Options []int64 // id opsi menurut urutan tampil
}

func LayoutOf(exam []ExamQuestion) map[int64]Layout {
	out := make(map[int64]Layout, len(exam))
	for _, q := range exam {
		ids := make([]int64, len(q.Options))
		for i, o := range q.Options {
			ids[i] = o.ID
		}
		out[q.ID] = Layout{Seq: q.Seq, Options: ids}
	}
	return out
}

// ApplyLayout menyusun ujian persis seperti layout tersimpan. Tidak konsisten dengan bank (soal/opsi tak cocok) -> error,
// BUKAN diacak ulang: siswa tidak boleh mendapat ujian yang diam-diam berbeda.
func ApplyLayout(qs []BankQuestion, lay map[int64]Layout) ([]ExamQuestion, error) {
	if len(lay) != len(qs) {
		return nil, fmt.Errorf("layout %d soal, bank %d soal", len(lay), len(qs))
	}
	out := make([]ExamQuestion, 0, len(qs))
	for _, q := range qs {
		l, ok := lay[q.ID]
		if !ok || len(l.Options) != len(q.Options) {
			return nil, fmt.Errorf("soal %d: layout tidak cocok dengan bank", q.ID)
		}
		byID := make(map[int64]ExamOption, len(q.Options))
		for _, o := range q.Options {
			byID[o.ID] = o
		}
		opts := make([]ExamOption, len(l.Options))
		for i, id := range l.Options {
			o, ok := byID[id]
			if !ok {
				return nil, fmt.Errorf("soal %d: opsi %d tidak ada di bank", q.ID, id)
			}
			delete(byID, id) // satu opsi hanya boleh muncul sekali
			o.Label = string(rune('A' + i))
			opts[i] = o
		}
		out = append(out, ExamQuestion{ID: q.ID, Type: q.Type, Seq: l.Seq, PassageID: q.PassageID, Text: q.Text, Options: opts})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	for i := range out {
		if out[i].Seq != i+1 {
			return nil, fmt.Errorf("urutan soal tidak berurutan (seq %d di posisi %d)", out[i].Seq, i+1)
		}
	}
	return out, nil
}

// loadLayout membaca layout tersimpan; kosong = belum pernah disimpan (percobaan lama atau baru dimulai).
func loadLayout(ctx context.Context, db *pgxpool.Pool, attempt int64) (map[int64]Layout, error) {
	rows, err := db.Query(ctx, `SELECT id_question, seq, option_order FROM t_attempt_questions WHERE id_attempt=$1 AND seq IS NOT NULL`, attempt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lay := map[int64]Layout{}
	for rows.Next() {
		var id int64
		var l Layout
		if err := rows.Scan(&id, &l.Seq, &l.Options); err != nil {
			return nil, err
		}
		lay[id] = l
	}
	return lay, rows.Err()
}

// saveLayout menulis layout satu kali (hanya baris yang seq-nya masih kosong): layout yang sudah ada tidak pernah ditimpa.
// limit membekukan batas waktu tiap soal (ms) dalam UPDATE yang sama dengan seq, jadi keduanya tulis-sekali dan selalu berpasangan.
func saveLayout(ctx context.Context, db *pgxpool.Pool, attempt int64, lay map[int64]Layout, limit map[int64]int, points map[int64][2]int) error {
	ids, seqs, opts, lims := []int64{}, []int32{}, []string{}, []int32{}
	bases, maxes := []int32{}, []int32{} // 0 = NULL: soal memakai poin milik attempt
	sorted := make([]int64, 0, len(lay)) // urutan kunci baris tetap (bukan urutan map): dua penulis bersamaan tidak saling deadlock
	for id := range lay {
		sorted = append(sorted, id)
	}
	slices.Sort(sorted)
	for _, id := range sorted {
		l := lay[id]
		s := make([]string, len(l.Options))
		for i, o := range l.Options {
			s[i] = strconv.FormatInt(o, 10)
		}
		bases, maxes = append(bases, int32(points[id][0])), append(maxes, int32(points[id][1]))
		ids, seqs, opts, lims = append(ids, id), append(seqs, int32(l.Seq)), append(opts, "{"+strings.Join(s, ",")+"}"), append(lims, int32(limit[id]))
	}
	_, err := db.Exec(ctx, `UPDATE t_attempt_questions t SET seq=x.seq, option_order=x.opts::bigint[], limit_ms=x.lim, points_base=NULLIF(x.base,0), points_max=NULLIF(x.mx,0)
		FROM unnest($2::bigint[], $3::int[], $4::text[], $5::int[], $6::int[], $7::int[]) AS x(id, seq, opts, lim, base, mx)
		WHERE t.id_attempt=$1 AND t.id_question=x.id AND t.seq IS NULL`, attempt, ids, seqs, opts, lims, bases, maxes)
	return err
}
