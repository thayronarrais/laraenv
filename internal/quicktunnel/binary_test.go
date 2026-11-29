package quicktunnel

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestBinaryResolverInstallsOnceAndRepairsCache(t *testing.T) {
	t.Setenv("PATH", "")
	const payload = "cloudflared test executable"
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		io.WriteString(w, payload)
	}))
	defer server.Close()
	dir := t.TempDir()
	resolve := newBinaryResolver(dir, server.URL, fmt.Sprintf("%x", sha256.Sum256([]byte(payload))), server.Client())
	want := filepath.Join(dir, cloudflaredVersion, "cloudflared.exe")
	var workers sync.WaitGroup
	for range 6 {
		workers.Go(func() {
			if path, err := resolve(t.Context()); path != want || err != nil {
				t.Errorf("resolve = %q, %v", path, err)
			}
		})
	}
	workers.Wait()
	if requests.Load() != 1 {
		t.Fatalf("downloaded %d times", requests.Load())
	}
	if err := os.WriteFile(want, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolve(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(want)
	if err != nil || string(got) != payload || requests.Load() != 2 {
		t.Fatalf("after repair, bytes %q, requests %d, error %v", got, requests.Load(), err)
	}
}

func TestBinaryResolverRejectsUnverifiedDownload(t *testing.T) {
	t.Setenv("PATH", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "unexpected payload")
	}))
	defer server.Close()
	dir := t.TempDir()
	resolve := newBinaryResolver(dir, server.URL, cloudflaredSHA256, server.Client())
	if path, err := resolve(t.Context()); path != "" || err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("resolve = %q, %v", path, err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, cloudflaredVersion))
	if err != nil || len(entries) != 0 {
		t.Fatalf("unverified download left entries %v, error %v", entries, err)
	}
}

func TestBinaryResolverRespectsCancellationWhileWaitingOrDownloading(t *testing.T) {
	t.Setenv("PATH", "")
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	resolve := newBinaryResolver(t.TempDir(), server.URL, cloudflaredSHA256, server.Client())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := resolve(ctx)
		result <- err
	}()
	<-started
	alreadyCanceled, stop := context.WithCancel(t.Context())
	stop()
	if _, err := resolve(alreadyCanceled); !errors.Is(err, context.Canceled) {
		t.Errorf("waiting resolver returned %v", err)
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("download returned %v", err)
	}
}

func TestBinaryResolverUsesInstalledExecutableAndSkipsWorkingDirectory(t *testing.T) {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cwd, installed := t.TempDir(), t.TempDir()
	t.Chdir(cwd)
	for _, dir := range []string{cwd, installed} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", strings.Join([]string{".", cwd, installed}, string(os.PathListSeparator)))
	got, err := NewBinaryResolver(t.TempDir())(t.Context())
	if want := filepath.Join(installed, name); got != want || err != nil {
		t.Fatalf("resolve = %q, %v; want %q", got, err, want)
	}
}
