package quicktunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Status struct {
	State string `json:"state"`
	URL   string `json:"url"`
	Error string `json:"error"`
}

// Origin identifies a project's loopback endpoint and its local virtual host.
type Origin struct {
	URL, Host, ServerName, CAPool string
}

type session struct {
	status   Status
	cancel   context.CancelCauseFunc
	done     chan struct{}
	stopping bool
}

type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	closed   bool
	resolve  func(context.Context) (string, error)
	timeout  time.Duration
}

func New(resolve func(context.Context) (string, error)) *Manager {
	return &Manager{sessions: make(map[string]*session), resolve: resolve, timeout: 90 * time.Second}
}

func (m *Manager) Status(name string) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[name]; s != nil {
		return s.status
	}
	return Status{State: "stopped"}
}

func (m *Manager) Start(name string, origin Origin) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Status{State: "stopped"}, errors.New("tunnel manager has shut down")
	}
	if s := m.sessions[name]; s != nil && s.status.State != "error" {
		if s.stopping {
			return s.status, errors.New("tunnel is stopping")
		}
		return s.status, nil
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	s := &session{status: Status{State: "starting"}, cancel: cancel, done: make(chan struct{})}
	m.sessions[name] = s
	go func() {
		err := m.run(ctx, s, origin)
		m.mu.Lock()
		defer m.mu.Unlock()
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		if s.stopping {
			delete(m.sessions, name)
		} else {
			s.status = Status{State: "error", Error: err.Error()}
		}
		cancel(nil)
		close(s.done)
	}()
	return s.status, nil
}

func (m *Manager) Stop(name string) (Status, error) {
	m.mu.Lock()
	s := m.sessions[name]
	if s != nil {
		m.stopLocked(name, s)
	}
	m.mu.Unlock()
	if s != nil {
		<-s.done
	}
	return Status{State: "stopped"}, nil
}

func (m *Manager) Close() {
	m.stopAll(true)
}

func (m *Manager) StopAll() {
	m.stopAll(false)
}

func (m *Manager) stopLocked(name string, s *session) {
	if s.status.State == "error" {
		delete(m.sessions, name)
	}
	s.stopping = true
	s.cancel(nil)
}

func (m *Manager) stopAll(closeManager bool) {
	m.mu.Lock()
	if closeManager {
		m.closed = true
	}
	var pending []*session
	for name, s := range m.sessions {
		m.stopLocked(name, s)
		pending = append(pending, s)
	}
	m.mu.Unlock()
	for _, s := range pending {
		<-s.done
	}
}

// Do not load the user's named tunnel configuration or inherit a CLI override
// that could redirect the selected origin or supply account credentials.
func tunnelEnvironment() []string {
	var env []string
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "TUNNEL_") || strings.HasPrefix(key, "CLOUDFLARED_") || key == "NO_TLS_VERIFY" {
			continue
		}
		env = append(env, pair)
	}
	return env
}

func (o Origin) args() []string {
	args := []string{"tunnel", "--config=", "--no-autoupdate", "--metrics", "127.0.0.1:0", "--url", o.URL}
	if o.Host != "" {
		args = append(args, "--http-host-header", o.Host)
	}
	if o.ServerName != "" {
		args = append(args, "--origin-server-name", o.ServerName)
	}
	if o.CAPool != "" {
		args = append(args, "--origin-ca-pool", o.CAPool)
	}
	return args
}

// Cloudflared writes the URL as a single cell of its startup table. Only
// accept the complete hostname, never a prefix of an unrelated URL.
var publicURL = regexp.MustCompile(`\|\s*(https://[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.trycloudflare\.com)\s*\|$`)

func (m *Manager) run(ctx context.Context, s *session, origin Origin) error {
	bin, err := m.resolve(ctx)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, bin, origin.args()...)
	cmd.Env = tunnelEnvironment()
	output, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer output.Close()
	cmd.Stdout, cmd.Stderr = writer, writer
	release, err := startProcess(cmd)
	writer.Close()
	if err != nil {
		return err
	}
	defer release()
	timer := time.AfterFunc(m.timeout, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if s.status.State == "starting" {
			s.cancel(errors.New("timed out waiting for cloudflared to connect"))
		}
	})
	defer timer.Stop()

	var address, diagnostic string
	var connected bool
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if address == "" {
			if match := publicURL.FindStringSubmatch(line); match != nil {
				address = match[1]
			}
		}
		connected = connected || strings.Contains(line, "Registered tunnel connection")
		if address != "" && connected {
			m.mu.Lock()
			if ctx.Err() == nil {
				s.status = Status{State: "running", URL: address}
			}
			m.mu.Unlock()
			timer.Stop()
			diagnostic = ""
			io.Copy(io.Discard, output)
			break
		}
		if len(line) > 0 && len(line) <= 1024 && !strings.Contains(line, " INF ") {
			diagnostic = line
		}
	}
	if err := lines.Err(); err != nil {
		s.cancel(fmt.Errorf("reading cloudflared output: %w", err))
	}
	err = cmd.Wait()
	if err == nil {
		err = errors.New("cloudflared exited")
	}
	if diagnostic != "" {
		return fmt.Errorf("%w: %s", err, diagnostic)
	}
	return err
}
