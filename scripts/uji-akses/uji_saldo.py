# Dijalankan dari uji.py (exec) sesudah uji_impor_sekolah.py: dompet OTP per Branch/Cluster (migrasi 00045). Memakai ab, ac, ab2, adm, dev, guru_a, bA, bB, cA1, cA2, cB1,
# SEK, SANDI, klien, ip_acak, sqlw, cek, time, random.
# Aturan: tiap OTP Rp120 ditahan di dompet wilayah sekolah (Cluster bila punya jatah, selain itu Branch) SEBELUM memanggil penyedia; verified = potong,
# kedaluwarsa = lepas; habis = daftar ditolak (503). Saklar mati = perilaku lama. Hanya admin pusat/superdev mengisi; admin Branch mengajukan dan membagi.
import concurrent.futures

H = 120
dompet = lambda c: c("GET", "/api/admin/otp/dompet")
BA, BB = bA["id"], bB["id"]
CA1, CA2, CB1 = cA1["id"], cA2["id"], cB1["id"]
cl = lambda c, cid: next(x for x in dompet(c)[1]["clusters"] if x["id"] == cid)
cab = lambda c, b: next(x for x in dompet(c)[1]["branches"] if x["id"] == b)

# --- siapa melihat apa ---
cek("tanpa hak: guru ditolak, siswa/tanpa login 401", (dompet(guru_a)[0], dompet(klien())[0]), (403, 401))
cek("pusat dan superdev melihat semua branch + saldo nyata, saklar mati", (dompet(adm)[1]["peran"], dompet(dev)[1]["peran"], "nyata" in dompet(adm)[1], dompet(adm)[1]["aktif"]), ("pusat", "pusat", True, False))
cek("admin Branch hanya cluster branch-nya (tanpa branch lain, tanpa saldo nyata)", (dompet(ab)[1]["peran"], {CA1, CA2} <= {x["id"] for x in dompet(ab)[1]["clusters"]} and CB1 not in {x["id"] for x in dompet(ab)[1]["clusters"]}, "nyata" in dompet(ab)[1], "branches" in dompet(ab)[1]), ("branch", True, False, False))
cek("admin Cluster hanya clusternya sendiri", (dompet(ac)[1]["peran"], [x["id"] for x in dompet(ac)[1]["clusters"]], "saldo" in dompet(ac)[1], "pengajuan" in dompet(ac)[1]), ("cluster", [CA1], False, False))
cek("jumlah siswa per cluster tampil untuk admin Branch", all("siswa" in x for x in dompet(ab)[1]["clusters"]), True)

# --- isi saldo: hanya admin pusat/superdev ---
isi = lambda c, b, n, cat="uji": c("POST", "/api/admin/otp/dompet/isi", {"id_branch": b, "nilai": n, "catatan": cat})[0]
cek("admin Branch, Cluster, guru tidak bisa mengisi", [isi(c, BA, 1000) for c in (ab, ac, guru_a)], [403, 403, 403])
cek("nominal tidak sah ditolak (0, negatif, terlalu besar) dan branch tidak ada", [isi(adm, BA, 0), isi(adm, BA, -5), isi(adm, BA, 2_000_000_000), isi(adm, 999999, 100)], [400, 400, 400, 400])
cek("admin pusat mengisi branch A Rp600 (5 pendaftar)", (isi(adm, BA, 5 * H), cab(adm, BA)["saldo"], cab(adm, BB)["saldo"]), (204, 5 * H, 0))
cek("admin Branch A melihat saldo dompetnya, Branch B melihat nol", (dompet(ab)[1]["saldo"]["saldo"], dompet(ab2)[1]["saldo"]["saldo"]), (5 * H, 0))

# --- pengajuan isi saldo ---
ajukan = lambda c, n=H: c("POST", "/api/admin/otp/pengajuan", {"nilai": n, "catatan": "transfer uji"})[0]
cek("hanya admin Branch yang mengajukan", [ajukan(ac), ajukan(guru_a), ajukan(adm), ajukan(dev)], [403, 403, 403, 403])
cek("pengajuan nominal tidak sah ditolak", ajukan(ab, 0), 400)
cek("admin Branch A mengajukan", ajukan(ab, 2 * H), 204)
ajuan = lambda: dompet(adm)[1]["pengajuan"]
cek("admin pusat melihat pengajuan menunggu dengan nama branch", [(x["id_branch"], x["nilai"], x["status"]) for x in ajuan()], [(BA, 2 * H, "menunggu")])
cek("admin Branch B tidak melihat pengajuan branch A", dompet(ab2)[1]["pengajuan"], [])
pid = ajuan()[0]["id"]
putus = lambda c, i, setuju: c("POST", f"/api/admin/otp/pengajuan/{i}", {"setuju": setuju, "catatan": "uji"})[0]
cek("admin Branch tidak bisa memutuskan pengajuan sendiri", (putus(ab, pid, True), putus(ac, pid, True)), (403, 403))
cek("setujui: saldo bertambah; diputuskan kedua kali 404", (putus(adm, pid, True), cab(adm, BA)["saldo"], putus(dev, pid, True)), (204, 7 * H, 404))
ajukan(ab, H)
cek("tolak: saldo tidak berubah", (putus(dev, ajuan()[0]["id"], False), cab(adm, BA)["saldo"], ajuan()), (204, 7 * H, []))
cek("riwayat pengajuan terlihat admin Branch (disetujui dan ditolak)", sorted(x["status"] for x in dompet(ab)[1]["pengajuan"]), ["disetujui", "ditolak"])
for _ in range(3):
    ajukan(ab)
cek("maksimal 3 pengajuan menunggu (409)", ajukan(ab), 409)
for x in ajuan():
    putus(adm, x["id"], False)

# --- jumlah dompet tidak boleh melebihi saldo OTP.ID (stub: Rp100.000), supaya satu transfer tidak tercatat dua kali ---
SISA = 100_000 - 7 * H
ajukan(ab, SISA + 1)
lebih = ajuan()[0]["id"]
cek("setujui melebihi saldo OTP.ID: 409, saldo tetap, pengajuan tetap menunggu", (putus(adm, lebih, True), cab(adm, BA)["saldo"], [x["id"] for x in ajuan()]), (409, 7 * H, [lebih]))
putus(adm, lebih, False)
cek("isi manual melebihi sisa: 409", (isi(adm, BB, SISA + 1), cab(adm, BB)["saldo"]), (409, 0))
with concurrent.futures.ThreadPoolExecutor(4) as ex:
    serentak = sorted(ex.map(lambda _: isi(adm, BB, SISA), range(4)))
cek("isi serentak sebesar sisa: hanya satu yang masuk", (serentak, cab(adm, BB)["saldo"]), ([204, 409, 409, 409], SISA))
sqlw(f"UPDATE m_otp_wallets SET saldo = 0 WHERE id_branch = {int(BB)}")

# --- bagi ke cluster (manual) dan tarik kembali ---
bagi = lambda c, cid, n: c("POST", "/api/admin/otp/bagi", {"id_cluster": cid, "nilai": n})[0]
cek("hanya admin Branch yang membagi", [bagi(ac, CA1, H), bagi(guru_a, CA1, H), bagi(adm, CA1, H)], [403, 403, 403])
cek("tidak bisa membagi ke cluster branch lain atau yang tidak ada", [bagi(ab, CB1, H), bagi(ab2, CA1, H), bagi(ab, 999999, H)], [403, 403, 403])
cek("nominal 0 ditolak; melebihi saldo 409 dan saldo tidak berubah", (bagi(ab, CA1, 0), bagi(ab, CA1, 99 * H), dompet(ab)[1]["saldo"]["saldo"]), (400, 409, 7 * H))
cek("bagi 2 pendaftar ke cluster A1", (bagi(ab, CA1, 2 * H), dompet(ab)[1]["saldo"]["saldo"], cl(ab, CA1)["saldo"]), (204, 5 * H, 2 * H))
cek("admin Cluster A1 melihat jatahnya", cl(ac, CA1)["saldo"], 2 * H)
cek("tarik kembali 1 pendaftar", (bagi(ab, CA1, -H), dompet(ab)[1]["saldo"]["saldo"], cl(ab, CA1)["saldo"]), (204, 6 * H, H))
cek("tarik melebihi jatah cluster 409", bagi(ab, CA1, -5 * H), 409)
cek("total semua dompet = isi - 0 terpakai (uang tidak hilang saat bagi)", dompet(adm)[1]["total"], 7 * H)

# --- saklar ---
sak = lambda c, on: c("PUT", "/api/admin/otp/saklar", {"on": on})[0]
cek("hanya superdev yang memegang saklar", [sak(ab, True), sak(adm, True), sak(guru_a, True)], [403, 403, 403])


# --- daftar memakai dompet ---
def calon2(sekolah, n):
    acak = f"{random.randint(0, 999999):06d}"
    return dict(nisn=f"95{n:02d}{acak}", name="Dompet Uji", gender="P", school_id=sekolah, phone=f"0813{n:02d}{acak}", password=SANDI)


def daftar_ke(sekolah, n):
    k = klien(ip=ip_acak())
    code, out = k("POST", "/api/siswa/daftar", calon2(sekolah, n))
    return code, out or {}, k


cek("saklar mati: daftar sekolah branch B (dompet kosong) tetap jalan", daftar_ke(SEK["b1"], 1)[0], 200)
cek("superdev menyalakan saklar", (sak(dev, True), dompet(adm)[1]["aktif"]), (204, True))
code, out, _ = daftar_ke(SEK["b1"], 2)
cek("saklar nyala: branch B tanpa saldo diblokir dengan pesan jelas", (code, "hubungi PIC sekolahmu" in out.get("error", "")), (503, True))
cek("pemblokiran tidak menahan apa pun", cab(adm, BB)["tertahan"], 0)

# sekolah a1 (cluster A1, jatah 1 pendaftar): satu lolos, kedua diblokir, dompet branch A tidak ikut terpakai
code, out, k_a1 = daftar_ke(SEK["a1"], 3)
cek("daftar sekolah cluster A1: lolos, harga ditahan di dompet cluster", (code, out.get("status"), cl(ab, CA1)["tertahan"], dompet(ab)[1]["saldo"]["tertahan"]), (200, "pending", H, 0))
cek("jatah cluster habis: diblokir, TIDAK mengambil dari dompet branch", (daftar_ke(SEK["a1"], 4)[0], dompet(ab)[1]["saldo"]["tertahan"]), (503, 0))
# sekolah a2 (cluster A2 tanpa jatah): memakai dompet Branch A
code, out, k_a2 = daftar_ke(SEK["a2"], 5)
cek("cluster tanpa jatah memakai dompet branch", (code, dompet(ab)[1]["saldo"]["tertahan"]), (200, H))

# serentak: 8 pendaftar bersamaan tidak boleh menembus saldo tersedia dompet branch A
tersedia = (dompet(ab)[1]["saldo"]["saldo"] - dompet(ab)[1]["saldo"]["tertahan"]) // H
with concurrent.futures.ThreadPoolExecutor(8) as ex:
    hasil = list(ex.map(lambda n: daftar_ke(SEK["a2"], 10 + n)[0], range(8)))
cek("serentak: yang lolos persis sebanyak saldo tersedia, sisanya 503", (hasil.count(200), hasil.count(503)), (min(8, tersedia), 8 - min(8, tersedia)))
s = dompet(ab)[1]["saldo"]
cek("saldo tidak pernah minus dan tahanan tidak melebihi saldo", (s["saldo"] >= 0, s["tertahan"] <= s["saldo"]), (True, True))

# verified (stub 3 detik): status memotong; cek berulang tidak memotong dua kali
time.sleep(4)
saldo_b = dompet(ab)[1]["saldo"]["saldo"]
cek("terverifikasi: tahanan cluster jadi potongan", (k_a1("GET", "/api/siswa/otp")[1].get("status"), cl(ab, CA1)["saldo"], cl(ab, CA1)["tertahan"], cl(ab, CA1)["terpakai"]), ("verified", 0, 0, H))
k_a1("GET", "/api/siswa/otp")
cek("cek ulang tidak memotong ganda", (cl(ab, CA1)["saldo"], cl(ab, CA1)["terpakai"]), (0, H))
cek("admin Cluster melihat pemakaian jatahnya", (cl(ac, CA1)["saldo"], cl(ac, CA1)["terpakai"]), (0, H))
k_a2("GET", "/api/siswa/otp")
cek("terverifikasi di dompet branch: saldo turun satu harga", dompet(ab)[1]["saldo"]["saldo"], saldo_b - H)

# kedaluwarsa: transaksi tertahan lama yang tidak terbukti verified dilepas pemeriksa berkala (tx_id tanpa awalan angka = stub menjawab belum verified)
dompet_a = "(SELECT id_wallet FROM m_otp_wallets WHERE id_branch=%d AND id_cluster IS NULL)" % BA
sebelum = dompet(ab)[1]["saldo"]
sqlw(f"""UPDATE m_otp_wallets SET tertahan = tertahan + {H} WHERE id_wallet = {dompet_a};
INSERT INTO t_otp_requests (tx_id, price, id_wallet, tahan, created_at) VALUES ('zz.uji', {H}, {dompet_a}, {H}, now() - interval '1 hour');
INSERT INTO t_otp_ledger (id_wallet, jenis, nilai, tx_id) VALUES ({dompet_a}, 'tahan', {H}, 'zz.uji')""")
cek("tahanan uji terpasang", dompet(ab)[1]["saldo"]["tertahan"], sebelum["tertahan"] + H)
for _ in range(20):
    time.sleep(5)
    if dompet(ab)[1]["saldo"]["tertahan"] == sebelum["tertahan"]:
        break
cek("kedaluwarsa: pemeriksa melepas tahanan, saldo tidak berkurang", (dompet(ab)[1]["saldo"]["tertahan"], dompet(ab)[1]["saldo"]["saldo"]), (sebelum["tertahan"], sebelum["saldo"]))

# verifikasi yang baru terbukti SESUDAH tahanan dilepas tetap dipotong (tahanan tidak dilepas dua kali)
akhir = dompet(ab)[1]["saldo"]
cek("webhook terlambat: dipotong satu harga, tahanan tidak berubah", (webhook(dict(event="otp.verified", otp_id="zz.uji", external_id="", channel="whatsapp_inbound", number="6281200000000", verified_at="2026-01-01 00:00:00")),
    dompet(ab)[1]["saldo"]["saldo"], dompet(ab)[1]["saldo"]["tertahan"]), (204, akhir["saldo"] - H, akhir["tertahan"]))
webhook(dict(event="otp.verified", otp_id="zz.uji", external_id="", channel="whatsapp_inbound", number="6281200000000", verified_at="2026-01-01 00:00:00"))
cek("webhook terlambat dikirim ulang: tidak dipotong dua kali", dompet(ab)[1]["saldo"]["saldo"], akhir["saldo"] - H)

cek("saklar dimatikan lagi", (sak(dev, False), dompet(adm)[1]["aktif"]), (204, False))
