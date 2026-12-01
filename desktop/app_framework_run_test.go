package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lara4ever/internal/i18n"
	"lara4ever/internal/php"
	"lara4ever/internal/projects"
)

func TestFrameworkRunStreamsBeforeCompletionAndReportsExit(t *testing.T) {
	if os.Getenv("LARAENV_FRAMEWORK_FIXTURE") == "1" {
		fmt.Print("first output\n")
		for i := 0; i < 250; i++ {
			if _, err := os.Stat("continue"); err == nil {
				fmt.Fprint(os.Stderr, "fixture stderr: stopped")
				os.Exit(7)
			}
			time.Sleep(20 * time.Millisecond)
		}
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "-test.run=^TestFrameworkRunStreamsBeforeCompletionAndReportsExit$")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "LARAENV_FRAMEWORK_FIXTURE=1")
	var stderr string
	err = runFrameworkProcess(ctx, cmd, func(stream, text string) {
		switch stream {
		case "stdout":
			if strings.Contains(text, "first output") {
				if e := os.WriteFile(filepath.Join(cmd.Dir, "continue"), nil, 0600); e != nil {
					t.Error(e)
				}
			}
		case "stderr":
			stderr += text
		default:
			t.Errorf("unexpected stream %q", stream)
		}
	})
	var problem *i18n.Error
	if !errors.As(err, &problem) || problem.Vars["code"] != 7 || problem.Err == nil || problem.Err.Error() != stderr || !strings.Contains(stderr, "fixture stderr") {
		t.Fatalf("exit or final output missing: %+v stderr=%q", problem, stderr)
	}
}

func TestFrameworkStreamsBoundEventsAndPreserveSplitUTF8(t *testing.T) {
	s := &frameworkStream{remaining: 8, capture: true, keepTail: true}
	_, _ = s.Write([]byte("A\xe2\x82"))
	if got := s.drain(false); got != "A" {
		t.Fatalf("first flush: %q", got)
	}
	_, _ = s.Write([]byte("\xac"))
	if got := s.drain(false); got != "€" {
		t.Fatalf("second flush: %q", got)
	}
	huge := bytes.Repeat([]byte("x"), 1<<20)
	if n, err := s.Write(huge); n != len(huge) || err != nil {
		t.Fatal(n, err)
	}
	if got := s.drain(true); !strings.HasPrefix(got, "xxxx\n") || len(got) > 256 {
		t.Fatalf("unbounded output: %d bytes", len(got))
	}
	if len(s.tail) != frameworkErrorTail || s.drain(true) != "" {
		t.Fatal("unbounded diagnostic or repeated truncation marker")
	}
}

func TestFrameworkRunRegistryCancelsOnClose(t *testing.T) {
	var runs frameworkRunRegistry
	ctx, finish, err := runs.begin(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	if _, _, err = runs.begin(context.Background(), "run-1"); err == nil {
		t.Fatal("duplicate id accepted")
	}
	runs.close()
	if ctx.Err() != context.Canceled {
		t.Fatal("active command survived shutdown")
	}
	if _, _, err = runs.begin(context.Background(), "run-2"); !errors.Is(err, context.Canceled) {
		t.Fatalf("accepted command during shutdown: %v", err)
	}
}

func TestFrameworkRunConfirmsBeforeStartingDestructiveCommand(t *testing.T) {
	a, dir := projectScriptsApp(t, "")
	if e := os.WriteFile(filepath.Join(dir, "artisan"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "composer.json"), []byte(`{"require":{"laravel/framework":"*"}}`), 0600); e != nil {
		t.Fatal(e)
	}
	e := a.RunFrameworkCommand("demo", "laravel:migrate:fresh", "run-1", false)
	var problem *i18n.Error
	if !errors.As(e, &problem) || problem.Key != "errors.frameworkCommands.confirmation" {
		t.Fatalf("confirmation not enforced before launch: %v", e)
	}
}

func TestFrameworkCommandUsesManagedRuntimeAndLiteralBatchPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "project %literal% & spaces")
	vendor := filepath.Join(dir, "vendor", "bin")
	if e := os.MkdirAll(vendor, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(vendor, "wp.bat"), []byte("@echo off\r\necho args=%*\r\necho cwd=%CD:~0,3%\r\n"), 0600); e != nil {
		t.Fatal(e)
	}
	a := &App{php: php.NewManager(filepath.Join(t.TempDir(), "php"))}
	p := projects.Project{Name: "demo", Path: dir}
	p.PhpRuntime.Version = "8.3"
	p.NodeRuntime.Status = "unmanaged"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd, e := a.frameworkProcess(ctx, p, FrameworkCommand{ID: "laravel:optimize:clear", Command: "php artisan optimize:clear"})
	if e != nil {
		t.Fatal(e)
	}
	if cmd.Path != filepath.Join(a.php.VersionDir("8.3"), "php.exe") || cmd.Dir != dir || strings.Join(cmd.Args[1:], " ") != "artisan optimize:clear" {
		t.Fatal(cmd.Path, cmd.Dir, cmd.Args)
	}
	selectedPath := false
	for _, kv := range cmd.Env {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			selectedPath = strings.HasPrefix(kv[5:], a.php.VersionDir("8.3")+string(os.PathListSeparator))
		}
	}
	if !selectedPath {
		t.Fatal("managed PHP missing from PATH")
	}
	cmd, e = a.frameworkProcess(ctx, p, FrameworkCommand{ID: "wp:cache:flush", Command: "wp cache flush"})
	if e != nil {
		t.Fatal(e)
	}
	var output string
	e = runFrameworkProcess(ctx, cmd, func(stream, text string) { output += text })
	if e != nil || !strings.Contains(output, "args=cache flush") {
		t.Fatalf("batch shim: %q, %v", output, e)
	}
	cmd, e = a.frameworkProcess(ctx, p, FrameworkCommand{Custom: true, Command: `(echo one) && (echo two)`})
	if e != nil {
		t.Fatal(e)
	}
	if e = runFrameworkProcess(ctx, cmd, nil); e != nil {
		t.Fatalf("custom command: %v", e)
	}
}
