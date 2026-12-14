# Dijalankan dari uji.py (exec) sesudah uji_wilayah.py (memakai ab, ac, gA..., SEK, SIS, murid_w, dev, adm, klien, sqlw).
nilai = lambda q: sqlw(q).stdout.strip()
penuh = lambda i: tuple(nilai(f"SELECT nisn||'|'||telkomsel_number FROM m_students WHERE id_student={int(i)}").split("|"))
sid = SIS["a1"]
nisn, hp = penuh(sid)
gw = klien("guru-w-a1")
samar_hp = hp[:4] + "•" * (len(hp) - 7) + hp[-3:]

SEMUA_PERAN = [("superdev", dev), ("admin", adm), ("branch", ab), ("cluster", ac), ("guru", gw)]
for label, c in SEMUA_PERAN:
    st = c("GET", f"/api/admin/siswa/{sid}")[1]["student"]
    cek(f"{label}: nomor WhatsApp dan NISN utuh di detail (rauf 2026-12-03)", (st["telkomsel_number"], st["nisn"]), (hp, nisn))
    cek(f"{label}: nomor penuh ikut di detail", hp in json.dumps(c("GET", f"/api/admin/siswa/{sid}")[1]), True)
    cek(f"{label}: daftar menampilkan nomor penuh (rauf 2026-12-03)", hp in json.dumps(c("GET", "/api/admin/siswa?q=Murid+Wilayah&size=50")[1]), True)
    cek(f"{label}: cari awalan NISN jalan", c("GET", f"/api/admin/siswa?q={nisn[:9]}")[1]["total"] >= 1, True)

for label, c in SEMUA_PERAN:
    code, out = c("POST", f"/api/admin/siswa/{sid}/nomor", {})
    cek(f"{label}: membuka nomor satu siswa", (code, out.get("telkomsel_number")), (200, hp))
    e = dev("GET", "/api/admin/log")[1]["items"][0]
    cek(f"{label}: pembukaan nomor tercatat tanpa nomornya", (e["path"], e["status"], e["note"], hp in json.dumps(e)), (f"/api/admin/siswa/{sid}/nomor", 200, "buka nomor siswa", False))
cek("branch, cluster, guru: nomor siswa luar cakupan 404", [c("POST", f"/api/admin/siswa/{SIS['b1']}/nomor", {})[0] for c in (ab, ac, gw)], [404, 404, 404])
cek("tanpa login: tidak bisa membuka nomor", klien()("POST", f"/api/admin/siswa/{sid}/nomor", {})[0], 401)

# menyimpan formulir yang masih berisi nilai tersamar atau kosong tidak merusak data asli
for label, c in [("branch", ab), ("cluster", ac), ("guru", gw)]:
    form = c("GET", f"/api/admin/siswa/{sid}")[1]["student"]
    cek(f"{label}: simpan formulir tersamar apa adanya", (c("PATCH", f"/api/admin/siswa/{sid}", dict(form, **{"class": "5A"}))[0], penuh(sid)), (200, (nisn, hp)))
    cek(f"{label}: nomor kosong = tidak diubah", (c("PATCH", f"/api/admin/siswa/{sid}", dict(form, telkomsel_number=""))[0], penuh(sid)), (200, (nisn, hp)))
form = ab("GET", f"/api/admin/siswa/{sid}")[1]["student"]
cek("branch: bisa mengganti nomor dengan nomor baru yang sah", (ab("PATCH", f"/api/admin/siswa/{sid}", dict(form, telkomsel_number="081355500099"))[0], penuh(sid)), (200, (nisn, "6281355500099")))
ab("PATCH", f"/api/admin/siswa/{sid}", dict(form, telkomsel_number=hp))
cek("nomor dikembalikan", penuh(sid), (nisn, hp))
# siswa yang sedang login = orang luar bagi panel: dipakai lagi di matriks semua rute
pelajar_luar = klien(ip=ip_acak())
pw_sementara = dev("POST", f"/api/admin/siswa/{SIS['a2']}/password-sementara", {})[1]["password"]
pelajar_luar("POST", "/api/siswa/masuk", {"nisn": penuh(SIS["a2"])[0], "password": pw_sementara})
pelajar_luar("POST", "/api/siswa/password", {"password": SANDI})
wa_ok(penuh(SIS["a2"])[0])
cek("sesi siswa untuk uji orang luar aktif", pelajar_luar("GET", "/api/siswa/me")[0], 200)

# tanpa nomor (rauf 2026-12-06): boleh ditambah; wajib verifikasi WhatsApp saat masuk (412 di semua rute siswa kecuali rute nomor)
kode, tn = dev("POST", "/api/admin/siswa", murid_w(60, SEK["a1"], telkomsel_number=""))
cek("tambah siswa tanpa nomor diterima", kode, 201)
nisn_tn = nilai(f"SELECT nisn FROM m_students WHERE id_student={int(tn['id'])}")
cek("nomor tersimpan NULL, bukan teks kosong", nilai(f"SELECT telkomsel_number IS NULL FROM m_students WHERE id_student={int(tn['id'])}"), "t")
cek("siswa kedua tanpa nomor tidak bentrok UNIQUE", dev("POST", "/api/admin/siswa", murid_w(61, SEK["a1"], telkomsel_number=""))[0], 201)
cek("detail siswa tanpa nomor terbaca", dev("GET", f"/api/admin/siswa/{tn['id']}")[0], 200)
cek("ubah siswa tanpa nomor (nomor tetap kosong)", dev("PATCH", f"/api/admin/siswa/{tn['id']}", murid_w(60, SEK["a1"], telkomsel_number="", nisn=nisn_tn))[0], 200)
pw_tn = dev("POST", f"/api/admin/siswa/{tn['id']}/password-sementara", {})[1]["password"]
st = klien(ip=ip_acak())
kode, out = st("POST", "/api/siswa/masuk", {"nisn": nisn_tn, "password": pw_tn})
cek("masuk siswa tanpa nomor: wajib ganti password + verifikasi nomor", (kode, out.get("must_change"), out.get("must_verify_phone")), (200, True, True))
cek("sebelum ganti password: 428", st("GET", "/api/kuis")[0], 428)
cek("ganti password", st("POST", "/api/siswa/password", {"password": SANDI})[0], 204)
cek("sesudah ganti password tanpa nomor: 412", st("GET", "/api/kuis")[0], 412)
cek("rute verifikasi nomor tetap terbuka", st("GET", "/api/siswa/nomor")[0], 200)
