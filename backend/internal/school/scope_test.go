package school

import (
	"fmt"
	"testing"
)

func ids(nodes []*node) string {
	out := ""
	for _, n := range nodes {
		out += fmt.Sprintf("%d(%s)", n.ID, ids(n.Children))
	}
	return out
}

func TestPruneTree(t *testing.T) {
	n := func(id int64, kids ...*node) *node { return &node{ID: id, Children: kids} }
	// id sengaja sama antar-tingkat: branch 1 dan cluster 1 tidak boleh tertukar
	tree := []*node{n(1, n(1, n(1, n(1, n(10)), n(2, n(20))), n(2, n(3, n(30))))), n(2, n(9, n(9, n(9))))}
	for _, c := range []struct {
		s    Scope
		want string
	}{
		{Scope{BranchID: 1}, "1(1(1(1(10())2(20()))))"},
		{Scope{ClusterID: 1}, "1(1(1(1(10()))))"},
		{Scope{BranchID: 99}, ""},
		{Scope{}, ""},
		{Scope{SchoolID: 1}, ""},
	} {
		if got := ids(pruneTree(tree, 0, c.s)); got != c.want {
			t.Errorf("%+v: %q, harus %q", c.s, got, c.want)
		}
	}
}
