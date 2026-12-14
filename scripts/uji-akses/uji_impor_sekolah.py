# Dijalankan dari uji.py (exec) sesudah uji_tahap234.py: impor data sekolah dari CSV + template. Memakai dev, adm, ab, ac, guru_a, klien, cek, sqlw, sesi_mentah.
# Aturan: hanya admin pusat dan superdev; semua atau tidak sama sekali; NPSN yang sudah ada dilewati; berkas yang sama aman diunggah ulang.
pohon = dev("GET", "/api/admin/wilayah")[1]
kota_pertama = pohon[0]["children"][0]["children"][0]["children"][0]["children"][0]["name"]
JUDUL = "npsn;nama_sekolah;jenjang;status;kota;alamat\n"
sekolah_total = lambda: dev("GET", "/api/admin/sekolah")[1].__len__()
impor = lambda c, csv: c("POST", "/api/admin/sekolah/impor", {"csv": csv})
baris = lambda n, **kw: f"{98110000 + n};Sekolah Impor {n};{kw.get('jenjang', 'SD')};{kw.get('status', 'Negeri')};{kw.get('kota', kota_pertama)};Jl. Uji {n}\n"

cek("impor sekolah: hanya admin pusat dan superdev", [impor(c, JUDUL)[0] for c in (guru_a, ac, ab, klien())], [403, 403, 403, 401])
cek("template sekolah: hanya admin pusat dan superdev", [c("GET", "/api/admin/sekolah/template")[0] for c in (guru_a, ac, ab, klien())], [403, 403, 403, 401])
mentah_dev = sesi_mentah("ujidev")
st, tipe, isi = mentah_dev("GET", "/api/admin/sekolah/template")
dev = klien("ujidev")  # satu akun satu sesi: login mentah di atas mencabut sesi `dev` lama
teks = isi.decode("utf-8")
cek("template: CSV UTF-8 dengan BOM, judul, petunjuk, dan daftar kota", (st, tipe.startswith("text/csv"), teks.startswith("﻿npsn;nama_sekolah;jenjang;status;kota;alamat"), "# " in teks, kota_pertama in teks), (200, True, True, True, True))

awal = sekolah_total()
# semua atau tidak sama sekali
buruk = JUDUL + baris(1) + baris(2, kota="Kota Yang Tidak Ada") + baris(3, jenjang="TK") + "123;x;SD;Negeri;" + kota_pertama + ";\n" + baris(1)
code, out = impor(adm, buruk)
cek("berkas bermasalah: tidak ada yang disimpan, semua kesalahan dilaporkan", (code, out["imported"], len(out["errors"]) >= 4, sekolah_total()), (200, 0, True, awal))
cek("pesan kesalahan menyebut baris dan sebabnya", [any(k in e for e in out["errors"]) for k in ("tidak ada. Tulis persis", "jenjang harus", "NPSN harus 8 angka", "NPSN sama dengan baris")], [True] * 4)

# berkas sah
sah = JUDUL + baris(1) + baris(2, jenjang="SMP", status="Swasta") + baris(3, jenjang="sma", status="")
code, out = impor(adm, sah)
cek("berkas sah: tiga sekolah masuk", (code, out["imported"], out["skipped"], out["errors"], sekolah_total()), (201, 3, 0, [], awal + 3))
disimpan = {s["npsn"]: s for s in dev("GET", "/api/admin/sekolah")[1]}
cek("isi tersimpan benar (jenjang huruf besar, status kosong boleh)", [(disimpan[f"9811000{n}"]["education_level"], disimpan[f"9811000{n}"]["ownership"]) for n in (1, 2, 3)], [("SD", "Negeri"), ("SMP", "Swasta"), ("SMA", "")])
# ulang: aman
code, out = impor(dev, sah)
cek("unggah ulang berkas yang sama: semua dilewati, tidak ganda", (code, out["imported"], out["skipped"], sekolah_total()), (200, 0, 3, awal + 3))
code, out = impor(dev, sah + baris(4))
cek("campuran: yang baru masuk, yang lama dilewati (tidak ditimpa)", (code, out["imported"], out["skipped"]), (201, 1, 3))
# berkas dari template: baris # diabaikan
code, out = impor(dev, teks + baris(5))
cek("berkas dari template (dengan baris #) bisa dipakai", (code, out["imported"]), (201, 1))
# pemisah dan judul lain
code, out = impor(adm, "NPSN,Nama Sekolah,Jenjang,Kota\n98110006,Sekolah Koma,SD," + kota_pertama + "\n")
cek("pemisah koma dan judul bergaya Excel", (code, out["imported"]), (201, 1))
cek("jejak audit mencatat jumlah impor tanpa isi berkas", dev("GET", "/api/admin/log")[1]["items"][0]["note"], "impor sekolah jumlah=1 dilewati=0")
cek("badan terlalu besar ditolak", adm("POST", "/api/admin/sekolah/impor", {"csv": JUDUL + "x" * (1 << 20)})[0], 400)
cek("badan bukan JSON ditolak", adm("POST", "/api/admin/sekolah/impor", None)[0], 400)
sqlw("DELETE FROM m_schools WHERE npsn LIKE '9811%'")
cek("sekolah uji impor dibersihkan", sekolah_total(), awal)
