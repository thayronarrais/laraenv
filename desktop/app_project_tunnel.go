package main

import (
	"bufio"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"

	"lara4ever/internal/i18n"
	"lara4ever/internal/netports"
	"lara4ever/internal/paths"
	"lara4ever/internal/projects"
	"lara4ever/internal/quicktunnel"
	"lara4ever/internal/vhost"
)

// Match a host produced by the project scanner, including underscores in
// existing project directories. Never interpret a directory name as a URL.
var tunnelHostname = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)+$`)

func (a *App) GetProjectTunnel(name string) quicktunnel.Status {
	if a.tunnels == nil {
		return quicktunnel.Status{State: "stopped"}
	}
	return a.tunnels.Status(name)
}

func (a *App) StartProjectTunnel(name string) (quicktunnel.Status, error) {
	if a.tunnels == nil || a.projects == nil || a.commandBar || a.detached {
		return quicktunnel.Status{}, errors.New("project tunnels are available in the main LaraEnv window")
	}
	// Register the tunnel before a concurrent pause, removal, or change of
	// domain can retire this route. Registration never waits for the download.
	a.projectRuntimeMu.Lock()
	defer a.projectRuntimeMu.Unlock()
	project, err := a.mcpProject(name)
	if err != nil {
		return quicktunnel.Status{}, err
	}
	if project.Paused {
		return quicktunnel.Status{}, i18n.Errorf("errors.projectTunnel.paused", nil)
	}
	origin, err := projectTunnelOrigin(project)
	if err != nil {
		return quicktunnel.Status{}, err
	}
	// A different application on port 80/443, or a missing site config
	// falling back to the web server's default site, is not this project.
	if a.services == nil || !a.anyWebServerRunning() {
		return quicktunnel.Status{}, i18n.Errorf("errors.projectTunnel.originUnavailable", nil)
	}
	listeners, err := netports.Listeners()
	if err != nil {
		return quicktunnel.Status{}, err
	}
	port := 80
	if project.SSL {
		port = 443
	}
	server := tunnelWebServer(listeners, a.managedWebServerProcesses(), port)
	site, err := a.vhostFileFor(name, server)
	if err != nil || !tunnelVhostDeclares(site, server, origin.Host) {
		return quicktunnel.Status{}, i18n.Errorf("errors.projectTunnel.originUnavailable", nil)
	}
	if err := checkTunnelOrigin(a.appContext(), origin); err != nil {
		return quicktunnel.Status{}, err
	}
	return a.tunnels.Start(name, origin)
}

// The connector dials IPv4 loopback. A dual-stack wildcard can also accept
// that connection on Windows when there is no dedicated IPv4 listener.
func tunnelWebServer(listeners []netports.Listener, owners map[int]string, port int) string {
	for _, addresses := range [][]string{{"127.0.0.1", "0.0.0.0"}, {"::"}} {
		var server string
		for _, l := range listeners {
			if l.Port != port || !slices.Contains(addresses, l.Addr) {
				continue
			}
			owner := owners[int(l.PID)]
			if owner == "" || (server != "" && server != owner) {
				return ""
			}
			server = owner
		}
		if server != "" {
			return server
		}
	}
	return ""
}

// Check the explicit site name in the managed config. Users can edit the
// file manually, so the mere presence of demo.conf cannot identify demo.
func tunnelVhostDeclares(path, server, host string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	caddyDepth := 0
	for lines.Scan() {
		line, _, _ := strings.Cut(lines.Text(), "#")
		if server == "nginx" {
			line, _, _ = strings.Cut(line, ";")
		}
		fields := strings.Fields(line)
		if server == "caddy" && len(fields) > 0 {
			topLevel := caddyDepth == 0
			if fields[0] == "}" {
				caddyDepth--
			}
			if fields[len(fields)-1] == "{" {
				caddyDepth++
			}
			if !topLevel {
				continue
			}
		}
		if len(fields) < 2 {
			continue
		}
		switch server {
		case "nginx":
			if fields[0] != "server_name" {
				continue
			}
			fields = fields[1:]
		case "apache":
			if !strings.EqualFold(fields[0], "ServerName") && !strings.EqualFold(fields[0], "ServerAlias") {
				continue
			}
			fields = fields[1:]
		case "caddy":
			if fields[len(fields)-1] != "{" {
				continue
			}
			fields = fields[:len(fields)-1]
		default:
			return false
		}
		for _, token := range fields {
			token = strings.Trim(strings.TrimRight(token, ","), `"'`)
			if server == "caddy" {
				token = strings.TrimPrefix(strings.TrimPrefix(token, "https://"), "http://")
			}
			if strings.EqualFold(token, host) {
				return true
			}
		}
	}
	return false
}

func projectTunnelOrigin(project projects.Project) (quicktunnel.Origin, error) {
	scheme, address := "http://", "127.0.0.1:80"
	if project.SSL {
		scheme, address = "https://", "127.0.0.1:443"
	}
	host, ok := strings.CutPrefix(project.URL, scheme)
	if !ok || len(host) > 253 || !tunnelHostname.MatchString(host) {
		return quicktunnel.Origin{}, i18n.Errorf("errors.projectTunnel.invalidHost", nil)
	}
	origin := quicktunnel.Origin{URL: scheme + address, Host: host}
	if project.SSL {
		origin.ServerName = host
		origin.CAPool = vhost.LocalCACertPath(paths.NginxCerts())
	}
	return origin, nil
}

func (a *App) StopProjectTunnel(name string) (quicktunnel.Status, error) {
	a.projectRuntimeMu.Lock()
	defer a.projectRuntimeMu.Unlock()
	return a.stopProjectTunnelLocked(name)
}

func (a *App) stopProjectTunnelLocked(name string) (quicktunnel.Status, error) {
	if a.tunnels == nil {
		return quicktunnel.Status{State: "stopped"}, nil
	}
	return a.tunnels.Stop(name)
}

func (a *App) stopTunnelsIfWebServerStopped() {
	a.projectRuntimeMu.Lock()
	defer a.projectRuntimeMu.Unlock()
	if a.tunnels != nil && !a.anyWebServerRunning() {
		a.tunnels.StopAll()
	}
}
