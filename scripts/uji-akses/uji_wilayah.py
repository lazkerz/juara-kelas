# Dijalankan dari uji.py (exec) sesudah uji_login.py: akses silang admin Branch / admin Cluster.
# Memakai dev, adm, klien, cek, pesan, akun, daftar, os, subprocess. Semua data fiktif.
psql_w = os.path.join(os.environ["PG_BIN"], "psql")


def sqlw(q):
    return subprocess.run([psql_w, os.environ["DATABASE_URL"], "-v", "ON_ERROR_STOP=1", "-Atc", q], capture_output=True, text=True)


pohon = dev("GET", "/api/admin/wilayah")[1]
region = next(t for a in pohon for t in a["children"] if t["name"].startswith("Territory Dummy"))
bA, bB = region["children"][0], region["children"][1]
cA1, cA2, cB1 = bA["children"][0], bA["children"][1], bB["children"][0]
kA1, kA1b, kA2, kB1 = cA1["children"][0]["id"], cA1["children"][1]["id"], cA2["children"][0]["id"], cB1["children"][0]["id"]


def data_sekolah(npsn, kota, nama="SD Wilayah"):
    return {"npsn": npsn, "name": f"{nama} {npsn}", "education_level": "SD", "city_id": kota, "address": "", "ownership": ""}


def murid_w(n, sekolah, **kw):
    d = dict(nisn=f"93000000{n:02d}", name=f"Murid Wilayah {n}", gender="L", education_level="SD", **{"class": ""},
             telkomsel_number=f"0812555000{n:02d}", status="active", school_id=sekolah)
    d.update(kw)
    return d


SEK, SIS, PIC, GURU = {}, {}, {}, {}
for i, (kunci, kota) in enumerate([("a1", kA1), ("a2", kA2), ("b1", kB1)], 1):
    SEK[kunci] = dev("POST", "/api/admin/sekolah", data_sekolah(f"6600000{i}", kota))[1]["id"]
    SIS[kunci] = dev("POST", "/api/admin/siswa", murid_w(i, SEK[kunci]))[1]["id"]
    PIC[kunci] = dev("POST", f"/api/admin/sekolah/{SEK[kunci]}/pic", {"name": f"PIC {kunci}", "phone": "0800000001", "email": "", "document_role": ""})[1]["id"]
    GURU[kunci] = akun(dev, f"guru-w-{kunci}", "guru", school_id=SEK[kunci])[1]["id"]

# akun wilayah dibuat lewat aplikasi oleh pusat
ID_AKUN = {}
for nama, peran, kw in [("ab-uji", "admin_branch", {"branch_id": bA["id"]}), ("ac-uji", "admin_cluster", {"cluster_id": cA1["id"]})]:
    code, out = akun(adm, nama, peran, **kw)
    cek(f"admin pusat membuat akun {peran}", code, 201)
    ID_AKUN[nama] = out["id"]
    e = dev("GET", "/api/admin/log")[1]["items"][0]
    cek(f"pembuatan {peran} tercatat berikut cakupannya", e["note"], f"akun={out['id']} peran={peran} " + " ".join(f"{k.split('_')[0]}={v}" for k, v in kw.items()))
for pembuat, c in [("superdev", dev), ("admin", adm)]:
    code, out = akun(c, f"wil-{pembuat}", "admin_cluster", cluster_id=cB1["id"])
    cek(f"{pembuat} membuat lalu menghapus akun wilayah", (code, c("DELETE", f"/api/admin/users/{out['id']}")[0]), (201, 204))
for ket, peran, kw, pesan_harap in [("branch tanpa branch", "admin_branch", {}, "Pilih branch untuk akun Admin Branch"),
                                    ("cluster tanpa cluster", "admin_cluster", {}, "Pilih cluster untuk akun Admin Cluster"),
                                    ("branch hanya diberi cluster", "admin_branch", {"cluster_id": cA1["id"]}, "Pilih branch untuk akun Admin Branch")]:
    code, out = akun(adm, "tolak-wil", peran, **kw)
    cek(f"{ket} ditolak", (code, pesan(out)), (400, pesan_harap))
cek("branch yang tidak ada ditolak", akun(adm, "tolak-wil", "admin_branch", branch_id=999999)[0], 400)
nama45, kode46 = "admin1_" + "n" * 38, akun(adm, "admin1_" + "n" * 39, "guru", school_id=SEK["a1"])[0]
c45, o45 = akun(adm, nama45, "guru", school_id=SEK["a1"])
cek("nama pengguna 45 karakter (huruf, garis bawah) diterima, 46 ditolak", (c45, kode46), (201, 400))
adm("DELETE", f"/api/admin/users/{o45['id']}")
code, out = akun(adm, "wil-campur", "admin_cluster", cluster_id=cA2["id"], branch_id=bB["id"], school_id=1)
u = daftar(adm)["wil-campur"]
cek("isian cakupan yang bukan milik perannya diabaikan", (code, u["cluster_id"], u["branch_id"], u["school_id"]), (201, cA2["id"], None, None))
cek("ganti peran cluster jadi branch tanpa branch ditolak", adm("PATCH", f"/api/admin/users/{out['id']}", {"role": "admin_branch"})[0], 400)
cek("ganti peran cluster jadi branch: cakupan lama lepas", (adm("PATCH", f"/api/admin/users/{out['id']}", {"role": "admin_branch", "branch_id": bB["id"]})[0],
    daftar(adm)["wil-campur"]["branch_id"], daftar(adm)["wil-campur"]["cluster_id"]), (204, bB["id"], None))
cek("nama saja diubah: cakupan tetap", (adm("PATCH", f"/api/admin/users/{out['id']}", {"name": "Wil"})[0], daftar(adm)["wil-campur"]["branch_id"]), (204, bB["id"]))
cek("admin pusat tidak bisa menaikkan akun wilayah jadi admin pusat", adm("PATCH", f"/api/admin/users/{out['id']}", {"role": "admin"})[0], 403)
adm("DELETE", f"/api/admin/users/{out['id']}")
cek("guru tidak bisa membuat akun wilayah", klien("guru-uji")("POST", "/api/admin/users", {"username": "tolak-wil", "role": "admin_cluster", "cluster_id": cA1["id"], "password": PW})[0], 403)
for ket, q in [("branch tanpa id", "role='admin_branch'"), ("cluster tanpa id", "role='admin_cluster'"),
               ("admin pusat ber-branch", f"role='admin', id_branch={bA['id']}"), ("peran tak dikenal", "role='admin_region'")]:
    cek(f"DB menolak akun {ket}", sqlw(f"UPDATE m_admins SET {q} WHERE username='admin2'").returncode != 0, True)


ab, ac = klien("ab-uji"), klien("ac-uji")
cek("login admin wilayah membawa cakupannya", [(m["role"], m["branch_id"], m["cluster_id"], m["school_id"]) for m in (c("GET", "/api/admin/me")[1] for c in (ab, ac))],
    [("admin_branch", bA["id"], None, None), ("admin_cluster", None, cA1["id"], None)])


def id_per_tingkat(simpul, tingkat=0, hasil=None):
    hasil = hasil if hasil is not None else [set() for _ in range(5)]
    for n in simpul:
        hasil[tingkat].add(n["id"])
        id_per_tingkat(n["children"], tingkat + 1, hasil)
    return hasil


for label, c, boleh_sek, cluster in [("branch", ab, ("a1", "a2"), bA["children"]), ("cluster", ac, ("a1",), [cA1])]:
    tolak_sek = [k for k in SEK if k not in boleh_sek]
    t = id_per_tingkat(c("GET", "/api/admin/wilayah")[1])
    cek(f"{label}: pohon wilayah hanya jalurnya", (len(t[0]), len(t[1]), t[2], t[3], t[4]),
        (1, 1, {bA["id"]}, {x["id"] for x in cluster}, {k["id"] for x in cluster for k in x["children"]}))

    semua = {s["id"] for s in c("GET", "/api/admin/sekolah")[1]}
    cek(f"{label}: daftar ringkas hanya sekolah wilayahnya", ({SEK[k] for k in boleh_sek} <= semua, {SEK[k] for k in tolak_sek} & semua), (True, set()))
    kunci_ids = {s["id"] for s in dev("GET", "/api/admin/sekolah")[1]}
    cek(f"{label}: daftar jauh lebih kecil dari daftar pusat", len(semua) < len(kunci_ids), True)
    hal = c("GET", "/api/admin/sekolah?page=1&size=50")[1]
    cek(f"{label}: per halaman, total ikut dibatasi", hal["total"], len(semua))
    ber_pic = {s["id"] for s in c("GET", "/api/admin/sekolah?page=1&size=50&q=6600000")[1]["items"] if s["pics"]}
    cek(f"{label}: PIC wilayahnya terlihat, luar wilayah tidak ikut", ber_pic, {SEK[k] for k in boleh_sek})
    cek(f"{label}: mencari NPSN luar wilayah kosong", c("GET", "/api/admin/sekolah?page=1&q=66000003")[1]["total"], 0)

    # siswa
    sw = c("GET", "/api/admin/siswa?q=Murid+Wilayah&size=50")[1]
    cek(f"{label}: daftar siswa hanya wilayahnya", ({s["school_id"] for s in sw["items"]}, sw["total"]), ({SEK[k] for k in boleh_sek}, len(boleh_sek)))
    cek(f"{label}: saringan sekolah luar wilayah kosong", c("GET", f"/api/admin/siswa?school_id={SEK['b1']}")[1]["total"], 0)
    cek(f"{label}: saringan sekolah wilayah sendiri jalan", c("GET", f"/api/admin/siswa?school_id={SEK['a1']}&q=Murid+Wilayah")[1]["total"], 1)
    cek(f"{label}: saringan cluster sendiri jalan, cluster branch lain kosong", [c("GET", f"/api/admin/siswa?cluster_id={k['id']}&q=Murid+Wilayah")[1]["total"] for k in (cA1, cB1)], [1, 0])
    cek(f"pusat ({label}): saringan cluster hanya sekolah cluster itu", [s["school_id"] for s in dev("GET", f"/api/admin/siswa?cluster_id={cB1['id']}&q=Murid+Wilayah")[1]["items"]], [SEK["b1"]])
    cek(f"{label}: detail siswa sendiri", c("GET", f"/api/admin/siswa/{SIS['a1']}")[0], 200)
    asli = {k: dev("GET", f"/api/admin/siswa/{SIS[k]}")[1]["student"] for k in SEK}
    for k in tolak_sek:
        cek(f"{label}: detail siswa {k}: 404", c("GET", f"/api/admin/siswa/{SIS[k]}")[0], 404)
        cek(f"{label}: ubah siswa {k} (sekolah asalnya di isian): 403", c("PATCH", f"/api/admin/siswa/{SIS[k]}", dict(asli[k], name="Diubah"))[0], 403)
        cek(f"{label}: tarik siswa {k} ke sekolah sendiri: 404", c("PATCH", f"/api/admin/siswa/{SIS[k]}", dict(asli[k], school_id=SEK["a1"], name="Diubah"))[0], 404)
        cek(f"{label}: lempar siswa sendiri ke sekolah {k}: 403", c("PATCH", f"/api/admin/siswa/{SIS['a1']}", dict(asli["a1"], school_id=SEK[k]))[0], 403)
        cek(f"{label}: password sementara siswa {k}: 404", c("POST", f"/api/admin/siswa/{SIS[k]}/password-sementara", {})[0], 404)
    cek(f"{label}: tidak ada siswa yang berubah", {k: dev("GET", f"/api/admin/siswa/{SIS[k]}")[1]["student"] for k in SEK}, asli)
    cek(f"{label}: ubah siswa sendiri", c("PATCH", f"/api/admin/siswa/{SIS['a1']}", asli["a1"])[0], 200)
    cek(f"{label}: password sementara siswa sendiri", c("POST", f"/api/admin/siswa/{SIS['a1']}/password-sementara", {})[0], 200)
    # tambah/impor siswa di wilayah sendiri diuji di uji_tahap234.py (admin Branch dan Cluster, rauf 2026-12-06)

    # sekolah
    foto = lambda: sqlw("SELECT md5(string_agg(concat_ws(',', id_school, npsn, name, id_city), ';' ORDER BY id_school)) FROM m_schools").stdout
    awal = foto()
    for k in tolak_sek:
        kota_asli = {"a2": kA2, "b1": kB1}[k]
        nomor = {"a2": "66000002", "b1": "66000003"}[k]
        cek(f"{label}: ubah sekolah {k}: 404", c("PATCH", f"/api/admin/sekolah/{SEK[k]}", data_sekolah(nomor, kota_asli, "Diubah"))[0], 404)
        cek(f"{label}: tarik sekolah {k} ke kota sendiri: 404 atau ditolak", c("PATCH", f"/api/admin/sekolah/{SEK[k]}", data_sekolah(nomor, kA1, "Diubah"))[0], 404)
        cek(f"{label}: buat sekolah di kota {k}: 403", c("POST", "/api/admin/sekolah", data_sekolah("66009999", kota_asli))[0], 403)
    for ket, kota in [("lain di wilayah sendiri", kA1b), ("luar wilayah", kB1)]:
        cek(f"{label}: pindah sekolah ke kota {ket} ditolak", c("PATCH", f"/api/admin/sekolah/{SEK['a1']}", data_sekolah("66000001", kota))[0], 403)
    cek(f"{label}: hapus sekolah luar wilayah: 404", [c("DELETE", f"/api/admin/sekolah/{SEK[k]}")[0] for k in tolak_sek], [404] * len(tolak_sek))
    cek(f"{label}: hapus sekolah sendiri yang masih punya siswa dan guru: 409", [c("DELETE", f"/api/admin/sekolah/{SEK[k]}")[0] for k in boleh_sek], [409] * len(boleh_sek))
    cek(f"{label}: semua penolakan tidak mengubah sekolah", foto(), awal)
    cek(f"{label}: ubah sekolah sendiri", c("PATCH", f"/api/admin/sekolah/{SEK['a1']}", data_sekolah("66000001", kA1, "SD Diperbarui"))[0], 200)
    nomor_baru = "66000011" if label == "branch" else "66000012"
    code, out = c("POST", "/api/admin/sekolah", data_sekolah(nomor_baru, kA1))
    cek(f"{label}: buat sekolah di kota sendiri", code, 200)
    cek(f"{label}: sekolah baru buatan sendiri bisa dihapus sendiri", c("DELETE", f"/api/admin/sekolah/{out['id']}")[0], 204)

    # PIC
    isi_pic = {"name": "PIC Diubah", "phone": "0800000002", "email": "", "document_role": ""}
    foto_pic = lambda: sqlw("SELECT md5(string_agg(concat_ws(',', id_pic, id_school, name, phone), ';' ORDER BY id_pic)) FROM m_school_pics").stdout
    awal = foto_pic()
    for k in tolak_sek:
        cek(f"{label}: tambah/ubah/hapus PIC {k}: 404", (c("POST", f"/api/admin/sekolah/{SEK[k]}/pic", isi_pic)[0], c("PATCH", f"/api/admin/pic/{PIC[k]}", isi_pic)[0], c("DELETE", f"/api/admin/pic/{PIC[k]}")[0]), (404, 404, 404))
    cek(f"{label}: PIC luar wilayah utuh", foto_pic(), awal)
    code, out = c("POST", f"/api/admin/sekolah/{SEK['a1']}/pic", isi_pic)
    cek(f"{label}: tambah, ubah, hapus PIC sendiri", (code, c("PATCH", f"/api/admin/pic/{out['id']}", isi_pic)[0], c("DELETE", f"/api/admin/pic/{out['id']}")[0]), (201, 204, 204))

    # akun guru
    d = daftar(c)
    # admin Branch mengelola admin Cluster di branch-nya (ac-uji ada di branch A); admin Cluster tidak menyentuh admin Branch
    cek(f"{label}: akun admin wilayah lain", c("PATCH", f"/api/admin/users/{ID_AKUN['ac-uji' if label == 'branch' else 'ab-uji']}", {"name": "Akun Uji"})[0], 204 if label == "branch" else 404)
    nama_saya = "ab-uji" if label == "branch" else "ac-uji"
    cek(f"{label}: daftar akun hanya guru (dan admin Cluster bagi Branch) wilayahnya + dirinya", ({x["role"] for n, x in d.items() if n != nama_saya}, {f"guru-w-{k}" for k in boleh_sek} <= set(d), {f"guru-w-{k}" for k in tolak_sek} & set(d)), ({"guru"} | ({"admin_cluster"} if label == "branch" else set()), True, set()))
    cek(f"{label}: semua guru yang terlihat ada di wilayahnya", {x["school_id"] for n, x in d.items() if n != nama_saya and x["role"] == "guru"} - semua, set())
    dilarang = ("admin", "superadmin", "superdev", "admin_branch") + (() if label == "branch" else ("admin_cluster",))  # admin Branch boleh membuat admin Cluster (uji_hierarki.py)
    cek(f"{label}: tidak bisa membuat peran di luar haknya", [akun(c, "tolak-wil", p)[0] for p in dilarang], [403] * len(dilarang))
    for k in tolak_sek:
        cek(f"{label}: buat guru di sekolah {k}: 403", akun(c, "tolak-wil", "guru", school_id=SEK[k])[0], 403)
        cek(f"{label}: ubah, ganti sandi, hapus guru {k}: 404", (c("PATCH", f"/api/admin/users/{GURU[k]}", {"name": "x"})[0], c("PATCH", f"/api/admin/users/{GURU[k]}", {"school_id": SEK["a1"]})[0],
                                                                  c("POST", f"/api/admin/users/{GURU[k]}/password", {"new_password": "SandiBaru-123"})[0], c("DELETE", f"/api/admin/users/{GURU[k]}")[0]), (404, 404, 404, 404))
        cek(f"{label}: pindahkan guru sendiri ke sekolah {k}: 403", c("PATCH", f"/api/admin/users/{GURU['a1']}", {"school_id": SEK[k]})[0], 403)
    cek(f"{label}: guru tidak berubah", {k: daftar(dev)[f"guru-w-{k}"]["school_id"] for k in SEK}, SEK)
    cek(f"{label}: akun pusat tidak bisa disentuh", c("DELETE", f"/api/admin/users/{daftar(dev)['admin2']['id']}")[0], 404)
    code, out = akun(c, f"guru-baru-{label}", "guru", school_id=SEK["a1"])
    cek(f"{label}: buat, ubah, ganti sandi, hapus guru sendiri", (code, c("PATCH", f"/api/admin/users/{out['id']}", {"name": "Guru Baru"})[0],
        c("POST", f"/api/admin/users/{out['id']}/password", {"new_password": "SandiBaru-123"})[0], c("DELETE", f"/api/admin/users/{out['id']}")[0]), (201, 204, 204, 204))

    # khusus pusat tetap tertutup; soal dan kunci kompetisi pusat tidak terlihat
    cek(f"{label}: log, monitor, otp tertutup", {c("GET", p)[0] for p in ("/api/admin/log", "/api/admin/monitor", "/api/admin/otp")}, {403})
    cek(f"{label}: soal dan pratinjau kompetisi pusat: 404", {c("GET", p)[0] for p in ("/api/admin/kompetisi/1/soal", "/api/admin/kompetisi/1/pratinjau")}, {404})
    cek(f"{label}: ubah struktur wilayah ditolak", c("POST", "/api/admin/wilayah/areas", {"name": "x"})[0], 403)

# cakupan dibaca dari DB di setiap permintaan: dipindah = langsung berlaku pada sesi yang sama
sqlw(f"UPDATE m_admins SET id_cluster={int(cB1['id'])} WHERE username='ac-uji'")
cek("cluster dipindah: sesi lama langsung memakai cakupan baru", (ac("GET", f"/api/admin/siswa/{SIS['a1']}")[0], ac("GET", f"/api/admin/siswa/{SIS['b1']}")[0]), (404, 200))
sqlw(f"UPDATE m_admins SET id_cluster={int(cA1['id'])} WHERE username='ac-uji'")
# sekolah dipindah pusat ke luar wilayah: langsung hilang dari admin wilayah
adm("PATCH", f"/api/admin/sekolah/{SEK['a1']}", data_sekolah("66000001", kB1))
cek("sekolah dipindah pusat: hilang dari branch dan cluster lama", [c("GET", f"/api/admin/siswa/{SIS['a1']}")[0] for c in (ab, ac)], [404, 404])
adm("PATCH", f"/api/admin/sekolah/{SEK['a1']}", data_sekolah("66000001", kA1))
# wilayah yang masih punya admin tidak bisa dihapus
kosong = dev("POST", "/api/admin/wilayah/clusters", {"name": "Cluster Kosong Uji", "parent_id": bA["id"]})[1]["id"]
sqlw(f"UPDATE m_admins SET id_cluster={int(kosong)} WHERE username='ac-uji'")
cek("cluster yang masih punya admin tidak bisa dihapus", dev("DELETE", f"/api/admin/wilayah/clusters/{kosong}")[0], 409)
cek("cluster tanpa kota: admin tidak melihat apa pun", (ac("GET", "/api/admin/sekolah")[1], ac("GET", "/api/admin/siswa")[1]["total"], ac("GET", "/api/admin/wilayah")[1][0]["name"] != ""), ([], 0, True))
sqlw(f"UPDATE m_admins SET id_cluster={int(cA1['id'])} WHERE username='ac-uji'")
