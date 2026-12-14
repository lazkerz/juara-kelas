package competition

import "testing"

func TestDiikutiWilayah(t *testing.T) {
	area := map[int64]string{1: "SD", 2: "SMP"}
	for _, c := range []struct {
		status, level string
		all           bool
		ids           []int64
		area          map[int64]string
		want          bool
	}{
		{"active", "SD", true, nil, area, true},
		{"finished", "SMP", true, nil, area, true},
		{"draft", "SD", true, []int64{1}, area, false},
		{"active", "SMA", true, nil, area, false},
		{"active", "SD", false, []int64{2}, area, true},
		{"active", "SD", false, []int64{9}, area, false},
		{"active", "SD", false, nil, area, false},
		{"active", "SD", true, nil, map[int64]string{}, false},
	} {
		if got := diikutiWilayah(c.status, c.level, c.all, c.ids, c.area); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
