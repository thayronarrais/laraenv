package main

import (
	"os"
	"slices"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"lara4ever/internal/config"
	"lara4ever/internal/i18n"
)

func (a *App) GetProjectWorkspaces() config.ProjectWorkspaces {
	return a.cfg.GetProjectWorkspaces()
}

func (a *App) projectWorkspacesChanged(state config.ProjectWorkspaces, err error) (config.ProjectWorkspaces, error) {
	if err == nil && a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "project:workspaces-changed", state)
	}
	return state, err
}

func (a *App) CreateProjectWorkspace(name string) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	return a.projectWorkspacesChanged(a.cfg.CreateProjectWorkspace(name))
}

func (a *App) RenameProjectWorkspace(id, name string) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	return a.projectWorkspacesChanged(a.cfg.RenameProjectWorkspace(id, name))
}

func (a *App) DeleteProjectWorkspace(id string) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	return a.projectWorkspacesChanged(a.cfg.DeleteProjectWorkspace(id))
}

func (a *App) MoveProjectWorkspace(id, beforeID string) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	return a.projectWorkspacesChanged(a.cfg.MoveProjectWorkspace(id, beforeID))
}

func (a *App) SetProjectWorkspaceCollapsed(id string, collapsed bool) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	return a.projectWorkspacesChanged(a.cfg.SetProjectWorkspaceCollapsed(id, collapsed))
}

func (a *App) AssignProjectWorkspace(project, id string) (config.ProjectWorkspaces, error) {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	entries, err := os.ReadDir(a.projects.Root())
	if err != nil {
		return config.ProjectWorkspaces{}, err
	}
	if !slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return entry.IsDir() && entry.Name() == project }) {
		return config.ProjectWorkspaces{}, i18n.Errorf("errors.app.projectNotFound", map[string]any{"name": project})
	}
	return a.projectWorkspacesChanged(a.cfg.AssignProjectWorkspace(project, id))
}

func (a *App) forgetProjectWorkspace(project string) error {
	a.projectWorkspaceMu.Lock()
	defer a.projectWorkspaceMu.Unlock()
	if a.cfg.GetProjectWorkspaces().Assignments[project] == "" {
		return nil
	}
	_, err := a.projectWorkspacesChanged(a.cfg.AssignProjectWorkspace(project, ""))
	return err
}
