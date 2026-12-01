package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"lara4ever/internal/config"
	"lara4ever/internal/devserver"
	"lara4ever/internal/i18n"
	"lara4ever/internal/projects"
)

type FrameworkCommand struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Command     string `json:"command"`
	Mode        string `json:"mode"`
	Destructive bool   `json:"destructive"`
	Pinned      bool   `json:"pinned"`
	Custom      bool   `json:"custom"`
}

func frameworkWPExecutable(projectPath string) string {
	for _, file := range []string{"wp.bat", "wp.cmd", "wp.exe"} {
		path := filepath.Join(projectPath, "vendor", "bin", file)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	if path, err := exec.LookPath("wp"); err == nil && filepath.IsAbs(path) {
		return path
	}
	return ""
}

func projectFrameworkCommands(path string, prefs config.FrameworkCommandPrefs) []FrameworkCommand {
	commands := []FrameworkCommand{}
	add := func(id, label, command string) {
		commands = append(commands, FrameworkCommand{ID: id, Label: label, Command: command, Mode: "text", Pinned: slices.Contains(prefs.Pinned, id)})
	}
	project := projects.Detect(path)
	switch project.Kind {
	case projects.KindLaravel:
		for _, action := range []string{"optimize:clear", "migrate", "migrate:fresh", "queue:restart", "storage:link"} {
			label := action
			if action == "migrate:fresh" {
				label += " --seed"
			}
			add("laravel:"+action, label, "php artisan "+label)
			commands[len(commands)-1].Destructive = action == "migrate:fresh"
		}
	case projects.KindWordPress:
		if frameworkWPExecutable(path) != "" {
			for _, action := range []string{"cache flush", "rewrite flush", "db export"} {
				add("wp:"+strings.ReplaceAll(action, " ", ":"), action, "wp "+action)
			}
		}
	}
	if project.PackageManager != "" {
		// A malformed package.json must not hide independent framework/custom
		// commands or prevent opening the catalogue for other projects.
		scripts, _ := devserver.ListScripts(path)
		for _, action := range []string{"build", "dev"} {
			if slices.Contains(scripts, action) {
				add("node:"+action, action, project.PackageManager+" run "+action)
				if action == "dev" {
					commands[len(commands)-1].Mode = "silent"
				}
			}
		}
	}
	for _, c := range prefs.Custom {
		commands = append(commands, FrameworkCommand{
			ID: c.ID, Label: c.Label, Command: c.Command, Mode: c.Mode, Custom: true,
			Destructive: c.Destructive, Pinned: slices.Contains(prefs.Pinned, c.ID),
		})
	}
	return commands
}

func (a *App) ListFrameworkCommands() (map[string][]FrameworkCommand, error) {
	cfg := a.cfg.Get()
	entries, err := os.ReadDir(cfg.Projects.Root)
	out := make(map[string][]FrameworkCommand)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			out[entry.Name()] = projectFrameworkCommands(filepath.Join(cfg.Projects.Root, entry.Name()), cfg.FrameworkCommands[entry.Name()])
		}
	}
	return out, nil
}

// Use the scanner's directory and exact-name criteria without detecting every
// other project's framework to execute or edit a single project's command.
func (a *App) frameworkProjectPath(name string) (string, error) {
	root := a.projects.Root()
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return entry.IsDir() && entry.Name() == name }) {
		return "", i18n.Errorf("errors.app.projectNotFound", map[string]any{"name": name})
	}
	return filepath.Join(root, name), nil
}

func (a *App) resolveFrameworkCommandForProject(project projects.Project, id string) (FrameworkCommand, error) {
	for _, command := range projectFrameworkCommands(project.Path, a.cfg.Get().FrameworkCommands[project.Name]) {
		if command.ID == id {
			return command, nil
		}
	}
	return FrameworkCommand{}, i18n.Errorf("errors.frameworkCommands.notFound", nil)
}

func (a *App) frameworkCommandsChanged(project string, err error) error {
	if err == nil && a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "project:framework-commands-changed", project)
	}
	return err
}

func (a *App) SaveFrameworkCommand(project, id, label, command, mode string, destructive bool) error {
	a.frameworkPrefsMu.Lock()
	defer a.frameworkPrefsMu.Unlock()
	if _, err := a.frameworkProjectPath(project); err != nil {
		return err
	}
	c := config.CustomFrameworkCommand{ID: id, Label: label, Command: command, Mode: mode, Destructive: destructive}
	return a.frameworkCommandsChanged(project, a.cfg.SaveFrameworkCommand(project, c))
}

func (a *App) DeleteFrameworkCommand(project, id string) error {
	a.frameworkPrefsMu.Lock()
	defer a.frameworkPrefsMu.Unlock()
	if _, err := a.frameworkProjectPath(project); err != nil {
		return err
	}
	return a.frameworkCommandsChanged(project, a.cfg.DeleteFrameworkCommand(project, id))
}

func (a *App) SetFrameworkCommandPinned(project, id string, pinned bool) error {
	a.frameworkPrefsMu.Lock()
	defer a.frameworkPrefsMu.Unlock()
	path, err := a.frameworkProjectPath(project)
	if err != nil {
		return err
	}
	var available []string
	for _, c := range projectFrameworkCommands(path, config.FrameworkCommandPrefs{}) {
		available = append(available, c.ID)
	}
	return a.frameworkCommandsChanged(project, a.cfg.SetFrameworkCommandPinned(project, id, pinned, available))
}

func (a *App) clearFrameworkCommands(project string) error {
	a.frameworkPrefsMu.Lock()
	defer a.frameworkPrefsMu.Unlock()
	return a.frameworkCommandsChanged(project, a.cfg.ClearFrameworkCommands(project))
}
