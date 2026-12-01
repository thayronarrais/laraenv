package config

import "maps"

func (s *Store) SetProjectDatabaseManaged(name string, managed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.data.Projects.ManagedDatabases
	if previous[name] == managed {
		return nil
	}
	next := maps.Clone(previous)
	if managed {
		if next == nil {
			next = make(map[string]bool)
		}
		next[name] = true
	} else {
		delete(next, name)
	}
	s.data.Projects.ManagedDatabases = next
	if err := s.save(); err != nil {
		s.data.Projects.ManagedDatabases = previous
		return err
	}
	return nil
}
