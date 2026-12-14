package competition

import "testing"

func TestDifficultyPoints(t *testing.T) {
	for diff, want := range map[string][2]int{"easy": {10, 15}, "medium": {15, 23}, "hard": {20, 30}, "very_hard": {25, 38}} {
		b, m := difficultyPoints(diff)
		if b != want[0] || m != want[1] {
			t.Errorf("%s = %d/%d, mau %d/%d", diff, b, m, want[0], want[1])
		}
		// jawaban instan = maksimal, di ujung waktu linear-v1 = dasar
		if formulas["linear-v1"](b, m, 0, 20000, 0) != m || formulas["linear-v1"](b, m, 0, 20000, 20000) != b || tieredV1(b, m, 6, 20000, 0) != m {
			t.Errorf("%s: rumus di batas salah", diff)
		}
	}
}
