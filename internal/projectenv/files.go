package projectenv

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxBytes = 1 << 20

// Validate ancestors with metadata-only access. Requiring directory listing
// rights on every ancestor rejects ordinary traverse-only user directories.
// Missing backup directories are created relative to the closest pinned one.
func directory(path string, create bool) (*os.Root, error) {
	if !filepath.IsAbs(path) {
		return nil, errInvalid
	}
	path = filepath.Clean(path)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) && filepath.Dir(path) != path {
		parent, err := directory(filepath.Dir(path), create)
		if err != nil {
			return nil, err
		}
		defer parent.Close()
		if !create {
			return nil, os.ErrNotExist
		}
		return childDirectory(parent, filepath.Base(path), true)
	}
	if err != nil {
		return nil, err
	}
	if linked(info) || !info.IsDir() {
		return nil, errInvalid
	}
	if err := checkAncestors(path); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) || checkAncestors(path) != nil {
		root.Close()
		return nil, errUnavailable
	}
	return root, nil
}

func checkAncestors(path string) error {
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		info, err := os.Lstat(parent)
		if err != nil {
			return err
		}
		if linked(info) || !info.IsDir() {
			return errInvalid
		}
		path = parent
	}
	return nil
}

func childDirectory(parent *os.Root, name string, create bool) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if create && errors.Is(err, os.ErrNotExist) {
		if err := parent.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if linked(info) || !info.IsDir() {
		return nil, errInvalid
	}
	next, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := next.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		next.Close()
		return nil, errUnavailable
	}
	return next, nil
}

func visit(root *os.Root, fn func(string)) error {
	file, err := root.Open(".")
	if err != nil {
		return err
	}
	defer file.Close()
	for {
		names, err := file.Readdirnames(128)
		for _, name := range names {
			fn(name)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func readText(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	if err != nil || linked(info) || !info.Mode().IsRegular() {
		return nil, errUnavailable
	}
	if info.Size() > maxBytes {
		return nil, errTooLarge
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, errUnavailable
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, errUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, errUnavailable
	}
	return data, validContent(string(data))
}

func validContent(content string) error {
	if len(content) > maxBytes {
		return errTooLarge
	}
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return errEncoding
	}
	return nil
}
