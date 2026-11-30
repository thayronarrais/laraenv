package agents

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
)

func TestActivityOwnerTerminalWithOpenBindingsFile(t *testing.T) {
	for _, tc := range []struct {
		name          string
		releaseReader bool
	}{
		{"transient reader", true},
		{"persistent reader", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			alive := func(ActivityOwnerIdentity) bool { return true }
			writer := NewActivityOwnerRegistry(root, alive)
			reader := NewActivityOwnerRegistry(root, alive)
			owner := ownerFixture(t, writer).Identity.ID
			bindings, err := os.Open(filepath.Join(writer.ownerDir(owner), "bindings.json"))
			if err != nil {
				t.Fatal(err)
			}
			defer bindings.Close()

			synctest.Test(t, func(t *testing.T) {
				done := make(chan error, 1)
				go func() { done <- writer.SetTerminal(owner, "new-terminal", true) }()
				// Wait for the first attempt while the file is still open.
				synctest.Wait()
				if tc.releaseReader {
					if err := bindings.Close(); err != nil {
						t.Fatal(err)
					}
				}
				var err error
				select {
				case err = <-done:
				case <-time.After(time.Second):
					bindings.Close()
					t.Fatal("terminal registration kept retrying a locked file")
				}
				if tc.releaseReader && err != nil {
					t.Fatalf("register terminal after reader released file: %v", err)
				}
				if !tc.releaseReader && !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
					t.Fatalf("expected native error from locked bindings file, got %v", err)
				}
			})
			live, err := reader.ResolveTerminal(owner, "new-terminal")
			if err != nil || live != tc.releaseReader {
				t.Fatalf("read new terminal from second registry: live=%v err=%v", live, err)
			}
			if live, err := reader.ResolveTerminal(owner, "terminal"); err != nil || !live {
				t.Fatalf("previous terminal lost: live=%v err=%v", live, err)
			}
		})
	}
}
