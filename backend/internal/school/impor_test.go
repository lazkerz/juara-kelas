package school

import (
	"strings"
	"testing"
)

// Semua data fiktif.
func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{"081200000001": "6281200000001", "+62 812-0000-0001": "6281200000001", "6285100000001": "6285100000001",
		"0853-7321-4413": "6285373214413", "+62 853 7321 4413": "6285373214413", "+62 0853-7321-4413": "6285373214413", "(0853) 7321.4413": "6285373214413",
		"85373214413": "6285373214413", "006285373214413": "6285373214413",
		"\u202a+62 853\u20117321\u00a04413\u202c": "6285373214413"} { // hasil salin dari kontak WhatsApp
		if got, ok := NormalizePhone(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "085700000001", "0812", "08120000000a", "081200000000000001", "6,28E+12", "123456789012"} {
		if _, ok := NormalizePhone(in); ok {
			t.Errorf("%q harus ditolak", in)
		}
	}
}

func TestParseStudentCSV(t *testing.T) {
	rows, problems := parseStudentCSV("\ufeffNISN;Nama;Jenis_Kelamin;Kelas\r\n0099000001;\"Murid; Satu\";l;VII-1\r\n;;;\r\n9900000002;Murid Dua;Perempuan;VII-1\r\n")
	if len(problems) != 0 || len(rows) != 2 {
		t.Fatalf("rows=%d problems=%v", len(rows), problems)
	}
	if rows[0].nisn != "0099000001" || rows[0].name != "Murid; Satu" || rows[0].gender != "L" || rows[1].gender != "P" || rows[1].line != 4 {
		t.Errorf("isi salah: %+v", rows)
	}

	// pemisah koma, urutan kolom bebas, NISN kehilangan angka 0, nomor terisi ditolak, NISN ganda di berkas
	_, problems = parseStudentCSV("nama,nisn,kelas,jenis_kelamin,nomor_telkomsel\nA,99000001,X,L,085700000001\nB,9900000003,X,Z,\nC,9900000003,123456789012345678901,P,\n")
	got := strings.Join(problems, "\n")
	for _, want := range []string{"Baris 2: NISN harus 10 angka", "Baris 2: nomor_telkomsel", "Baris 3: jenis_kelamin", "Baris 4: kelas", "Baris 4: NISN sama dengan baris 3"} {
		if !strings.Contains(got, want) {
			t.Errorf("kurang %q dalam:\n%s", want, got)
		}
	}

	for name, text := range map[string]string{"kosong": "", "tanpa kolom wajib": "nisn;nama\n1;2", "hanya judul": strings.Join(importColumns, ","),
		"terlalu banyak": strings.Join(importColumns, ",") + "\n" + strings.Repeat("9900000001,A,L,X,081200000001\n", maxImportRows+1)} {
		if _, p := parseStudentCSV(text); len(p) == 0 {
			t.Errorf("%s: harus ada kesalahan", name)
		}
	}
}

// nomor_telkomsel harus kosong atau kolomnya tidak ada (rauf 2026-12-12): siswa verifikasi WhatsApp sendiri saat masuk.
func TestParseStudentCSVTanpaNomor(t *testing.T) {
	rows, problems := parseStudentCSV("nisn,nama,jenis_kelamin,kelas\n0099000001,A,L,X\n0099000002,B,P,X\n")
	if len(problems) != 0 || len(rows) != 2 || rows[0].phone != "" {
		t.Fatalf("kolom nomor tidak ada: %v %v", rows, problems)
	}
	rows, problems = parseStudentCSV("nisn;nama;jenis_kelamin;kelas;nomor_telkomsel\n0099000001;A;L;X;\n0099000002;B;P;X;\n0099000003;C;L;X;081200000003\n")
	if len(rows) != 3 || len(problems) != 1 || !strings.HasPrefix(problems[0], "Baris 4: nomor_telkomsel harus dikosongkan") {
		t.Fatalf("nomor terisi harus ditolak: %v %v", rows, problems)
	}
}
