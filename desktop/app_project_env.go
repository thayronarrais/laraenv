package main

import (
	"errors"
	"path/filepath"

	"lara4ever/internal/projectenv"
)

// Environment files are available only to the local desktop editor. Keep the
// document and its backups out of configuration, events and MCP responses.
func (a *App) projectEnv(name string) (projectenv.Service, error) {
	if a.projects == nil || a.cfg == nil {
		return projectenv.Service{}, errors.New("project directory unavailable")
	}
	p, err := a.mcpProject(name)
	if err != nil {
		return projectenv.Service{}, err
	}
	keys := []string{"APP_URL"}
	if a.cfg.Get().Projects.ManagedDatabases[p.Name] {
		keys = append(keys, "DB_CONNECTION", "DB_DATABASE", "DB_HOST", "DB_PASSWORD", "DB_PORT", "DB_USERNAME")
	}
	return projectenv.Service{
		ProjectDir:  p.Path,
		BackupDir:   filepath.Join(a.cfg.Directory(), "backups", p.Name, "env"),
		ManagedKeys: keys,
	}, nil
}

func (a *App) ListProjectEnvFiles(project string) ([]string, error) {
	service, err := a.projectEnv(project)
	if err != nil {
		return nil, err
	}
	return service.List()
}

func (a *App) ReadProjectEnvFile(project, name string) (projectenv.Document, error) {
	service, err := a.projectEnv(project)
	if err != nil {
		return projectenv.Document{}, err
	}
	return service.Read(name)
}

func (a *App) SaveProjectEnvFile(project, name, content, revision string, backup bool) (projectenv.Document, error) {
	service, err := a.projectEnv(project)
	if err != nil {
		return projectenv.Document{}, err
	}
	return service.Save(name, content, revision, backup)
}

func (a *App) RestoreProjectEnvBackup(project, name, id, revision string) (projectenv.Document, error) {
	service, err := a.projectEnv(project)
	if err != nil {
		return projectenv.Document{}, err
	}
	return service.Restore(name, id, revision)
}
