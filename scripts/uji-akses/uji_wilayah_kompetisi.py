# Dijalankan dari uji.py (exec) sesudah uji_lihat.py: admin Branch/Cluster hanya mengelola kompetisi yang pesertanya
# SELURUHNYA di wilayahnya, dan dashboard hanya memuat wilayahnya. Memakai ab, ac, dev, SEK, SIS, sqlw, satu, kompetisi, soal, cek.
MILIK_A1 = kompetisi("Milik A1 wk", "draft", "SD", False, [SEK["a1"]])
MILIK_A2 = kompetisi("Milik A2 wk", "draft", "SD", False, [SEK["a2"]])
LUAR = kompetisi("Luar B1 wk", "draft", "SD", False, [SEK["b1"]])
CAMPUR = kompetisi("Campur A1 B1 wk", "active", "SD", False, [SEK["a1"], SEK["b1"]])
SEMUA = kompetisi("Semua sekolah wk", "active", "SD", True)
KOSONG = kompetisi("Tanpa sekolah wk", "draft", "SD", False)
Q = {k: soal(k, f"SOAL-WK-{k}") for k in (MILIK_A1, MILIK_A2, LUAR, CAMPUR, SEMUA, KOSONG)}
for label, c, milik in [("branch", ab, {MILIK_A1, MILIK_A2}), ("cluster", ac, {MILIK_A1})]:
    for k, q in Q.items():
        dapat = (c("GET", f"/api/admin/kompetisi/{k}/soal")[0], c("GET", f"/api/admin/kompetisi/{k}/pratinjau")[0], c("GET", f"/api/admin/soal/{q}/gambar")[0] != 403)
        if k in milik:
            cek(f"{label}: soal+kunci kompetisi sendiri {k} terbuka", dapat[:2], (200, 200))
        else:
            cek(f"{label}: soal, pratinjau, ubah, hapus, status, impor kompetisi {k}: 404", (dapat[:2],
                {c(m, p, {})[0] for m, p in [("POST", f"/api/admin/kompetisi/{k}/soal"), ("PATCH", f"/api/admin/soal/{q}"), ("DELETE", f"/api/admin/soal/{q}"),
                 ("PATCH", f"/api/admin/kompetisi/{k}"), ("PATCH", f"/api/admin/kompetisi/{k}/status"), ("DELETE", f"/api/admin/kompetisi/{k}"),
                 ("POST", f"/api/admin/kompetisi/{k}/impor")]}), ((404, 404), {404}))
    daftar_c = {x["id"]: x for x in c("GET", "/api/admin/kompetisi")[1]}
    cek(f"{label}: milik sendiri bisa dikelola", {k for k, x in daftar_c.items() if k in Q and not x["view_only"]}, milik)
    cek(f"{label}: yang hanya diikuti tanpa kode, sekolah, atau jumlah soal", [(daftar_c[k]["view_only"], daftar_c[k]["school_ids"], daftar_c[k]["questions"], daftar_c[k]["join_code"]) for k in (CAMPUR, SEMUA)], [(True, [], 0, "")] * 2)
    cek(f"{label}: kompetisi luar dan tanpa sekolah tidak terdaftar", {LUAR, KOSONG} & set(daftar_c), set())

    isi = {"name": f"Buatan {label}", "education_level": "SD", "total_question": 5, "duration_minutes": 10, "start_date": "2027-01-01", "end_date": "2027-01-02",
           "weight_easy": 1, "weight_medium": 2, "weight_hard": 3, "weight_very_hard": 4, "subjects": [], "kind": "challenge"}
    for ket, tambah, kode in [("tanpa sekolah", {}, 400), ("sekolah kosong", {"school_ids": []}, 400), ("sekolah luar", {"school_ids": [SEK["b1"]]}, 403),
                              ("campur dengan luar", {"kind": "kompetisi", "school_ids": [SEK["a1"], SEK["b1"]]}, 403),
                              ("semua sekolah", {"kind": "kompetisi", "all_schools": True}, 403), ("jenjang beda", {"school_ids": [SEK["a1"]], "education_level": "SMA"}, 400)]:
        cek(f"{label}: buat {ket} ditolak", c("POST", "/api/admin/kompetisi", dict(isi, **tambah))[0], kode)
    for jenis in ("challenge", "kompetisi"):
        code, out = c("POST", "/api/admin/kompetisi", dict(isi, kind=jenis, school_ids=[SEK["a1"]]))
        cek(f"{label}: buat {jenis} untuk sekolah sendiri", code, 200)
        if code != 200:
            print(out)
            continue
        baru = out["id"]
        cek(f"{label}: {jenis} buatan sendiri: tidak bisa diperluas ke luar wilayah", [c("PATCH", f"/api/admin/kompetisi/{baru}", dict(isi, kind=jenis, **t))[0] for t in
            ({"school_ids": [SEK["b1"]]}, {"school_ids": []}, {"all_schools": True})], [403, 400, 403])
        cek(f"{label}: {jenis} buatan sendiri: ubah lalu hapus", (c("PATCH", f"/api/admin/kompetisi/{baru}", dict(isi, kind=jenis, school_ids=[SEK["a1"]]))[0], c("DELETE", f"/api/admin/kompetisi/{baru}")[0]), (200, 204))

    d = c("GET", "/api/admin/dashboard")[1]
    sekolah_c = {x["id"] for x in c("GET", "/api/admin/sekolah")[1]}
    cek(f"{label}: dashboard jumlah sekolah dan siswa = cakupannya", (d["school"]["schools"], d["school"]["students"]), (len(sekolah_c), c("GET", "/api/admin/siswa?size=1")[1]["total"]))
    cek(f"{label}: dashboard rincian satu tingkat di bawah, berjumlah sama", (d["school"]["group_by"], sum(x["count"] for x in d["school"]["by_territory"]), d["school"]["scope_name"] != ""),
        ("Cluster" if label == "branch" else "Kota", d["school"]["students"], True))
    nama = {x["id"] for x in d["competition"]["list"]}
    cek(f"{label}: dashboard tanpa kompetisi luar wilayah", (milik <= nama, {LUAR, KOSONG} & nama), (True, set()))

pusat = dev("GET", "/api/admin/dashboard")[1]
cek("pusat: dashboard memuat semuanya", (set(Q) <= {x["id"] for x in pusat["competition"]["list"]}, pusat["school"]["group_by"], pusat["school"]["scope_name"]), (True, "Region", ""))
cek("guru: dashboard hanya sekolahnya", (gA("GET", "/api/admin/dashboard")[1]["school"]["schools"], gA("GET", "/api/admin/dashboard")[1]["school"]["group_by"]), (1, "Sekolah"))
for x in Q:
    sqlw(f"DELETE FROM m_question_options WHERE id_question IN (SELECT id_question FROM m_questions WHERE id_competition={x}); DELETE FROM m_questions WHERE id_competition={x}; "
         f"DELETE FROM m_competition_schools WHERE id_competition={x}; DELETE FROM m_competitions WHERE id_competition={x}")
