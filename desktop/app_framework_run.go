package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
	"lara4ever/internal/i18n"
	"lara4ever/internal/paths"
	"lara4ever/internal/processtree"
	"lara4ever/internal/projects"
)

type frameworkRunRegistry struct {
	mu     sync.Mutex
	active map[string]context.CancelFunc
	closed bool
}

func (r *frameworkRunRegistry) begin(parent context.Context, id string) (context.Context, func(), error) {
	if strings.TrimSpace(id) == "" || len(id) > 128 {
		return nil, nil, i18n.Errorf("errors.frameworkCommands.invalidRun", nil)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, nil, context.Canceled
	}
	if r.active[id] != nil || len(r.active) >= 8 {
		return nil, nil, i18n.Errorf("errors.frameworkCommands.busy", nil)
	}
	if r.active == nil {
		r.active = make(map[string]context.CancelFunc)
	}
	ctx, cancel := context.WithTimeout(parent, time.Hour)
	r.active[id] = cancel
	return ctx, func() {
		cancel()
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.active, id)
	}, nil
}

func (r *frameworkRunRegistry) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	for _, cancel := range r.active {
		cancel()
	}
}

type frameworkCommandOutput struct {
	RunID  string `json:"runID"`
	Text   string `json:"text"`
	Stream string `json:"stream"`
}

func (a *App) RunFrameworkCommand(project, id, runID string, confirmed bool) error {
	ctx, done, err := a.frameworkRuns.begin(a.appContext(), runID)
	if err != nil {
		return err
	}
	defer done()
	p, err := a.mcpProject(project)
	if err != nil {
		return err
	}
	command, err := a.resolveFrameworkCommandForProject(p, id)
	if err != nil {
		return err
	}
	if command.Destructive && !confirmed {
		return i18n.Errorf("errors.frameworkCommands.confirmation", nil)
	}
	if command.Mode == "terminal" {
		return i18n.Errorf("errors.frameworkCommands.terminalMode", nil)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if id == "node:dev" {
		_, err := a.StartDevServer(p.Name)
		return err
	}
	cmd, err := a.frameworkProcess(ctx, p, command)
	if err != nil {
		return err
	}
	var emit func(string, string)
	if command.Mode != "silent" && a.ctx != nil {
		emit = func(stream, text string) {
			wruntime.EventsEmit(a.ctx, "project:framework-command-output", frameworkCommandOutput{RunID: runID, Stream: stream, Text: text})
		}
	}
	return runFrameworkProcess(ctx, cmd, emit)
}

func (a *App) frameworkProcess(ctx context.Context, project projects.Project, command FrameworkCommand) (*exec.Cmd, error) {
	phpDir, nodeDir := "", ""
	if project.PhpRuntime.Version != "" {
		phpDir = a.php.VersionDir(project.PhpRuntime.Version)
	}
	if project.NodeRuntime.Version != "" {
		nodeDir = a.nodejs.VersionDir(project.NodeRuntime.Version)
	}
	var dirs []string
	if phpDir != "" {
		dirs = append(dirs, phpDir)
	}
	if nodeDir != "" {
		dirs = append(dirs, nodeDir)
	}
	env, err := a.localProjectTLSEnvironment(project.Name, project.Path, mcpEnvironment(append(dirs, paths.ComposerRoot())))
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	if command.Custom {
		if err := runtimeRequirementError(project.Name, "PHP", project.PhpRuntime); err != nil {
			return nil, err
		}
		if err := runtimeRequirementError(project.Name, "Node", project.NodeRuntime); err != nil {
			return nil, err
		}
		cmd, err = frameworkShell(ctx, command.Command)
	} else {
		words := strings.Fields(command.Command) // Only the curated catalogue emits built-in arguments.
		if len(words) < 2 {
			return nil, i18n.Errorf("errors.frameworkCommands.unavailable", nil)
		}
		var bin string
		args := words[1:]
		switch {
		case strings.HasPrefix(command.ID, "laravel:"):
			if err := runtimeRequirementError(project.Name, "PHP", project.PhpRuntime); err != nil {
				return nil, err
			}
			if phpDir == "" {
				return nil, i18n.Errorf("errors.projects.noPhpAvailable", nil)
			}
			bin = filepath.Join(phpDir, "php.exe")
		case strings.HasPrefix(command.ID, "wp:"):
			if err := runtimeRequirementError(project.Name, "PHP", project.PhpRuntime); err != nil {
				return nil, err
			}
			bin = frameworkWPExecutable(project.Path)
			if bin == "" {
				return nil, i18n.Errorf("errors.frameworkCommands.unavailable", nil)
			}
		case command.ID == "node:build":
			if err := runtimeRequirementError(project.Name, "Node", project.NodeRuntime); err != nil {
				return nil, err
			}
			bin, err = projects.ResolvePackageManagerPublic(words[0], nodeDir)
			if err != nil {
				return nil, err
			}
		default:
			return nil, i18n.Errorf("errors.frameworkCommands.unavailable", nil)
		}
		// Windows command shims are batch files. Expand the absolute path from an
		// environment variable once so spaces, percent signs and ampersands in
		// the installation path stay literal; only fixed catalogue arguments follow.
		switch strings.ToLower(filepath.Ext(bin)) {
		case ".bat", ".cmd":
			env = append(env, "LARAENV_FRAMEWORK_TOOL="+bin)
			cmd, err = frameworkShell(ctx, `"%LARAENV_FRAMEWORK_TOOL%" `+strings.Join(args, " "))
		default:
			cmd = exec.CommandContext(ctx, bin, args...)
		}
	}
	if err != nil {
		return nil, err
	}
	cmd.Dir, cmd.Env = project.Path, env
	return cmd, nil
}

func frameworkShell(ctx context.Context, line string) (*exec.Cmd, error) {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(systemDir, "cmd.exe")
	cmd := exec.CommandContext(ctx, bin)
	// cmd.exe parses the tail after /c according to its own quoting rules.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(bin) + ` /d /v:off /s /c "` + line + `"`}
	return cmd, nil
}

const frameworkStreamLimit = 256 << 10
const frameworkErrorTail = 2048

type frameworkStream struct {
	mu        sync.Mutex
	pending   []byte
	tail      []byte
	remaining int
	truncated bool
	keepTail  bool
	capture   bool
}

func (s *frameworkStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keepTail {
		if len(p) >= frameworkErrorTail {
			s.tail = append(s.tail[:0], p[len(p)-frameworkErrorTail:]...)
		} else {
			discard := max(0, len(s.tail)+len(p)-frameworkErrorTail)
			s.tail = append(s.tail[:copy(s.tail, s.tail[discard:])], p...)
		}
	}
	if s.capture {
		n := min(len(p), s.remaining)
		s.pending = append(s.pending, p[:n]...)
		s.remaining -= n
		if n < len(p) {
			s.truncated = true
			s.capture = false
		}
	}
	return len(p), nil
}

func (s *frameworkStream) drain(final bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.pending)
	// A pipe read may split a UTF-8 character. Retain the partial character
	// for the next flush while more bytes can still arrive.
	if n > 0 && !final && s.capture {
		start := n - 1
		for start > 0 && n-start < utf8.UTFMax && !utf8.RuneStart(s.pending[start]) {
			start--
		}
		if !utf8.FullRune(s.pending[start:]) {
			n = start
		}
	}
	out := string(bytes.ToValidUTF8(s.pending[:n], []byte("\uFFFD")))
	s.pending = s.pending[:copy(s.pending, s.pending[n:])]
	if s.truncated {
		out += "\n" + i18n.T("git.outputTruncated", nil) + "\n"
		s.truncated = false
	}
	return out
}

func runFrameworkProcess(ctx context.Context, cmd *exec.Cmd, emit func(string, string)) error {
	stdout := &frameworkStream{remaining: frameworkStreamLimit, capture: emit != nil}
	stderr := &frameworkStream{remaining: frameworkStreamLimit, capture: emit != nil, keepTail: true}
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second
	if emit != nil {
		cmd.Stdout = stdout
		finished, flushed := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(flushed)
			timer := time.NewTicker(50 * time.Millisecond)
			defer timer.Stop()
			for {
				final := false
				select {
				case <-timer.C:
				case <-finished:
					final = true
				}
				if text := stdout.drain(final); text != "" {
					emit("stdout", text)
				}
				if text := stderr.drain(final); text != "" {
					emit("stderr", text)
				}
				if final {
					return
				}
			}
		}()
		defer func() { close(finished); <-flushed }()
	} else {
		cmd.Stdout = nil // os/exec connects the child directly to the null device.
	}
	err := processtree.Run(cmd)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	vars := map[string]any{"code": exit.ExitCode()}
	if detail := strings.TrimSpace(strings.ToValidUTF8(string(stderr.tail), "�")); detail != "" {
		return i18n.Wrapf(errors.New(detail), "errors.frameworkCommands.exit", vars)
	}
	return i18n.Errorf("errors.frameworkCommands.exit", vars)
}
