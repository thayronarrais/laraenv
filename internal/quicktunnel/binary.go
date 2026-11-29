package quicktunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Cloudflare publishes the executable and its SHA-256 at
// https://github.com/cloudflare/cloudflared/releases/tag/2026.11.2.
const (
	cloudflaredVersion = "2026.11.2"
	cloudflaredURL     = "https://github.com/cloudflare/cloudflared/releases/download/" + cloudflaredVersion + "/cloudflared-windows-amd64.exe"
	cloudflaredSHA256  = "555b46c85582461d189cac30d14ad05480d612613801be9f110b8ce08c5b2113"
	maxBinarySize      = 100 << 20
)

// NewBinaryResolver returns a reusable resolver for a private tool directory
// such as <LaraEnv>/bin/cloudflared. It only downloads on first use. Other
// builds can still use cloudflared from the user's PATH.
func NewBinaryResolver(dir string) func(context.Context) (string, error) {
	url := ""
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		url = cloudflaredURL
	}
	return newBinaryResolver(dir, url, cloudflaredSHA256, &http.Client{Timeout: 3 * time.Minute})
}

func newBinaryResolver(dir, sourceURL, digest string, client *http.Client) func(context.Context) (string, error) {
	gate := make(chan struct{}, 1)
	path := filepath.Join(dir, cloudflaredVersion, "cloudflared.exe")
	return func(ctx context.Context) (string, error) {
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		case <-ctx.Done():
			return "", ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if sourceURL != "" && filepath.IsAbs(dir) && verifiedBinary(path, digest) {
			return path, nil
		}
		if installed := cloudflaredOnPath(); installed != "" {
			return installed, nil
		}
		if sourceURL == "" {
			return "", errors.New("install cloudflared on PATH for this platform")
		}
		if !filepath.IsAbs(dir) {
			return "", errors.New("cloudflared installation directory must be absolute")
		}
		if err := downloadBinary(ctx, client, sourceURL, path, digest); err != nil {
			return "", fmt.Errorf("install cloudflared: %w", err)
		}
		return path, nil
	}
}

// Windows also searches the current working directory before PATH. Only
// consider explicit, absolute installation directories and native binaries.
func cloudflaredOnPath() string {
	name := "cloudflared"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cwd, _ := os.Stat(".")
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		info, err := os.Stat(dir)
		if err != nil || os.SameFile(info, cwd) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return path
		}
	}
	return ""
}

func verifiedBinary(path, digest string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBinarySize {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sum := sha256.New()
	_, err = io.Copy(sum, io.LimitReader(f, maxBinarySize+1))
	return err == nil && hex.EncodeToString(sum.Sum(nil)) == digest
}

func downloadBinary(ctx context.Context, client *http.Client, sourceURL, path, digest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".download-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(resp.Body, maxBinarySize+1))
	if err != nil {
		return err
	}
	if n > maxBinarySize || hex.EncodeToString(sum.Sum(nil)) != digest {
		return errors.New("download does not match the published cloudflared SHA-256")
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		// A second LaraEnv process can finish first and already be running
		// the executable, which prevents replacing it on Windows.
		if !verifiedBinary(path, digest) {
			return err
		}
	}
	return nil
}
