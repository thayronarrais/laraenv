package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
	"lara4ever/internal/installer"
	"lara4ever/internal/netports"
	"lara4ever/internal/projects"
	"lara4ever/internal/sitedoctor"
	"lara4ever/internal/vcruntime"
)

type DashboardHealthComponent struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
}

type DashboardHealth struct {
	State      string                     `json:"state"`
	Components []DashboardHealthComponent `json:"components"`
}

func (h *DashboardHealth) add(c DashboardHealthComponent) {
	h.Components = append(h.Components, c)
	if c.State == "problem" || (c.State == "attention" && h.State == "healthy") {
		h.State = c.State
	}
}

// GetDashboardHealth only reads service state, route configuration and local OS
// evidence. It does not run project commands or start services to test them.
func (a *App) GetDashboardHealth() DashboardHealth {
	h := DashboardHealth{State: "healthy"}
	web := a.dashboardWebHealth()
	h.add(web)
	runtimeURL := a.dashboardProjectHealth(&h, web.State == "healthy")
	watcher := DashboardHealthComponent{ID: "watcher", State: "attention"}
	if a.watcher != nil && a.watcher.Running() {
		watcher.State = "healthy"
	}
	h.add(watcher)
	h.add(dashboardRuntimeHealth(runtimeURL))
	listeners, err := netports.Listeners()
	var owners map[int]string
	if a.services != nil {
		owners = a.managedWebServerProcesses()
	}
	h.add(dashboardPortHealth(listeners, owners, err))
	return h
}

func (a *App) dashboardWebHealth() DashboardHealthComponent {
	c := DashboardHealthComponent{ID: "web", State: "attention", Action: "openDownloads"}
	if a.services == nil {
		return c
	}
	for _, name := range []string{"nginx", "apache", "caddy"} {
		if a.services.Status(name) == "running" {
			return DashboardHealthComponent{ID: "web", State: "healthy", Detail: name}
		}
	}
	for _, def := range a.services.Active() {
		switch def.Name {
		case "nginx", "apache", "caddy":
			c.Detail = def.Name
			if mcpDiagnosticRegularFile(def.Path) {
				c.Action, c.Target = "startService", def.Name
				return c
			}
		}
	}
	return c
}

// Collect pool versions only for routes that actually serve PHP. Static and
// proxy routes, CLI-only PHP requirements, and paused sites need no pool.
func (a *App) dashboardProjectHealth(h *DashboardHealth, webRunning bool) string {
	runtimeURL := vcruntime.RedistURL
	unknown := func() string {
		h.add(DashboardHealthComponent{ID: "php", State: "attention"})
		h.add(DashboardHealthComponent{ID: "hosts", State: "attention"})
		return runtimeURL
	}
	if a.projects == nil || !mcpDiagnosticDirectory(a.projects.Root()) {
		return unknown()
	}
	list, err := a.projects.List()
	if err != nil {
		return unknown()
	}
	var mappings sitedoctor.HostMappings
	hostsOK := false
	if a.hosts != nil {
		if data, err := a.hosts.Snapshot(); err == nil {
			mappings = sitedoctor.IndexHosts(data)
			hostsOK = true
		}
	}
	inventory := installedRuntimeInventory(a.php, nil)
	pools := map[string]DashboardHealthComponent{}
	var hostIssues []DashboardHealthComponent
	for _, p := range list {
		if p.Paused {
			continue
		}
		var hosts []string
		a.visitProjectWebRoutes(p, func(_, host, path string, proxy int, _ bool) {
			hosts = append(hosts, host)
			det := projects.Detection{Kind: projects.Kind(p.Kind), DocRoot: p.DocRoot}
			if !sameWindowsPath(path, p.Path) {
				det = projects.Detect(path)
			}
			if !usesProjectPHPPool(det, proxy) {
				return
			}
			r := projects.ResolvePHP(path, p.PhpVersion, inventory.DefaultPHP, inventory.PHP, inventory.AvailablePHP)
			if r.Version == "" {
				detail := p.Name
				if r.Constraint != "" {
					detail += " · " + r.Constraint
				}
				id := "php:project:" + host
				pools[id] = DashboardHealthComponent{ID: id, State: "problem", Detail: detail, Action: "openDownloads", Target: r.InstallVersion}
				return
			}
			if url := installer.RedistURLForPHPSeries(r.Version); url != "" {
				runtimeURL = url
			}
			id := "php:" + r.Version
			if _, seen := pools[id]; !seen {
				pools[id] = a.dashboardPoolHealth(r.Version, webRunning, inventory.AvailablePHP)
			}
		})
		if hostsOK {
			if missing, repairable := mappings.Missing(hosts); len(missing) > 0 {
				c := DashboardHealthComponent{ID: "hosts:" + p.Name, State: "problem", Detail: strings.Join(missing, ", ")}
				if repairable {
					c.Action, c.Target = "repairHosts", p.Name
				}
				hostIssues = append(hostIssues, c)
			}
		}
	}
	var ids []string
	for id := range pools {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		h.add(pools[id])
	}
	if len(pools) == 0 {
		h.add(DashboardHealthComponent{ID: "php", State: "healthy"})
	}
	switch {
	case !hostsOK:
		h.add(DashboardHealthComponent{ID: "hosts", State: "attention"})
	case len(hostIssues) == 0:
		h.add(DashboardHealthComponent{ID: "hosts", State: "healthy"})
	default:
		for _, issue := range hostIssues {
			h.add(issue)
		}
	}
	return runtimeURL
}

func (a *App) dashboardPoolHealth(version string, webRunning bool, available []projects.RuntimeCandidate) DashboardHealthComponent {
	name := "php-fpm:" + version
	c := DashboardHealthComponent{ID: "php:" + version, State: "healthy", Detail: version}
	if a.services != nil && a.services.Status(name) == "running" {
		return c
	}
	c.State = "attention"
	if webRunning {
		c.State = "problem"
	}
	if a.php != nil && a.services != nil && mcpDiagnosticRegularFile(a.php.CgiBinary(version)) {
		c.Action, c.Target = "startService", name
	} else {
		c.State, c.Action = "problem", "openDownloads"
		for _, candidate := range available {
			if candidate.Version == version {
				c.Target = candidate.FullVersion
				break
			}
		}
	}
	return c
}

func dashboardRuntimeHealth(url string) DashboardHealthComponent {
	c := DashboardHealthComponent{ID: "vcRuntime", State: "attention"}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\VisualStudio\14.0\VC\Runtimes\x64`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	var installed uint64
	if err == nil {
		defer key.Close()
		installed, _, err = key.GetIntegerValue("Installed")
	}
	switch {
	case err == nil && installed != 0:
		c.State = "healthy"
	case err == nil || errors.Is(err, os.ErrNotExist):
		c.State, c.Action, c.Target = "problem", "installRuntime", url
	}
	return c
}

func dashboardPortHealth(listeners []netports.Listener, managed map[int]string, err error) DashboardHealthComponent {
	c := DashboardHealthComponent{ID: "ports", State: "healthy"}
	if err != nil {
		c.State = "attention"
		return c
	}
	conflicts := map[string]bool{}
	for _, l := range listeners {
		if (l.Port == 80 || l.Port == 443) && managed[int(l.PID)] == "" {
			conflicts[fmt.Sprintf("%d (PID %d)", l.Port, l.PID)] = true
		}
	}
	if len(conflicts) > 0 {
		var entries []string
		for entry := range conflicts {
			entries = append(entries, entry)
		}
		sort.Strings(entries)
		c.State, c.Detail = "problem", strings.Join(entries, ", ")
	}
	return c
}
