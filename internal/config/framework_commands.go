package config

import (
	"slices"
	"strings"

	"github.com/google/uuid"
	"lara4ever/internal/i18n"
)

type CustomFrameworkCommand struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Command     string `json:"command"`
	Mode        string `json:"mode"`
	Destructive bool   `json:"destructive"`
}

type FrameworkCommandPrefs struct {
	Custom []CustomFrameworkCommand `json:"custom,omitempty"`
	Pinned []string                 `json:"pinned,omitempty"`
}

func (p FrameworkCommandPrefs) clone() FrameworkCommandPrefs {
	p.Custom = slices.Clone(p.Custom)
	p.Pinned = slices.Clone(p.Pinned)
	return p
}

func (s *Store) updateFrameworkCommands(project string, change func(*FrameworkCommandPrefs) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, existed := s.data.FrameworkCommands[project]
	next := previous.clone()
	if err := change(&next); err != nil {
		return err
	}
	if slices.Equal(next.Custom, previous.Custom) && slices.Equal(next.Pinned, previous.Pinned) {
		return nil
	}
	if s.data.FrameworkCommands == nil {
		s.data.FrameworkCommands = make(map[string]FrameworkCommandPrefs)
	}
	if len(next.Custom) == 0 && len(next.Pinned) == 0 {
		delete(s.data.FrameworkCommands, project)
	} else {
		s.data.FrameworkCommands[project] = next
	}
	if err := s.save(); err != nil {
		if existed {
			s.data.FrameworkCommands[project] = previous
		} else {
			delete(s.data.FrameworkCommands, project)
		}
		return err
	}
	return nil
}

func (s *Store) SaveFrameworkCommand(project string, command CustomFrameworkCommand) error {
	command.Label = strings.TrimSpace(command.Label)
	command.Command = strings.TrimSpace(command.Command)
	if command.Label == "" || command.Command == "" || strings.ContainsRune(command.Command, 0) ||
		!slices.Contains([]string{"text", "silent", "url", "terminal"}, command.Mode) {
		return i18n.Errorf("errors.frameworkCommands.invalid", nil)
	}
	return s.updateFrameworkCommands(project, func(p *FrameworkCommandPrefs) error {
		if command.ID == "" {
			command.ID = "custom:" + uuid.NewString()
			p.Custom = append(p.Custom, command)
			return nil
		}
		for i, existing := range p.Custom {
			if existing.ID == command.ID && strings.HasPrefix(command.ID, "custom:") {
				p.Custom[i] = command
				return nil
			}
		}
		return i18n.Errorf("errors.frameworkCommands.notFound", nil)
	})
}

func (s *Store) DeleteFrameworkCommand(project, id string) error {
	return s.updateFrameworkCommands(project, func(p *FrameworkCommandPrefs) error {
		index := slices.IndexFunc(p.Custom, func(c CustomFrameworkCommand) bool { return c.ID == id })
		if index < 0 || !strings.HasPrefix(id, "custom:") {
			return i18n.Errorf("errors.frameworkCommands.notFound", nil)
		}
		p.Custom = slices.Delete(p.Custom, index, index+1)
		p.Pinned = slices.DeleteFunc(p.Pinned, func(pin string) bool { return pin == id })
		return nil
	})
}

// availableBuiltins reflects the project's current framework and scripts. Drop
// stale pins before applying the limit so a removed script cannot occupy a slot.
func (s *Store) SetFrameworkCommandPinned(project, id string, pinned bool, availableBuiltins []string) error {
	return s.updateFrameworkCommands(project, func(p *FrameworkCommandPrefs) error {
		available := func(id string) bool {
			return slices.Contains(availableBuiltins, id) || slices.ContainsFunc(p.Custom, func(c CustomFrameworkCommand) bool { return c.ID == id })
		}
		p.Pinned = slices.DeleteFunc(p.Pinned, func(pin string) bool { return !available(pin) || (pin == id && !pinned) })
		if !pinned || slices.Contains(p.Pinned, id) {
			return nil
		}
		if !available(id) {
			return i18n.Errorf("errors.frameworkCommands.notFound", nil)
		}
		if len(p.Pinned) >= 2 {
			return i18n.Errorf("errors.frameworkCommands.pinLimit", nil)
		}
		p.Pinned = append(p.Pinned, id)
		return nil
	})
}

func (s *Store) ClearFrameworkCommands(project string) error {
	return s.updateFrameworkCommands(project, func(p *FrameworkCommandPrefs) error {
		*p = FrameworkCommandPrefs{}
		return nil
	})
}
