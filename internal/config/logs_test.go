package config

import (
	"path/filepath"
	"testing"
)

func TestProjectLogDirectoryPersistenceAndIsolation(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetProjectLogDirectory("demo", "var/log"); err != nil {
		t.Fatal(err)
	}
	snapshot := s.Get()
	snapshot.Projects.LogDirectories["demo"] = "changed"
	if s.Get().Projects.LogDirectories["demo"] != "var/log" {
		t.Fatal("snapshot aliased")
	}
	again, err := NewStore(s.path)
	if err != nil || again.Get().Projects.LogDirectories["demo"] != "var/log" {
		t.Fatal("not persisted", err)
	}
	if err := again.SetProjectLogDirectory("demo", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Get().Projects.LogDirectories["demo"]; ok {
		t.Fatal("not reset")
	}
}

func TestProjectLogDirectorySaveFailureRollsBack(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetProjectLogDirectory("demo", "logs"); err != nil {
		t.Fatal(err)
	}
	s.path = filepath.Join(s.path, "impossible.json")
	if err := s.SetProjectLogDirectory("demo", "other"); err == nil {
		t.Fatal("expected save error")
	}
	if s.Get().Projects.LogDirectories["demo"] != "logs" {
		t.Fatal("failed write changed memory")
	}
}
