# Dijalankan dari uji.py (exec) PALING AKHIR (memakai dev, adm, gA, klien, cek, PW, os, subprocess, json).
psql = os.path.join(os.environ["PG_BIN"], "psql")


def sql(q):
    return subprocess.run([psql, os.environ["DATABASE_URL"], "-Atc", q], capture_output=True, text=True)


def log(call=dev, **q):
    return call("GET", "/api/admin/log" + ("?" + "&".join(f"{k}={v}" for k, v in q.items()) if q else ""))


terakhir = lambda: log()[1]["items"][0]
ringkas = lambda e: (e["actor_name"], e["method"], e["path"], e["status"])

cek("log hanya superdev", [log(c)[0] for c in (klien(), gA, adm, dev)], [401, 403, 403, 200])

rahasia = "SandiRahasiaUji-9x7"
code, out = dev("POST", "/api/admin/users", {"username": "audit-uji", "name": "Nama Audit", "role": "admin", "password": rahasia})
uid = out["id"]
e = terakhir()
cek("buat akun tercatat berikut id baru", (ringkas(e), e["note"]), (("ujidev", "POST", "/api/admin/users", 201), f"akun={uid} peran=admin"))
dev("PATCH", f"/api/admin/users/{uid}", {"is_active": False})
cek("ubah akun tercatat berikut perubahan aksesnya", (ringkas(terakhir()), terakhir()["note"]), (("ujidev", "PATCH", f"/api/admin/users/{uid}", 204), "aktif=false"))
dev("DELETE", f"/api/admin/users/{uid}")
cek("hapus akun tercatat", ringkas(terakhir()), ("ujidev", "DELETE", f"/api/admin/users/{uid}", 204))

kota = dev("GET", "/api/admin/sekolah?page=1")[1]["items"][0]["city_id"]
code, out = adm("POST", "/api/admin/sekolah", {"npsn": "70000077", "name": "SD Audit", "education_level": "SD", "city_id": kota, "address": "", "ownership": ""})
sid = out["id"]
cek("buat sekolah tercatat berikut id", (ringkas(terakhir()), terakhir()["note"]), (("admin1", "POST", "/api/admin/sekolah", 200), f"sekolah={sid}"))
code, out = adm("POST", f"/api/admin/sekolah/{sid}/pic", {"name": "PIC Rahasia", "phone": "081277770000", "email": "", "document_role": ""})
cek("buat PIC tercatat berikut id", terakhir()["note"], f"pic={out['id']}")

code, out = dev("POST", "/api/admin/siswa", dict(nisn="9955000001", name="Siswa Rahasia", gender="L", education_level="SD", **{"class": ""},
                                                 telkomsel_number="081266660000", status="active", school_id=sid))
murid_id = out["id"]
cek("tambah siswa tercatat berikut id", terakhir()["note"], f"siswa={murid_id} sekolah={sid} status=active")
dev("POST", "/api/admin/siswa/impor", {"school_id": sid, "csv": "nisn;nama;jenis_kelamin;kelas\n9955000002;Impor Rahasia;L;\n"})
cek("impor tercatat berikut jumlah", terakhir()["note"], f"impor sekolah={sid} jumlah=1")
cek("aksi ditolak juga tercatat", (adm("POST", "/api/admin/siswa/password-sementara-massal", {})[0], ringkas(terakhir())), (403, ("admin1", "POST", "/api/admin/siswa/password-sementara-massal", 403)))

code, a = dev("POST", "/api/admin/wilayah/areas", {"name": "Area Audit"})
cek("buat wilayah tercatat berikut id", terakhir()["note"], f"areas={a['id']}")
dev("DELETE", f"/api/admin/wilayah/areas/{a['id']}")
cek("hapus wilayah tercatat", ringkas(terakhir()), ("ujidev", "DELETE", f"/api/admin/wilayah/areas/{a['id']}", 204))

klien(ip=ip_login())("POST", "/api/admin/login", {"username": "admin1", "password": "salah-total-123"})
cek("login gagal ke akun yang ada tercatat atas akun itu", ringkas(terakhir()), ("admin1", "POST", "/api/admin/login", 401))
klien(ip=ip_login())("POST", "/api/admin/login", {"username": "salahketiksandi123", "password": "x-123456789"})
cek("login nama tak dikenal: isiannya tidak disimpan", (ringkas(terakhir()), terakhir()["actor_id"]), (("", "POST", "/api/admin/login", 401), 0))
masuk_log = klien(ip=ip_login())
masuk_log("POST", "/api/admin/login", {"username": "admin1", "password": PW})
cek("login berhasil tercatat", ringkas(terakhir()), ("admin1", "POST", "/api/admin/login", 200))
masuk_log("POST", "/api/admin/logout", {})
cek("keluar tercatat", ringkas(terakhir()), ("admin1", "POST", "/api/admin/logout", 204))

jumlah = lambda: sql("SELECT count(*) FROM t_audit_log").stdout.strip()
sebelum = jumlah()
klien()("POST", "/api/admin/users", {})
penahan = ip_login()
[coba(penahan, "hantu-audit") for _ in range(8)]
cek("anonim dan yang sudah ditahan pembatas tidak membanjiri log (hanya 5 gagal)", int(jumlah()) - int(sebelum), 5)
adm("GET", "/api/admin/sekolah")
cek("membaca data tidak dicatat", int(jumlah()) - int(sebelum), 5)

semua = sql("SELECT coalesce(string_agg(concat_ws(' ', actor_name, method, path, note), ' | '), '') FROM t_audit_log").stdout
cek("log tanpa password, nama orang, nomor, NISN, atau isian login asing",
    [x for x in (rahasia, PW, "Rahasia", "Nama Audit", "081277770000", "081266660000", "9955000001", "salahketiksandi123", "salah-total-123") if x in semua], [])

for perintah in ("UPDATE t_audit_log SET note='x'", "DELETE FROM t_audit_log", "TRUNCATE t_audit_log"):
    r = sql(perintah)
    cek(f"jejak tidak bisa diubah: {perintah.split()[0]}", (r.returncode != 0, "hanya boleh ditambah" in r.stderr), (True, True))

hal1 = log()[1]
cek("per halaman 50, halaman berikutnya lebih lama", (len(hal1["items"]) <= 50, all(x["id"] < hal1["next"] for x in log(before=hal1["next"])[1]["items"]) if hal1["next"] else True), (True, True))
