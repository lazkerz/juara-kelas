"""Matriks hak akses semua rute /api/admin/* x (4 peran + tanpa login) dan aturan buat akun.

Daftar rute dibaca dari kode Go, jadi rute baru otomatis ikut dan DITOLAK untuk guru kecuali didaftarkan di GURU_BOLEH.
Hanya untuk server uji dengan DB scratch (lihat jalankan.sh): uji ini membuat dan menghapus akun.
"""
import http.cookiejar, json, os, pathlib, re, sys, urllib.error, urllib.request

BASE = "http://127.0.0.1:8099"
PW = os.environ["ADMIN_PASSWORD"]
STAF = {"superdev", "admin"}
# Rute yang boleh dilewati guru. Yang ber-{id} dibatasi ke challenge sekolahnya (diuji terpisah di bagian "batas sekolah").
GURU_BOLEH = {("GET", "/api/admin/me"), ("PATCH", "/api/admin/me"), ("POST", "/api/admin/me/password"),
              ("GET", "/api/admin/skor"), ("GET", "/api/admin/skor/pratinjau"), ("GET", "/api/admin/mapel"),
              ("GET", "/api/admin/kompetisi"), ("POST", "/api/admin/kompetisi"),
              ("PATCH", "/api/admin/kompetisi/{id}"), ("DELETE", "/api/admin/kompetisi/{id}"),
              ("PATCH", "/api/admin/kompetisi/{id}/mapel/{sid}"), ("PUT", "/api/admin/kompetisi/{id}/sesi"), ("PATCH", "/api/admin/kompetisi/{id}/status"),
              ("GET", "/api/admin/kompetisi/{id}/soal"), ("POST", "/api/admin/kompetisi/{id}/soal"),
              ("PATCH", "/api/admin/soal/{id}"), ("DELETE", "/api/admin/soal/{id}"),
              ("GET", "/api/admin/soal/{id}/gambar"), ("PUT", "/api/admin/soal/{id}/gambar"), ("DELETE", "/api/admin/soal/{id}/gambar"),
              ("POST", "/api/admin/kompetisi/{id}/impor"),
              ("DELETE", "/api/admin/impor/{id}"), ("GET", "/api/admin/kompetisi/{id}/pratinjau"),
              ("GET", "/api/admin/kompetisi/{id}/peringkat"), ("GET", "/api/admin/dashboard"),
              ("GET", "/api/admin/dashboard/gambar"), ("GET", "/api/admin/dashboard/gambar/berkas"),
              ("GET", "/api/admin/sekolah"), ("GET", "/api/admin/siswa"),
              ("GET", "/api/admin/siswa/{id}"), ("PATCH", "/api/admin/siswa/{id}"),
              ("POST", "/api/admin/siswa/{id}/password-sementara"), ("POST", "/api/admin/siswa/{id}/nomor")}
# Rute yang boleh dilewati admin Branch/Cluster: semuanya membatasi diri dengan cakupan (diuji di uji_wilayah.py).
WILAYAH_BOLEH = {("GET", "/api/admin/me"), ("PATCH", "/api/admin/me"), ("POST", "/api/admin/me/password"),
                 ("GET", "/api/admin/lihat/kompetisi"), ("GET", "/api/admin/lihat/kompetisi/{id}"), ("GET", "/api/admin/lihat/soal/{id}/gambar"),
                 ("GET", "/api/admin/wilayah"), ("GET", "/api/admin/sekolah"), ("POST", "/api/admin/sekolah"), ("PATCH", "/api/admin/sekolah/{id}"),
                 ("POST", "/api/admin/sekolah/{id}/pic"), ("PATCH", "/api/admin/pic/{id}"), ("DELETE", "/api/admin/pic/{id}"),
                 ("GET", "/api/admin/siswa"), ("GET", "/api/admin/siswa/{id}"), ("PATCH", "/api/admin/siswa/{id}"), ("POST", "/api/admin/siswa/{id}/password-sementara"),
                 ("POST", "/api/admin/siswa/{id}/nomor"), ("GET", "/api/admin/users"), ("POST", "/api/admin/users"), ("PATCH", "/api/admin/users/{id}"),
                 ("POST", "/api/admin/users/{id}/password"), ("DELETE", "/api/admin/users/{id}")}
# Rute kompetisi dan dashboard: boleh dilewati admin wilayah, dibatasi di handler (diuji di uji_wilayah_kompetisi.py).
WILAYAH_BOLEH |= {("DELETE", "/api/admin/sekolah/{id}"), ("POST", "/api/admin/mapel")}  # hapus sekolah dan mapel baru: hanya di wilayahnya (diuji di uji_tahap234.py)
WILAYAH_BOLEH |= {r for r in GURU_BOLEH if r[1].startswith(("/api/admin/kompetisi", "/api/admin/soal", "/api/admin/impor", "/api/admin/skor", "/api/admin/mapel", "/api/admin/dashboard"))}
GURU_SAJA = {("GET", "/api/admin/beranda-sekolah")}
# admin pusat, superdev, dan admin Branch (admin Branch hanya branch/wilayahnya sendiri, dibatasi di handler): gambar Dashboard sendiri, gambar per branch, tambah siswa
PUSAT_BRANCH = {("PUT", "/api/admin/dashboard/gambar"), ("DELETE", "/api/admin/dashboard/gambar"), ("GET", "/api/admin/branch/{id}/gambar"),
                ("GET", "/api/admin/branch/{id}/gambar/{slot}"), ("PUT", "/api/admin/branch/{id}/gambar/{slot}"), ("DELETE", "/api/admin/branch/{id}/gambar/{slot}"),
                ("POST", "/api/admin/siswa"), ("POST", "/api/admin/siswa/impor"), ("GET", "/api/admin/siswa/ekspor")}
GURU_TAMBAH = {("POST", "/api/admin/siswa"), ("POST", "/api/admin/siswa/impor"), ("GET", "/api/admin/siswa/ekspor")}  # guru dan admin Cluster: hanya sekolahnya/clusternya (rauf 2026-12-06; diuji di uji_siswa.py dan uji_tahap234.py)
# dompet OTP: lihat = admin pusat, superdev, admin Branch/Cluster (isi dibatasi per peran di handler); isi/putuskan = pusat (default STAF); ajukan/bagi = admin Branch saja
DOMPET_LIHAT = {("GET", "/api/admin/otp/dompet")}
BRANCH_SAJA = {("POST", "/api/admin/otp/pengajuan"), ("POST", "/api/admin/otp/bagi")}
SUPERDEV_SAJA = {("PUT", "/api/admin/otp/saklar"), ("GET", "/api/admin/monitor"), ("GET", "/api/admin/log"), ("GET", "/api/admin/otp"), ("PUT", "/api/admin/otp"), ("POST", "/api/admin/otp/buka-nomor"),
                  ("POST", "/api/admin/siswa/password-sementara-massal"), ("POST", "/api/admin/wilayah/{level}"), ("PATCH", "/api/admin/wilayah/{level}/{id}"), ("DELETE", "/api/admin/wilayah/{level}/{id}")}
gagal = lulus = 0


def klien(user=None, ip=None):
    op = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def call(method, path, body=None, raw=None, ctype="application/json", teks=False):
        data = raw if raw is not None else None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(BASE + path, method=method, data=data, headers={"Content-Type": ctype, **({"X-Real-IP": ip} if ip else {})})
        for sisa in (2, 1, 0):
            try:
                with op.open(req) as r:
                    code, raw = r.status, r.read()
            except urllib.error.HTTPError as e:
                code, raw = e.code, e.read()
            except ConnectionError:
                # Windows: server menolak tanpa membaca body lalu menutup koneksi, klien kadang menerima reset. Ulangi.
                if sisa:
                    continue
                sys.exit(f"KONEKSI PUTUS 3x pada {method} {path}")
            break
        try:
            return code, json.loads(raw)
        except ValueError:
            return code, (raw.decode("utf-8-sig") if teks else None)  # teks=True: isi CSV ekspor

    if user:
        code, out = call("POST", "/api/admin/login", {"username": user, "password": PW})
        assert code == 200, (user, code, out)
        if out.get("must_change_password"):  # guru baru: ganti ke sandi lain lalu kembali ke PW supaya login berikutnya tetap pakai PW
            assert call("POST", "/api/admin/me/password", {"current_password": PW, "new_password": PW + "x"})[0] == 204
            assert call("POST", "/api/admin/me/password", {"current_password": PW + "x", "new_password": PW})[0] == 204
    return call


def cek(nama, dapat, harap):
    global gagal, lulus
    if dapat == harap:
        lulus += 1
    else:
        gagal += 1
        print(f"GAGAL {nama}: dapat {dapat}, harus {harap}")


def pesan(out):
    return (out or {}).get("error") if isinstance(out, dict) else None


# ---------- aturan buat akun (sekaligus menyiapkan akun guru) ----------
dev, adm = klien("ujidev"), klien("admin1")
sekolah = dev("GET", "/api/admin/sekolah")[1]
assert len(sekolah) >= 2, "seed harus punya minimal 2 sekolah"
s1, s2 = sekolah[0]["id"], sekolah[1]["id"]


def akun(call, username, role, **kw):
    return call("POST", "/api/admin/users", dict(username=username, name="Akun Uji", role=role, password=PW, **kw))


def daftar(call):
    return {u["username"]: u for u in call("GET", "/api/admin/users")[1]}


cek("admin membuat guru", akun(adm, "guru-uji", "guru", school_id=s1)[0], 201)
cek("admin membuat guru di sekolah lain", akun(adm, "guru-uji2", "guru", school_id=s2)[0], 201)
cek("superdev membuat admin", akun(dev, "admin-uji", "admin")[0], 201)
cek("superdev membuat superdev lain", akun(dev, "super-uji", "superdev")[0], 201)
for nama, call, role in [("admin membuat admin", adm, "admin"), ("admin membuat superdev", adm, "superdev"),
                         ("admin membuat superadmin (peran dihapus)", adm, "superadmin"), ("superdev membuat superadmin (peran dihapus)", dev, "superadmin"),
                         ("superdev membuat peran tak dikenal", dev, "root")]:
    cek(nama + " ditolak", akun(call, "tolak-uji", role)[0], 403)
code, out = akun(adm, "tolak-uji", "guru")
cek("guru tanpa sekolah ditolak", (code, pesan(out)), (400, "Pilih sekolah untuk akun guru"))
cek("guru di sekolah yang tidak ada ditolak", akun(adm, "tolak-uji", "guru", school_id=999999)[0], 400)
cek("nama pengguna ganda ditolak", akun(adm, "guru-uji", "guru", school_id=s1)[0], 409)
cek("akun yang ditolak tidak tersimpan", "tolak-uji" in daftar(dev), False)
cek("sekolah akun bukan-guru diabaikan", (akun(dev, "admin-uji2", "admin", school_id=s1)[0], daftar(dev)["admin-uji2"]["school_id"]), (201, None))

u = daftar(dev)
cek("sekolah guru tersimpan", u["guru-uji"]["school_id"], s1)
cek("daftar admin: hanya guru + dirinya", sorted({x["role"] for k, x in daftar(adm).items() if k != "admin1"}), ["guru"])
gid, aid = u["guru-uji"]["id"], u["admin-uji"]["id"]
cek("admin mengubah sekolah guru", (adm("PATCH", f"/api/admin/users/{gid}", {"school_id": s2})[0], daftar(dev)["guru-uji"]["school_id"]), (204, s2))
cek("ubah nama saja tidak melepas sekolah", (adm("PATCH", f"/api/admin/users/{gid}", {"name": "Guru Dua"})[0], daftar(dev)["guru-uji"]["school_id"]), (204, s2))
cek("admin menaikkan guru jadi admin ditolak", adm("PATCH", f"/api/admin/users/{gid}", {"role": "admin"})[0], 403)
cek("admin menyentuh akun admin lain: 404", adm("PATCH", f"/api/admin/users/{aid}", {"name": "x"})[0], 404)
cek("admin menghapus superdev: 404", adm("DELETE", f"/api/admin/users/{daftar(dev)['super-uji']['id']}")[0], 404)
cek("jadi guru tanpa sekolah ditolak", dev("PATCH", f"/api/admin/users/{aid}", {"role": "guru"})[0], 400)
cek("superdev menjadikan admin sebagai guru", (dev("PATCH", f"/api/admin/users/{aid}", {"role": "guru", "school_id": s1})[0], daftar(dev)["admin-uji"]["school_id"]), (204, s1))
cek("guru jadi admin melepas sekolah", (dev("PATCH", f"/api/admin/users/{aid}", {"role": "admin"})[0], daftar(dev)["admin-uji"]["school_id"]), (204, None))
code, out = klien()("POST", "/api/admin/login", {"username": "guru-uji", "password": PW})
cek("login guru mengembalikan peran + sekolah", (code, out.get("role"), out.get("school_id")), (200, "guru", s2))

# guru baru wajib ganti sandi: sebelum diganti hanya /me dan ganti sandi yang terbuka
g = klien()
code, out = g("POST", "/api/admin/login", {"username": "guru-uji", "password": PW})
cek("guru baru: wajib ganti sandi", out.get("must_change_password"), True)
cek("guru wajib ganti: /me terbuka, siswa 403", (g("GET", "/api/admin/me")[0], g("GET", "/api/admin/siswa")[0]), (200, 403))
cek("ganti sandi sama dengan lama ditolak", g("POST", "/api/admin/me/password", {"current_password": PW, "new_password": PW})[0], 400)
cek("ganti sandi melepas kewajiban", (g("POST", "/api/admin/me/password", {"current_password": PW, "new_password": PW + "x"})[0], g("GET", "/api/admin/me")[1]["must_change_password"], g("GET", "/api/admin/siswa")[0]), (204, False, 200))
cek("admin mereset sandi guru: wajib ganti lagi", (dev("POST", f"/api/admin/users/{gid}/password", {"new_password": PW})[0], klien()("POST", "/api/admin/login", {"username": "guru-uji", "password": PW})[1]["must_change_password"]), (204, True))
cek("admin tidak diwajibkan ganti sandi", adm("GET", "/api/admin/me")[1]["must_change_password"], False)

# sekolah yang masih punya guru tidak bisa dihapus
code, out = dev("POST", "/api/admin/sekolah", {"npsn": "99999901", "name": "SMA Uji Hapus", "education_level": "SMA", "city_id": sekolah[0]["city_id"], "address": ""})
assert code == 200, out
sbaru = out["id"]
cek("guru di sekolah baru", akun(adm, "guru-uji3", "guru", school_id=sbaru)[0], 201)
cek("hapus sekolah yang punya guru ditolak", dev("DELETE", f"/api/admin/sekolah/{sbaru}")[0], 409)

# ---------- gambar: slot Dashboard hanya superdev, slot Beranda siswa admin pusat dan superdev ----------
png = b"\x89PNG\r\n\x1a\n" + bytes(32)  # cukup untuk deteksi tipe di server
gambar = lambda call, m, slot: call(m, f"/api/admin/banner/{slot}", raw=png if m == "PUT" else None, ctype="image/png")[0]
dash = lambda c, m="PUT": c(m, "/api/admin/dashboard/gambar", raw=png if m == "PUT" else None, ctype="image/png")[0]
cek("superdev unggah gambar Dashboard sendiri", dash(dev), 204)
cek("admin unggah gambar Dashboard sendiri", dash(adm), 204)
cek("slot Dashboard tidak bisa lewat rute banner (admin dan superdev tidak saling mengubah)", [gambar(c, "PUT", s) for c in (dev, adm) for s in ("admin", "superdev")], [404] * 4)
cek("gambar Dashboard dua pemilik tersimpan terpisah", {"admin", "superdev"} <= set(klien()("GET", "/api/banner")[1]), True)
cek("admin unggah header Beranda", gambar(adm, "PUT", "header"), 204)
cek("superdev unggah promo Beranda", gambar(dev, "PUT", "promo1"), 204)
cek("admin unggah promo Beranda", gambar(adm, "PUT", "promo2"), 204)
cek("superdev hapus gambar Dashboard sendiri: milik admin tetap", (dash(dev, "DELETE"), "superdev" in klien()("GET", "/api/banner")[1], "admin" in klien()("GET", "/api/banner")[1]), (204, False, True))
cek("admin hapus gambar Dashboard sendiri", dash(adm, "DELETE"), 204)

# ---------- batas sekolah, mode kompetisi/challenge ----------
exec(pathlib.Path("scripts/uji-akses/uji_mode.py").read_text(encoding="utf-8"))

# ---------- kelola siswa ----------
exec(pathlib.Path("scripts/uji-akses/uji_siswa.py").read_text(encoding="utf-8"))

# ---------- pembatas login admin ----------
exec(pathlib.Path("scripts/uji-akses/uji_login.py").read_text(encoding="utf-8"))

# ---------- batas wilayah (admin Branch/Cluster) ----------
exec(pathlib.Path("scripts/uji-akses/uji_wilayah.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_samar.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_lihat.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_wilayah_kompetisi.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_hierarki.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_gambar_wilayah.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_tahap234.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_impor_sekolah.py").read_text(encoding="utf-8"))
import time
exec(pathlib.Path("scripts/uji-akses/uji_saldo.py").read_text(encoding="utf-8"))
exec(pathlib.Path("scripts/uji-akses/uji_sesi.py").read_text(encoding="utf-8"))

# ---------- matriks semua rute ----------
rute = {}
for f in pathlib.Path("backend").rglob("*.go"):
    for baris in f.read_text(encoding="utf-8").splitlines():
        for m, p in re.findall(r'"(GET|POST|PUT|PATCH|DELETE) (/api/admin/[^"]*)"', baris):
            rute[(m, p)] = baris.strip().startswith("sr(")  # sr = khusus admin pusat dan superdev (bank.go)
for r in [("POST", "/api/admin/login"), ("POST", "/api/admin/logout")]:
    rute.pop(r)
assert len(rute) > 30 and GURU_BOLEH <= set(rute) and WILAYAH_BOLEH <= set(rute), f"pembacaan rute dari kode tidak lengkap: {len(rute)}"

peran = {"tanpa-login": klien(), "siswa": pelajar_luar, "guru": klien("guru-uji"), "branch": ab, "cluster": ac, "admin": adm, "superdev": dev}
# /me/password terakhir: percobaan sandi salah tidak mengganggu rute lain.
for (m, p), khusus_super in sorted(rute.items(), key=lambda x: (x[0][1].endswith("/password"), x[0][1], x[0][0])):
    path = re.sub(r"\{[^}]*\}", "999999", p)
    boleh = STAF | ({"guru"} if (m, p) in GURU_BOLEH else set()) | ({"branch", "cluster"} if (m, p) in WILAYAH_BOLEH else set())
    if khusus_super:
        boleh = {"admin", "superdev"}
    if (m, p) in GURU_SAJA:
        boleh = {"guru"}
    if (m, p) in PUSAT_BRANCH:
        boleh = {"admin", "superdev", "branch"} | ({"guru", "cluster"} if (m, p) in GURU_TAMBAH else set())
    if (m, p) in DOMPET_LIHAT:
        boleh = {"admin", "superdev", "branch", "cluster"}
    if (m, p) in BRANCH_SAJA:
        boleh = {"branch"}
    if (m, p) in SUPERDEV_SAJA:
        boleh = {"superdev"}
    for nama, call in peran.items():
        code, out = call(m, path, None if m == "GET" else {})
        dapat = "401" if code == 401 else "403" if code == 403 and pesan(out) == "tidak punya akses" else "lolos guard"
        harap = "401" if nama in ("tanpa-login", "siswa") else "lolos guard" if nama in boleh else "403"
        cek(f"{nama:11} {m:6} {p} (HTTP {code})", dapat, harap)

# ---------- jejak audit (paling akhir) ----------
exec(pathlib.Path("scripts/uji-akses/uji_audit.py").read_text(encoding="utf-8"))

print(f"{len(rute)} rute x {len(peran)} peran; {lulus} lulus, {gagal} gagal")
sys.exit(1 if gagal else 0)
