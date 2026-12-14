package school

import "testing"

func TestRedact(t *testing.T) {
	s := Student{NISN: "0012345678", TelkomselNumber: "6281234567890"}
	Redact(&s)
	if s.NISN != "0012345678" || s.TelkomselNumber != "6281••••••890" {
		t.Errorf("%q %q", s.NISN, s.TelkomselNumber)
	}
	if got := maskPhone("1234567"); got != "•••••••" {
		t.Errorf("nilai pendek bocor: %q", got)
	}
	if maskPhone("") != "" || keep("", "a", "m") != "a" || keep("m", "a", "m") != "a" || keep("baru", "a", "m") != "baru" {
		t.Error("aturan pertahankan nilai salah")
	}
}
