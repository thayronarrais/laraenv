package applicationcontext

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogDirectoryRawAndClearOneFile(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "var/log/app.log", "[2026-11-28 10:00:00] local.INFO: keep raw token=private\n")
	fixtureFile(t, root, "var/log/other.log", "untouched\n")
	got, err := ReadLogDirectory(context.Background(), root, "var/log", "", false, 200)
	if err != nil || len(got.Entries) != 0 || len(got.Sources) != 2 || len(got.RawLines) != 2 || strings.Contains(strings.Join(got.Lines, ""), "private") {
		t.Fatalf("raw logs: %+v %v", got, err)
	}
	// Keep the application's append handle open across the clear.
	f, err := os.OpenFile(filepath.Join(root, "var/log/app.log"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := ClearLogFile(root, "var/log", "app.log"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "var/log/app.log"))
	if err != nil || len(data) != 0 {
		t.Fatalf("file not emptied: %q %v", data, err)
	}
	data, _ = os.ReadFile(filepath.Join(root, "var/log/other.log"))
	if string(data) != "untouched\n" {
		t.Fatal("cleared another file")
	}
	// A writer holding the same file can append after truncation.
	if _, err = f.WriteString("new entry\n"); err != nil {
		t.Fatal(err)
	}
	got, err = ReadLogDirectory(context.Background(), root, "var/log", "app.log", false, 200)
	if err != nil || len(got.Sources) != 1 || got.Lines[0] != "new entry" {
		t.Fatalf("read after clear: %+v %v", got, err)
	}
}

func TestLogLocationsRejectEscapesAndNonLogs(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	fixtureFile(t, root, "logs/app.log", "KEEP")
	fixtureFile(t, root, "logs/secret.txt", "KEEP")
	fixtureFile(t, outside, "external.log", "KEEP")
	for _, directory := range []string{"../", outside, "logs/../../", "C:logs", "logs:stream"} {
		if _, err := ReadLogDirectory(context.Background(), root, directory, "", false, 20); err == nil {
			t.Fatalf("accepted directory %q", directory)
		}
	}
	for _, name := range []string{"../app.log", "sub/app.log", `sub\app.log`, "secret.txt", "app.log:stream", "missing.log"} {
		if err := ClearLogFile(root, "logs", name); err == nil {
			t.Fatalf("accepted clear %q", name)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "external.log"), filepath.Join(root, "logs/link.log")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if err := ClearLogFile(root, "logs", "link.log"); err == nil {
		t.Fatal("cleared external link")
	}
	data, _ := os.ReadFile(filepath.Join(outside, "external.log"))
	if string(data) != "KEEP" {
		t.Fatal("external data changed")
	}
}

func TestRawLogResponseKeepsSourceAndBounds(t *testing.T) {
	root := t.TempDir()
	fixtureFile(t, root, "logs/app.log", strings.Repeat("a"+strings.Repeat("x", 8000)+"\n", 20))
	got, err := ReadLogDirectory(context.Background(), root, "logs", "", false, 3)
	if err != nil || !got.Truncated || len(got.RawLines) != 3 || len(got.Lines) != 3 {
		t.Fatalf("bounds: %+v %v", got, err)
	}
	for _, line := range got.RawLines {
		if line.Source != "app.log" {
			t.Fatal("lost source")
		}
	}
}
