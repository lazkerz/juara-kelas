# Dijalankan dari uji.py (exec): batas sekolah guru lewat ID, aturan mode Kompetisi/Challenge, dan apa yang dilihat siswa.
# Memakai klien, cek, pesan, akun, dev, adm, PW dari uji.py.
import datetime, subprocess, uuid

HARI_INI = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=7))).date()  # jadwal dinilai menurut WIB


def tgl(selisih):
    return (HARI_INI + datetime.timedelta(days=selisih)).isoformat()

SANDI = "Uji" + uuid.uuid4().hex[:12]  # password siswa uji, acak tiap jalan
siswa = []
for hlm in range(1, 20):
    items = dev("GET", f"/api/admin/siswa?level=SMA&status=active&size=50&page={hlm}")[1]["items"]
    siswa += items
    if len(items) < 50:
        break
per_sekolah = {}
for s in siswa:
    per_sekolah.setdefault(s["school_id"], s)
assert len(per_sekolah) >= 2, "seed harus punya siswa SMA di minimal 2 sekolah"
(A, sA), (B, sB) = list(per_sekolah.items())[:2]


def login_siswa(s):
    c = klien()
    code, out = adm("POST", f"/api/admin/siswa/{s['id']}/password-sementara", {})
    assert code == 200, (code, out)
    code, out = c("POST", "/api/siswa/masuk", {"nisn": s["nisn"], "password": out["password"]})
    assert code == 200 and out["must_change"], (code, out)
    assert c("POST", "/api/siswa/password", {"password": SANDI})[0] == 204
    # gerbang kini menuntut wa_verified_at (bukan sekadar nomor ada): tandai terverifikasi seperti sesudah OTP
    subprocess.run([os.path.join(os.environ["PG_BIN"], "psql"), os.environ["DATABASE_URL"], "-v", "ON_ERROR_STOP=1", "-Atc", f"UPDATE m_student_credentials SET wa_verified_at=now() WHERE id_student={int(s['id'])}"], check=True, capture_output=True)
    return c


cek("akun guru A", akun(adm, "guru-a", "guru", school_id=A)[0], 201)
cek("akun guru B", akun(adm, "guru-b", "guru", school_id=B)[0], 201)
gA, gB, pelajarA, pelajarB = klien("guru-a"), klien("guru-b"), login_siswa(sA), login_siswa(sB)
mapel = next(s for s in dev("GET", "/api/admin/mapel")[1] if s["name"] == "Matematika" and s["education_level"] == "SMA")["id"]


def komp(nama, **kw):
    d = dict(name=nama, description="uji", education_level="SMA", total_question=5, duration_minutes=10, start_date=tgl(0),
             end_date=tgl(5), shuffle_questions=True, shuffle_options=True, weight_easy=2, weight_medium=3, weight_hard=4, weight_very_hard=5,
             sec_easy=20, sec_medium=30, sec_hard=45, sec_very_hard=60, mix=True, subjects=[], points_base=0, points_max=0, id_scoring_preset=None, speed_tiers=0)
    d.update(kw)
    return d


def semua(call):
    return {c["id"]: c for c in call("GET", "/api/admin/kompetisi")[1]}


def buat(call, nama, **kw):
    code, out = call("POST", "/api/admin/kompetisi", komp(nama, **kw))
    assert code == 200, (nama, code, out)
    return out["id"]


def tambah_soal(call, cid):
    return call("POST", f"/api/admin/kompetisi/{cid}/soal", dict(subject_id=mapel, difficulty="easy", text="Soal uji batas", point=1,
                correct="A", options=[{"label": l, "text": f"pilihan {l}"} for l in "ABCD"]))


def status(call, cid, s):
    return call("PATCH", f"/api/admin/kompetisi/{cid}/status", {"status": s})[0]


# --- aturan pembuatan ---
code, out = adm("POST", "/api/admin/kompetisi", komp("K sekolah A", kind="kompetisi", school_ids=[A]))
cek("admin boleh membuat kompetisi", code, 200)
kA = out["id"]
kSemua = buat(adm, "K semua sekolah", kind="kompetisi", all_schools=True, school_ids=[A])
row = semua(adm)[kSemua]
cek("semua sekolah: penanda tersimpan, daftar kosong", (row["all_schools"], row["school_ids"]), (True, []))
cek("kompetisi tanpa kode", (row["join_code"], semua(adm)[kA]["join_code"]), ("", ""))
cek("challenge semua sekolah ditolak", adm("POST", "/api/admin/kompetisi", komp("x", kind="challenge", all_schools=True))[0], 400)
code, out = adm("POST", "/api/admin/kompetisi", komp("x", kind="kompetisi", points_base=500, points_max=5000, speed_tiers=5))
cek("admin pusat: skor kustom diterima (hak admin sejak superadmin dihapus)", code, 200)
if code == 200:
    adm("DELETE", f"/api/admin/kompetisi/{out['id']}")
# ubah tanpa menyebut all_schools tidak mengubahnya
adm("PATCH", f"/api/admin/kompetisi/{kSemua}", komp("K semua sekolah", points_base=row["points_base"], points_max=row["points_max"], speed_tiers=row["speed_tiers"], id_scoring_preset=row["id_scoring_preset"]))
cek("ubah tanpa all_schools: tetap semua sekolah", semua(adm)[kSemua]["all_schools"], True)

cA = buat(gA, "Challenge A", kind="challenge")
row = semua(adm)[cA]
cek("challenge guru: sekolahnya dipaksakan", (row["school_ids"], row["all_schools"], row["kind"]), ([A], False, "challenge"))
cek("challenge punya kode 6 digit", len(row["join_code"]), 6)
for nama, kw, harap in [("kompetisi", dict(kind="kompetisi"), 403), ("tanpa jenis (= kompetisi)", dict(), 403),
                        ("untuk sekolah lain", dict(kind="challenge", school_ids=[B]), 403), ("untuk dua sekolah", dict(kind="challenge", school_ids=[A, B]), 403),
                        ("semua sekolah", dict(kind="challenge", all_schools=True), 400), ("jenjang lain", dict(kind="challenge", education_level="SMP"), 400),
                        ("skor kustom", dict(kind="challenge", points_base=500, points_max=5000, speed_tiers=5), 403)]:
    cek(f"guru membuat {nama} ditolak", gA("POST", "/api/admin/kompetisi", komp("x", **kw))[0], harap)
ubah = komp("Challenge A baru", points_base=row["points_base"], points_max=row["points_max"], speed_tiers=row["speed_tiers"], id_scoring_preset=row["id_scoring_preset"])
cek("guru mengubah challenge-nya", gA("PATCH", f"/api/admin/kompetisi/{cA}", ubah)[0], 200)
cek("guru memindahkan challenge ke sekolah lain ditolak", gA("PATCH", f"/api/admin/kompetisi/{cA}", dict(ubah, school_ids=[B]))[0], 403)
cek("guru melepas sekolah challenge ditolak", gA("PATCH", f"/api/admin/kompetisi/{cA}", dict(ubah, school_ids=[]))[0], 403)

# --- guru mengelola challenge-nya ---
code, out = tambah_soal(gA, cA)
cek("guru menambah soal", code, 200)
qid = out["id"]
cek("guru melihat soal challenge-nya", gA("GET", f"/api/admin/kompetisi/{cA}/soal")[0], 200)
cek("guru mem-publish challenge-nya", status(gA, cA, "active"), 204)
cek("guru pratinjau challenge-nya", gA("GET", f"/api/admin/kompetisi/{cA}/pratinjau")[0], 200)

# --- guru B mencoba menembus lewat ID ---
sebelum = semua(adm)[cA]
for m, p in [("GET", f"/api/admin/kompetisi/{cA}/soal"), ("POST", f"/api/admin/kompetisi/{cA}/soal"), ("PATCH", f"/api/admin/kompetisi/{cA}"),
             ("DELETE", f"/api/admin/kompetisi/{cA}"), ("PATCH", f"/api/admin/kompetisi/{cA}/status"), ("PATCH", f"/api/admin/kompetisi/{cA}/mapel/{mapel}"), ("PUT", f"/api/admin/kompetisi/{cA}/sesi"),
             ("GET", f"/api/admin/kompetisi/{cA}/pratinjau"), ("POST", f"/api/admin/kompetisi/{cA}/impor"),
             ("GET", f"/api/admin/kompetisi/{cA}/peringkat"), ("PATCH", f"/api/admin/soal/{qid}"), ("DELETE", f"/api/admin/soal/{qid}"),
             ("GET", f"/api/admin/soal/{qid}/gambar"), ("PUT", f"/api/admin/soal/{qid}/gambar"), ("DELETE", f"/api/admin/soal/{qid}/gambar")]:
    cek(f"guru sekolah lain {m} {p}", gB(m, p, None if m == "GET" else {"status": "draft", "active": False})[0], 404)
cek("sesudah percobaan itu challenge A tidak berubah", semua(adm)[cA], sebelum)
cek("guru B tidak melihat challenge A di daftar", cA in semua(gB), False)

# unggahan PDF: id unggahan (batch) juga dibatasi
pdf = pathlib.Path("docs/contoh-soal/Soal_MATEMATIKA_SMA_dummy.pdf").read_bytes()
cB = buat(gA, "Challenge A impor", kind="challenge")
batas = uuid.uuid4().hex
badan = (f'--{batas}\r\nContent-Disposition: form-data; name="subject_id"\r\n\r\n{mapel}\r\n--{batas}\r\n'
         f'Content-Disposition: form-data; name="file"; filename="uji.pdf"\r\nContent-Type: application/pdf\r\n\r\n').encode() + pdf + f"\r\n--{batas}--\r\n".encode()
code, out = gA("POST", f"/api/admin/kompetisi/{cB}/impor", raw=badan, ctype=f"multipart/form-data; boundary={batas}")
cek("guru mengunggah PDF ke challenge-nya", code, 201)
if code == 201:
    cek("guru lain membatalkan unggahan itu: 404", gB("DELETE", f"/api/admin/impor/{out['batch_id']}")[0], 404)
    cek("guru pemilik boleh membatalkannya", gA("DELETE", f"/api/admin/impor/{out['batch_id']}")[0], 204)

# --- guru pada kompetisi ---
cek("kompetisi draf tidak terlihat guru", kA in semua(gA), False)
cek("peringkat kompetisi draf: 404", gA("GET", f"/api/admin/kompetisi/{kA}/peringkat")[0], 404)
for k in (kA, kSemua):
    assert tambah_soal(adm, k)[0] == 200
cek("publish kompetisi sekolah tertentu", status(adm, kA, "active"), 204)
cek("publish kompetisi semua sekolah (tanpa baris sekolah)", status(adm, kSemua, "active"), 204)
kKosong = buat(adm, "K tanpa sekolah", kind="kompetisi")
tambah_soal(adm, kKosong)
cek("publish tanpa sekolah peserta ditolak", status(adm, kKosong, "active"), 409)
lihat = semua(gA)[kA]
cek("guru melihat kompetisi sekolahnya", (lihat["name"], lihat["status"]), ("K sekolah A", "active"))
cek("tanpa soal, skor, atau daftar sekolah", (lihat["questions"], lihat["total_question"], lihat["points_max"], lihat["school_ids"], lihat["subjects"], lihat["join_code"]), (0, 0, 0, [], [], ""))
cek("guru B tidak melihat kompetisi khusus A", kA in semua(gB), False)
cek("kompetisi semua sekolah terlihat kedua guru", (kSemua in semua(gA), kSemua in semua(gB)), (True, True))
soal_admin = adm("GET", f"/api/admin/kompetisi/{kA}/soal")[1]
qk = (soal_admin["questions"] if isinstance(soal_admin, dict) else soal_admin)[0]["id"]
for m, p in [("GET", f"/api/admin/kompetisi/{kA}/soal"), ("GET", f"/api/admin/kompetisi/{kA}/pratinjau"), ("PATCH", f"/api/admin/kompetisi/{kA}"),
             ("DELETE", f"/api/admin/kompetisi/{kA}"), ("PATCH", f"/api/admin/soal/{qk}"), ("GET", f"/api/admin/soal/{qk}/gambar")]:
    cek(f"guru peserta tetap tertutup: {m} {p}", gA(m, p, None if m == "GET" else {})[0], 404)

# guru boleh melanjutkan challenge sekolahnya yang dibuat admin
cAdm = buat(adm, "Challenge buatan admin", kind="challenge", school_ids=[A])
cek("guru mengelola challenge sekolahnya buatan admin", gA("GET", f"/api/admin/kompetisi/{cAdm}/soal")[0], 200)

# --- sisi siswa ---
def nama(call):
    return [k["name"] for k in call("GET", "/api/kuis")[1]]


def kode(call, nama_komp):
    return next(k["code"] for k in call("GET", "/api/kuis")[1] if k["name"] == nama_komp)


cek("siswa A langsung melihat kompetisi sekolahnya", "K sekolah A" in nama(pelajarA), True)
cek("siswa B tidak melihatnya", "K sekolah A" in nama(pelajarB), False)
cek("semua sekolah terlihat siswa A dan B", ("K semua sekolah" in nama(pelajarA), "K semua sekolah" in nama(pelajarB)), (True, True))
cek("kompetisi draf tidak terlihat siswa", "K tanpa sekolah" in nama(pelajarA), False)
pubA, pubSemua = kode(pelajarA, "K sekolah A"), kode(pelajarA, "K semua sekolah")
cek("siswa A membuka mapel", pelajarA("GET", f"/api/kuis/{pubA}/mapel")[0], 200)
cek("siswa B menebak alamat kompetisi A: 404", pelajarB("GET", f"/api/kuis/{pubA}/mapel")[0], 404)
cek("challenge belum terlihat tanpa kode", "Challenge A baru" in nama(pelajarA), False)
kodeA = semua(adm)[cA]["join_code"]
cek("siswa sekolah lain dengan kode challenge: 403", pelajarB("GET", f"/api/kode-kuis/{kodeA}")[0], 403)
cek("siswa A bergabung dengan kode", pelajarA("GET", f"/api/kode-kuis/{kodeA}")[0], 200)
cek("challenge tampil paling atas setelah bergabung", nama(pelajarA)[0], "Challenge A baru")
# kode di kolom join_code milik kompetisi tidak berlaku
psql = os.path.join(os.environ["PG_BIN"], "psql")
kodeK = subprocess.run([psql, os.environ["DATABASE_URL"], "-Atc", f"SELECT join_code FROM m_competitions WHERE id_competition={int(kA)}"], capture_output=True, text=True, check=True).stdout.strip()
cek("kode milik kompetisi tidak dipakai", pelajarA("GET", f"/api/kode-kuis/{kodeK}")[0], 404)

mapel_siswa = pelajarA("GET", f"/api/kuis/{pubSemua}/mapel")[1][0]["id_subject"]
cek("siswa A mulai mengerjakan tanpa kode", pelajarA("GET", f"/api/kuis/{pubSemua}/soal?mapel={mapel_siswa}")[0], 200)
cek("siswa B mulai mengerjakan", pelajarB("GET", f"/api/kuis/{pubSemua}/soal?mapel={mapel_siswa}")[0], 200)


def peringkat(call):
    out = call("GET", f"/api/admin/kompetisi/{kSemua}/peringkat")[1]
    return sorted(r["name"] for r in out["rows"])


cek("admin melihat hasil semua sekolah", peringkat(adm), sorted([sA["name"], sB["name"]]))
cek("guru A hanya hasil siswanya", peringkat(gA), [sA["name"]])
cek("guru B hanya hasil siswanya", peringkat(gB), [sB["name"]])

# --- riwayat siswa tetap ada sesudah Selesai; daftar acara menyebut jenisnya ---
jenis = {k["name"]: k.get("kind") for k in pelajarA("GET", "/api/kuis")[1]}
cek("daftar siswa menyebut jenis acara", (jenis.get("Challenge A baru"), jenis.get("K semua sekolah")), ("challenge", "kompetisi"))
cek("siswa A mengirim jawaban", pelajarA("POST", f"/api/kuis/{pubSemua}/kirim?mapel={mapel_siswa}", {"kunci": None})[0], 200)


def riwayat():
    out = pelajarA("GET", "/api/kuis/hasil")[1]
    return ("K semua sekolah" in [h["competition"] for h in out["history"]], bool(out["subjects"]))


# peringkat siswa ditutup selama Berlangsung (409), dibuka sesudah Selesai: baris sendiri membawa peringkat di sekolahnya; baris siswa lain tidak
cek("peringkat siswa ditutup selama Berlangsung", pelajarA("GET", f"/api/kuis/{pubSemua}/peringkat?mapel={mapel_siswa}")[0], 409)
assert status(adm, kSemua, "finished") == 204
papan = pelajarA("GET", f"/api/kuis/{pubSemua}/peringkat?mapel={mapel_siswa}")[1]
cek("peringkat sendiri punya peringkat sekolah", [r.get("school_rank") for r in papan if r["me"]], [1])
cek("baris siswa lain tanpa peringkat sekolah", [r.get("school_rank") for r in papan if not r["me"] and "school_rank" in r], [])
cek("hasil admin menyebut id sekolah", all(r["school_id"] > 0 for r in adm("GET", f"/api/admin/kompetisi/{kSemua}/peringkat")[1]["rows"]), True)
assert status(adm, kSemua, "active") == 204
cek("riwayat tampil saat Berlangsung", riwayat(), (True, True))
assert status(adm, kSemua, "finished") == 204
cek("riwayat tetap tampil sesudah Selesai", riwayat(), (True, True))
assert status(adm, kSemua, "draft") == 204
cek("riwayat acara yang kembali ke Draf disembunyikan", riwayat(), (False, False))
assert status(adm, kSemua, "active") == 204

# --- peringkat dihitung ulang, jenis dan penanda selesai ikut dikirim ---
cek("siswa B mengirim jawaban", pelajarB("POST", f"/api/kuis/{pubSemua}/kirim?mapel={mapel_siswa}", {"kunci": None})[0], 200)
subprocess.run([os.path.join(os.environ["PG_BIN"], "psql"), os.environ["DATABASE_URL"], "-qc",
                f"UPDATE t_attempts SET score_total=999 WHERE id_competition={int(kSemua)} AND id_student={int(sB['id'])}; UPDATE t_score_history SET rank=1 WHERE id_competition={int(kSemua)}"], check=True)


def baris(call, acara):
    return next(h for h in call("GET", "/api/kuis/hasil")[1]["history"] if h["competition"] == acara)


h = baris(pelajarA, "K semua sekolah")
cek("riwayat menyebut jenis, kode, belum Selesai, semua mapel beres", (h["kind"], h["code"] == pubSemua, h["ended"], h["complete"]), ("kompetisi", True, False, True))
assert status(adm, kSemua, "finished") == 204
cek("sesudah Selesai ditandai", baris(pelajarA, "K semua sekolah")["ended"], True)
cek("peringkat dihitung ulang sesudah Selesai (disalip), bukan yang tersimpan", (baris(pelajarA, "K semua sekolah")["rank"], baris(pelajarB, "K semua sekolah")["rank"]), (2, 1))
cek("ringkasan mapel menyebut jenis", {x["kind"] for x in pelajarA("GET", "/api/kuis/hasil")[1]["subjects"]}, {"kompetisi"})
assert status(adm, kSemua, "active") == 204

# --- perubahan hanya saat Draf ---
def soal(cid):
    return adm("GET", f"/api/admin/kompetisi/{cid}/soal")[1]["questions"]


cEdit = buat(adm, "K aturan draf", kind="kompetisi", all_schools=True)
assert tambah_soal(adm, cEdit)[0] == 200
assert status(adm, cEdit, "active") == 204
q1 = soal(cEdit)[0]["id"]
isi = komp("K aturan draf", all_schools=True)
badan_soal = dict(subject_id=mapel, difficulty="easy", text="ubah", point=1, correct="A", options=[{"label": l, "text": l} for l in "ABCD"])
for s_nama in ("active", "finished"):
    if s_nama == "finished":
        assert status(adm, cEdit, "finished") == 204
    cek(f"{s_nama}: tambah soal ditolak", tambah_soal(adm, cEdit)[0], 409)
    cek(f"{s_nama}: ubah soal ditolak", adm("PATCH", f"/api/admin/soal/{q1}", badan_soal)[0], 409)
    cek(f"{s_nama}: hapus soal ditolak", adm("DELETE", f"/api/admin/soal/{q1}")[0], 409)
    cek(f"{s_nama}: ubah pengaturan ditolak", adm("PATCH", f"/api/admin/kompetisi/{cEdit}", isi)[0], 409)
    cek(f"{s_nama}: hapus kompetisi ditolak", adm("DELETE", f"/api/admin/kompetisi/{cEdit}")[0], 409)
cek("kembali ke Draf", status(adm, cEdit, "draft"), 204)
cek("draf: ubah soal boleh", adm("PATCH", f"/api/admin/soal/{q1}", badan_soal)[0], 200)

# soal belum lengkap menahan publish; disimpan lengkap atau diberi gambar menjadi siap
def paksa(qid, flag):
    subprocess.run([os.path.join(os.environ["PG_BIN"], "psql"), os.environ["DATABASE_URL"], "-qc",
                    f"UPDATE m_questions SET status='draft', flags=ARRAY['{flag}'] WHERE id_question={int(qid)}"], check=True)


paksa(q1, "tanpa_kunci")
code, out = adm("PATCH", f"/api/admin/kompetisi/{cEdit}/status", {"status": "active"})
cek("publish dengan soal belum lengkap ditolak", (code, "belum lengkap" in (pesan(out) or "")), (409, True))
cek("disimpan ulang lengkap", adm("PATCH", f"/api/admin/soal/{q1}", badan_soal)[0], 200)
cek("status soal jadi siap", soal(cEdit)[0]["status"], "published")
paksa(q1, "perlu_gambar")
png = b"\x89PNG\r\n\x1a\n" + b"0" * 32
cek("unggah gambar", adm("PUT", f"/api/admin/soal/{q1}/gambar", raw=png, ctype="image/png")[0], 204)
cek("gambar membuat soal siap", soal(cEdit)[0]["status"], "published")
cek("hapus gambar", adm("DELETE", f"/api/admin/soal/{q1}/gambar")[0], 204)
cek("tanpa gambar jadi belum lengkap lagi", soal(cEdit)[0]["status"], "draft")
cek("draf: hapus soal boleh", adm("DELETE", f"/api/admin/soal/{q1}")[0], 204)
cek("draf: hapus kompetisi boleh", adm("DELETE", f"/api/admin/kompetisi/{cEdit}")[0], 204)

# unggah PDF: soal lengkap langsung siap, batalkan unggahan menghapus semuanya
cPdf = buat(adm, "K impor siap", kind="kompetisi", all_schools=True)
code, out = adm("POST", f"/api/admin/kompetisi/{cPdf}/impor", raw=badan, ctype=f"multipart/form-data; boundary={batas}")
cek("unggah PDF", code, 201)
hasil_pdf = soal(cPdf)
cek("soal lengkap langsung siap, sisanya belum lengkap", sum(q["status"] == "draft" for q in hasil_pdf), out["flagged"])
cek("ada soal yang langsung siap", any(q["status"] == "published" for q in hasil_pdf), True)
cek("batalkan unggahan", adm("DELETE", f"/api/admin/impor/{out['batch_id']}")[0], 204)
cek("semua soal unggahan terhapus", soal(cPdf), [])

# kembali ke Draf: tertutup lagi bagi siswa yang belum mengerjakan
cek("kompetisi A kembali ke Draf", status(adm, kA, "draft"), 204)
cek("draf tidak bisa dibuka siswa yang belum mengerjakan", pelajarA("GET", f"/api/kuis/{pubA}/mapel")[0], 404)

# --- jadwal (WIB, tanggal mulai dan selesai ikut) ---
def jadwal(nama_komp, mulai, selesai):
    cid = buat(adm, nama_komp, kind="kompetisi", all_schools=True, start_date=tgl(mulai), end_date=tgl(selesai))
    assert tambah_soal(adm, cid)[0] == 200
    return cid


def mulai_kerja(call, nama_komp):
    pub = kode(call, nama_komp)
    m = call("GET", f"/api/kuis/{pub}/mapel")[1][0]["id_subject"]
    return call("GET", f"/api/kuis/{pub}/soal?mapel={m}")


besok, lampau, sehari = jadwal("J besok", 1, 3), jadwal("J lampau", -5, -1), jadwal("J sehari", 0, 0)
cek("publish sebelum tanggal mulai boleh", status(adm, besok, "active"), 204)
code, out = adm("PATCH", f"/api/admin/kompetisi/{lampau}/status", {"status": "active"})
cek("publish yang tanggalnya sudah lewat ditolak", (code, (pesan(out) or "").startswith("Tanggal selesai sudah lewat")), (409, True))
cek("publish jadwal satu hari (hari ini)", status(adm, sehari, "active"), 204)
code, out = mulai_kerja(pelajarA, "J besok")
cek("mulai sebelum jadwal ditolak dengan pesan", (code, (pesan(out) or "").startswith("Belum waktunya")), (409, True))
cek("yang dalam jadwal didahulukan di daftar siswa", nama(pelajarA).index("J sehari") < nama(pelajarA).index("J besok"), True)
cek("mulai tepat di hari jadwal", mulai_kerja(pelajarA, "J sehari")[0], 200)


def geser(cid, mulai, selesai):
    subprocess.run([psql, os.environ["DATABASE_URL"], "-qc", f"UPDATE m_competitions SET start_date='{tgl(mulai)}', end_date='{tgl(selesai)}' WHERE id_competition={int(cid)}"], check=True)


geser(sehari, -3, -1)  # jadwal berakhir saat siswa A masih mengerjakan
cek("percobaan yang sudah dimulai tetap bisa dilanjutkan", mulai_kerja(pelajarA, "J sehari")[0], 200)
code, out = mulai_kerja(pelajarB, "J sehari")
cek("percobaan baru sesudah berakhir ditolak", (code, (pesan(out) or "").startswith("Kompetisi sudah berakhir")), (409, True))

# --- sesi per mapel (jam WIB) ---
mapel2 = next(s for s in dev("GET", "/api/admin/mapel")[1] if s["name"] != "Matematika" and s["education_level"] == "SMA")["id"]
isian_sesi = dict(kind="kompetisi", all_schools=True, mix=False, total_question=2, duration_minutes=10, sec_easy=0, sec_medium=0, sec_hard=0, sec_very_hard=0,
                  start_date=tgl(-1), end_date=tgl(5), subjects=[{"subject_id": mapel, "count": 1}, {"subject_id": mapel2, "count": 1}])
cSesi = buat(adm, "K sesi", **isian_sesi)
for m in (mapel, mapel2):
    code, out = adm("POST", f"/api/admin/kompetisi/{cSesi}/soal", dict(subject_id=m, difficulty="very_hard" if m == mapel2 else "easy", text="soal sesi", point=1, correct="A", options=[{"label": l, "text": l} for l in "ABCD"]))
    assert code == 200, (code, out)
SEKARANG = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=7))).replace(second=0, microsecond=0, tzinfo=None)


def jam(menit):
    return (SEKARANG + datetime.timedelta(minutes=menit)).strftime("%Y-%m-%dT%H:%M")


def simpan_sesi(call, *daftar, hari=False):
    code, out = call("PUT", f"/api/admin/kompetisi/{cSesi}/sesi", {"by_day": hari, "sessions": [{"subject_id": m, "open": a, "close": b} for m, a, b in daftar]})
    return code, pesan(out) or ""


def sesi_tersimpan():
    c = semua(adm)[cSesi]
    return c["session_by_day"], sorted((s["subject_id"], s["session_open"], s["session_close"]) for s in c["subjects"])


code, teks = simpan_sesi(adm, (mapel, jam(-60), jam(60)), (mapel2, jam(69), jam(120)))
cek("sesi yang tumpang tindih ditolak (kurang 1 menit)", (code, "tumpang tindih" in teks), (400, True))
code, teks = simpan_sesi(adm, (mapel, jam(-60), jam(60)))
cek("sesi sebagian mapel ditolak", (code, "belum punya jadwal" in teks), (400, True))
cek("sesi di luar tanggal acara ditolak", simpan_sesi(adm, (mapel, jam(-60), jam(60)), (mapel2, jam(70), jam(60 * 24 * 7)))[0], 400)
cek("yang ditolak tidak tersimpan", sesi_tersimpan(), (False, sorted([(mapel, "", ""), (mapel2, "", "")])))
cek("dua mapel di hari yang sama ditolak", simpan_sesi(adm, (mapel, tgl(0), tgl(0)), (mapel2, tgl(0), tgl(0)), hari=True)[0], 400)
cek("sesi per hari tersimpan", simpan_sesi(adm, (mapel, tgl(0), tgl(0)), (mapel2, tgl(1), tgl(2)), hari=True)[0], 204)
cek("tanggalnya terbaca kembali", sesi_tersimpan(), (True, sorted([(mapel, tgl(0), tgl(0)), (mapel2, tgl(1), tgl(2))])))
cek("sesi per jam tersimpan (tepat sesudah durasi)", simpan_sesi(adm, (mapel, jam(-60), jam(60)), (mapel2, jam(70), jam(120)))[0], 204)
cek("jamnya terbaca kembali", sesi_tersimpan(), (False, sorted([(mapel, jam(-60), jam(60)), (mapel2, jam(70), jam(120))])))
d = komp("K sesi", **{k: v for k, v in isian_sesi.items() if k != "kind"})
d.update({k: semua(adm)[cSesi][k] for k in ("points_base", "points_max", "speed_tiers", "id_scoring_preset")})
cek("durasi diperpanjang di Pengaturan", adm("PATCH", f"/api/admin/kompetisi/{cSesi}", dict(d, duration_minutes=11))[0], 200)
cek("mengubah Pengaturan tidak menghapus sesi", sesi_tersimpan()[1][0][1] != "", True)
code, out = adm("PATCH", f"/api/admin/kompetisi/{cSesi}/status", {"status": "active"})
cek("publish ditolak bila durasi baru membuat sesi bertabrakan", (code, "tumpang tindih" in (pesan(out) or "")), (409, True))
adm("PATCH", f"/api/admin/kompetisi/{cSesi}", d)
cek("publish dengan sesi sah", status(adm, cSesi, "active"), 204)
cek("sesi tidak bisa diubah sesudah publish", simpan_sesi(adm)[0], 409)


def daftar_mapel(call):
    return {m["id_subject"]: m for m in call("GET", f"/api/kuis/{kode(call, 'K sesi')}/mapel")[1]}


def mulai_mapel(call, m):
    code, out = call("GET", f"/api/kuis/{kode(call, 'K sesi')}/soal?mapel={m}")
    return code, pesan(out) or ""


lihat = daftar_mapel(pelajarA)
cek("sesi berjalan bisa dimulai", (lihat[mapel]["bisa"], lihat[mapel]["ket"].startswith("Bisa dimulai sampai")), (True, True))
cek("sesi berikutnya belum bisa", (lihat[mapel2]["bisa"], lihat[mapel2]["ket"].startswith("Dibuka")), (False, True))
code, teks = mulai_mapel(pelajarA, mapel2)
cek("server menolak mulai sebelum sesi", (code, teks.startswith("Sesi mapel ini: Dibuka")), (409, True))
cek("mulai di dalam sesi", mulai_mapel(pelajarA, mapel)[0], 200)
cek("yang berjalan menampilkan sisa waktu", daftar_mapel(pelajarA)[mapel]["ket"].startswith("Sisa waktu"), True)
subprocess.run([psql, os.environ["DATABASE_URL"], "-qc", f"UPDATE m_competition_subjects SET session_open='{jam(-120)}', session_close='{jam(-1)}' WHERE id_competition={int(cSesi)} AND id_subject={int(mapel)}"], check=True)
cek("sudah mulai: tetap bisa dilanjutkan sesudah sesi ditutup", mulai_mapel(pelajarA, mapel)[0], 200)
lihat = daftar_mapel(pelajarB)[mapel]
cek("belum mulai: tampil sudah ditutup", (lihat["bisa"], lihat["ket"].startswith("Sudah ditutup")), (False, True))
code, teks = mulai_mapel(pelajarB, mapel)
cek("belum mulai: server menolak sesudah ditutup", (code, teks.startswith("Sesi mapel ini: Sudah ditutup")), (409, True))
cek("acara yang belum dimulai: semua mapel belum bisa", [(m["bisa"], m["ket"].startswith("Belum waktunya")) for m in pelajarA("GET", f"/api/kuis/{kode(pelajarA, 'J besok')}/mapel")[1]], [(False, True)])

# --- Kompetisi dan Challenge dikerjakan bersamaan; waktu percobaan tetap berjalan selagi siswa keluar ---
pubCh = kode(pelajarA, "Challenge A baru")
mapel_ch = pelajarA("GET", f"/api/kuis/{pubCh}/mapel")[1][0]["id_subject"]
cek("Challenge bisa dimulai saat Kompetisi masih berjalan", pelajarA("GET", f"/api/kuis/{pubCh}/soal?mapel={mapel_ch}")[0], 200)
cek("Kompetisi tadi tetap bisa dilanjutkan", mulai_mapel(pelajarA, mapel)[0], 200)
cek("dua percobaan berjalan sendiri-sendiri", (daftar_mapel(pelajarA)[mapel]["status"], pelajarA("GET", f"/api/kuis/{pubCh}/mapel")[1][0]["status"]), ("in_progress", "in_progress"))
subprocess.run([psql, os.environ["DATABASE_URL"], "-qc", f"UPDATE t_attempts SET clock_start = clock_start - interval '1 hour' WHERE id_competition={int(cSesi)} AND id_subject={int(mapel)} AND status='in_progress'"], check=True)
cek("kembali sesudah waktunya habis: ditolak", mulai_mapel(pelajarA, mapel), (409, "Waktu pengerjaan sudah habis"))
cek("Challenge tidak ikut tertutup", pelajarA("GET", f"/api/kuis/{pubCh}/soal?mapel={mapel_ch}")[0], 200)
h = next(x for x in pelajarA("GET", "/api/kuis/hasil")[1]["history"] if x["competition"] == "K sesi")
cek("satu dari dua mapel: acara belum lengkap diselesaikan", h["complete"], False)

# --- Poin Standar: poin dasar menurut kesulitan + bonus kecepatan maks 50% ---
KES = {"easy": (10, 15), "medium": (15, 23), "hard": (20, 30), "very_hard": (25, 38)}
d = dict(kind="kompetisi", all_schools=True, mix=False, total_question=4, points_by_difficulty=True, subjects=[{"subject_id": mapel, "count": 4}])
cPoin = buat(adm, "K poin", **d)
for k in KES:
    code, out = adm("POST", f"/api/admin/kompetisi/{cPoin}/soal", dict(subject_id=mapel, difficulty=k, text=f"soal {k}", point=1, correct="A", options=[{"label": l, "text": f"pilihan {l}"} for l in "ABCD"]))
    assert code == 200, (code, out)
cek("poin standar tersimpan", semua(adm)[cPoin]["points_by_difficulty"], True)
cek("publish poin standar", status(adm, cPoin, "active"), 204)
pub = kode(pelajarA, "K poin")
code, ujian = pelajarA("GET", f"/api/kuis/{pub}/soal?mapel={mapel}")
cek("mulai poin standar", code, 200)
cek("poin tiap soal menurut kesulitan", all((q["points_base"], q["points_max"]) == KES[q["difficulty"]] for q in ujian["questions"]), True)
benar, total = [], 0
for n, q in enumerate(ujian["questions"]):
    jawab = {"soal": q["id"], "spent_ms": 0, "pilihan": next(o["id"] for o in q["options"] if o["text"] == "pilihan A")}
    if n < 3:
        r = pelajarA("POST", f"/api/kuis/{pub}/jawab?mapel={mapel}", jawab)[1]
    else:
        code, akhir = pelajarA("POST", f"/api/kuis/{pub}/kirim?mapel={mapel}", {"kunci": jawab})
        break
    benar.append(q["points_base"] <= r["poin"] <= q["points_max"])
    total += r["poin"]
cek("poin jawaban di antara dasar dan maksimal", benar, [True, True, True])
dasar = sum(b for b, _ in KES.values())
cek("total dalam rentang dan bonus = total - dasar", (dasar <= akhir["score_total"] <= sum(m for _, m in KES.values()), akhir["bonus_total"]), (True, akhir["score_total"] - dasar))
cek("kirim ulang: hasil sama", pelajarA("POST", f"/api/kuis/{pub}/kirim?mapel={mapel}", {})[1], akhir)
riwayat = pelajarA("GET", "/api/kuis/hasil")[1]["history"]
cek("riwayat menandai Poin Standar hanya pada acara Poin Standar", {x["competition"] for x in riwayat if x["points_by_difficulty"]}, {"K poin"})

# --- Poin Sama: satu poin dasar (10-100) untuk semua soal + bonus 50% ---
sama = dict(kind="kompetisi", all_schools=True, mix=False, total_question=2, points_by_difficulty=False, points_base=10, points_max=15, speed_tiers=semua(adm)[cPoin]["speed_tiers"], subjects=[{"subject_id": mapel, "count": 2}])
cek("poin sama di luar bentuk ditolak untuk admin", adm("POST", "/api/admin/kompetisi", komp("x", **dict(sama, points_max=20)))[0] in (400, 403), True)
cSama = buat(adm, "K sama", **sama)
cek("admin menyimpan poin sama 10/15", (semua(adm)[cSama]["points_base"], semua(adm)[cSama]["points_max"], semua(adm)[cSama]["points_by_difficulty"]), (10, 15, False))
cek("guru boleh poin sama", gA("POST", "/api/admin/kompetisi", komp("Challenge sama", kind="challenge", points_base=20, points_max=30, speed_tiers=semua(adm)[cPoin]["speed_tiers"]))[0], 200)
for k in ("easy", "very_hard"):
    bacaan = {"new_passage": {"title": "Bacaan uji", "body": "Paragraf satu.\nParagraf dua."}} if k == "easy" else {}
    code, out = adm("POST", f"/api/admin/kompetisi/{cSama}/soal", dict(subject_id=mapel, difficulty=k, text=f"soal sama {k}", point=1, correct="A", options=[{"label": l, "text": f"pilihan {l}"} for l in "ABCD"], **bacaan))
    assert code == 200, (code, out)
cek("publish poin sama", status(adm, cSama, "active"), 204)
code, ujian = pelajarA("GET", f"/api/kuis/{kode(pelajarA, 'K sama')}/soal?mapel={mapel}")
pb = {q["difficulty"]: str(q.get("passage_id") or "") for q in ujian["questions"]}
cek("siswa menerima bacaan soalnya, soal tanpa bacaan tidak berbacaan", (pb["very_hard"], ujian["passages"]), ("", {pb["easy"]: {"id": int(pb["easy"] or 0), "title": "Bacaan uji", "body": "Paragraf satu.\nParagraf dua."}}))
cek("semua soal 10/15 apa pun kesulitannya", sorted((q["difficulty"], q["points_base"], q["points_max"]) for q in ujian["questions"]), [("easy", 10, 15), ("very_hard", 10, 15)])

# --- tabel Benar/Salah: jawaban +id = Benar, -id = Salah; benar hanya bila semua pernyataan tepat ---
for mode_uji, kunci, nama_t in (("tka", "", "K tabel tka"), ("quiz", "AC", "K tabel quiz")):
    cT = buat(adm, nama_t, **dict(sama, total_question=1, subjects=[{"subject_id": mapel, "count": 1}], **({"exam_mode": "tka"} if mode_uji == "tka" else {})))
    code, out = adm("POST", f"/api/admin/kompetisi/{cT}/soal", dict(type="statements", subject_id=mapel, difficulty="easy", text="tentukan", point=1, correct=kunci, options=[{"label": l, "text": f"pernyataan {l}"} for l in "ABC"]))
    cek(f"{mode_uji}: simpan soal tabel (kunci '{kunci}')", code, 200)
    cek(f"{mode_uji}: publish soal tabel", status(adm, cT, "active"), 204)
    pubT = kode(pelajarA, nama_t)
    code, ujT = pelajarA("GET", f"/api/kuis/{pubT}/soal?mapel={mapel}")
    soalT = ujT["questions"][0]
    ids = [o["id"] for o in soalT["options"]]
    cek(f"{mode_uji}: siswa menerima tabel berurutan tanpa kunci", (code, soalT["type"], [o["text"] for o in soalT["options"]], "is_correct" in json.dumps(ujT)), (200, "statements", ["pernyataan A", "pernyataan B", "pernyataan C"], False))
    tepat = [i if huruf in kunci else -i for i, huruf in zip(ids, "ABC")]
    kirim_t = lambda jawab, **kw: pelajarA("POST", f"/api/kuis/{pubT}/jawab?mapel={mapel}", dict(soal=soalT["id"], pilihan=kw.get("pilihan"), pilihan_banyak=jawab, spent_ms=1000))
    cek(f"{mode_uji}: satu pernyataan dijawab dua kali ditolak", kirim_t([ids[0], -ids[0]])[0], 400)
    cek(f"{mode_uji}: id asing ditolak", kirim_t([999999999])[0], 400)
    cek(f"{mode_uji}: pilihan tunggal ditolak", kirim_t([], pilihan=ids[0])[0], 400)
    if mode_uji == "tka":
        cek("tka: jawaban sebagian tersimpan tanpa membuka benar/salah", (kirim_t(tepat[:2])[0], pelajarA("GET", f"/api/kuis/{pubT}/soal?mapel={mapel}")[1]["answers"][0]["pilihan_banyak"]), (200, sorted(tepat[:2])))
        kirim_t(tepat)
        akhirT = pelajarA("POST", f"/api/kuis/{pubT}/kirim?mapel={mapel}", {})[1]
        cek("tka: semua Salah yang tepat dinilai benar", (akhirT["correct_count"], akhirT["score_total"]), (1, 100))
    else:
        salah = [tepat[0], tepat[1], -tepat[2]]
        code, kunciT = kirim_t(salah)
        cek("quiz: satu pernyataan keliru = tanpa poin", (code, kunciT["benar"], kunciT["poin"]), (200, False, 0))
        cek("quiz: kirim ulang sama diterima, jawaban lain ditolak", (kirim_t(list(reversed(salah)))[0], kirim_t(tepat)[0]), (200, 409))

# --- gambar otomatis saat impor (?otomatis=1) menahan soal sebagai draf sampai diperiksa lalu disimpan ---
cG = buat(adm, "K gambar", **dict(sama, total_question=1, subjects=[{"subject_id": mapel, "count": 1}]))
badan_g = dict(subject_id=mapel, difficulty="easy", text="lihat", point=1, correct="A", options=[{"label": l, "text": f"pilihan {l}"} for l in "ABCD"])
qG = adm("POST", f"/api/admin/kompetisi/{cG}/soal", badan_g)[1]["id"]
isi_g = lambda: next((q["status"], q["flags"], q["has_image"]) for q in adm("GET", f"/api/admin/kompetisi/{cG}/soal")[1]["questions"] if q["id"] == qG)
cek("gambar otomatis diterima", adm("PUT", f"/api/admin/soal/{qG}/gambar?otomatis=1", raw=png, ctype="image/png")[0], 204)
cek("gambar otomatis menahan soal sebagai draf", isi_g(), ("draft", ["perlu_gambar"], True))
cek("kompetisi tidak bisa dipublish sebelum gambar diperiksa", status(adm, cG, "active") == 204, False)
cek("disimpan sesudah diperiksa: siap, gambar tetap", (adm("PATCH", f"/api/admin/soal/{qG}", badan_g)[0], isi_g()), (200, ("published", [], True)))
cek("unggah gambar biasa tidak menjadikan draf", (adm("PUT", f"/api/admin/soal/{qG}/gambar", raw=png, ctype="image/png")[0], isi_g()[0]), (204, "published"))

# --- emblem kompetensi: hasil mapel = minimal 10 soal dan benar >= 80%; Challenge tidak dihitung ---
def emblem():
    return {e["name"]: e["have"] for e in pelajarA("GET", "/api/kuis/hasil")[1]["emblems"]}


def kerjakan(nama_ev, jumlah, benar_n, jenis="kompetisi"):
    kw = dict(kind=jenis, mix=False, total_question=jumlah, points_by_difficulty=True, subjects=[{"subject_id": mapel, "count": jumlah}])
    kw.update(dict(all_schools=True) if jenis == "kompetisi" else dict(school_ids=[A]))
    cid = buat(adm, nama_ev, **kw)
    for n in range(jumlah):
        code, out = adm("POST", f"/api/admin/kompetisi/{cid}/soal", dict(subject_id=mapel, difficulty="hard", text=f"soal emblem {n}", point=1, correct="A", options=[{"label": l, "text": f"pilihan {l}"} for l in "ABCD"]))
        assert code == 200, (code, out)
    assert status(adm, cid, "active") == 204, nama_ev
    if jenis == "challenge":
        assert pelajarA("GET", f"/api/kode-kuis/{semua(adm)[cid]['join_code']}")[0] == 200, nama_ev
    pub_ev = kode(pelajarA, nama_ev)
    code, ujian_ev = pelajarA("GET", f"/api/kuis/{pub_ev}/soal?mapel={mapel}")
    assert code == 200, (nama_ev, code, ujian_ev)
    for n, q in enumerate(ujian_ev["questions"]):
        teks = "pilihan A" if n < benar_n else "pilihan B"
        jawab = {"soal": q["id"], "spent_ms": 0, "pilihan": next(o["id"] for o in q["options"] if o["text"] == teks)}
        if n < jumlah - 1:
            assert pelajarA("POST", f"/api/kuis/{pub_ev}/jawab?mapel={mapel}", jawab)[0] == 200, nama_ev
        else:
            assert pelajarA("POST", f"/api/kuis/{pub_ev}/kirim?mapel={mapel}", {"kunci": jawab})[0] == 200, nama_ev


for nama_ev, jumlah, benar_n, jenis, naik_mtk, naik_sulit in [
        ("E 8 dari 10", 10, 8, "kompetisi", 1, 8), ("E 7 dari 10", 10, 7, "kompetisi", 0, 7),
        ("E 9 soal", 9, 9, "kompetisi", 0, 9), ("E challenge", 10, 10, "challenge", 0, 0)]:
    awal = emblem()
    kerjakan(nama_ev, jumlah, benar_n, jenis)
    akhir_e = emblem()
    cek(f"emblem {nama_ev}", (akhir_e["Math Master"] - awal["Math Master"], akhir_e["Problem Solver"] - awal["Problem Solver"]), (naik_mtk, naik_sulit))
cek("emblem mapel lain tidak ikut naik", (emblem()["Science Explorer"], emblem()["Literasi Hebat"]), (0, 0))
cek("Pemburu Poin sama dengan total Poin Standar", emblem()["Pemburu Poin"], sum(x["score"] for x in pelajarA("GET", "/api/kuis/hasil")[1]["history"] if x["points_by_difficulty"]))

# --- Draf yang sudah dikerjakan: waktu, pengacakan, jumlah soal boleh diubah; jenjang, skor, jenis, mapel lama tetap terkunci ---
tipe = semua(adm)[cPoin]
dasar_ubah = komp("K poin", kind="kompetisi", all_schools=True, mix=False, total_question=4, points_by_difficulty=True, subjects=[{"subject_id": mapel, "count": 4}],
                  points_base=tipe["points_base"], points_max=tipe["points_max"], speed_tiers=tipe["speed_tiers"], id_scoring_preset=tipe["id_scoring_preset"])
lama = [x for x in pelajarA("GET", "/api/kuis/hasil")[1]["history"] if x["competition"] == "K poin"]
assert lama, "riwayat K poin kosong"
cek("poin: kembalikan ke Draf", status(adm, cPoin, "draft"), 204)


def ubah_live(**kw):
    return adm("PATCH", f"/api/admin/kompetisi/{cPoin}", dict(dasar_ubah, **kw))[0]


cek("sudah dikerjakan: ubah waktu, pengacakan, jumlah soal diterima", ubah_live(sec_easy=40, shuffle_questions=False, shuffle_options=False, total_question=3, subjects=[{"subject_id": mapel, "count": 3}]), 200)
row = semua(adm)[cPoin]
cek("perubahan tersimpan", (row["sec_easy"], row["shuffle_questions"], row["total_question"], row["started"]), (40, False, 3, True))
cek("skor lama tidak berubah", [(x["subject"], x["score"]) for x in pelajarA("GET", "/api/kuis/hasil")[1]["history"] if x["competition"] == "K poin"] if status(adm, cPoin, "active") == 204 else None, [(x["subject"], x["score"]) for x in lama])
cek("poin: kembali Draf lagi", status(adm, cPoin, "draft"), 204)
for apa, kw in [("jenjang", dict(education_level="SMP", subjects=[], total_question=4)), ("jenis Campuran", dict(mix=True)), ("skor", dict(points_by_difficulty=False, points_base=10, points_max=15)),
                ("hapus mapel lama", dict(subjects=[], total_question=4))]:
    cek(f"sudah dikerjakan: ubah {apa} ditolak", ubah_live(**kw), 409)

# --- Campuran: 3 sesi ---
cGel = buat(adm, "K gelombang", kind="kompetisi", all_schools=True, mix=True, total_question=2, subjects=[{"subject_id": mapel, "count": 2}])
for n in range(2):
    assert tambah_soal(adm, cGel)[0] == 200


def gel(*isi, **kw):
    body = kw or {"sessions": [{"subject_id": i + 1, "open": a, "close": b} for i, (a, b) in enumerate(isi)]}
    return adm("PUT", f"/api/admin/kompetisi/{cGel}/sesi", body)


def jadwal_gel():
    return [(x["session_open"], x["session_close"]) for x in semua(adm)[cGel]["mix_sessions"]]


cek("campuran baru tanpa sesi", jadwal_gel(), [])
cek("isi 3 sesi otomatis", gel(auto=True)[0], 204)
cek("otomatis 09-10, 11-12, 13-14 di tanggal mulai", jadwal_gel(), [(f"{tgl(0)}T{a}", f"{tgl(0)}T{b}") for a, b in [("09:00", "10:00"), ("11:00", "12:00"), ("13:00", "14:00")]])
cek("isi otomatis ditolak untuk per mapel", adm("PUT", f"/api/admin/kompetisi/{cPoin}/sesi", {"auto": True})[0], 400)
cek("hanya 2 sesi ditolak", gel((f"{tgl(1)}T08:00", f"{tgl(1)}T09:00"), (f"{tgl(1)}T11:00", f"{tgl(1)}T12:00"))[0], 400)
cek("sesi tumpang tindih ditolak", gel((f"{tgl(1)}T08:00", f"{tgl(1)}T10:00"), (f"{tgl(1)}T09:00", f"{tgl(1)}T11:00"), (f"{tgl(1)}T13:00", f"{tgl(1)}T14:00"))[0], 400)
besok = [(f"{tgl(n)}T08:00", f"{tgl(n)}T09:00") for n in (1, 2, 3)]
cek("sesi bisa diedit", (gel(*besok)[0], jadwal_gel()), (204, besok))
cek("publish campuran bersesi", status(adm, cGel, "active"), 204)
cek("sesi terkunci saat Berlangsung", gel(auto=True)[0], 409)
pubGel = kode(pelajarA, "K gelombang")
m = pelajarA("GET", f"/api/kuis/{pubGel}/mapel")[1][0]
cek("belum waktunya: tampil jadwal sesi 1", (m["bisa"], m["ket"].startswith("Sesi 1: Dibuka")), (False, True))
code, out = pelajarA("GET", f"/api/kuis/{pubGel}/soal?mapel={m['id_subject']}")
cek("belum waktunya: server menolak mulai", (code, (pesan(out) or "").startswith("Sesi 1: Dibuka")), (409, True))
cek("campuran bersesi: kembali Draf", status(adm, cGel, "draft"), 204)
cek("kosongkan sesi", (gel(sessions=[])[0], jadwal_gel()), (204, []))
cek("publish tanpa sesi", status(adm, cGel, "active"), 204)
cek("tanpa sesi: bisa mulai mengikuti tanggal acara", pelajarA("GET", f"/api/kuis/{pubGel}/soal?mapel={m['id_subject']}")[0], 200)
