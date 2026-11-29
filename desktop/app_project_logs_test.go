package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectAppLogsReadsLaravelWithoutExecutingProject(t *testing.T) {
	app, path := projectScriptsApp(t, "")
	for name, body := range map[string]string{
		"composer.json":                       `{"require":{"laravel/framework":"^12.0"}}`,
		"artisan":                             "<?php throw new Exception('must not run');",
		"storage/logs/laravel.log":            "[2026-11-15 10:00:00] local.ERROR: Broken token=private\n[stacktrace]\n#0 example.php:10\n",
		"storage/logs/laravel-2026-11-15.log": "[2026-11-15 11:00:00] local.INFO: Recovered\n",
		"storage/logs/payments.log":           "[2026-11-15 12:00:00] payments.INFO: Paid {\"order_id\":42}\n",
	} {
		file := filepath.Join(path, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := app.GetProjectAppLogs("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "available" || len(got.Entries) != 3 || got.Entries[1].Message != "Recovered" || !strings.Contains(got.Entries[0].Stack, "example.php") {
		t.Fatalf("unexpected logs: %+v", got)
	}
	if strings.Contains(got.Entries[0].Message, "private") {
		t.Fatal("lost reader redaction")
	}
	if got.Entries[2].Source != "payments.log" || got.Entries[2].Context == nil {
		t.Fatal("custom channel missing from project API")
	}
}

func TestProjectAppLogsRejectsUnknownProjects(t *testing.T) {
	app, _ := projectScriptsApp(t, "")
	for _, name := range []string{"missing", "../demo", `..\demo`, ""} {
		if _, err := app.GetProjectAppLogs(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := (&App{}).GetProjectAppLogs("demo"); err == nil {
		t.Fatal("unavailable scanner accepted")
	}
}

func TestProjectAppLogsGenericConfigureResetAndClear(t *testing.T) {
	app, path := projectScriptsApp(t, "")
	got, err := app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "log_directory_required" {
		t.Fatalf("unconfigured: %+v %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(path, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "logs", "app.log")
	if err := os.WriteFile(file, []byte("hello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.SetProjectLogDirectory("demo", "logs"); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Mode != "raw" || got.ConfiguredDirectory != "logs" || len(got.RawLines) != 1 {
		t.Fatalf("configured: %+v %v", got, err)
	}
	for _, tc := range []struct {
		file, directory string
		confirmed       bool
	}{
		{"app.log", "logs", false}, {"app.log", "old", true}, {"../app.log", "logs", true}, {"missing.log", "logs", true},
	} {
		if err := app.ClearProjectAppLog("demo", tc.directory, tc.file, tc.confirmed); err == nil {
			t.Fatalf("unsafe clear accepted: %+v", tc)
		}
	}
	data, _ := os.ReadFile(file)
	if string(data) != "hello\n" {
		t.Fatal("unconfirmed clear changed file")
	}
	if err := app.ClearProjectAppLog("demo", "logs", "app.log", true); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(file)
	if len(data) != 0 {
		t.Fatal("clear failed")
	}
	if err := app.SetProjectLogDirectory("demo", "../outside"); err == nil {
		t.Fatal("escaped project")
	}
	if app.cfg.Get().Projects.LogDirectories["demo"] != "logs" {
		t.Fatal("failed save changed config")
	}
	if err := app.SetProjectLogDirectory("demo", ""); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "log_directory_required" {
		t.Fatalf("reset: %+v %v", got, err)
	}
}

func TestProjectAppLogsWordPressEnabledDisabledAndDynamic(t *testing.T) {
	app, path := projectScriptsApp(t, "")
	if err := os.MkdirAll(filepath.Join(path, "wp-content"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"debug.log", "other.log"} {
		if err := os.WriteFile(filepath.Join(path, "wp-content", name), []byte("PHP Warning: example token=private\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ debug, status string }{{"true", "available"}, {"false", "wordpress_logging_disabled"}, {"getenv('DEBUG')", "wordpress_logging_unknown"}} {
		config := "<?php define('WP_DEBUG', " + tc.debug + "); define('WP_DEBUG_LOG', true); file_put_contents('must-not-run', 'bad');"
		if err := os.WriteFile(filepath.Join(path, "wp-config.php"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := app.GetProjectAppLogs("demo")
		if err != nil || got.Status != tc.status {
			t.Fatalf("wordpress: %+v %v", got, err)
		}
		if tc.status == "available" {
			if len(got.Sources) != 1 || got.Sources[0] != "debug.log" || len(got.RawLines) != 1 || strings.Contains(got.Lines[0], "private") {
				t.Fatalf("wordpress scope: %+v", got)
			}
			if err := app.ClearProjectAppLog("demo", "wp-content", "other.log", true); err == nil {
				t.Fatal("cleared non-debug log")
			}
		} else if err := app.ClearProjectAppLog("demo", "wp-content", "debug.log", true); err == nil {
			t.Fatal("cleared disabled/unknown log")
		}
	}
	if _, err := os.Stat(filepath.Join(path, "must-not-run")); !os.IsNotExist(err) {
		t.Fatal("executed PHP")
	}
}

func TestProjectAppLogsWordPressCustomLiteralAndClear(t *testing.T) {
	app, path := projectScriptsApp(t, "")
	if err := os.MkdirAll(filepath.Join(path, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "logs", "wp.log")
	if err := os.WriteFile(file, []byte("PHP Warning\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(path, "wp-config.php")
	config := "<?php define('WP_DEBUG', true); define('WP_DEBUG_LOG', 'logs/wp.log');"
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := app.GetProjectAppLogs("demo")
	if err != nil || got.Directory != "logs" || len(got.Sources) != 1 || got.Sources[0] != "wp.log" {
		t.Fatalf("custom WordPress: %+v %v", got, err)
	}
	if err := app.ClearProjectAppLog("demo", "logs", "wp.log", true); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "available" || len(got.Lines) != 0 {
		t.Fatalf("clear WordPress: %+v %v", got, err)
	}
	config = "<?php define('WP_DEBUG', true); define('WP_DEBUG_LOG', '../outside.log');"
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "wordpress_logging_unknown" {
		t.Fatalf("unsafe WordPress location: %+v %v", got, err)
	}
}

func TestProjectAppLogsMissingEmptyAndUnreadable(t *testing.T) {
	app, path := projectScriptsApp(t, "")
	if err := os.WriteFile(filepath.Join(path, "composer.json"), []byte(`{"require":{"laravel/framework":"^12.0"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "artisan"), []byte("<?php"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "unavailable" {
		t.Fatalf("missing: %+v %v", got, err)
	}
	logs := filepath.Join(path, "storage", "logs")
	if err := os.MkdirAll(logs, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(logs, "laravel.log")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "available" || len(got.Lines) != 0 {
		t.Fatalf("empty: %+v %v", got, err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	got, err = app.GetProjectAppLogs("demo")
	if err != nil || got.Status != "unavailable" || len(got.Sources) != 0 {
		t.Fatalf("directory should not be a log source: %+v %v", got, err)
	}
}
