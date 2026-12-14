package school

import "testing"

func TestCsvSel(t *testing.T) {
	for in, want := range map[string]string{"Budi": "Budi", "": "", "=1+1": "'=1+1", "-x": "'-x", "@a": "'@a", "+62": "'+62"} {
		if got := csvSel(in); got != want {
			t.Errorf("csvSel(%q)=%q, want %q", in, got, want)
		}
	}
}
