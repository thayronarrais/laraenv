package config

import (
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"lara4ever/internal/i18n"
)

type ProjectWorkspace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Collapsed bool   `json:"collapsed"`
}

// ProjectWorkspaces stores group order and membership independently of project
// tags. The empty ID identifies the implicit Ungrouped section.
type ProjectWorkspaces struct {
	Groups             []ProjectWorkspace `json:"groups"`
	Assignments        map[string]string  `json:"assignments"`
	UngroupedCollapsed bool               `json:"ungroupedCollapsed"`
}

func (w ProjectWorkspaces) clone() ProjectWorkspaces {
	w.Groups = append([]ProjectWorkspace{}, w.Groups...)
	assignments := make(map[string]string, len(w.Assignments))
	maps.Copy(assignments, w.Assignments)
	w.Assignments = assignments
	return w
}

func (s *Store) GetProjectWorkspaces() ProjectWorkspaces {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.ProjectWorkspaces.clone()
}

func (s *Store) updateProjectWorkspaces(change func(*ProjectWorkspaces) error) (ProjectWorkspaces, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.data.ProjectWorkspaces
	next := previous.clone()
	if err := change(&next); err != nil {
		return ProjectWorkspaces{}, err
	}
	if next.UngroupedCollapsed == previous.UngroupedCollapsed && slices.Equal(next.Groups, previous.Groups) && maps.Equal(next.Assignments, previous.Assignments) {
		return next, nil
	}
	s.data.ProjectWorkspaces = next
	if err := s.save(); err != nil {
		s.data.ProjectWorkspaces = previous
		return ProjectWorkspaces{}, err
	}
	return next.clone(), nil
}

func (w *ProjectWorkspaces) index(id string) (int, error) {
	for i, group := range w.Groups {
		if group.ID == id {
			return i, nil
		}
	}
	return -1, i18n.Errorf("errors.projectWorkspaces.notFound", nil)
}

func (w *ProjectWorkspaces) validateName(name, exceptID string) error {
	if name == "" {
		return i18n.Errorf("errors.app.nameRequired", nil)
	}
	for _, group := range w.Groups {
		if group.ID != exceptID && strings.EqualFold(name, group.Name) {
			return i18n.Errorf("errors.projectWorkspaces.duplicateName", nil)
		}
	}
	return nil
}

func (s *Store) CreateProjectWorkspace(name string) (ProjectWorkspaces, error) {
	name = strings.TrimSpace(name)
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		if err := w.validateName(name, ""); err != nil {
			return err
		}
		w.Groups = append(w.Groups, ProjectWorkspace{ID: uuid.NewString(), Name: name})
		return nil
	})
}

func (s *Store) RenameProjectWorkspace(id, name string) (ProjectWorkspaces, error) {
	name = strings.TrimSpace(name)
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		index, err := w.index(id)
		if err != nil {
			return err
		}
		if err := w.validateName(name, id); err != nil {
			return err
		}
		w.Groups[index].Name = name
		return nil
	})
}

func (s *Store) DeleteProjectWorkspace(id string) (ProjectWorkspaces, error) {
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		index, err := w.index(id)
		if err != nil {
			return err
		}
		w.Groups = slices.Delete(w.Groups, index, index+1)
		maps.DeleteFunc(w.Assignments, func(_ string, assigned string) bool { return assigned == id })
		return nil
	})
}

func (s *Store) MoveProjectWorkspace(id, beforeID string) (ProjectWorkspaces, error) {
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		from, err := w.index(id)
		if err != nil || id == beforeID {
			return err
		}
		group := w.Groups[from]
		w.Groups = slices.Delete(w.Groups, from, from+1)
		to := len(w.Groups)
		if beforeID != "" {
			to, err = w.index(beforeID)
			if err != nil {
				return err
			}
		}
		w.Groups = slices.Insert(w.Groups, to, group)
		return nil
	})
}

func (s *Store) SetProjectWorkspaceCollapsed(id string, collapsed bool) (ProjectWorkspaces, error) {
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		if id == "" {
			w.UngroupedCollapsed = collapsed
			return nil
		}
		index, err := w.index(id)
		if err != nil {
			return err
		}
		w.Groups[index].Collapsed = collapsed
		return nil
	})
}

func (s *Store) AssignProjectWorkspace(project, id string) (ProjectWorkspaces, error) {
	return s.updateProjectWorkspaces(func(w *ProjectWorkspaces) error {
		if id == "" {
			delete(w.Assignments, project)
			return nil
		}
		if _, err := w.index(id); err != nil {
			return err
		}
		w.Assignments[project] = id
		return nil
	})
}
