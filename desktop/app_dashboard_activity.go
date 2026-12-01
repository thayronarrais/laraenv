package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"lara4ever/internal/atomicfile"
	"lara4ever/internal/updater"

	"github.com/google/uuid"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const dashboardActivityLimit = 200

type DashboardActivityEntry struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Page      string `json:"page"`
	Target    string `json:"target"`
	Detail    string `json:"detail,omitempty"`
	Timestamp string `json:"timestamp"`
}

type dashboardHistoryFile struct {
	Version string                   `json:"version"`
	Entries []DashboardActivityEntry `json:"entries"`
}

type dashboardHistory struct {
	mu   sync.Mutex
	path string
	file dashboardHistoryFile // newest first
}

// Only the primary window opens the history. Compare running versions across
// launches: handing a download to the installer does not establish success.
func openDashboardHistory(path, version string) *dashboardHistory {
	h := &dashboardHistory{path: path}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		fmt.Printf("[dashboard] read history: %v\n", err)
		return &dashboardHistory{}
	}
	if err == nil {
		if err := json.Unmarshal(b, &h.file); err != nil {
			backup := path + ".corrupt-" + uuid.NewString()
			if err := os.Rename(path, backup); err != nil {
				fmt.Printf("[dashboard] preserve damaged history: %v\n", err)
				return &dashboardHistory{}
			}
			fmt.Printf("[dashboard] preserved damaged history at %s\n", backup)
			h.file = dashboardHistoryFile{}
		}
	}
	if len(h.file.Entries) > dashboardActivityLimit {
		h.file.Entries = h.file.Entries[:dashboardActivityLimit]
	}
	if previous := h.file.Version; version != previous {
		h.file.Version = version
		if previous != "" && updater.IsNewerVersion(version, previous) {
			h.appendLocked("update-installed", "updates", version, "")
		}
		h.saveLocked()
	}
	return h
}

func (h *dashboardHistory) appendLocked(kind, page, target, detail string) {
	entry := DashboardActivityEntry{
		ID: uuid.NewString(), Kind: kind, Page: page, Target: target, Detail: detail,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if len(h.file.Entries) < dashboardActivityLimit {
		h.file.Entries = append(h.file.Entries, DashboardActivityEntry{})
	}
	copy(h.file.Entries[1:], h.file.Entries)
	h.file.Entries[0] = entry
}

func (h *dashboardHistory) saveLocked() {
	if h.path == "" {
		return
	}
	b, err := json.Marshal(h.file)
	if err == nil {
		err = atomicfile.Write(h.path, b, 0600)
	}
	if err != nil {
		fmt.Printf("[dashboard] save history: %v\n", err)
	}
}

func (a *App) recordDashboardActivity(kind, page, target, detail string) {
	h := a.dashboardHistory
	if h == nil {
		return
	}
	h.mu.Lock()
	h.appendLocked(kind, page, target, detail)
	h.saveLocked()
	h.mu.Unlock()
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, "dashboard:activity")
	}
}

func (a *App) GetDashboardActivity() []DashboardActivityEntry {
	h := a.dashboardHistory
	if h == nil {
		return []DashboardActivityEntry{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]DashboardActivityEntry{}, h.file.Entries...)
}
