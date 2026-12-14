package school

import (
	"strings"
	"testing"
)

func kota() map[string][]int64 {
	return map[string][]int64{"kota padang": {1}, "kabupaten pesisir selatan": {2}, "kota kembar": {3, 4}}
}

func TestParseSchoolCSV(t *testing.T) {
	const judul = "npsn;nama_sekolah;jenjang;status;kota;alamat\n"
	baik := judul + "10000001;SDN 01;sd;negeri;Kota Padang;Jl. A\n10000002;SMP 02;SMP;;kabupaten pesisir selatan;\n"
	for _, c := range []struct {
		nama, csv string
		baris     int
		masalah   []string // potongan pesan yang harus ada
	}{
		{"sah, jenjang dan status tidak peka huruf besar", baik, 2, nil},
		{"BOM, baris kosong, dan catatan # diabaikan", string(rune(0xFEFF)) + judul + "# contoh;1\n\n10000001;SDN;SD;Swasta;Kota Padang;\n", 1, nil},
		{"pemisah koma", "npsn,nama_sekolah,jenjang,kota\n10000001,SDN,SD,Kota Padang\n", 1, nil},
		{"judul dengan spasi dan huruf besar", "NPSN|Nama Sekolah|Jenjang|Status|Kota\n10000001|SDN|SD|Negeri|Kota Padang\n", 1, nil},
		{"kolom wajib tidak ada", "npsn;nama_sekolah;jenjang;status\n10000001;SDN;SD;Negeri\n", 0, []string{"Baris judul harus memuat kolom"}},
		{"berkas kosong", "", 0, []string{"kosong"}},
		{"hanya judul", judul, 0, []string{"Tidak ada baris sekolah"}},
		{"semua kesalahan dikumpulkan", judul + "123;;SMX;Mungkin;Kota Mana;\n10000001;SDN;SD;Negeri;Kota Padang;\n10000001;SDN dua;SD;Negeri;Kota Padang;\n",
			3, []string{"NPSN harus 8 angka", "nama_sekolah wajib", "jenjang harus", "status harus", "tidak ada. Tulis persis", "NPSN sama dengan baris 3"}},
		{"kota kembar ditandai", judul + "10000001;SDN;SD;Negeri;Kota Kembar;\n", 1, []string{"lebih dari satu cluster"}},
		{"kota kosong", judul + "10000001;SDN;SD;Negeri;;\n", 1, []string{"kota wajib diisi"}},
		{"alamat terlalu panjang", judul + "10000001;SDN;SD;Negeri;Kota Padang;" + strings.Repeat("x", 301) + "\n", 1, []string{"alamat maks 300"}},
	} {
		rows, masalah := parseSchoolCSV(c.csv, kota())
		if len(rows) != c.baris && len(c.masalah) == 0 {
			t.Errorf("%s: %d baris, harus %d (masalah: %v)", c.nama, len(rows), c.baris, masalah)
		}
		if len(c.masalah) == 0 && len(masalah) > 0 {
			t.Errorf("%s: kesalahan tak terduga %v", c.nama, masalah)
		}
		for _, m := range c.masalah {
			if !strings.Contains(strings.Join(masalah, "\n"), m) {
				t.Errorf("%s: tidak ada kesalahan %q di %v", c.nama, m, masalah)
			}
		}
	}
	rows, _ := parseSchoolCSV(baik, kota())
	if rows[0].level != "SD" || rows[0].ownership != "Negeri" || rows[0].city != 1 || rows[1].ownership != "" || rows[1].city != 2 {
		t.Errorf("nilai terparse salah: %+v", rows)
	}
}
