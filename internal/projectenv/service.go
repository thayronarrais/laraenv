// Package projectenv edits local dotenv documents for a backend-selected project.
package projectenv

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"

	"lara4ever/internal/atomicfile"
	"lara4ever/internal/workspacefiles"
)

type Service struct {
	ProjectDir  string
	BackupDir   string
	ManagedKeys []string
}

type Backup struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
}

type Document struct {
	Name               string   `json:"name"`
	Content            string   `json:"content"`
	Revision           string   `json:"revision"`
	MissingKeys        []string `json:"missingKeys"`
	ManagedKeys        []string `json:"managedKeys"`
	Backups            []Backup `json:"backups"`
	BackupsUnavailable bool     `json:"backupsUnavailable,omitempty"`
}

var (
	errInvalid     = errors.New("env_invalid_file")
	errUnavailable = errors.New("env_unavailable")
	errConflict    = errors.New("env_conflict")
	errTooLarge    = errors.New("env_too_large")
	errEncoding    = errors.New("env_invalid_encoding")
	errBackup      = errors.New("env_backup_unavailable")
	// A new Service may be constructed for every binding call. Guard the
	// check-and-replace across callers, including multiple windows.
	mutations sync.Mutex
)

func validName(name string) bool {
	return (name == ".env" || strings.HasPrefix(name, ".env.")) &&
		!strings.ContainsAny(name, "/<>|\"?*\r\n\t") && workspacefiles.ValidRelativePath(name, false)
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileRevision(scope, name string, content []byte) string {
	hash := sha256.New()
	hash.Write([]byte(scope + "\x00" + name + "\x00"))
	hash.Write(content)
	return hex.EncodeToString(hash.Sum(nil))
}

func (s Service) List() ([]string, error) {
	root, err := directory(s.ProjectDir, false)
	if err != nil {
		return nil, errUnavailable
	}
	defer root.Close()
	names := []string{}
	err = visit(root, func(name string) {
		if !validName(name) {
			return
		}
		info, err := root.Lstat(name)
		if err == nil && info.Mode().IsRegular() && !linked(info) {
			names = append(names, name)
		}
	})
	if err != nil {
		return nil, errUnavailable
	}
	slices.Sort(names)
	return names, nil
}

func (s Service) Read(name string) (Document, error) {
	if !validName(name) {
		return Document{}, errInvalid
	}
	root, err := directory(s.ProjectDir, false)
	if err != nil {
		return Document{}, errUnavailable
	}
	defer root.Close()
	data, err := readText(root, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Document{}, errUnavailable
		}
		return Document{}, err
	}
	scope, err := projectScope(root)
	if err != nil {
		return Document{}, err
	}
	return s.document(root, scope, name, data), nil
}

func (s Service) document(root *os.Root, scope, name string, data []byte) Document {
	doc := Document{Name: name, Content: string(data), Revision: fileRevision(scope, name, data), MissingKeys: []string{}, ManagedKeys: []string{}, Backups: []Backup{}}
	keys := envKeys(doc.Content)
	if name != ".env.example" {
		example, err := readText(root, ".env.example")
		if err == nil {
			for key := range envKeys(string(example)) {
				if !keys[key] {
					doc.MissingKeys = append(doc.MissingKeys, key)
				}
			}
			slices.Sort(doc.MissingKeys)
		}
	}
	if name == ".env" {
		for key := range keys {
			if slices.Contains(s.ManagedKeys, key) {
				doc.ManagedKeys = append(doc.ManagedKeys, key)
			}
		}
		slices.Sort(doc.ManagedKeys)
	}
	backups, err := s.backups(scope, name)
	if err != nil {
		doc.BackupsUnavailable = true
	} else {
		doc.Backups = backups
	}
	return doc
}

func (s Service) Save(name, content, revision string, backup bool) (Document, error) {
	return s.update(name, revision, content, "", backup)
}

func (s Service) Restore(name, id, revision string) (Document, error) {
	if _, ok := backupTime(id); !ok {
		return Document{}, errInvalid
	}
	return s.update(name, revision, "", id, false)
}

func (s Service) update(name, revision, content, id string, backup bool) (Document, error) {
	if !validName(name) {
		return Document{}, errInvalid
	}
	mutations.Lock()
	defer mutations.Unlock()
	root, err := directory(s.ProjectDir, false)
	if err != nil {
		return Document{}, errUnavailable
	}
	defer root.Close()
	current, err := readText(root, name)
	if err != nil {
		return Document{}, errUnavailable
	}
	scope, err := projectScope(root)
	if err != nil {
		return Document{}, err
	}
	if revision != fileRevision(scope, name, current) {
		return Document{}, errConflict
	}
	if id != "" {
		dir, err := s.backupRoot(scope, name, false)
		if err != nil {
			return Document{}, errBackup
		}
		defer dir.Close()
		data, err := readText(dir, id)
		if err != nil {
			return Document{}, errBackup
		}
		content = string(data)
	}
	if err := validContent(content); err != nil {
		return Document{}, err
	}
	data := []byte(content)
	doc := s.document(root, scope, name, data)
	var snapshots *os.Root
	var snapshot Backup
	if backup {
		snapshots, err = s.backupRoot(scope, name, true)
		if err != nil {
			return Document{}, errBackup
		}
		defer snapshots.Close()
		snapshot, err = createBackup(snapshots, current)
		if err != nil {
			return Document{}, errBackup
		}
		doc.Backups = append([]Backup{snapshot}, doc.Backups...)
	}
	err = atomicfile.ReplaceInRoot(root, name, data, func(parent *os.Root, leaf string) error {
		latest, err := readText(parent, leaf)
		if err != nil || fileRevision(scope, name, latest) != revision {
			return errConflict
		}
		return nil
	})
	if err != nil && snapshots != nil {
		_ = snapshots.Remove(snapshot.ID)
	}
	if errors.Is(err, errConflict) || errors.Is(err, atomicfile.ErrChanged) {
		return Document{}, errConflict
	}
	if err != nil {
		return Document{}, errUnavailable
	}
	return doc, nil
}
