package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"lara4ever/internal/netports"
	"lara4ever/internal/projectroutes"
	"lara4ever/internal/projects"
	"lara4ever/internal/services"
)

func TestDashboardHealthOnlyChecksServingPoolsAndExpectedRoutes(t *testing.T) {
	app, dir, phpDir, _ := doctorAppFixture(t)
	app.services = services.NewManager(app.cfg)
	available := []projects.RuntimeCandidate{{Version: "8.3", FullVersion: "8.3.30"}}
	if c := app.dashboardPoolHealth("8.3", true, available); c.State != "problem" || c.Action != "openDownloads" || c.Target != "8.3.30" {
		t.Fatalf("missing pool executable: %+v", c)
	}
	if err := os.WriteFile(filepath.Join(phpDir, "php-cgi.exe"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	routes, err := projectroutes.NewStore(filepath.Join(t.TempDir(), "routes.json"))
	if err != nil {
		t.Fatal(err)
	}
	preview := t.TempDir()
	if err := routes.ReplaceProject("demo", []projectroutes.Route{
		{ID: "main", ProjectName: "demo", Hostname: "demo.test", Canonical: true, TargetPath: dir, TargetKind: projectroutes.TargetMainCheckout},
		{ID: "preview", ProjectName: "demo", Hostname: "preview.demo.test", TargetPath: preview, TargetKind: projectroutes.TargetWorktree},
	}); err != nil {
		t.Fatal(err)
	}
	app.routes = projectroutes.NewManager(routes, app.resolveRouteProject, nil, nil)
	if err := app.hosts.Restore([]byte("::1 demo.test\n")); err != nil {
		t.Fatal(err)
	}
	get := func(webRunning bool) (DashboardHealth, map[string]DashboardHealthComponent) {
		h := DashboardHealth{State: "healthy"}
		app.dashboardProjectHealth(&h, webRunning)
		components := map[string]DashboardHealthComponent{}
		for _, c := range h.Components {
			components[c.ID] = c
		}
		return h, components
	}
	h, comps := get(true)
	if pool := comps["php:8.3"]; pool.State != "problem" || pool.Action != "startService" || pool.Target != "php-fpm:8.3" {
		t.Fatalf("unexpected pool: %+v", pool)
	}
	if host := comps["hosts:demo"]; h.State != "problem" || host.Action != "repairHosts" || host.Target != "demo" || host.Detail != "preview.demo.test" {
		t.Fatalf("missing preview: %+v", h)
	}
	if err := app.hosts.Restore([]byte("::1 demo.test\n192.0.2.1 preview.demo.test # user\n")); err != nil {
		t.Fatal(err)
	}
	_, comps = get(false)
	if comps["hosts:demo"].Action != "" || comps["php:8.3"].State != "attention" {
		t.Fatalf("user-owned conflict and intentionally stopped stack: %+v", comps)
	}
	if err := app.cfg.SetProjectProxyPort("demo", 5173); err != nil {
		t.Fatal(err)
	}
	_, comps = get(true)
	if comps["php"].State != "healthy" || len(comps) != 2 {
		t.Fatalf("proxied main app and static preview should need no PHP: %+v", comps)
	}
	if err := app.cfg.SetProjectPaused("demo", true); err != nil {
		t.Fatal(err)
	}
	h, comps = get(true)
	if h.State != "healthy" || comps["hosts"].State != "healthy" {
		t.Fatalf("paused project should need neither a managed host nor a pool: %+v", h)
	}
}

func TestDashboardWebHealthUsesEnabledInstalledServer(t *testing.T) {
	app, _, phpDir, _ := doctorAppFixture(t)
	app.services = services.NewManager(app.cfg)
	if err := app.cfg.SetServiceEnabled("nginx", false); err != nil {
		t.Fatal(err)
	}
	if err := app.cfg.SetServiceEnabled("caddy", true); err != nil {
		t.Fatal(err)
	}
	app.services.RegisterDef(services.Definition{Name: "caddy", Path: filepath.Join(phpDir, "php.exe")})
	c := app.dashboardWebHealth()
	if c.State != "attention" || c.Action != "startService" || c.Target != "caddy" {
		t.Fatalf("incorrect server action: %+v", c)
	}
	if err := app.cfg.SetServiceEnabled("caddy", false); err != nil {
		t.Fatal(err)
	}
	if c := app.dashboardWebHealth(); c.Action != "openDownloads" {
		t.Fatalf("no enabled server: %+v", c)
	}
}

func TestDashboardPortHealthDeduplicatesAndExcludesManagedProcesses(t *testing.T) {
	listeners := []netports.Listener{
		{Port: 80, PID: 50}, {Port: 443, PID: 50}, {Port: 8080, PID: 60},
	}
	owners := map[int]string{50: "caddy"}
	if c := dashboardPortHealth(listeners, owners, nil); c.State != "healthy" {
		t.Fatalf("managed web server reported as foreign: %+v", c)
	}
	listeners = append(listeners, netports.Listener{Port: 80, PID: 60}, netports.Listener{Port: 80, PID: 60})
	if c := dashboardPortHealth(listeners, owners, nil); c.State != "problem" || c.Detail != "80 (PID 60)" {
		t.Fatalf("unexpected conflicting listeners: %+v", c)
	}
	if c := dashboardPortHealth(nil, nil, errors.New("unavailable")); c.State != "attention" {
		t.Fatalf("failure reported as free ports: %+v", c)
	}
}
