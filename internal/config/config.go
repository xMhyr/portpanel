// Package config reads and writes the panel's own network settings.
package config

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"

	"portpanel/internal/db"
	"portpanel/internal/hostcompat"
)

const (
	KeyListen   = "panel_listen"
	KeyPort     = "panel_port"
	KeyBasePath = "panel_base_path"
	KeyTLSCert  = "panel_tls_cert"
	KeyTLSKey   = "panel_tls_key"

	DefaultPort = 2087
)

// Panel holds how the web panel is served. HTTPS is optional: it is used
// only when both a certificate and a key are configured.
type Panel struct {
	Listen   string `json:"listen"` // "" = all addresses
	Port     int    `json:"port"`
	BasePath string `json:"base_path"` // always "/x/" form
	TLSCert  string `json:"tls_cert"`
	TLSKey   string `json:"tls_key"`
}

// TLS reports whether HTTPS is enabled.
func (p Panel) TLS() bool { return p.TLSCert != "" && p.TLSKey != "" }

// Addr is the listen address.
func (p Panel) Addr() string {
	if p.Listen == "" {
		return fmt.Sprintf(":%d", p.Port)
	}
	a, err := netip.ParseAddr(p.Listen)
	if err == nil && a.Is6() {
		return fmt.Sprintf("[%s]:%d", p.Listen, p.Port)
	}
	return fmt.Sprintf("%s:%d", p.Listen, p.Port)
}

// Load reads panel settings.
func Load(ctx context.Context, d *db.DB) Panel {
	port, _ := strconv.Atoi(d.Get(ctx, KeyPort, ""))
	if port < 1 || port > 65535 {
		port = DefaultPort
	}
	return Panel{
		Listen:   d.Get(ctx, KeyListen, ""),
		Port:     port,
		BasePath: NormalizePath(d.Get(ctx, KeyBasePath, "/")),
		TLSCert:  d.Get(ctx, KeyTLSCert, ""),
		TLSKey:   d.Get(ctx, KeyTLSKey, ""),
	}
}

var pathRe = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)

// NormalizePath turns "abc", "/abc", "/abc/" into "/abc/".
func NormalizePath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if p == "" {
		return "/"
	}
	return "/" + p + "/"
}

// Validate checks values before saving.
func (p *Panel) Validate() error {
	p.BasePath = NormalizePath(p.BasePath)
	if !pathRe.MatchString(strings.Trim(p.BasePath, "/")) {
		return fmt.Errorf("base path may contain only letters, digits, - and _")
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	p.Listen = strings.TrimSpace(p.Listen)
	if p.Listen != "" {
		if _, err := netip.ParseAddr(p.Listen); err != nil {
			return fmt.Errorf("listen must be an IP address or empty")
		}
	}
	p.TLSCert, p.TLSKey = strings.TrimSpace(p.TLSCert), strings.TrimSpace(p.TLSKey)
	if (p.TLSCert == "") != (p.TLSKey == "") {
		return fmt.Errorf("set both certificate and key, or neither")
	}
	for _, f := range []string{p.TLSCert, p.TLSKey} {
		if f == "" {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("file not found: %s", f)
		}
	}
	return nil
}

// Save stores panel settings.
func Save(ctx context.Context, d *db.DB, p Panel) error {
	return d.Set(ctx, map[string]string{
		KeyListen: p.Listen, KeyPort: strconv.Itoa(p.Port), KeyBasePath: p.BasePath,
		KeyTLSCert: p.TLSCert, KeyTLSKey: p.TLSKey,
	})
}

const (
	KeyConntrackMax  = "conntrack_max"
	KeyConntrackIdle = "conntrack_idle_timeout"
)

// LoadConntrack reads the connection-table policy (zero values = automatic).
func LoadConntrack(ctx context.Context, d *db.DB) hostcompat.ConntrackPolicy {
	maxN, _ := strconv.Atoi(d.Get(ctx, KeyConntrackMax, "0"))
	idle, _ := strconv.Atoi(d.Get(ctx, KeyConntrackIdle, "0"))
	return hostcompat.ConntrackPolicy{Max: maxN, IdleTimeout: idle}
}

// SaveConntrack stores the connection-table policy.
func SaveConntrack(ctx context.Context, d *db.DB, p hostcompat.ConntrackPolicy) error {
	return d.Set(ctx, map[string]string{
		KeyConntrackMax: strconv.Itoa(p.Max), KeyConntrackIdle: strconv.Itoa(p.IdleTimeout),
	})
}
