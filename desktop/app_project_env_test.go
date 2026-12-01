package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"lara4ever/internal/config"
	"lara4ever/internal/projects"
)

func TestProjectEnvEditSaveRestoreThroughBindings(t *testing.T) {
	app, project := projectScriptsApp(t, "")
	original := "APP_URL=http://demo.test\nDB_PASSWORD=original_fixture\n"
	file := filepath.Join(project, ".env")
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := app.ListProjectEnvFiles("demo")
	if err != nil || !slices.Equal(files, []string{".env"}) {
		t.Fatalf("unexpected file list: %v, %v", files, err)
	}
	doc, err := app.ReadProjectEnvFile("demo", ".env")
	if err != nil || doc.Content != original || !slices.Equal(doc.ManagedKeys, []string{"APP_URL"}) {
		t.Fatal("expected an editable file with APP_URL marked and user-supplied DB settings unmarked", err)
	}
	updated, err := app.SaveProjectEnvFile("demo", ".env", "APP_URL=http://edited.test\n", doc.Revision, true)
	if err != nil || len(updated.Backups) != 1 {
		t.Fatal("expected backup on save", err)
	}
	installDir := filepath.Dir(filepath.Dir(project))
	if _, err := os.Stat(filepath.Join(installDir, "backups", "demo", "env")); err != nil {
		t.Fatal("backup missing from the local installation", err)
	}
	if err := app.cfg.SetProjectDatabaseManaged("demo", true); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(installDir, "config.json")
	store, err := config.NewStore(configPath)
	if err != nil {
		t.Fatal(err)
	}
	reopened := &App{cfg: store, projects: projects.NewScanner(store)}
	restored, err := reopened.RestoreProjectEnvBackup("demo", ".env", updated.Backups[0].ID, updated.Revision)
	if err != nil || restored.Content != original || !slices.Contains(restored.ManagedKeys, "DB_PASSWORD") {
		t.Fatal("expected original content and saved ownership after restart", err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != original {
		t.Fatal("restore did not restore original bytes", err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil || strings.Contains(string(data), "original_fixture") {
		t.Fatal("environment file content must stay out of app configuration", err)
	}
	if _, err := app.ReadProjectEnvFile("../demo", ".env"); err == nil {
		t.Fatal("expected project lookup to reject paths")
	}
	prefs := store.Get().Projects
	prefs.ManagedDatabases = nil
	if err := store.SetProjects(prefs); err != nil || !store.Get().Projects.ManagedDatabases["demo"] {
		t.Fatal("a settings change dropped the provisioning record", err)
	}
	prefs.Root = t.TempDir()
	if err := store.SetProjects(prefs); err != nil || store.Get().Projects.ManagedDatabases["demo"] {
		t.Fatal("a different project root inherited database ownership", err)
	}
}
