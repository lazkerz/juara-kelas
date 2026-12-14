# Dijalankan dari uji.py (exec) sesudah uji_samar.py: soal/kompetisi hanya-lihat untuk admin wilayah (memakai ab, ac, SEK, sqlw, dev, gA, klien).
satu = lambda q: sqlw(q).stdout.strip().split("\n")[0]
KUNCI_TERLARANG = ("is_correct", "correct", "explanation", "point", "flags", "source", "difficulty", "join_code", "kunci", "school_ids")


def semua_kunci(x, hasil=None):
    hasil = set() if hasil is None else hasil
    if isinstance(x, dict):
        for k, v in x.items():
            hasil.add(k)
            semua_kunci(v, hasil)
    elif isinstance(x, list):
        for v in x:
            semua_kunci(v, hasil)
    return hasil


def kompetisi(nama, status, jenjang, semua, sekolah=()):
    cid = int(satu(f"INSERT INTO m_competitions (name, education_level, status, all_schools, kind, total_question, duration_minutes, public_code, start_date, end_date, points_base, points_max) "
                   f"VALUES ('{nama}', '{jenjang}', '{status}', {str(semua).lower()}, 'kompetisi', 1, 10, 'uji{abs(hash(nama)) % 10**7:07d}', current_date, current_date + 1, 100, 200) RETURNING id_competition"))
    for s in sekolah:
        sqlw(f"INSERT INTO m_competition_schools (id_competition, id_school) VALUES ({cid}, {s})")
    return cid


def soal(cid, teks, status="published"):
    topik = satu("SELECT id_topic FROM m_topics ORDER BY id_topic LIMIT 1") or satu("INSERT INTO m_topics (id_subject, name) SELECT id_subject, 'Topik Uji' FROM m_subjects LIMIT 1 RETURNING id_topic")
    qid = int(satu(f"INSERT INTO m_questions (id_competition, id_topic, difficulty, question_text, explanation, point, status, source) "
                   f"VALUES ({cid}, {topik}, 'easy', '{teks}', 'PEMBAHASAN-RAHASIA', 7, '{status}', 'manual') RETURNING id_question"))
    for label, benar in (("A", "false"), ("B", "true")):
        r = sqlw(f"INSERT INTO m_question_options (id_question, option_label, option_text, is_correct) VALUES ({qid}, '{label}', 'Pilihan {label}', {benar})")
        assert r.returncode == 0, r.stderr
    return qid


KA = kompetisi("Lihat A1 khusus uji", "active", "SD", False, [SEK["a1"]])
KB = kompetisi("Lihat B1 khusus uji", "active", "SD", False, [SEK["b1"]])
KD = kompetisi("Lihat draf  uji-draf", "draft", "SD", False, [SEK["a1"]])
qa, qdraf, qb, qd = soal(KA, "SOAL-WILAYAH-A"), soal(KA, "SOAL-BELUM-TERBIT", "draft"), soal(KB, "SOAL-WILAYAH-B"), soal(KD, "SOAL-DRAF")

for label, c in [("branch", ab), ("cluster", ac)]:
    daftar_k = c("GET", "/api/admin/lihat/kompetisi")[1]
    ids = {x["id"] for x in daftar_k}
    cek(f"{label}: daftar memuat kompetisi wilayahnya saja, tanpa draf", (KA in ids, KB in ids, KD in ids), (True, False, False))
    cek(f"{label}: daftar tanpa kolom pengelola", semua_kunci(daftar_k) & set(KUNCI_TERLARANG), set())
    code, out = c("GET", f"/api/admin/lihat/kompetisi/{KA}")
    teks = json.dumps(out)
    cek(f"{label}: melihat soal terbit berikut pilihannya", (code, [q["text"] for q in out["questions"]], [o["label"] for o in out["questions"][0]["options"]]), (200, ["SOAL-WILAYAH-A"], ["A", "B"]))
    cek(f"{label}: tidak ada kolom kunci, pembahasan, poin, atau catatan pengelola", semua_kunci(out) & set(KUNCI_TERLARANG), set())
    cek(f"{label}: isi pembahasan dan soal belum terbit tidak ikut", [x for x in ("PEMBAHASAN-RAHASIA", "SOAL-BELUM-TERBIT") if x in teks], [])
    cek(f"{label}: tiap pilihan hanya label dan teks", {frozenset(o) for q in out["questions"] for o in q["options"]}, {frozenset({"label", "text"})})
    cek(f"{label}: kompetisi luar wilayah, draf, dan tak ada: 404", [c("GET", f"/api/admin/lihat/kompetisi/{x}")[0] for x in (KB, KD, 999999, 0)], [404] * 4)
    cek(f"{label}: gambar soal luar wilayah, draf, belum terbit: 404", [c("GET", f"/api/admin/lihat/soal/{x}/gambar")[0] for x in (qb, qd, qdraf, 999999)], [404] * 4)
    cek(f"{label}: rute pengelola kompetisi luar wilayah tertutup", {c(m, p, None if m == "GET" else {})[0] for m, p in [
        ("GET", f"/api/admin/kompetisi/{KB}/soal"), ("GET", f"/api/admin/kompetisi/{KB}/pratinjau"), ("GET", f"/api/admin/soal/{qb}/gambar"),
        ("POST", f"/api/admin/kompetisi/{KB}/soal"), ("PATCH", f"/api/admin/soal/{qb}"), ("DELETE", f"/api/admin/soal/{qb}"),
        ("PATCH", f"/api/admin/kompetisi/{KB}/status"), ("DELETE", f"/api/admin/kompetisi/{KB}")]}, {404})
cek("guru dan orang luar tidak memakai rute lihat", [c("GET", "/api/admin/lihat/kompetisi")[0] for c in (gA, klien(), pelajar_luar)], [403, 401, 401])
for x in (KA, KB, KD):
    sqlw(f"DELETE FROM m_question_options WHERE id_question IN (SELECT id_question FROM m_questions WHERE id_competition={x}); DELETE FROM m_questions WHERE id_competition={x}; "
         f"DELETE FROM m_competition_schools WHERE id_competition={x}; DELETE FROM m_competitions WHERE id_competition={x}")
