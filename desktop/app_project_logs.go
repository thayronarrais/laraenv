package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"lara4ever/internal/applicationcontext"
	"lara4ever/internal/projects"
	"lara4ever/internal/sitedoctor"
)

var projectLogMutation sync.Mutex

type projectLogLocation struct {
	path, directory, filename, configured, status string
	parse                                         bool
}

func (a *App) projectLogLocation(name string) (projectLogLocation, error) {
	loc := projectLogLocation{}
	if a.projects == nil || a.cfg == nil {
		return loc, errors.New("configured projects directory is unavailable")
	}
	project, err := a.mcpProject(name)
	if err != nil {
		return loc, err
	}
	loc.path = project.Path
	loc.parse = project.Kind == string(projects.KindLaravel)
	loc.configured = a.cfg.Get().Projects.LogDirectories[name]
	if loc.configured != "" {
		loc.directory, err = applicationcontext.NormalizeLogDirectory(project.Path, loc.configured)
		return loc, err
	}
	switch project.Kind {
	case string(projects.KindLaravel):
		loc.directory = "storage/logs"
	case string(projects.KindWordPress):
		root, openErr := os.OpenRoot(project.Path)
		if openErr != nil {
			return loc, errors.New("project unavailable")
		}
		defer root.Close()
		f, openErr := root.Open("wp-config.php")
		if openErr != nil {
			loc.status = "wordpress_logging_unknown"
			return loc, nil
		}
		defer f.Close()
		info, statErr := f.Stat()
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			loc.status = "wordpress_logging_unknown"
			return loc, nil
		}
		data, readErr := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		if readErr != nil {
			loc.status = "wordpress_logging_unknown"
			return loc, nil
		}
		logPath, parseErr := sitedoctor.WordPressDebugLog(data)
		if parseErr != nil {
			loc.status = parseErr.Error()
			return loc, nil
		}
		if filepath.IsAbs(logPath) {
			logPath, err = filepath.Rel(project.Path, logPath)
			if err != nil {
				loc.status = "wordpress_logging_unknown"
				return loc, nil
			}
		}
		if !filepath.IsLocal(logPath) || strings.Contains(logPath, ":") || !strings.EqualFold(filepath.Ext(logPath), ".log") {
			loc.status = "wordpress_logging_unknown"
			return loc, nil
		}
		loc.directory, err = applicationcontext.NormalizeLogDirectory(project.Path, filepath.Dir(logPath))
		if err != nil {
			loc.status = "wordpress_logging_unknown"
			return loc, nil
		}
		loc.filename = filepath.Base(logPath)
	default:
		loc.status = "log_directory_required"
	}
	return loc, nil
}

// GetProjectAppLogs reads bounded project logs. The caller supplies a
// registered project name, never a filesystem path; no application code runs.
func (a *App) GetProjectAppLogs(name string) (applicationcontext.Logs, error) {
	loc, err := a.projectLogLocation(name)
	if err != nil {
		return applicationcontext.Logs{}, err
	}
	if loc.status != "" {
		return applicationcontext.Logs{Status: loc.status, Mode: "raw", Lines: []string{}, Entries: []applicationcontext.LogEntry{}, Errors: []applicationcontext.LogEntry{}, Sources: []string{}}, nil
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	out, err := applicationcontext.ReadLogDirectory(ctx, loc.path, loc.directory, loc.filename, loc.parse, 200)
	out.ConfiguredDirectory = loc.configured
	return out, err
}

func (a *App) SetProjectLogDirectory(name, directory string) error {
	projectLogMutation.Lock()
	defer projectLogMutation.Unlock()
	if a.projects == nil || a.cfg == nil {
		return errors.New("project unavailable")
	}
	project, err := a.mcpProject(name)
	if err != nil {
		return err
	}
	directory = strings.TrimSpace(directory)
	if directory != "" {
		directory, err = applicationcontext.NormalizeLogDirectory(project.Path, directory)
		if err != nil {
			return err
		}
	}
	return a.cfg.SetProjectLogDirectory(name, directory)
}

// ClearProjectAppLog requires explicit UI confirmation and the folder shown in
// that confirmation. Re-resolve configuration before changing any file.
func (a *App) ClearProjectAppLog(name, directory, source string, confirmed bool) error {
	if !confirmed {
		return errors.New("log_clear_confirmation_required")
	}
	projectLogMutation.Lock()
	defer projectLogMutation.Unlock()
	loc, err := a.projectLogLocation(name)
	if err != nil {
		return err
	}
	if loc.status != "" || loc.directory != directory || (loc.filename != "" && loc.filename != source) {
		return errors.New("log_location_changed")
	}
	return applicationcontext.ClearLogFile(loc.path, loc.directory, source)
}
