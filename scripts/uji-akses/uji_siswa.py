# Dijalankan dari uji.py (exec) sesudah uji_mode.py (yang mengimpor subprocess) (memakai A, B, sB, gA, adm, klien, cek, pesan, OTP). Semua data fiktif.
import random, time
ASLI_B = adm("GET", f"/api/admin/siswa/{sB['id']}")[1]["student"]


def wa_ok(nisn):  # tanda lolos OTP (wa_verified_at), seperti sesudah verifikasi WhatsApp sungguhan; gerbang siswa menuntutnya
    subprocess.run([os.path.join(os.environ["PG_BIN"], "psql"), os.environ["DATABASE_URL"], "-v", "ON_ERROR_STOP=1", "-Atc",
                    f"UPDATE m_student_credentials SET wa_verified_at=now() WHERE id_student=(SELECT id_student FROM m_students WHERE nisn='{nisn}')"], check=True, capture_output=True)


def murid(nomor, **kw):
    d = dict(nisn=f"99000000{nomor:02d}", name=f"Murid Uji {nomor}", gender="L", education_level="SMA", **{"class": "X-1"},
             telkomsel_number=f"081200099{nomor:02d}", status="active")
    d.update(kw)
    return d


cek("guru menambah siswa hanya ke sekolahnya (A 201; sekolah B 403)", [gA("POST", "/api/admin/siswa", murid(70, school_id=A, telkomsel_number=""))[0], gA("POST", "/api/admin/siswa", murid(71, school_id=B, telkomsel_number=""))[0]], [201, 403])
cek("guru mengisi nomor siswa baru ditolak (nomor hanya dari verifikasi siswa)", gA("POST", "/api/admin/siswa", murid(72, school_id=A))[0], 403)
cek("penolakan itu tidak menambah siswa satuan", adm("GET", "/api/admin/siswa?q=9900000001")[1]["total"], 0)
code, out = dev("POST", "/api/admin/siswa", murid(1, school_id=A))
cek("superdev menambah siswa ke sekolah A", code, 201)
baru = out["id"]
cek("jenjang beda dari sekolah ditolak", dev("POST", "/api/admin/siswa", murid(2, school_id=A, education_level="SMP"))[0], 400)
for nama_uji, kw in [("NISN 9 angka", dict(nisn="123456789")), ("tanpa nama", dict(name=" ")), ("tanpa jenis kelamin", dict(gender="")),
                     ("nomor tidak valid", dict(telkomsel_number="abc")), ("status tak dikenal", dict(status="hapus"))]:
    cek(f"tambah siswa {nama_uji} ditolak", dev("POST", "/api/admin/siswa", murid(2, school_id=A, **kw))[0], 400)
cek("NISN ganda ditolak", dev("POST", "/api/admin/siswa", murid(2, school_id=A, nisn=ASLI_B["nisn"]))[0], 409)
cek("nomor Telkomsel ganda ditolak (format lain)", dev("POST", "/api/admin/siswa", murid(2, school_id=A, telkomsel_number="628120009901"))[0], 409)
cek("superdev: sekolah tidak ada", dev("POST", "/api/admin/siswa", murid(3, school_id=999999))[0], 400)
cek("superdev: tanpa sekolah", dev("POST", "/api/admin/siswa", murid(3))[0], 400)
cek("superdev menambah siswa ke sekolah B", dev("POST", "/api/admin/siswa", murid(3, school_id=B))[0], 201)

for kueri in ("", f"?school_id={B}&size=50", f"?q={ASLI_B['nisn']}"):
    items = gA("GET", "/api/admin/siswa" + kueri)[1]["items"]
    cek(f"daftar guru hanya sekolahnya ({kueri or 'semua'})", {s["school_id"] for s in items} - {A}, set())
cek("guru mencari NISN sekolah lain: kosong", gA("GET", f"/api/admin/siswa?q={ASLI_B['nisn']}")[1]["total"], 0)
csv_guru = gA("GET", f"/api/admin/siswa/ekspor?school_id={B}", teks=True)[1]  # saringan sekolah lain dari URL diabaikan untuk guru
cek("ekspor guru: hanya siswa sekolahnya", (murid(1)["nisn"] in csv_guru, ASLI_B["nisn"] in csv_guru), (True, False))
cek("guru mengubah nomor siswa ditolak; nomor sama/dikosongkan tidak mengubah apa pun", [gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, telkomsel_number="081200099999"))[0], gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A))[0], gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, telkomsel_number=""))[0]], [403, 200, 200])
cek("nomor siswa tetap setelah itu", adm("GET", f"/api/admin/siswa/{baru}")[1]["student"]["telkomsel_number"], "628120009901")
cek("guru membuka detail siswanya", gA("GET", f"/api/admin/siswa/{baru}")[0], 200)
cek("guru membuka detail siswa sekolah lain: 404", gA("GET", f"/api/admin/siswa/{sB['id']}")[0], 404)
cek("guru mengubah siswa sekolah lain: 404", gA("PATCH", f"/api/admin/siswa/{sB['id']}", dict(ASLI_B, school_id=A, name="Diubah"))[0], 404)
cek("guru memakai sekolah asli siswa itu: 403", gA("PATCH", f"/api/admin/siswa/{sB['id']}", dict(ASLI_B, name="Diubah"))[0], 403)
cek("siswa sekolah lain tidak berubah", adm("GET", f"/api/admin/siswa/{sB['id']}")[1]["student"], ASLI_B)
cek("guru memindahkan siswanya ke sekolah lain ditolak", gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=B))[0], 403)
code, out = gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, nisn=ASLI_B["nisn"]))
cek("guru memakai NISN sekolah lain ditolak", code, 409)
cek("pesan ganda tidak membocorkan nama/sekolah pemiliknya", any(x in (pesan(out) or "") for x in (ASLI_B["name"], ASLI_B["school_name"])), False)

ip_acak = lambda: "10." + ".".join(str(random.randint(0, 255)) for _ in range(3))  # kuota per IP di Redis tidak terbawa antar-jalan
sandi_baru = lambda i: adm("POST", f"/api/admin/siswa/{i}/password-sementara", {})
cek("siswa tanpa password tidak bisa masuk", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": "apasaja123"})[0], 401)
cek("login OTP tiruan lama sudah tidak ada", klien()("POST", "/api/siswa/login", {"nisn": "9900000001", "otp": "123456"})[0] in (404, 405), True)
cek("guru sekolah lain tidak bisa membuat password: 404", gB("POST", f"/api/admin/siswa/{baru}/password-sementara", {})[0], 404)
code, out = gA("POST", f"/api/admin/siswa/{baru}/password-sementara", {})
cek("guru membuat password sementara siswanya", (code, len(out.get("password", ""))), (200, 9))
sementara = out["password"]
s0 = klien(ip=ip_acak())
code, out = s0("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": sementara.lower().replace("-", "")})
cek("password sementara boleh huruf kecil tanpa strip, wajib ganti", (code, out.get("must_change")), (200, True))
cek("sebelum ganti password, halaman lain ditolak", (s0("GET", "/api/siswa/me")[0], s0("GET", "/api/kuis")[0]), (428, 428))
for nama_uji, pw in [("pendek", "abc12"), ("sama dengan NISN", "9900000001"), ("sama dengan nomor", "08120009901"), ("sama dengan yang sementara", sementara)]:
    cek(f"password baru {nama_uji} ditolak", s0("POST", "/api/siswa/password", {"password": pw})[0], 400)
cek("ganti password", s0("POST", "/api/siswa/password", {"password": SANDI})[0], 204)
cek("sesudah ganti password, nomor tercatat tetapi belum terverifikasi: halaman ditolak 412", (s0("GET", "/api/siswa/me")[0], s0("GET", "/api/kuis")[0]), (412, 412))
cek("belum terverifikasi: nomor tercatat dikembalikan untuk diisikan di layar verifikasi", s0("GET", "/api/siswa/nomor")[1], {"status": "none", "phone": "628120009901"})
code, out = s0("POST", "/api/siswa/nomor", {"phone": "08120009901", "password": SANDI})
cek("belum terverifikasi: nomor tercatat boleh dipakai untuk verifikasi", (code, out.get("status")), (200, "pending"))
s0("POST", "/api/siswa/nomor/batal", {})
wa_ok("9900000001")
cek("sesudah verifikasi OTP, halaman terbuka", s0("GET", "/api/siswa/me")[0], 200)
cek("sudah terverifikasi: nomor yang sama ditolak", s0("POST", "/api/siswa/nomor", {"phone": "08120009901", "password": SANDI})[0], 400)
cek("ganti lagi lewat jalur sementara ditolak", s0("POST", "/api/siswa/password", {"password": SANDI + "x"})[0], 409)
cek("password sementara mati sesudah diganti", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": sementara})[0], 401)
cek("bukan JSON ditolak", klien()("POST", "/api/siswa/masuk", raw=b"{}", ctype="text/plain")[0], 415)
penebak, nisn_tebak = klien(ip=ip_acak()), f"96{random.randint(0, 99999999):08d}"
tebak = [penebak("POST", "/api/siswa/masuk", {"nisn": nisn_tebak, "password": "salah12345"})[0] for _ in range(6)]
cek("tebakan dibatasi 5 per NISN+IP", tebak, [401] * 5 + [429])

masuk = lambda call=None: (call or klien(ip=ip_acak()))("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": SANDI})[0]
sesi = klien()
cek("siswa baru bisa login", masuk(sesi), 200)
cek("sesi siswa aktif berlaku", sesi("GET", "/api/siswa/me")[0], 200)
cek("guru menonaktifkan siswanya", gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, status="inactive"))[0], 200)
cek("sesi lama siswa nonaktif langsung ditolak (profil)", sesi("GET", "/api/siswa/me")[0], 401)
cek("sesi lama siswa nonaktif langsung ditolak (kuis)", sesi("GET", "/api/kuis")[0], 401)
cek("siswa nonaktif tidak bisa login", masuk(), 401)
cek("guru mengaktifkan lagi", gA("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A))[0], 200)
cek("sesi lama tetap mati sesudah diaktifkan lagi", sesi("GET", "/api/siswa/me")[0], 401)
cek("bisa login lagi", masuk(sesi), 200)
cek("sesi baru berlaku", sesi("GET", "/api/siswa/me")[0], 200)
cek("membuat password sementara lagi mencabut sesi", (sandi_baru(baru)[0], sesi("GET", "/api/siswa/me")[0]), (200, 401))
cek("password buatan siswa tidak berlaku lagi", masuk(), 401)

sek = gA("GET", "/api/admin/sekolah")[1]
cek("daftar sekolah guru: hanya sekolahnya, tanpa PIC", [(s["id"], s["pics"]) for s in sek], [(A, [])])
cek("pencarian sekolah guru tetap dibatasi", [s["id"] for s in gA("GET", "/api/admin/sekolah?q=SMA")[1] if s["id"] != A], [])

# --- daftar sekolah: ringkas (semua) dan per halaman (tabel) ---
psql = os.path.join(os.environ["PG_BIN"], "psql")
kota = adm("GET", "/api/admin/sekolah")[1][0]["city_id"]
subprocess.run([psql, os.environ["DATABASE_URL"], "-qc", f"INSERT INTO m_schools (npsn, name, education_level, id_city, ownership) SELECT (80000000 + i)::text, 'SD Uji ' || lpad(i::text, 3, '0'), 'SD', {int(kota)}, CASE WHEN i <= 5 THEN 'Swasta' ELSE 'Negeri' END FROM generate_series(1, 260) i"], check=True)
semua_sek = adm("GET", "/api/admin/sekolah")[1]
cek("daftar ringkas tidak terpotong di 200", len(semua_sek) > 260, True)
cek("daftar ringkas tanpa PIC", any(s["pics"] for s in semua_sek), False)
hal = adm("GET", "/api/admin/sekolah?page=1&q=SD+Uji")[1]
cek("per halaman: 20 baris + total", (len(hal["items"]), hal["total"], hal["page"], hal["size"]), (20, 260, 1, 20))
cek("halaman terakhir", len(adm("GET", "/api/admin/sekolah?page=13&q=SD+Uji")[1]["items"]), 20)
cek("saringan status", adm("GET", "/api/admin/sekolah?page=1&q=SD+Uji&ownership=Swasta")[1]["total"], 5)
cek("saringan jenjang + awalan NPSN", adm("GET", "/api/admin/sekolah?page=1&q=800000&level=SMA")[1]["total"], 0)
cek("ukuran halaman dibatasi", adm("GET", "/api/admin/sekolah?page=1&size=9999")[1]["size"], 20)
cek("halaman membawa PIC", any(s["pics"] for s in adm("GET", "/api/admin/sekolah?page=1&size=50&level=SMA")[1]["items"]), True)
g = gA("GET", "/api/admin/sekolah?page=1")[1]
cek("guru per halaman: hanya sekolahnya tanpa PIC", (g["total"], [(s["id"], s["pics"]) for s in g["items"]]), (1, [(A, [])]))
baru_sek = dict(npsn="70000001", name="SD Uji Status", education_level="SD", city_id=kota, address="", ownership="Swasta")
code, out = adm("POST", "/api/admin/sekolah", baru_sek)
cek("tambah sekolah dengan status", code, 200)
cek("status tersimpan", adm("GET", "/api/admin/sekolah?page=1&q=70000001")[1]["items"][0]["ownership"], "Swasta")
cek("status tak dikenal ditolak", adm("PATCH", f"/api/admin/sekolah/{out['id']}", dict(baru_sek, ownership="Lain"))[0], 400)

# --- beranda guru: hanya sekolahnya ---
b = gA("GET", "/api/admin/beranda-sekolah")[1]
milik = {c["id"]: c for c in gA("GET", "/api/admin/kompetisi")[1]}
cek("beranda guru: daftar sama dengan yang boleh dilihat guru", sorted(c["id"] for c in b["competitions"]), sorted(milik))
cek("beranda guru: jumlah siswa sekolahnya", b["school"]["students"], gA("GET", "/api/admin/siswa")[1]["total"])
cek("beranda guru: tanpa daftar id siswa", "StudentIDs" in b["school"] or "student_ids" in b["school"], False)
semuaB = {c["id"]: c for c in gB("GET", "/api/admin/beranda-sekolah")[1]["competitions"]}
cek("beranda guru B tanpa challenge sekolah A", cA in semuaB, False)
ka = next(c for c in b["competitions"] if c["id"] == kSemua)
kb = semuaB[kSemua]
cek("peserta dihitung per sekolah (A dan B masing-masing 1 pada kompetisi bersama)", (ka["participants"], kb["participants"]), (1, 1))

# --- monitoring superdev ---
code, mon = dev("GET", "/api/admin/monitor")
srv = mon["server"]
cek("monitor: terbaca", (code, srv["db"]["ok"], srv["redis"]["ok"]), (200, True, True))
cek("monitor: CPU, RAM, disk terisi", all(x is not None for x in (srv["cpu_pct"], srv["memory"], srv["disk"])), True)
cek("monitor: angka masuk akal", (0 <= srv["cpu_pct"] <= 100, 0 < srv["memory"]["pct"] <= 100, 0 < srv["disk"]["pct"] <= 100, srv["db"]["size_bytes"] > 0, srv["redis"]["used_bytes"] > 0), (True,) * 5)
cek("monitor: siswa yang sedang ujian terhitung", mon["exams"]["students"] >= 1, True)
teks = json.dumps(mon)
cek("monitor: tanpa URL koneksi atau kata sandi", any(x and x in teks for x in (os.environ.get("DATABASE_URL"), PW)), False)

# --- impor CSV (data fiktif) ---
JUDUL = "nisn;nama;jenis_kelamin;kelas\n"


def berkas(*nomor, ganti=None):
    baris = [f"98000000{i:02d};Impor Uji {i};{'L' if i % 2 else 'P'};X-1" for i in nomor]
    if ganti:
        baris[-1] = ganti
    return JUDUL + "\n".join(baris) + "\n"


def jumlah(sekolah):
    return adm("GET", f"/api/admin/siswa?school_id={sekolah}&size=1")[1]["total"]


awalA, awalB = jumlah(A), jumlah(B)
def impor(*nomor, **kw):
    return dev("POST", "/api/admin/siswa/impor", {"school_id": A, "csv": berkas(*nomor, **kw)})


cek("guru mengimpor CSV hanya ke sekolahnya (A 201; sekolah B 404 dan tidak menambah)", (gA("POST", "/api/admin/siswa/impor", {"school_id": A, "csv": berkas(80)})[0], gA("POST", "/api/admin/siswa/impor", {"school_id": B, "csv": berkas(81)})[0], jumlah(A) - awalA, jumlah(B) - awalB), (201, 404, 1, 0))
awalA = jumlah(A)
code, out = impor(1, 2, 3)
cek("superdev mengimpor 3 siswa", (code, out["imported"], out["errors"], jumlah(A) - awalA), (201, 3, [], 3))
cek("siswa hasil impor belum punya password", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": "9800000001", "password": "apasaja123"})[0], 401)
code, out = impor(4, 5, 6, ganti="123;Rusak;L;X-1")
cek("satu baris salah: tidak ada yang disimpan", (code, out["imported"], len(out["errors"]) > 0, jumlah(A) - awalA), (200, 0, True, 3))
bentrok = f"{ASLI_B['nisn']};Bentrok;L;X-1"
code, out = impor(7, 8, ganti=bentrok)
cek("NISN sekolah lain: ditolak semua", (out["imported"], jumlah(A) - awalA, jumlah(B) - awalB), (0, 3, 0))
code, out = dev("POST", "/api/admin/siswa/impor", {"school_id": A, "csv": "nisn;nama;jenis_kelamin;kelas;nomor_telkomsel\n9800000009;X;L;X-1;081300000001\n"})
cek("impor dengan nomor terisi ditolak: pakai templat baru", (code, out["imported"], len(out["errors"]), "templat baru" in out["errors"][0]), (200, 0, 1, True))
# siswa sekolah ini yang sudah aktif sendiri (WA terverifikasi) dilewati; yang belum aktif tetap dilaporkan sudah terdaftar
subprocess.run([os.path.join(os.environ["PG_BIN"], "psql"), os.environ["DATABASE_URL"], "-v", "ON_ERROR_STOP=1", "-Atc", "INSERT INTO m_student_credentials (id_student, password_hash, wa_verified_at) SELECT id_student, 'x', now() FROM m_students WHERE nisn='9800000001'"], check=True, capture_output=True)
code, out = impor(1)
cek("siswa yang sudah aktif sendiri dilewati", (code, out["imported"], out["skipped"], out["errors"], jumlah(A) - awalA), (201, 0, 1, [], 3))
cek("siswa belum aktif tetap dilaporkan sudah terdaftar", impor(2)[1]["errors"], ["Baris 2: NISN sudah terdaftar"])
# kolom password_sementara: siswa baru langsung bisa masuk, huruf besar/kecil diabaikan, wajib ganti password (428)
code, out = dev("POST", "/api/admin/siswa/impor", {"school_id": A, "csv": "nisn;nama;jenis_kelamin;kelas;nomor_telkomsel;password_sementara\n9800000090;Impor Uji 90;L;X-1;;Sandi Uji-90\n"})
cek("impor dengan password_sementara", (code, out["imported"], out["errors"]), (201, 1, []))
k90 = klien(ip=ip_acak())
code = k90("POST", "/api/siswa/masuk", {"nisn": "9800000090", "password": "sandi uji-90"})[0]
cek("siswa masuk dengan password_sementara (huruf kecil), lalu wajib ganti password", (code, k90("GET", "/api/kuis")[0]), (200, 428))
cek("password_sementara salah ditolak", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": "9800000090", "password": "salahsalah"})[0], 401)
cek("superdev tanpa sekolah ditolak", dev("POST", "/api/admin/siswa/impor", {"csv": berkas(10)})[0], 400)
cek("superdev mengimpor ke sekolah B", dev("POST", "/api/admin/siswa/impor", {"school_id": B, "csv": berkas(11, 12)})[1]["imported"], 2)
cek("berkas terlalu besar ditolak", dev("POST", "/api/admin/siswa/impor", {"school_id": B, "csv": "x" * 600000})[0], 400)

# --- password sementara massal ---
massal = lambda call, **kw: call("POST", "/api/admin/siswa/password-sementara-massal", dict({"school_id": A}, **kw))
cek("massal hanya superdev: guru, admin ditolak", [massal(c, run=True)[0] for c in (gA, adm)], [403, 403])
cek("massal tanpa sekolah ditolak", massal(dev, school_id=0)[0], 400)
k = klien(ip=ip_acak())
k("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": sandi_baru(baru)[1]["password"]})
cek("siswa menetapkan password sendiri", k("POST", "/api/siswa/password", {"password": SANDI})[0], 204)
hit = massal(dev)[1]
code, out = massal(dev, run=True)
cek("massal: jumlah sesuai hitungan, maks 100", (code, len(out["items"])), (200, min(hit["total"], 100)))
cek("massal tidak menyentuh password buatan siswa", (any(x["nisn"] == "9900000001" for x in out["items"]), masuk()), (False, 200))
satu = out["items"][0]
sisa = out["remaining"]
while sisa:
    sisa = massal(dev, run=True)[1]["remaining"]
cek("sesudah massal tidak ada yang tanpa password", massal(dev)[1]["total"], 0)
cek("lembar massal bisa dipakai masuk", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": satu["nisn"], "password": satu["password"]})[0], 200)
ulang = massal(dev, redo=True)[1]
r1 = massal(dev, redo=True, run=True, since=ulang["since"])[1]
cek("buat ulang: hanya password sementara, batch berikutnya maju", (len(r1["items"]), r1["remaining"], any(x["nisn"] == "9900000001" for x in r1["items"])), (min(ulang["total"], 100), max(ulang["total"] - 100, 0), False))


# --- daftar mandiri (OTP tiruan, lolos sesudah 3 detik) ---
def calon(n, **kw):
    acak = f"{random.randint(0, 999999):06d}"
    d = dict(nisn=f"97{n:02d}{acak}", name="Daftar Uji", gender="P", school_id=A, phone=f"0813{n:02d}{acak}", password=SANDI)
    d.update(kw)
    return d


# nomor lama yang tidak sesuai format tidak boleh menghalangi admin menonaktifkan siswanya
subprocess.run([psql, os.environ["DATABASE_URL"], "-qc", f"UPDATE m_students SET telkomsel_number='12345678' WHERE id_student={int(baru)}"], check=True)
cek("nomor lama tak sesuai format: siswa tetap bisa dinonaktifkan", adm("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, status="inactive", telkomsel_number="12345678"))[0], 200)
cek("mengganti ke nomor tak sesuai tetap ditolak", adm("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A, telkomsel_number="12345679"))[0], 400)
cek("nomor dikembalikan", adm("PATCH", f"/api/admin/siswa/{baru}", murid(1, school_id=A))[0], 200)
cek("daftar tersedia (mode uji ditandai)", klien()("GET", "/api/siswa/daftar")[1], {"available": True, "trial": True})
for nama_uji, kw in [("nomor bukan Telkomsel", dict(phone="085700000001")), ("password pendek", dict(password="abc")), ("tanpa sekolah", dict(school_id=0))]:
    cek(f"daftar {nama_uji} ditolak", klien(ip=ip_acak())("POST", "/api/siswa/daftar", calon(1, **kw))[0], 400)
cek("daftar NISN terdaftar ditolak", klien(ip=ip_acak())("POST", "/api/siswa/daftar", calon(2, nisn="9900000001"))[0], 409)
cek("daftar nomor terdaftar (format lain) ditolak", klien(ip=ip_acak())("POST", "/api/siswa/daftar", calon(2, phone="+62 812-0009-901"))[0], 409)
d, alamat = calon(3), ip_acak()
p, lain = klien(ip=alamat), klien(ip=alamat)
code, out = p("POST", "/api/siswa/daftar", d)
cek("daftar membuat transaksi", (code, out.get("status"), out.get("phone")), (200, "pending", "62" + d["phone"][1:]))
cek("belum terverifikasi: akun belum dibuat", adm("GET", f"/api/admin/siswa?q={d['nisn']}")[1]["total"], 0)
cek("kirim ulang data sama memakai transaksi lama", p("POST", "/api/siswa/daftar", d)[1].get("wa_link"), out["wa_link"])
cek("nomor sama dari browser lain kena jeda", lain("POST", "/api/siswa/daftar", d)[0], 429)
cek("browser lain tidak melihat transaksi", lain("GET", "/api/siswa/otp")[1], {"status": "none"})
time.sleep(5.5)
hasil = p("GET", "/api/siswa/otp")
cek("terverifikasi: akun dibuat", (hasil[0], hasil[1].get("status"), adm("GET", f"/api/admin/siswa?q={d['nisn']}")[1]["total"]), (200, "verified", 1))
cek("verifikasi TIDAK langsung memasukkan siswa", p("GET", "/api/siswa/me")[0], 401)
cek("cek ulang tidak membuat akun ganda", (p("GET", "/api/siswa/otp")[1].get("status"), adm("GET", f"/api/admin/siswa?q={d['nisn']}")[1]["total"]), ("verified", 1))
cek("masuk sendiri sesudah daftar, tanpa wajib ganti", (p("POST", "/api/siswa/masuk", {"nisn": d["nisn"], "password": SANDI})[0], p("GET", "/api/siswa/me")[0]), (200, 200))
cek("keluar menghapus sisa transaksi daftar", (p("POST", "/api/siswa/logout", {})[0], p("GET", "/api/siswa/otp")[1], p("GET", "/api/siswa/me")[0]), (204, {"status": "none"}, 401))
cek("masuk dengan password buatan sendiri", klien(ip=ip_acak())("POST", "/api/siswa/masuk", {"nisn": d["nisn"], "password": SANDI})[0], 200)
q = klien(ip=ip_acak())
q("POST", "/api/siswa/daftar", calon(4))
cek("ganti nomor membatalkan transaksi", (q("POST", "/api/siswa/otp/batal", {})[0], q("GET", "/api/siswa/otp")[1]), (204, {"status": "none"}))
cek("jeda per browser tetap berlaku sesudah ganti nomor", q("POST", "/api/siswa/daftar", calon(5))[0], 429)
cek("cari sekolah: minimal 3 huruf", klien()("GET", "/api/sekolah/cari?q=SM")[1], [])
cari = klien()("GET", "/api/sekolah/cari?q=SMA")[1]
cek("cari sekolah: maks 10, tanpa PIC", (0 < len(cari) <= 10, sorted(cari[0])), (True, ["city", "education_level", "id", "name", "npsn"]))
cek("cari sekolah: % bukan wildcard", klien()("GET", "/api/sekolah/cari?q=%25%25%25")[1], [])

# --- webhook, biaya, dan jatah OTP (superdev) ---
import hashlib, hmac, urllib.error, urllib.request

RAHASIA = os.environ["OTPID_WEBHOOK_SECRET"]


def webhook(isi, rahasia=RAHASIA, umur=0):
    badan = json.dumps(isi).encode()
    waktu = str(int(time.time()) - umur)
    tanda = hmac.new(rahasia.encode(), waktu.encode() + b"." + badan, hashlib.sha256).hexdigest()
    req = urllib.request.Request(BASE + "/api/otp/webhook", data=badan, method="POST",
                                 headers={"Content-Type": "application/json", "X-OTPID-Timestamp": waktu, "X-OTPID-Signature": tanda})
    try:
        with urllib.request.urlopen(req) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


def redis(*arg):
    return subprocess.run(["C:/Program Files/Memurai/memurai-cli.exe", "-n", "9", "--raw", *arg], capture_output=True, text=True).stdout.strip()


def pending_milik(nisn):
    for kunci in redis("keys", "otppend:*").split():
        isi = redis("get", kunci)
        if isi.startswith("{") and json.loads(isi)["reg"]["nisn"] == nisn:
            return kunci, json.loads(isi)


def tx_milik(nisn):
    return pending_milik(nisn)[1]["tx"]


h, w = calon(6), klien(ip=ip_acak())
cek("daftar untuk uji webhook", w("POST", "/api/siswa/daftar", h)[0], 200)
tx = tx_milik(h["nisn"])
nomor62 = "62" + h["phone"][1:]
peristiwa = dict(event="otp.verified", otp_id=tx, external_id="", channel="whatsapp_inbound", number=nomor62, verified_at="2026-01-01 00:00:00")
cek("webhook tanda tangan salah ditolak", webhook(peristiwa, rahasia="salah"), 401)
cek("webhook basi ditolak", webhook(peristiwa, umur=3600), 401)
cek("webhook sah untuk nomor lain diterima", webhook(dict(peristiwa, number="6281200000000")), 204)
cek("nomor tidak cocok: belum dianggap terverifikasi", w("GET", "/api/siswa/otp")[1]["status"], "pending")
cek("webhook sah diterima, juga bila terkirim dua kali", [webhook(peristiwa), webhook(peristiwa)], [204, 204])
cek("webhook membuat verifikasi langsung berlaku (tanpa menunggu penyedia)", w("GET", "/api/siswa/otp")[1]["status"], "verified")

code, o = dev("GET", "/api/admin/otp")
cek("ringkasan OTP superdev", (code, o["mode"], o["balance"], o["webhook"]), (200, "stub", 100000, True))
cek("transaksi tercatat berikut biayanya", (o["month_count"] >= 3, o["month_spend"], o["month_verified"] >= 2), (True, o["month_count"] * 120, True))
cek("batas bawaan terpasang", (o["monthly_cap"], o["low_balance"]), (100000, 12000))
cek("batas tidak valid ditolak", [dev("PUT", "/api/admin/otp", x)[0] for x in ({"monthly_cap": -1, "low_balance": 0}, {"monthly_cap": 5})], [400, 400])
cek("ubah batas", (dev("PUT", "/api/admin/otp", {"monthly_cap": o["month_spend"], "low_balance": 500})[0], dev("GET", "/api/admin/otp")[1]["monthly_cap"]), (204, o["month_spend"]))
code, out = klien(ip=ip_acak())("POST", "/api/siswa/daftar", calon(7))
cek("batas biaya tercapai: daftar ditutup", (code, "ditutup" in pesan(out)), (503, True))
cek("transaksi tidak bertambah saat ditutup", dev("GET", "/api/admin/otp")[1]["month_count"], o["month_count"])
dev("PUT", "/api/admin/otp", {"monthly_cap": 0, "low_balance": 500})
j, x = calon(8), klien(ip=ip_acak())
cek("batas 0 = tanpa batas", x("POST", "/api/siswa/daftar", j)[0], 200)
cek("nomor kena jeda dari browser lain", klien(ip=ip_acak())("POST", "/api/siswa/daftar", j)[0], 429)
cek("buka jatah nomor (format bebas)", dev("POST", "/api/admin/otp/buka-nomor", {"phone": "+62 " + j["phone"][1:]})[1], {"unlocked": True})
cek("sesudah dibuka bisa minta lagi", klien(ip=ip_acak())("POST", "/api/siswa/daftar", j)[0], 200)
cek("buka jatah nomor tidak valid ditolak", dev("POST", "/api/admin/otp/buka-nomor", {"phone": "123"})[0], 400)

# pesan terkirim tepat waktu tetapi siswa telat kembali: akun tetap dibuat
t, y = calon(9), klien(ip=ip_acak())
code, out = y("POST", "/api/siswa/daftar", t)
cek("layar tunggu membawa data kirim manual", (code, out["to_number"], bool(out["message"])), (200, "6280000000000", True))
kunci, isi = pending_milik(t["nisn"])
isi["expires"] = "2020-01-01T00:00:00Z"
redis("set", kunci, json.dumps(isi), "keepttl")
time.sleep(5.5)
cek("lewat waktu tetapi sudah terverifikasi: akun tetap dibuat", (y("GET", "/api/siswa/otp")[1].get("status"), adm("GET", f"/api/admin/siswa?q={t['nisn']}")[1]["total"]), ("verified", 1))

# --- ganti nomor oleh siswa (SOP sama dengan daftar) ---
g = klien(ip=ip_acak())
cek("ganti nomor tanpa login ditolak", g("POST", "/api/siswa/nomor", {"phone": "081300000000", "password": SANDI})[0], 401)
cek("siswa daftar tadi masuk", g("POST", "/api/siswa/masuk", {"nisn": d["nisn"], "password": SANDI})[0], 200)
lama = adm("GET", f"/api/admin/siswa?q={d['nisn']}")[1]["items"][0]["id"]
nomor_siswa = lambda: adm("POST", f"/api/admin/siswa/{lama}/nomor", {})[1]["telkomsel_number"]
awal = nomor_siswa()
baru_hp = f"0852{random.randint(0, 99999999):08d}"
minta = lambda c, hp, pw=SANDI: c("POST", "/api/siswa/nomor", {"phone": hp, "password": pw})
code, out = minta(g, baru_hp, "salah-sandi-123")
cek("password salah: ditolak tanpa mengeluarkan siswa", (code, pesan(out), g("GET", "/api/siswa/me")[0]), (400, "Password salah", 200))
cek("nomor bukan Telkomsel ditolak", minta(g, "085712345678")[0], 400)
cek("nomor yang sama ditolak", minta(g, awal)[0], 400)
cek("nomor milik siswa lain ditolak", minta(g, "62" + h["phone"][1:])[0], 409)
code, out = minta(g, "+62 " + baru_hp[1:5] + "-" + baru_hp[5:])
cek("minta ganti nomor (format bebas)", (code, out.get("status"), out.get("phone"), out.get("to_number")), (200, "pending", "62" + baru_hp[1:], "6280000000000"))
cek("sebelum terverifikasi nomor tidak berubah", nomor_siswa(), awal)
cek("minta ulang nomor sama memakai transaksi lama", minta(g, baru_hp)[1].get("wa_link"), out["wa_link"])
cek("siswa lain tidak melihat transaksinya", pelajarB("GET", "/api/siswa/nomor")[1]["status"], "none")
time.sleep(5.5)
cek("terverifikasi: nomor berubah", (g("GET", "/api/siswa/nomor")[1].get("status"), nomor_siswa()), ("verified", "62" + baru_hp[1:]))
cek("cek ulang tetap berhasil, sesi tetap berlaku", (g("GET", "/api/siswa/nomor")[1].get("status"), g("GET", "/api/siswa/me")[0]), ("verified", 200))
cek("batal membersihkan status", (g("POST", "/api/siswa/nomor/batal", {})[0], g("GET", "/api/siswa/nomor")[1]["status"]), (204, "none"))
# jatah harian per siswa: sudah 1 transaksi, sisa 2 (jeda per browser/nomor dibuka lewat Redis uji)
coba = []
for _ in range(3):
    for k in redis("keys", "otpcool:*").split():
        redis("del", k)
    coba.append(minta(g, f"0853{random.randint(0, 99999999):08d}")[0])
cek("maksimal 3 transaksi ganti nomor per siswa per hari", coba, [200, 200, 429])
cek("password sementara dari guru membatalkan ganti nomor", (sandi_baru(lama)[0], redis("exists", f"otpnomor:{lama}")), (200, "0"))
salah = klien(ip=ip_acak())
cek("siswa lain masuk untuk uji tebakan", salah("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": SANDI})[0], 200)
cek("tebakan password lewat ganti nomor dibatasi", [minta(salah, "081300000000", "tebak-sandi-123")[0] for _ in range(6)], [400] * 5 + [429])
