package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"lara4ever/internal/projects"
)

func (a *App) resolveFrameworkCommand(project, id string) (FrameworkCommand, error) {
	path, err := a.frameworkProjectPath(project)
	if err != nil {
		return FrameworkCommand{}, err
	}
	return a.resolveFrameworkCommandForProject(projects.Project{Name: project, Path: path}, id)
}

func TestFrameworkCatalogUsesCurrentFrameworkPackageManagerAndScripts(t *testing.T) {
	app, path := projectScriptsApp(t, `{"packageManager":"pnpm@10","scripts":{"dev":"vite","build":"vite build"}}`)
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(path, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("artisan", "<?php")
	write("composer.json", `{"require":{"laravel/framework":"*"}}`)
	catalog, err := app.ListFrameworkCommands()
	if err != nil || len(catalog["demo"]) != 7 {
		t.Fatalf("catalog: %v, %v", catalog, err)
	}
	fresh, err := app.resolveFrameworkCommand("demo", "laravel:migrate:fresh")
	if err != nil || fresh.Command != "php artisan migrate:fresh --seed" || !fresh.Destructive {
		t.Fatalf("fresh: %+v, %v", fresh, err)
	}
	dev, err := app.resolveFrameworkCommand("demo", "node:dev")
	if err != nil || dev.Command != "pnpm run dev" || dev.Mode != "silent" {
		t.Fatalf("dev: %+v, %v", dev, err)
	}
	if _, err := app.resolveFrameworkCommand("../demo", dev.ID); err == nil {
		t.Fatal("accepted out-of-root project name")
	}
	write("package.json", "{")
	if _, err := app.resolveFrameworkCommand("demo", dev.ID); err == nil {
		t.Fatal("resolved removed script")
	}
	if _, err := app.resolveFrameworkCommand("demo", fresh.ID); err != nil {
		t.Fatal("invalid package.json hid Laravel command", err)
	}
}

func TestFrameworkCatalogOffersWordPressOnlyWhenWPIsInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	app, path := projectScriptsApp(t, "")
	if err := os.WriteFile(filepath.Join(path, "wp-config.php"), []byte("<?php"), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := app.ListFrameworkCommands()
	if err != nil || len(catalog["demo"]) != 0 {
		t.Fatalf("offered unavailable commands: %v, %v", catalog, err)
	}
	binDir := filepath.Join(path, "vendor", "bin")
	if err := os.MkdirAll(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "wp.bat"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err = app.ListFrameworkCommands()
	if err != nil || len(catalog["demo"]) != 3 || catalog["demo"][2].Command != "wp db export" {
		t.Fatalf("local wp: %v, %v", catalog, err)
	}
}

func TestFrameworkCommandsPinsSurviveEditsAndReleaseUnavailableScripts(t *testing.T) {
	app, path := projectScriptsApp(t, `{"scripts":{"dev":"vite","build":"vite build"}}`)
	if err := app.SaveFrameworkCommand("demo", "", "Visit", "echo http://localhost", "url", false); err != nil {
		t.Fatal(err)
	}
	catalog, err := app.ListFrameworkCommands()
	if err != nil || len(catalog["demo"]) != 3 {
		t.Fatalf("catalog: %v, %v", catalog, err)
	}
	id := catalog["demo"][2].ID
	for _, pin := range []string{"node:build", "node:dev"} {
		if err := app.SetFrameworkCommandPinned("demo", pin, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.SetFrameworkCommandPinned("demo", id, true); err == nil {
		t.Fatal("allowed third pin")
	}
	if err := os.WriteFile(filepath.Join(path, "package.json"), []byte(`{"scripts":{"dev":"vite"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.SetFrameworkCommandPinned("demo", id, true); err != nil {
		t.Fatal("removed build script occupied pin slot", err)
	}
	if err := app.SaveFrameworkCommand("demo", id, "Visit again", "echo http://localhost:3000", "terminal", true); err != nil {
		t.Fatal(err)
	}
	edited, err := app.resolveFrameworkCommand("demo", id)
	if err != nil || !edited.Custom || !edited.Destructive || !edited.Pinned || edited.Mode != "terminal" {
		t.Fatalf("edited: %+v, %v", edited, err)
	}
	if err := app.DeleteFrameworkCommand("demo", "node:dev"); err == nil {
		t.Fatal("deleted built-in")
	}
	if err := app.DeleteFrameworkCommand("demo", id); err != nil {
		t.Fatal(err)
	}
	if pins := app.cfg.Get().FrameworkCommands["demo"].Pinned; !slices.Equal(pins, []string{"node:dev"}) {
		t.Fatalf("pins after deletion: %v", pins)
	}
	if err := app.clearFrameworkCommands("demo"); err != nil || len(app.cfg.Get().FrameworkCommands) != 0 {
		t.Fatalf("project removal left preferences: %v", err)
	}
}
