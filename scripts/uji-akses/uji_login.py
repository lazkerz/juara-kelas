# Dijalankan dari uji.py (exec): pembatas login admin (memakai klien, cek, PW, random dari uji_siswa.py). IP palsu lewat X-Real-IP (dipercaya dari loopback).
from concurrent.futures import ThreadPoolExecutor

ip_login = lambda: "10." + ".".join(str(random.randint(0, 255)) for _ in range(3))
hantu = lambda: f"hantu{random.randint(0, 10**9)}"  # akun yang tidak ada


def coba(ip, user, pw="salah-sekali-123"):
    return klien(ip=ip)("POST", "/api/admin/login", {"username": user, "password": pw})[0]


# satu akun dari satu IP; huruf besar dan spasi tidak boleh jadi celah
u, a = hantu(), ip_login()
cek("login admin: 5 gagal per akun+IP lalu ditahan", [coba(a, x) for x in [u, u.upper(), f" {u} ", u, u, u]], [401] * 5 + [429])

# pemilik akun di IP lain tidak ikut terkunci oleh penebak
a = ip_login()
[coba(a, "admin2") for _ in range(6)]
cek("login admin: penebak tertahan, pemilik di IP lain tetap bisa masuk", (coba(a, "admin2", PW), coba(ip_login(), "admin2", PW)), (429, 200))

# serbuan serentak tidak boleh meloloskan lebih dari 5
u, a = hantu(), ip_login()
with ThreadPoolExecutor(max_workers=20) as ex:
    hasil = sorted(ex.map(lambda _: coba(a, u), range(20)))
cek("login admin: 20 serentak, hanya 5 yang diperiksa", (hasil.count(401), hasil.count(429)), (5, 15))

# satu password dicoba ke banyak akun dari satu IP
a = ip_login()
cek("login admin: sebar ke banyak akun ditahan per IP", [coba(a, hantu()) for _ in range(31)], [401] * 30 + [429])

# banyak IP menyerang satu akun
u = hantu()
semua = [coba(ip, u) for ip in [ip_login() for _ in range(5)] for _ in range(4)]
cek("login admin: 20 gagal per akun dari banyak IP, lalu IP baru pun ditahan", (semua, coba(ip_login(), u)), ([401] * 20, 429))

# login berhasil tidak menghabiskan jatah (satu kantor satu IP)
a = ip_login()
cek("login admin: berhasil berulang tidak terhitung", {coba(a, "admin2", PW) for _ in range(35)}, {200})
