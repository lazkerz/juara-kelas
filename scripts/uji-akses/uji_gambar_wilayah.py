# Dijalankan dari uji.py (exec) sesudah uji_hierarki.py: gambar per pemilik. Memakai ab, ac, dev, adm, bA, bB, SEK, SIS, akun, klien, png, cek, login_siswa.
# Aturan: tiap akun mengubah Dashboard-nya sendiri (admin pusat, superdev, admin Branch = gambar branch); admin Cluster dan guru hanya melihat gambar branch induk;
# gambar branch (Dashboard + Beranda) boleh diubah admin Branch itu, admin pusat, dan superdev; siswa melihat gambar Beranda branch sekolahnya, selain itu pusat.
akun(adm, "ab2-uji", "admin_branch", branch_id=bB["id"])
akun(adm, "guru-gw-a", "guru", school_id=SEK["a1"])
akun(adm, "guru-gw-b", "guru", school_id=SEK["b1"])
ab2, guru_a, guru_b = klien("ab2-uji"), klien("guru-gw-a"), klien("guru-gw-b")
BA, BB = bA["id"], bB["id"]
dash = "/api/admin/dashboard/gambar"
cb = lambda b, slot="": f"/api/admin/branch/{b}/gambar" + (f"/{slot}" if slot else "")
kirim = lambda c, url, m="PUT", raw=png: c(m, url, raw=raw if m == "PUT" else None, ctype="image/png")[0]
versi = lambda c: c("GET", dash)[1]["v"]

cek("awal: belum ada gambar Dashboard siapa pun", [versi(c) for c in (ab, ac, ab2, guru_a, guru_b, adm, dev)], [0] * 7)

# Dashboard milik sendiri: admin pusat dan superdev tidak saling melihat atau mengubah
cek("admin pusat dan superdev mengunggah milik sendiri", (kirim(adm, dash), kirim(dev, dash)), (204, 204))
cek("hapus milik superdev: milik admin tetap, wilayah tidak terpengaruh", (kirim(dev, dash, "DELETE"), versi(dev), versi(adm) > 0, versi(ab)), (204, 0, True, 0))
kirim(adm, dash, "DELETE")

# Dashboard branch: dilihat Branch, Cluster, guru di bawahnya; diubah admin Branch itu
cek("admin Branch A mengunggah Dashboard branch-nya", kirim(ab, dash), 204)
cek("admin Branch A, Cluster A1, guru A1 melihatnya", [versi(c) > 0 for c in (ab, ac, guru_a)], [True] * 3)
cek("tidak bocor: Branch B, guru B, admin pusat, superdev", [versi(c) for c in (ab2, guru_b, adm, dev)], [0] * 4)
cek("berkas bisa dibuka (cluster, guru) dan 404 bagi yang tanpa gambar", [c("GET", dash + "/berkas")[0] for c in (ac, guru_a, guru_b)], [200, 200, 404])
cek("admin Cluster dan guru tidak bisa mengubah Dashboard", [(kirim(c, dash), kirim(c, dash, "DELETE")) for c in (ac, guru_a)], [(403, 403)] * 2)

# membantu satu branch: admin pusat dan superdev boleh branch mana pun; admin Branch hanya miliknya
cek("admin pusat membantu branch B", kirim(adm, cb(BB, "dashboard")), 204)
cek("superdev membantu branch A (menimpa)", kirim(dev, cb(BA, "dashboard")), 204)
cek("gambar bantuan terlihat pemilik wilayahnya", (versi(ab2) > 0, versi(guru_b) > 0), (True, True))
cek("admin Branch tidak bisa mengubah branch lain (gambar, daftar)", [kirim(ab, cb(BB, "dashboard")), kirim(ab, cb(BB, "header"), "DELETE"), ab("GET", cb(BB))[0]], [403, 403, 403])
cek("admin Branch B tidak bisa mengubah branch A", kirim(ab2, cb(BA, "header")), 403)
cek("admin Cluster dan guru tidak bisa mengubah gambar branch", [kirim(c, cb(BA, "header")) for c in (ac, guru_a)], [403, 403])
cek("slot salah, bukan gambar, branch tidak ada", (kirim(adm, cb(BA, "lain")), kirim(adm, cb(BA, "header"), raw=b"bukan gambar"), kirim(adm, cb(999999, "header"))), (404, 400, 404))
cek("admin Branch menghapus Dashboard branch-nya: Cluster ikut kosong", (kirim(ab, dash, "DELETE"), versi(ab), versi(ac)), (204, 0, 0))
cek("Dashboard branch B milik B tetap", versi(ab2) > 0, True)
kirim(adm, cb(BB, "dashboard"), "DELETE")

# Beranda siswa: header + promo branch menimpa pusat untuk siswa sekolah di branch itu
def siswa_login(kunci):
    st = dev("GET", f"/api/admin/siswa/{SIS[kunci]}")[1]["student"]
    return login_siswa({"id": SIS[kunci], "nisn": st["nisn"]})


sa, sb = siswa_login("a1"), siswa_login("b1")
pusat = klien()("GET", "/api/banner")[1]
cek("siswa tanpa login ditolak", klien()("GET", "/api/beranda/banner")[0], 401)
cek("tanpa gambar branch: siswa melihat versi pusat", [{k: v for k, v in c("GET", "/api/beranda/banner")[1].items()} for c in (sa, sb)], [{k: pusat[k] for k in ("header", "promo1", "promo2")}] * 2)
cek("admin Branch A mengunggah header Beranda branch-nya", kirim(ab, cb(BA, "header")), 204)
cek("siswa branch A melihat header branch, promo tetap pusat", (sa("GET", "/api/beranda/banner")[1]["header"] == ab("GET", cb(BA))[1]["header"], sa("GET", "/api/beranda/banner")[1]["promo1"]), (True, pusat["promo1"]))
cek("siswa branch B tetap header pusat", sb("GET", "/api/beranda/banner")[1]["header"], pusat["header"])
cek("berkas Beranda siswa terbuka; Dashboard bukan slot Beranda", (sa("GET", "/api/beranda/banner/header")[0], sa("GET", "/api/beranda/banner/dashboard")[0]), (200, 404))
cek("admin pusat membantu branch B (promo)", kirim(adm, cb(BB, "promo3")), 204)
cek("siswa branch B melihat promo3 branch-nya, branch A tidak", ("promo3" in sb("GET", "/api/beranda/banner")[1], "promo3" in sa("GET", "/api/beranda/banner")[1]), (True, "promo3" in pusat))
cek("admin Branch A menghapus header branch: kembali ke pusat", (kirim(ab, cb(BA, "header"), "DELETE"), sa("GET", "/api/beranda/banner")[1]["header"]), (204, pusat["header"]))
kirim(adm, cb(BB, "promo3"), "DELETE")

# gambar pusat (header/promo): admin pusat dan superdev saja
cek("admin Branch, Cluster, guru tidak bisa mengubah gambar pusat", [kirim(c, "/api/admin/banner/header") for c in (ab, ac, guru_a)], [403, 403, 403])

# --- isi gambar apa adanya dan batas ukuran (admin Branch A, slot promo3 branch A) ---
import http.cookiejar as _cj, urllib.error as _ue, urllib.request as _ur


def sesi_mentah(username):
    op = _ur.build_opener(_ur.HTTPCookieProcessor(_cj.CookieJar()))
    op.open(_ur.Request(BASE + "/api/admin/login", data=json.dumps({"username": username, "password": PW}).encode(), headers={"Content-Type": "application/json"}, method="POST")).read()

    def kirim(metode, path, data=None):
        r = _ur.Request(BASE + path, data=data, method=metode, headers={"Content-Type": "application/octet-stream"})
        try:
            with op.open(r) as x:
                return x.status, x.headers.get("Content-Type"), x.read()
        except _ue.HTTPError as e:
            return e.code, e.headers.get("Content-Type"), e.read()
        except ConnectionError:  # Windows: server menolak badan besar lalu menutup koneksi
            return 0, None, b""
    return kirim


mentah = sesi_mentah("ab-uji")
url = cb(BA, "promo3")
webp = lambda n: b"RIFF" + (n - 8).to_bytes(4, "little") + b"WEBPVP8 " + bytes(n - 16)
jpeg = b"\xff\xd8\xff\xe0" + bytes(100)
MB = 1 << 20
cek("JPEG kecil diterima, dibaca kembali persis sama dengan tipe yang benar", (mentah("PUT", url, jpeg)[0], mentah("GET", url)[0:3:2], mentah("GET", url)[1]), (204, (200, jpeg), "image/jpeg"))
cek("WebP tepat 1 MB diterima dan dibaca kembali utuh", (mentah("PUT", url, webp(MB))[0], len(mentah("GET", url)[2]), mentah("GET", url)[1]), (204, MB, "image/webp"))
st = mentah("PUT", url, webp(MB + 1))[0]
cek("1 MB + 1 byte ditolak (400, atau koneksi ditutup server)", st in (400, 0), True)
cek("gambar sebelumnya tidak tertimpa oleh yang ditolak", len(mentah("GET", url)[2]), MB)
cek("GIF dan berkas kosong ditolak", (mentah("PUT", url, b"GIF89a" + bytes(50))[0], mentah("PUT", url, b"")[0]), (400, 400))
cek("gambar Beranda juga mengikuti batas yang sama (slot header)", mentah("PUT", cb(BA, "header"), webp(MB))[0], 204)
for s in ("header", "promo3"):
    mentah("DELETE", cb(BA, s))
ab = klien("ab-uji")  # satu akun satu sesi: login mentah di atas mencabut sesi `ab` lama
