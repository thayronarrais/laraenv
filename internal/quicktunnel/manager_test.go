package quicktunnel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const exampleURL = "https://four-random-words-here.trycloudflare.com"

// Act as the cloudflared subprocess. The parent controls registration and
// unexpected exit through local files, with no dependency on Cloudflare.
func TestMain(m *testing.M) {
	dir := os.Getenv("LARAENV_TUNNEL_TEST_DIR")
	if dir == "" || len(os.Args) < 2 || os.Args[1] != "tunnel" {
		os.Exit(m.Run())
	}
	fmt.Fprintln(os.Stderr, "2026-11-28T12:00:00Z INF |  "+exampleURL+"          |")
	if err := os.WriteFile(filepath.Join(dir, "offered"), []byte("1"), 0600); err != nil {
		os.Exit(2)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "register")); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	fmt.Fprintln(os.Stdout, "2026-11-28T12:00:00Z INF Registered tunnel connection connIndex=0")
	for {
		if _, err := os.Stat(filepath.Join(dir, "exit")); err == nil {
			os.Exit(1)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func awaitCondition(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func fixture(t *testing.T) (*Manager, string, *atomic.Int32) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LARAENV_TUNNEL_TEST_DIR", dir)
	calls := new(atomic.Int32)
	m := New(func(context.Context) (string, error) {
		calls.Add(1)
		return os.Executable()
	})
	t.Cleanup(m.Close)
	return m, dir, calls
}

func mark(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPublicLinkWaitsForRegistrationAndIsClearedOnExit(t *testing.T) {
	m, dir, calls := fixture(t)
	for range 4 {
		if status, err := m.Start("demo", Origin{URL: "http://127.0.0.1"}); err != nil || status != (Status{State: "starting"}) {
			t.Fatalf("start: %+v, %v", status, err)
		}
	}
	awaitCondition(t, "URL in subprocess output", func() bool {
		_, err := os.Stat(filepath.Join(dir, "offered"))
		return err == nil
	})
	if calls.Load() != 1 || m.Status("demo") != (Status{State: "starting"}) {
		t.Fatalf("before registration: calls=%d status=%+v", calls.Load(), m.Status("demo"))
	}
	mark(t, dir, "register")
	awaitCondition(t, "registered tunnel", func() bool { return m.Status("demo") == (Status{State: "running", URL: exampleURL}) })
	mark(t, dir, "exit")
	awaitCondition(t, "unexpected exit", func() bool { return m.Status("demo").State == "error" })
	if status := m.Status("demo"); status.URL != "" || status.Error == "" {
		t.Fatalf("after exit: %+v", status)
	}
}

func TestFailedStartCanRetryAndStopAllAllowsNewTunnels(t *testing.T) {
	m, dir, _ := fixture(t)
	m.timeout = 150 * time.Millisecond
	m.Start("demo", Origin{})
	awaitCondition(t, "startup timeout", func() bool { return strings.Contains(m.Status("demo").Error, "timed out") })
	mark(t, dir, "register")
	m.timeout = 8 * time.Second
	m.Start("demo", Origin{})
	m.Start("other", Origin{})
	awaitCondition(t, "both tunnels", func() bool { return m.Status("demo").State == "running" && m.Status("other").State == "running" })
	m.StopAll()
	if m.Status("demo").State != "stopped" || m.Status("other").State != "stopped" {
		t.Fatal("StopAll retained active tunnels")
	}
	m.Start("demo", Origin{})
	awaitCondition(t, "restarted tunnel", func() bool { return m.Status("demo").State == "running" })
	m.Close()
	if status, err := m.Start("new", Origin{}); err == nil || status.State != "stopped" {
		t.Fatalf("start after Close: %+v, %v", status, err)
	}
}

func TestStopDuringBinaryDownload(t *testing.T) {
	entered := make(chan struct{})
	m := New(func(ctx context.Context) (string, error) {
		close(entered)
		<-ctx.Done()
		return "", ctx.Err()
	})
	t.Cleanup(m.Close)
	m.Start("demo", Origin{})
	<-entered
	if status, err := m.Stop("demo"); err != nil || status != (Status{State: "stopped"}) || m.Status("demo") != status {
		t.Fatalf("stop: %+v, %v; current: %+v", status, err, m.Status("demo"))
	}
}

func TestCheckQuickTunnelURLAndIsolateOriginConfiguration(t *testing.T) {
	for _, spoof := range []string{
		"http://demo.trycloudflare.com", exampleURL + ".example.org", exampleURL + "@example.org",
		exampleURL + "/page", "https://deep.label.trycloudflare.com", "https://-bad.trycloudflare.com",
	} {
		if publicURL.MatchString("INF |  " + spoof + "  |") {
			t.Fatalf("accepted %q", spoof)
		}
	}
	t.Setenv("TUNNEL_NAME", "existing-tunnel")
	t.Setenv("TUNNEL_TOKEN", "test-token")
	t.Setenv("NO_TLS_VERIFY", "true")
	for _, pair := range tunnelEnvironment() {
		if pair == "TUNNEL_NAME=existing-tunnel" || pair == "TUNNEL_TOKEN=test-token" || pair == "NO_TLS_VERIFY=true" {
			t.Fatalf("inherited tunnel override %s", pair)
		}
	}
	origin := Origin{URL: "https://127.0.0.1:443", Host: "project.test", ServerName: "project.test", CAPool: "public CA.crt"}
	want := []string{"tunnel", "--config=", "--no-autoupdate", "--metrics", "127.0.0.1:0", "--url", origin.URL, "--http-host-header", origin.Host, "--origin-server-name", origin.ServerName, "--origin-ca-pool", origin.CAPool}
	if args := origin.args(); !slices.Equal(args, want) {
		t.Fatalf("unexpected cloudflared arguments: %v", args)
	}
}
