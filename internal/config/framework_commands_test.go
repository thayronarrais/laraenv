package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFrameworkCommandsPersistIsolateProjectsAndRollBackFailedEdits(t *testing.T) {
	s := newTestStore(t)
	custom := CustomFrameworkCommand{Label: " Command ", Command: " echo ok ", Mode: "silent"}
	if err := s.SaveFrameworkCommand("demo", custom); err != nil {
		t.Fatal(err)
	}
	id := s.Get().FrameworkCommands["demo"].Custom[0].ID
	if err := s.SetFrameworkCommandPinned("demo", id, true, nil); err != nil {
		t.Fatal(err)
	}
	before := s.Get().FrameworkCommands
	if before["demo"].Custom[0].Command != "echo ok" || before["demo"].Custom[0].Label != "Command" {
		t.Fatalf("untrimmed values: %v", before)
	}
	if err := s.DeleteFrameworkCommand("other", id); err == nil {
		t.Fatal("removed another project's command")
	}
	reopened, err := NewStore(s.path)
	if err != nil || !reflect.DeepEqual(reopened.Get().FrameworkCommands, before) {
		t.Fatalf("preferences not persisted: %v", err)
	}
	snapshot := s.Get().FrameworkCommands["demo"]
	snapshot.Custom[0].Label = "changed"
	snapshot.Pinned[0] = "changed"
	s.path = filepath.Join(s.path, "invalid.json")
	if err := s.DeleteFrameworkCommand("demo", id); err == nil {
		t.Fatal("expected write error")
	}
	if after := s.Get().FrameworkCommands; !reflect.DeepEqual(after, before) {
		t.Fatalf("failed write or snapshot changed live preferences: %v", after)
	}
}
