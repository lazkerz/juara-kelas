# Dijalankan dari uji.py (exec) paling akhir sebelum matriks rute: tambah siswa, hapus sekolah, dan mapel per wilayah. Memakai ab, ac, dev, adm, SEK, bA, bB, cA1,
# murid_w, akun, klien, sqlw, cek, guru_a, ab2 (dari uji_gambar_wilayah.py).
# Aturan: admin Branch menambah/impor siswa dan menghapus sekolah hanya di wilayahnya; admin Cluster juga menambah/impor siswa di clusternya (rauf 2026-12-06) dan boleh menghapus sekolah di
# clusternya; mapel baru milik wilayah pembuatnya (nama tetap unik per jenjang di semua pemilik).
# --- tambah siswa ---
nisn_baru = lambda n: dict(murid_w(80 + n, SEK["a1"]), nisn=f"9399000{n:03d}", telkomsel_number=f"0812777{n:04d}")
cek("admin Branch menambah siswa di sekolah wilayahnya", [ab("POST", "/api/admin/siswa", dict(nisn_baru(i), school_id=SEK[k]))[0] for i, k in ((1, "a1"), (2, "a2"))], [201, 201])
cek("admin Branch menambah siswa di luar wilayah ditolak", ab("POST", "/api/admin/siswa", dict(nisn_baru(3), school_id=SEK["b1"]))[0], 403)
cek("admin pusat menambah siswa di sekolah mana pun", adm("POST", "/api/admin/siswa", dict(nisn_baru(4), school_id=SEK["b1"]))[0], 201)
cek("admin Cluster menambah siswa di clusternya, di luar clusternya ditolak", (ac("POST", "/api/admin/siswa", dict(nisn_baru(5), school_id=SEK["a1"], telkomsel_number=""))[0], ac("POST", "/api/admin/siswa", dict(nisn_baru(6), school_id=SEK["b1"]))[0]), (201, 403))
cek("admin Cluster mengisi nomor siswa ditolak, admin Branch boleh (nomor hanya dari verifikasi untuk Cluster/guru)", ac("POST", "/api/admin/siswa", dict(nisn_baru(7), school_id=SEK["a1"]))[0], 403)
cek("impor CSV: admin Branch di wilayahnya lolos ke pemeriksaan isi, luar wilayah 404", (ab("POST", "/api/admin/siswa/impor", {"school_id": SEK["a1"], "csv": "x"})[0], ab("POST", "/api/admin/siswa/impor", {"school_id": SEK["b1"], "csv": "x"})[0]), (200, 404))
cek("impor CSV: admin Cluster di clusternya lolos ke pemeriksaan isi, luar cluster 404", (ac("POST", "/api/admin/siswa/impor", {"school_id": SEK["a1"], "csv": "x"})[0], ac("POST", "/api/admin/siswa/impor", {"school_id": SEK["b1"], "csv": "x"})[0]), (200, 404))
ada = lambda call: [n in call("GET", "/api/admin/siswa/ekspor", teks=True)[1] for n in ("9399000001", "9399000004", "9399000005")]  # a1, b1 (luar), a1
cek("ekspor: admin Branch hanya wilayahnya, Cluster hanya clusternya, pusat semua", (ada(ab)[:2], ada(ac)[1:], ada(adm)[:2]), ([True, False], [False, True], [True, True]))
sqlw("DELETE FROM m_student_credentials WHERE id_student IN (SELECT id_student FROM m_students WHERE nisn LIKE '9399000%'); DELETE FROM m_students WHERE nisn LIKE '9399000%'")

# --- mapel per wilayah ---
level = "SD"  # sekolah uji wilayah berjenjang SD
mapel = lambda c: {(s["name"], s["education_level"]): s for s in c("GET", "/api/admin/mapel")[1]}
buat = lambda c, nama: c("POST", "/api/admin/mapel", {"name": nama, "education_level": level})
cek("admin Branch A membuat mapel branch", buat(ab, "Mapel Uji Branch A")[0], 201)
cek("admin Cluster A1 membuat mapel cluster", buat(ac, "Mapel Uji Cluster A1")[0], 201)
cek("admin pusat membuat mapel pusat", buat(adm, "Mapel Uji Pusat")[0], 201)
cek("guru tidak bisa membuat mapel", buat(guru_a, "Mapel Uji Guru")[0], 403)
pemilik = lambda c, nama: mapel(c).get((nama, level), {}).get("owner")
cek("pemilik tercatat (dilihat admin pusat)", [pemilik(adm, n) for n in ("Mapel Uji Branch A", "Mapel Uji Cluster A1", "Mapel Uji Pusat")], ["branch", "cluster", "pusat"])
cek("admin Branch A melihat milik branch dan cluster di branch-nya + pusat", [pemilik(ab, n) for n in ("Mapel Uji Branch A", "Mapel Uji Cluster A1", "Mapel Uji Pusat")], ["branch", "cluster", "pusat"])
cek("admin Cluster A1 dan guru A1: milik branch induk, cluster sendiri, pusat", [[pemilik(c, n) for n in ("Mapel Uji Branch A", "Mapel Uji Cluster A1", "Mapel Uji Pusat")] for c in (ac, guru_a)], [["branch", "cluster", "pusat"]] * 2)
cek("branch lain dan gurunya hanya melihat pusat", [[pemilik(c, n) for n in ("Mapel Uji Branch A", "Mapel Uji Cluster A1", "Mapel Uji Pusat")] for c in (ab2, guru_b)], [[None, None, "pusat"]] * 2)
cek("superdev melihat semua", [pemilik(dev, n) for n in ("Mapel Uji Branch A", "Mapel Uji Cluster A1", "Mapel Uji Pusat")], ["branch", "cluster", "pusat"])
cek("nama mapel tetap unik di semua pemilik (409)", [buat(ab2, "Mapel Uji Branch A")[0], buat(ab, "Mapel Uji Pusat")[0], buat(adm, "Mapel Uji Branch A")[0]], [409, 409, 409])

# mapel wilayah dalam kompetisi: hanya yang terlihat oleh pembuat kompetisi
ids = {n: mapel(adm)[(n, level)]["id"] for n in ("Mapel Uji Branch A", "Mapel Uji Pusat")}
isi = {"name": "Kompetisi mapel wilayah", "education_level": level, "total_question": 3, "duration_minutes": 10, "start_date": "2027-01-01", "end_date": "2027-01-02",
       "weight_easy": 1, "weight_medium": 2, "weight_hard": 3, "weight_very_hard": 4, "kind": "challenge", "mix": False, "points_by_difficulty": True,
       "subjects": [{"subject_id": ids["Mapel Uji Branch A"], "count": 3}]}
code, out = ab("POST", "/api/admin/kompetisi", dict(isi, school_ids=[SEK["a1"]]))
cek("admin Branch A memakai mapel branch-nya dalam kompetisi", code, 200)
if code == 200:
    ab("DELETE", f"/api/admin/kompetisi/{out['id']}")
else:
    print(out)
code, out = ab2("POST", "/api/admin/kompetisi", dict(isi, school_ids=[SEK["b1"]]))
cek("admin Branch B memakai mapel branch A ditolak", (code, "wilayah Anda" in (out or {}).get("error", "")), (400, True))
code, out = ab2("POST", "/api/admin/kompetisi", dict(isi, school_ids=[SEK["b1"]], subjects=[{"subject_id": ids["Mapel Uji Pusat"], "count": 3}]))
cek("admin Branch B memakai mapel pusat dalam kompetisi", code, 200)
if code == 200:
    ab2("DELETE", f"/api/admin/kompetisi/{out['id']}")
code, out = adm("POST", "/api/admin/kompetisi", dict(isi, school_ids=[SEK["a1"]]))
cek("admin pusat boleh memakai mapel wilayah mana pun", code, 200)
if code == 200:
    adm("DELETE", f"/api/admin/kompetisi/{out['id']}")
# bersih: mapel uji (belum dipakai soal)
sqlw("DELETE FROM m_topics WHERE id_subject IN (SELECT id_subject FROM m_subjects WHERE name LIKE 'Mapel Uji %'); DELETE FROM m_subjects WHERE name LIKE 'Mapel Uji %'")
