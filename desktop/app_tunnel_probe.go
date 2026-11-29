package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"lara4ever/internal/i18n"
	"lara4ever/internal/quicktunnel"
)

// Probe the same virtual host, transport and trust chain as cloudflared.
// The application may require authentication or legitimately respond with an
// error on "/". Only gateway failures indicate an unavailable upstream here.
func checkTunnelOrigin(ctx context.Context, origin quicktunnel.Origin) error {
	const unavailable = "errors.projectTunnel.originUnavailable"
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, origin.URL, nil)
	if err != nil {
		return i18n.Wrapf(err, unavailable, nil)
	}
	if !net.ParseIP(req.URL.Hostname()).IsLoopback() || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return i18n.Errorf(unavailable, nil)
	}
	req.Host = origin.Host
	transport := &http.Transport{DisableKeepAlives: true}
	if req.URL.Scheme == "https" {
		cert, err := os.ReadFile(origin.CAPool)
		if err != nil {
			return i18n.Wrapf(err, unavailable, nil)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(cert) {
			return i18n.Wrapf(errors.New("invalid local CA certificate"), unavailable, nil)
		}
		transport.TLSClientConfig = &tls.Config{ServerName: origin.ServerName, RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return i18n.Wrapf(err, unavailable, nil)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return i18n.Wrapf(fmt.Errorf("upstream responded with HTTP %d", resp.StatusCode), unavailable, nil)
	}
	return nil
}
