package projectenv

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"lara4ever/internal/workspacefiles"
)

const stampLayout = "20060102T150405.000000000Z"

var backupPattern = regexp.MustCompile(`^([0-9]{8}T[0-9]{6}\.[0-9]{9}Z)-[A-Z2-7]{26,64}$`)

func backupTime(id string) (time.Time, bool) {
	match := backupPattern.FindStringSubmatch(id)
	if match == nil {
		return time.Time{}, false
	}
	t, err := time.Parse(stampLayout, match[1])
	return t, err == nil
}

func projectScope(project *os.Root) (string, error) {
	file, err := project.Open(".")
	if err != nil {
		return "", errUnavailable
	}
	defer file.Close()
	_, identity, err := workspacefiles.OpenedFileIdentity(file)
	if err != nil {
		return "", errUnavailable
	}
	return digest([]byte(identity)), nil
}

func (s Service) backupRoot(scope, name string, create bool) (*os.Root, error) {
	return directory(filepath.Join(s.BackupDir, scope, name), create)
}

func (s Service) backups(scope, name string) ([]Backup, error) {
	items := []Backup{}
	dir, err := s.backupRoot(scope, name, false)
	if errors.Is(err, os.ErrNotExist) {
		return items, nil
	}
	if err != nil {
		return nil, errBackup
	}
	defer dir.Close()
	err = visit(dir, func(id string) {
		t, ok := backupTime(id)
		if !ok {
			return
		}
		info, err := dir.Lstat(id)
		if err == nil && info.Mode().IsRegular() && !linked(info) {
			items = append(items, Backup{ID: id, CreatedAt: t.Format(time.RFC3339Nano)})
		}
	})
	if err != nil {
		return nil, errBackup
	}
	slices.SortFunc(items, func(a, b Backup) int { return strings.Compare(b.ID, a.ID) })
	return items, nil
}

func createBackup(dir *os.Root, data []byte) (Backup, error) {
	now := time.Now().UTC()
	id := now.Format(stampLayout) + "-" + rand.Text()
	stage := ".saving-" + rand.Text()
	f, err := createPrivate(dir, stage)
	if err != nil {
		return Backup{}, err
	}
	defer dir.Remove(stage)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return Backup{}, err
	}
	if err := dir.Rename(stage, id); err != nil {
		return Backup{}, err
	}
	return Backup{ID: id, CreatedAt: now.Format(time.RFC3339Nano)}, nil
}
