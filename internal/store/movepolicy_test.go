package store

import (
	"strings"
	"testing"
)

// Policy groups keep the order they are put in, also after the file is read again.
func TestMovePolicy(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, n := range []string{"a", "b", "c", "d"} {
		p, err := s.SavePolicy(Policy{Name: n, Match: PolicyKeyword, Keyword: n, Mode: PolicySelect})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	order := func(st *Store) string {
		var names []string
		for _, p := range st.Policies() {
			names = append(names, p.Name)
		}
		return strings.Join(names, "")
	}
	for _, step := range []struct {
		id   int64
		to   int
		want string
	}{{ids[3], 0, "dabc"}, {ids[3], 2, "abdc"}, {ids[0], 99, "bdca"}, {ids[1], -5, "bdca"}, {ids[2], 1, "bcda"}} {
		if err := s.MovePolicy(step.id, step.to); err != nil {
			t.Fatal(err)
		}
		if got := order(s); got != step.want {
			t.Fatalf("after moving to %d: %s, want %s", step.to, got, step.want)
		}
	}
	if err := s.MovePolicy(12345, 0); err == nil {
		t.Error("a group that is not there was moved")
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := order(again); got != "bcda" {
		t.Errorf("read again: %s", got)
	}
}
