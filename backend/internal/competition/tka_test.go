package competition

import "testing"

func TestTKAScore(t *testing.T) {
	for _, c := range []struct{ benar, total, want int }{{0, 0, 0}, {0, 10, 0}, {10, 10, 100}, {1, 3, 33}, {2, 3, 67}, {1, 8, 13}} {
		if got := tkaScore(c.benar, c.total); got != c.want {
			t.Errorf("tkaScore(%d,%d)=%d, mau %d", c.benar, c.total, got, c.want)
		}
	}
}
