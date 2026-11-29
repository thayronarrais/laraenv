package config

import "maps"

// SetProjectLogDirectory persists a local-only preference; callers validate the
// folder against the registered project. Empty restores framework discovery.
func (s *Store) SetProjectLogDirectory(name, directory string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.data.Projects.LogDirectories
	next := maps.Clone(previous)
	if next == nil {
		next = map[string]string{}
	}
	if directory == "" {
		delete(next, name)
	} else {
		next[name] = directory
	}
	s.data.Projects.LogDirectories = next
	if err := s.save(); err != nil {
		s.data.Projects.LogDirectories = previous
		return err
	}
	return nil
}
