package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestDashboardActivityRetentionAndVersionAcrossLaunches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity.json")
	app := &App{dashboardHistory: openDashboardHistory(path, "0.5.11")}
	if len(app.GetDashboardActivity()) != 0 {
		t.Fatal("first launch reported an update")
	}
	for i := 0; i < dashboardActivityLimit; i++ {
		app.dashboardHistory.appendLocked("project-created", "projects", fmt.Sprint(i), "")
	}
	app.dashboardHistory.saveLocked()
	app = &App{dashboardHistory: openDashboardHistory(path, "0.5.11")}
	for i := dashboardActivityLimit; i < dashboardActivityLimit+2; i++ {
		app.recordDashboardActivity("project-created", "projects", fmt.Sprint(i), "")
	}
	app = &App{dashboardHistory: openDashboardHistory(path, "0.5.12")}
	entries := app.GetDashboardActivity()
	if len(entries) != dashboardActivityLimit {
		t.Fatalf("retained %d entries", len(entries))
	}
	if entries[0].Kind != "update-installed" || entries[0].Target != "0.5.12" ||
		entries[1].Target != "201" || entries[199].Target != "3" {
		t.Fatalf("unexpected retained history: len=%d first=%+v last=%+v", len(entries), entries[0], entries[len(entries)-1])
	}
	if _, err := time.Parse(time.RFC3339Nano, entries[0].Timestamp); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"0.5.12", "0.5.11"} {
		reopened := &App{dashboardHistory: openDashboardHistory(path, version)}
		if got := reopened.GetDashboardActivity()[0]; got.ID != entries[0].ID {
			t.Fatalf("reopening at %s recorded another update: %+v", version, got)
		}
	}
}

func TestDashboardActivityConcurrentWritersAndIndependentSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity.json")
	app := &App{dashboardHistory: openDashboardHistory(path, "1.0")}
	var writers sync.WaitGroup
	for i := 0; i < 12; i++ {
		writers.Add(1)
		go func(i int) {
			defer writers.Done()
			app.recordDashboardActivity("service-started", "services", fmt.Sprint(i), "")
		}(i)
	}
	writers.Wait()
	snapshot := app.GetDashboardActivity()
	snapshot[0].Target = "changed"
	reopened := &App{dashboardHistory: openDashboardHistory(path, "1.0")}
	persisted, live := reopened.GetDashboardActivity(), app.GetDashboardActivity()
	if len(persisted) != 12 || len(live) != len(persisted) {
		t.Fatalf("lost concurrent entries: disk=%d memory=%d", len(persisted), len(live))
	}
	ids := map[string]bool{}
	for i, entry := range persisted {
		if entry.ID == "" || ids[entry.ID] || entry != live[i] {
			t.Fatalf("invalid persisted entry %d: %+v", i, entry)
		}
		ids[entry.ID] = true
	}
}

func TestDashboardActivityPreservesMalformedFileAndResumesPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity.json")
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{dashboardHistory: openDashboardHistory(path, "1.0")}
	app.recordDashboardActivity("worker-healed", "projects", "demo", "queue")
	if entries := app.GetDashboardActivity(); len(entries) != 1 || entries[0].Detail != "queue" {
		t.Fatalf("unexpected live history: %+v", entries)
	}
	backups, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("missing damaged history: %v, %v", backups, err)
	}
	if data, err := os.ReadFile(backups[0]); err != nil || string(data) != "damaged" {
		t.Fatalf("original file changed: %q, err=%v", data, err)
	}
	reopened := &App{dashboardHistory: openDashboardHistory(path, "1.0")}
	if entries := reopened.GetDashboardActivity(); len(entries) != 1 || entries[0].Target != "demo" {
		t.Fatalf("new activity did not survive a restart: %+v", entries)
	}
}
