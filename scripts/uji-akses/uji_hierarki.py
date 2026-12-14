# Dijalankan dari uji.py (exec) sesudah uji_wilayah_kompetisi.py: hierarki akun sesudah superadmin dihapus. Memakai ab, ac, dev, adm, cA1, cB1, akun, daftar, cek.
# Aturan: superdev mengelola semua peran; admin pusat mengelola admin Branch/Cluster dan guru; admin Branch mengelola admin Cluster di branch-nya dan guru
# di wilayahnya; admin Cluster hanya guru; peran superadmin tidak ada lagi.
dalam, luar = cA1["id"], cB1["id"]  # cluster di branch A (milik ab) dan di branch lain
code, out = akun(ab, "hk-cluster", "admin_cluster", cluster_id=dalam)
cek("admin Branch membuat admin Cluster di branch-nya", code, 201)
hk = out["id"] if code == 201 else 0
cek("admin Branch membuat admin Cluster di branch lain ditolak", akun(ab, "hk-luar", "admin_cluster", cluster_id=luar)[0], 403)
cek("admin Branch melihat admin Cluster miliknya", "hk-cluster" in daftar(ab), True)
cek("admin Cluster tidak melihat admin Cluster lain", "hk-cluster" in daftar(ac), False)
cek("admin Cluster membuat admin Cluster ditolak", akun(ac, "hk-ac", "admin_cluster", cluster_id=dalam)[0], 403)
cek("admin Branch memindahkan admin Cluster ke cluster branch lain ditolak", ab("PATCH", f"/api/admin/users/{hk}", {"cluster_id": luar})[0], 403)
cek("admin Branch menyetel ulang sandi dan menonaktifkan admin Cluster", (ab("POST", f"/api/admin/users/{hk}/password", {"new_password": PW + "x"})[0], ab("PATCH", f"/api/admin/users/{hk}", {"is_active": False})[0]), (204, 204))
cek("admin pusat menyentuh admin Cluster itu", adm("PATCH", f"/api/admin/users/{hk}", {"name": "Admin Cluster Uji"})[0], 204)
cek("admin Branch menghapus admin Cluster miliknya", ab("DELETE", f"/api/admin/users/{hk}")[0], 204)
# admin Cluster di branch lain: tak terlihat dan tak tersentuh oleh admin Branch A
code, out = akun(adm, "hk-luar2", "admin_cluster", cluster_id=luar)
cek("admin pusat membuat admin Cluster di branch lain", code, 201)
cek("admin Branch A tidak melihat atau menyentuh admin Cluster branch lain", ("hk-luar2" in daftar(ab), ab("PATCH", f"/api/admin/users/{out['id']}", {"name": "x"})[0], ab("DELETE", f"/api/admin/users/{out['id']}")[0]), (False, 404, 404))
adm("DELETE", f"/api/admin/users/{out['id']}")
cek("admin pusat tidak boleh membuat admin", akun(adm, "hk-admin", "admin")[0], 403)
cek("peran superadmin tidak dikenal lagi (DB menolak)", sqlw("UPDATE m_admins SET role='superadmin' WHERE username='admin2'").returncode != 0, True)
