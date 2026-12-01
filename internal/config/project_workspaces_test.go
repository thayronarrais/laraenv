package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestProjectWorkspacesPersistOrderAssignmentsAndCollapse(t *testing.T) {
	s := newTestStore(t)
	empty := s.GetProjectWorkspaces()
	if empty.Groups == nil || empty.Assignments == nil {
		t.Fatal("expected empty collections for existing profiles")
	}
	first, err := s.CreateProjectWorkspace("  Client A ")
	if err != nil {
		t.Fatal(err)
	}
	a := first.Groups[0].ID
	second, err := s.CreateProjectWorkspace("Experiments")
	if err != nil {
		t.Fatal(err)
	}
	b := second.Groups[1].ID
	if _, err := s.AssignProjectWorkspace("demo", a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RenameProjectWorkspace(a, "CLIENT A"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetProjectWorkspaceCollapsed(a, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetProjectWorkspaceCollapsed("", true); err != nil {
		t.Fatal(err)
	}
	moved, err := s.MoveProjectWorkspace(b, a)
	if err != nil || moved.Groups[0].ID != b {
		t.Fatalf("move before first: %+v, %v", moved, err)
	}
	moved, err = s.MoveProjectWorkspace(b, "")
	if err != nil || moved.Groups[1].ID != b {
		t.Fatalf("move to end: %+v, %v", moved, err)
	}
	want := ProjectWorkspaces{
		Groups:      []ProjectWorkspace{{ID: a, Name: "CLIENT A", Collapsed: true}, {ID: b, Name: "Experiments"}},
		Assignments: map[string]string{"demo": a}, UngroupedCollapsed: true,
	}
	reopened, err := NewStore(s.path)
	if err != nil || !reflect.DeepEqual(reopened.GetProjectWorkspaces(), want) {
		t.Fatalf("reload: %v, %v", s.GetProjectWorkspaces(), err)
	}
	if _, err := reopened.DeleteProjectWorkspace(b); err != nil || reopened.GetProjectWorkspaces().Assignments["demo"] != a {
		t.Fatalf("unrelated membership lost: %v", err)
	}
	deleted, err := reopened.DeleteProjectWorkspace(a)
	if err != nil || len(deleted.Assignments) != 0 || len(deleted.Groups) != 0 {
		t.Fatalf("deleted workspace not emptied: %+v, %v", deleted, err)
	}
}

func TestProjectWorkspaceEditsAreIsolatedAndTransactional(t *testing.T) {
	s := newTestStore(t)
	state, err := s.CreateProjectWorkspace("Personal")
	if err != nil {
		t.Fatal(err)
	}
	id := state.Groups[0].ID
	if _, err := s.AssignProjectWorkspace("demo", id); err != nil {
		t.Fatal(err)
	}
	before := s.GetProjectWorkspaces()
	for _, read := range []ProjectWorkspaces{state, s.GetProjectWorkspaces(), s.Get().ProjectWorkspaces} {
		read.Groups[0].Name = "Changed snapshot"
		read.Assignments["demo"] = "changed"
	}
	if _, err := s.CreateProjectWorkspace("personal"); err == nil {
		t.Fatal("accepted duplicate")
	}
	if _, err := s.RenameProjectWorkspace(id, " "); err == nil {
		t.Fatal("accepted empty name")
	}
	if _, err := s.MoveProjectWorkspace(id, "missing"); err == nil {
		t.Fatal("accepted missing destination")
	}
	if _, err := s.AssignProjectWorkspace("demo", "missing"); err == nil {
		t.Fatal("accepted missing workspace")
	}
	path := s.path
	s.path = filepath.Join(path, "impossible.json")
	if _, err := s.DeleteProjectWorkspace(id); err == nil {
		t.Fatal("expected save failure")
	}
	if got := s.GetProjectWorkspaces(); !reflect.DeepEqual(got, before) {
		t.Fatalf("failed edit changed state: %+v", got)
	}
	reopened, err := NewStore(path)
	if err != nil || !reflect.DeepEqual(reopened.GetProjectWorkspaces(), before) {
		t.Fatalf("failed edit changed persisted state: %v", err)
	}
}
