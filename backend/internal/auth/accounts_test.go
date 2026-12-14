package auth

import (
	"testing"

	"github.com/lazkerz/juara-kelas/backend/internal/school"
)

// Matriks "buat/kelola akun" (docs/rencana-role-guru.md). Yang tidak tercantum di sini harus ditolak.
func TestCanManage(t *testing.T) {
	roles := []string{"superdev", "superadmin", "admin", "admin_branch", "admin_cluster", "guru", "", "root"}
	boleh := map[string]bool{
		"superdev>superdev": true, "superdev>admin": true, "superdev>admin_branch": true, "superdev>admin_cluster": true, "superdev>guru": true,
		"admin>admin_branch": true, "admin>admin_cluster": true, "admin>guru": true,
		"admin_branch>admin_cluster": true, "admin_branch>guru": true, "admin_cluster>guru": true,
	}
	for _, v := range roles {
		for _, target := range roles {
			if got := canManage(v, target); got != boleh[v+">"+target] {
				t.Errorf("canManage(%q, %q) = %v", v, target, got)
			}
		}
	}
}

func TestSchoolScope(t *testing.T) {
	seven, zero, neg := int64(7), int64(0), int64(-3)
	all := school.Scope{All: true}
	for _, c := range []struct {
		a    admin
		want school.Scope
	}{
		{admin{Role: "superdev"}, all}, {admin{Role: "admin"}, all},
		{admin{Role: "guru", SchoolID: &seven}, school.Scope{SchoolID: 7}},
		{admin{Role: "admin_branch", BranchID: &seven}, school.Scope{BranchID: 7}},
		{admin{Role: "admin_cluster", ClusterID: &seven}, school.Scope{ClusterID: 7}},
		// tanpa id, id salah tempat, atau peran tak dikenal = cakupan kosong
		{admin{Role: "guru"}, school.Scope{}}, {admin{Role: "guru", SchoolID: &zero}, school.Scope{}}, {admin{Role: "guru", SchoolID: &neg}, school.Scope{}},
		{admin{Role: "admin_branch", SchoolID: &seven, ClusterID: &seven}, school.Scope{}}, {admin{Role: "admin_cluster", BranchID: &seven}, school.Scope{}},
		{admin{Role: "root", SchoolID: &seven}, school.Scope{}}, {admin{Role: "superadmin"}, school.Scope{}}, {admin{}, school.Scope{}},
	} {
		if got := schoolScope(c.a); got != c.want {
			t.Errorf("%+v: %+v, harus %+v", c.a, got, c.want)
		}
	}
}
