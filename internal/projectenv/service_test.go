package projectenv

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEditSaveAndRestore(t *testing.T) {
	dir := t.TempDir()
	s := Service{ProjectDir: dir, BackupDir: filepath.Join(t.TempDir(), "project", "env"), ManagedKeys: []string{"APP_URL"}}
	original := "\ufeffAPP_URL=http://app.test\r\nSECRET='keep # verbatim'\r\n"
	edited := original + "EXTRA=first"
	writeFixture(t, dir, ".env", original)
	writeFixture(t, dir, ".env.example", "APP_URL=\nMISSING=example-value\n")
	writeFixture(t, dir, "unrelated.txt", "skip")
	names, err := s.List()
	if err != nil || !slices.Equal(names, []string{".env", ".env.example"}) {
		t.Fatalf("list = %v, %v", names, err)
	}
	doc, err := s.Read(".env")
	if err != nil || doc.Content != original || !slices.Equal(doc.MissingKeys, []string{"MISSING"}) || !slices.Equal(doc.ManagedKeys, []string{"APP_URL"}) {
		t.Fatalf("read document mismatch: %v", err)
	}
	saved, err := s.Save(".env", edited, doc.Revision, true)
	if err != nil || len(saved.Backups) != 1 || saved.Revision == doc.Revision {
		t.Fatalf("save failed or missing backup: %v", err)
	}
	if _, err := time.Parse(time.RFC3339Nano, saved.Backups[0].CreatedAt); err != nil {
		t.Fatal("invalid snapshot timestamp")
	}
	if _, err := s.Restore(".env", saved.Backups[0].ID, doc.Revision); err == nil {
		t.Fatal("accepted stale restore")
	}
	restored, err := s.Restore(".env", saved.Backups[0].ID, saved.Revision)
	if err != nil || restored.Content != original {
		t.Fatalf("restore mismatch: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil || string(data) != original {
		t.Fatalf("restored bytes on disk differ: %v", err)
	}
}

func TestBackupsBelongToProjectAndFilename(t *testing.T) {
	first := Service{ProjectDir: t.TempDir(), BackupDir: filepath.Join(t.TempDir(), "shared", "env"), ManagedKeys: []string{"APP_URL", "DB_HOST"}}
	second := first
	second.ProjectDir = t.TempDir()
	for _, s := range []Service{first, second} {
		for _, name := range []string{".env", ".env.production", ".env.example"} {
			writeFixture(t, s.ProjectDir, name, "APP_URL=private\nDB_HOST=localhost\n")
		}
	}
	start, err := first.Read(".env")
	if err != nil || !slices.Equal(start.ManagedKeys, []string{"APP_URL", "DB_HOST"}) {
		t.Fatalf("managed keys = %v, %v", start.ManagedKeys, err)
	}
	saved, err := first.Save(".env", "APP_URL=changed", start.Revision, true)
	if err != nil {
		t.Fatal(err)
	}
	id := saved.Backups[0].ID
	for _, check := range []struct {
		s    Service
		name string
	}{{first, ".env.production"}, {first, ".env.example"}, {second, ".env"}} {
		other, err := check.s.Read(check.name)
		if err != nil || len(other.Backups) != 0 {
			t.Fatalf("unrelated backups: %v", err)
		}
		if check.name != ".env" && len(other.ManagedKeys) != 0 {
			t.Fatal("variant includes managed keys")
		}
		if _, err := check.s.Restore(check.name, id, other.Revision); err == nil {
			t.Fatal("restored unrelated backup")
		}
	}
	if _, err := first.Restore(".env", "../"+id, saved.Revision); err == nil {
		t.Fatal("accepted non-local ID")
	}
}

func TestRejectsStaleFileAndConcurrentChanges(t *testing.T) {
	s := Service{ProjectDir: t.TempDir(), BackupDir: t.TempDir()}
	writeFixture(t, s.ProjectDir, ".env", "FIRST=one")
	doc, err := s.Read(".env")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, s.ProjectDir, ".env", "EXTERNAL=secret")
	if _, err := s.Save(".env", "SECOND=two", doc.Revision, true); !errors.Is(err, errConflict) {
		t.Fatalf("stale save = %v", err)
	}
	doc, err = s.Read(".env")
	if err != nil || len(doc.Backups) != 0 || doc.Content != "EXTERNAL=secret" {
		t.Fatalf("stale save changed files: %v", err)
	}
	results := make(chan error, 2)
	for _, content := range []string{"THIRD=three", "FOURTH=four"} {
		go func() { _, err := s.Save(".env", content, doc.Revision, false); results <- err }()
	}
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, errConflict)) || (b == nil && errors.Is(a, errConflict))) {
		t.Fatalf("concurrent saves = %v, %v", a, b)
	}
	fresh, err := s.Read(".env")
	if err != nil || len(fresh.Backups) != 0 {
		t.Fatalf("backup-free save: %v", err)
	}
}

func TestOnlyDotenvDocumentsAndSafeMetadata(t *testing.T) {
	s := Service{ProjectDir: t.TempDir(), BackupDir: t.TempDir()}
	writeFixture(t, s.ProjectDir, ".env", "PRESENT=\n")
	writeFixture(t, s.ProjectDir, ".env.example", "\ufeffexport PRESENT=\"\nPRIVATE_FRAGMENT=credential\n\"\n# IGNORED=x\nexport REQUIRED='value'\nBAD-KEY=xxx\nREQUIRED=again\n")
	doc, err := s.Read(".env")
	if err != nil || !slices.Equal(doc.MissingKeys, []string{"REQUIRED"}) {
		t.Fatalf("keys = %v, %v", doc.MissingKeys, err)
	}
	for _, name := range []string{"", ".env.", ".env..", "../.env", ".env/inner", ".env.local:secret", "secrets", "/tmp/.env", ".env.local "} {
		if _, err := s.Read(name); !errors.Is(err, errInvalid) {
			t.Fatalf("read(%q) = %v", name, err)
		}
	}
	for _, value := range []string{"secret\x00value", "secret\xffvalue", strings.Repeat("x", maxBytes+1)} {
		if _, err := s.Save(".env", value, doc.Revision, true); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid text accepted or leaked")
		}
	}
	writeFixture(t, s.ProjectDir, ".env.invalid", "private\x00value")
	if _, err := s.Read(".env.invalid"); !errors.Is(err, errEncoding) {
		t.Fatalf("invalid document = %v", err)
	}
	writeFixture(t, s.ProjectDir, ".env.large", strings.Repeat("z", maxBytes+1))
	if _, err := s.Read(".env.large"); !errors.Is(err, errTooLarge) {
		t.Fatalf("large document = %v", err)
	}
}

func TestRefusesLinkedEnv(t *testing.T) {
	s := Service{ProjectDir: t.TempDir(), BackupDir: t.TempDir()}
	writeFixture(t, s.ProjectDir, "outside", "private")
	if err := os.Symlink(filepath.Join(s.ProjectDir, "outside"), filepath.Join(s.ProjectDir, ".env")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	list, err := s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("listed link: %v", err)
	}
	if _, err := s.Read(".env"); err == nil {
		t.Fatal("read link")
	}
	root, err := directory(s.ProjectDir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	scope, err := projectScope(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(".env", "other", fileRevision(scope, ".env", []byte("private")), true); err == nil {
		t.Fatal("saved link")
	}
}

func TestUnavailableBackupStorageDoesNotBlockEditing(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "occupied", "not a directory")
	s := Service{ProjectDir: t.TempDir(), BackupDir: filepath.Join(dir, "occupied", "env")}
	writeFixture(t, s.ProjectDir, ".env", "ORIGINAL=1")
	doc, err := s.Read(".env")
	if err != nil || !doc.BackupsUnavailable || len(doc.Backups) != 0 {
		t.Fatalf("unavailable backup status: %v", err)
	}
	saved, err := s.Save(".env", "UPDATED=2", doc.Revision, false)
	if err != nil || !saved.BackupsUnavailable || saved.Content != "UPDATED=2" {
		t.Fatalf("save without backup: %v", err)
	}
	if _, err := s.Save(".env", "FAILED=3", saved.Revision, true); !errors.Is(err, errBackup) {
		t.Fatalf("save with unavailable storage = %v", err)
	}
	after, err := s.Read(".env")
	if err != nil || after.Content != saved.Content {
		t.Fatal("failed backup changed document")
	}
}

func TestRevisionBelongsToProjectAndFile(t *testing.T) {
	first := Service{ProjectDir: filepath.Join(t.TempDir(), "demo"), BackupDir: t.TempDir()}
	second := Service{ProjectDir: filepath.Join(t.TempDir(), "demo"), BackupDir: first.BackupDir}
	for _, s := range []Service{first, second} {
		if err := os.Mkdir(s.ProjectDir, 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, s.ProjectDir, ".env", "SHARED=identical")
		writeFixture(t, s.ProjectDir, ".env.production", "SHARED=identical")
	}
	old, err := first.Read(".env")
	if err != nil {
		t.Fatal(err)
	}
	current, err := second.Read(".env")
	if err != nil {
		t.Fatal(err)
	}
	// A genuine backup in the receiving project distinguishes a revision
	// rejection from a lookup failure for a foreign backup ID.
	withBackup, err := second.Save(".env", current.Content, current.Revision, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Restore(".env", withBackup.Backups[0].ID, old.Revision); !errors.Is(err, errConflict) {
		t.Fatalf("restore using another project's revision = %v", err)
	}
	if _, err := second.Save(".env", "STALE=draft", old.Revision, false); !errors.Is(err, errConflict) {
		t.Fatalf("save using another project's revision = %v", err)
	}
	if _, err := first.Save(".env.production", "STALE=draft", old.Revision, false); !errors.Is(err, errConflict) {
		t.Fatalf("save using another file's revision = %v", err)
	}
	checked, err := second.Read(".env")
	if err != nil || checked.Content != current.Content || len(checked.Backups) != 1 {
		t.Fatal("cross-project operation changed files")
	}
}

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
