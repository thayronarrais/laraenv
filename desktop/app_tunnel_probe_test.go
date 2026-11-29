package main

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"lara4ever/internal/quicktunnel"
)

func TestTunnelProbeChecksSelectedHostAndAllowsProjectResponses(t *testing.T) {
	for _, code := range []int{204, 302, 401, 404, 405, 500, 502, 503, 504} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodHead || r.URL.Path != "/" || r.Host != "demo.test" {
				t.Errorf("unexpected probe %s %s %s", r.Method, r.Host, r.URL)
			}
			if code == http.StatusFound {
				w.Header().Set("Location", "http://127.0.0.1:1/must-not-follow")
			}
			w.WriteHeader(code)
		}))
		err := checkTunnelOrigin(context.Background(), quicktunnel.Origin{URL: server.URL, Host: "demo.test"})
		server.Close()
		if wantFailure := code == 502 || code == 503 || code == 504; (err != nil) != wantFailure {
			t.Fatalf("HTTP %d: got %v", code, err)
		}
	}
}

func TestTunnelProbeVerifiesLocalCertificateAndSNI(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != r.Host {
			t.Errorf("SNI %q differed from virtual host %q", r.TLS.ServerName, r.Host)
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	cert := server.Certificate()
	ca := filepath.Join(t.TempDir(), "test-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	origin := quicktunnel.Origin{URL: server.URL, Host: cert.DNSNames[0], ServerName: cert.DNSNames[0], CAPool: ca}
	if err := checkTunnelOrigin(context.Background(), origin); err != nil {
		t.Fatal(err)
	}
	origin.ServerName = "wrong.test"
	if err := checkTunnelOrigin(context.Background(), origin); err == nil {
		t.Fatal("unmatched origin certificate was accepted")
	}
}

func TestTunnelProbeRejectsUnavailableOrNonLoopbackOrigins(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	origin := quicktunnel.Origin{URL: server.URL, Host: "demo.test"}
	if err := checkTunnelOrigin(context.Background(), origin); err == nil {
		t.Fatal("closed listener was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := checkTunnelOrigin(ctx, origin); !errors.Is(err, context.Canceled) {
		t.Fatalf("probe ignored cancellation: %v", err)
	}
	origin.URL = "http://example.org"
	if err := checkTunnelOrigin(context.Background(), origin); err == nil {
		t.Fatal("non-loopback origin was accepted")
	}
}
