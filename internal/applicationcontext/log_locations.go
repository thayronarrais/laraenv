package applicationcontext

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func validLogDirectory(directory string) bool {
	return directory != "" && filepath.IsLocal(directory) && !strings.ContainsAny(directory, ":\x00")
}

func validLogFilename(name string) bool {
	return name != "" && !strings.ContainsAny(name, "/\\:\x00") && filepath.IsLocal(name) && strings.HasSuffix(strings.ToLower(name), ".log")
}

// NormalizeLogDirectory accepts only project-relative folders. Missing folders
// may be saved before the application creates its first log; existing links
// must still resolve inside the project.
func NormalizeLogDirectory(path, directory string) (string, error) {
	directory = strings.TrimSpace(directory)
	if !validLogDirectory(directory) {
		return "", errors.New("log_directory_invalid")
	}
	directory = filepath.ToSlash(filepath.Clean(directory))
	root, err := os.OpenRoot(path)
	if err != nil {
		return "", errors.New("log_directory_invalid")
	}
	defer root.Close()
	folder, err := root.OpenRoot(directory)
	if err != nil && !os.IsNotExist(err) {
		return "", errors.New("log_directory_invalid")
	}
	if folder != nil {
		folder.Close()
	}
	return directory, nil
}

// ClearLogFile opens without O_TRUNC/O_CREATE, checks the opened handle, then
// truncates that same file. No shell, removal, or replacement is involved.
func ClearLogFile(path, directory, name string) error {
	if !validLogDirectory(directory) || !validLogFilename(name) {
		return errors.New("invalid log location")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return errors.New("log_clear_failed")
	}
	defer root.Close()
	logs, err := root.OpenRoot(directory)
	if err != nil {
		return errors.New("log_clear_failed")
	}
	defer logs.Close()
	f, err := logs.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return errors.New("log_clear_failed")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("log_clear_failed")
	}
	if err := f.Truncate(0); err != nil {
		return errors.New("log_clear_failed")
	}
	if err := f.Sync(); err != nil {
		return errors.New("log_clear_failed")
	}
	return nil
}
