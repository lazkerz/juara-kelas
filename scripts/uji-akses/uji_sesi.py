# Dijalankan dari uji.py (exec) sesudah uji_saldo.py: satu akun satu sesi. Memakai dev, klien, akun, ip_acak, SANDI, cek.
# Aturan: login baru menggantikan sesi lama akun yang sama (perangkat lama kena 401); akun lain tidak terpengaruh. Berlaku untuk admin dan siswa.
akun(dev, "sesi-uji", "admin")
a1, a2 = klien("sesi-uji"), klien("sesi-uji")
cek("admin: sesi lama dicabut, sesi baru hidup", (a1("GET", "/api/admin/me")[0], a2("GET", "/api/admin/me")[0]), (401, 200))
a3 = klien("sesi-uji")
cek("admin: login ketiga mencabut yang kedua", (a2("GET", "/api/admin/me")[0], a3("GET", "/api/admin/me")[0]), (401, 200))
cek("admin lain tidak terpengaruh", dev("GET", "/api/admin/me")[0], 200)

masuk_siswa = lambda: klien(ip=ip_acak())
s1, s2 = masuk_siswa(), masuk_siswa()
for s in (s1, s2):
    assert s("POST", "/api/siswa/masuk", {"nisn": "9900000001", "password": SANDI})[0] == 200
cek("siswa: sesi lama dicabut, sesi baru hidup", (s1("GET", "/api/siswa/me")[0], s2("GET", "/api/siswa/me")[0]), (401, 200))

import concurrent.futures
with concurrent.futures.ThreadPoolExecutor(2) as ex:
    dua = list(ex.map(lambda _: klien("sesi-uji"), range(2)))
cek("login serentak: tidak saling mencabut sampai keduanya mati", sum(c("GET", "/api/admin/me")[0] == 200 for c in dua) >= 1, True)
