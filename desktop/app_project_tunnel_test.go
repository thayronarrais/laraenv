package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"lara4ever/internal/netports"
	"lara4ever/internal/paths"
	"lara4ever/internal/projects"
	"lara4ever/internal/quicktunnel"
	"lara4ever/internal/vhost"
)

func TestProjectTunnelTargetsCanonicalLoopbackVhost(t *testing.T) {
	for _, tc := range []struct {
		url, address string
		ssl          bool
	}{
		{"http://demo_site.local", "http://127.0.0.1:80", false},
		{"https://demo_site.local", "https://127.0.0.1:443", true},
	} {
		origin, err := projectTunnelOrigin(projects.Project{URL: tc.url, SSL: tc.ssl, ProxyPort: 3000})
		if err != nil || origin.URL != tc.address || origin.Host != "demo_site.local" {
			t.Fatalf("origin for %s = %+v, %v", tc.url, origin, err)
		}
		if tc.ssl && (origin.ServerName != origin.Host || origin.CAPool != vhost.LocalCACertPath(paths.NginxCerts())) {
			t.Fatalf("incorrect TLS configuration: %+v", origin)
		}
		if !tc.ssl && (origin.ServerName != "" || origin.CAPool != "") {
			t.Fatalf("unexpected TLS configuration: %+v", origin)
		}
	}
	for _, url := range []string{"file:///demo.test", "http://demo.test:8080", "http://demo.test/path", "http://example@demo.test", "http://demo .test", "http://demo#.test"} {
		if _, err := projectTunnelOrigin(projects.Project{URL: url}); err == nil {
			t.Errorf("invalid virtual host accepted: %s", url)
		}
	}
}

func TestProjectTunnelRequiresAvailableRegisteredProject(t *testing.T) {
	app, _ := projectScriptsApp(t, "")
	app.tunnels = quicktunnel.New(func(context.Context) (string, error) {
		t.Error("resolver invoked without a shareable project")
		return "", context.Canceled
	})
	t.Cleanup(app.tunnels.Close)
	for _, name := range []string{"../demo", "missing", "demo"} {
		if _, err := app.StartProjectTunnel(name); err == nil {
			t.Errorf("started tunnel for %q without a running project", name)
		}
	}
	if err := app.cfg.SetProjectPaused("demo", true); err != nil {
		t.Fatal(err)
	}
	if _, err := app.StartProjectTunnel("demo"); err == nil {
		t.Fatal("started tunnel for paused project")
	}
	if status := app.GetProjectTunnel("demo"); status.State != "stopped" {
		t.Fatalf("unexpected status %+v", status)
	}
}

func TestProjectTunnelChecksTheLocalListenerOwner(t *testing.T) {
	owners := map[int]string{1: "caddy", 2: "nginx"}
	listeners := []netports.Listener{{PID: 1, Addr: "::", Port: 80}, {PID: 2, Addr: "192.0.2.1", Port: 80}}
	if got := tunnelWebServer(listeners, owners, 80); got != "caddy" {
		t.Fatalf("dual-stack owner = %q", got)
	}
	listeners = append(listeners, netports.Listener{PID: 3, Addr: "127.0.0.1", Port: 80})
	if got := tunnelWebServer(listeners, owners, 80); got != "" {
		t.Fatalf("unmanaged loopback listener accepted as %q", got)
	}
}

func TestProjectTunnelChecksExplicitSiteName(t *testing.T) {
	for _, tc := range []struct{ server, config string }{
		{"caddy", "http://demo.test {\n reverse_proxy ignored.test {\n }\n}"},
		{"apache", "<VirtualHost *:80>\n ServerName DEMO.test\n # ServerAlias ignored.test\n</VirtualHost>"},
		{"nginx", "server {\n server_name alias.test demo.test; # ignored.test\n root /ignored.test;\n}"},
	} {
		path := filepath.Join(t.TempDir(), "site.conf")
		if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
			t.Fatal(err)
		}
		if !tunnelVhostDeclares(path, tc.server, "demo.test") || tunnelVhostDeclares(path, tc.server, "ignored.test") {
			t.Fatalf("wrong site selected from %s config", tc.server)
		}
	}
}
