// Package model holds the core domain types shared across PortPanel.
package model

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// Protocol of a forward.
type Protocol string

const (
	TCP  Protocol = "tcp"
	UDP  Protocol = "udp"
	Both Protocol = "both"
)

// HasTCP reports whether the protocol includes TCP.
func (p Protocol) HasTCP() bool { return p == TCP || p == Both }

// HasUDP reports whether the protocol includes UDP.
func (p Protocol) HasUDP() bool { return p == UDP || p == Both }

// Overlaps reports whether two protocols share at least one transport.
func (p Protocol) Overlaps(o Protocol) bool {
	return (p.HasTCP() && o.HasTCP()) || (p.HasUDP() && o.HasUDP())
}

// Valid reports whether p is a known protocol.
func (p Protocol) Valid() bool { return p == TCP || p == UDP || p == Both }

// Forward is one port-forwarding rule.
//
// Fields that future features need (quota, expiry, speed limit, node)
// are added through database migrations and new fields here; the rest of
// the system passes Forward values around whole, so adding fields does not
// break existing backends.
type Forward struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Kind says what runs behind the forward (e.g. "Reality Vision"); free text.
	Kind       string   `json:"kind"`
	Protocol   Protocol `json:"protocol"`
	ListenPort int      `json:"listen_port"`
	TargetIP   string   `json:"target_ip"`
	TargetPort int      `json:"target_port"`
	Enabled    bool     `json:"enabled"`
	// Backend selects the forwarding engine ("nft" today). Lets future
	// engines (userspace proxy, iptables, ...) coexist per forward.
	Backend string `json:"backend"`
	Note    string `json:"note"`

	Upload         int64     `json:"upload"`   // bytes client -> target
	Download       int64     `json:"download"` // bytes target -> client
	TrafficResetAt time.Time `json:"traffic_reset_at"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// SameRoute reports whether the data-plane part of two forwards is equal
// (used to decide whether existing connections must be dropped).
func (f Forward) SameRoute(o Forward) bool {
	return f.Protocol == o.Protocol && f.ListenPort == o.ListenPort &&
		f.TargetIP == o.TargetIP && f.TargetPort == o.TargetPort &&
		f.Enabled == o.Enabled && f.Backend == o.Backend
}

// DefaultBackend is used when a forward does not specify one.
const DefaultBackend = "nft"

// ErrValidation wraps user input errors.
var ErrValidation = errors.New("validation")

// ValidationError carries a translatable code plus a human message.
type ValidationError struct {
	Code string `json:"code"`
	Msg  string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Msg }
func (e *ValidationError) Unwrap() error { return ErrValidation }

func verr(code, format string, a ...any) error {
	return &ValidationError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// Normalize trims and fills defaults, then validates the static fields.
func (f *Forward) Normalize() error {
	f.Name = strings.TrimSpace(f.Name)
	f.Note = strings.TrimSpace(f.Note)
	f.Kind = strings.TrimSpace(f.Kind)
	f.TargetIP = strings.TrimSpace(f.TargetIP)
	f.Protocol = Protocol(strings.ToLower(string(f.Protocol)))
	if f.Backend == "" {
		f.Backend = DefaultBackend
	}
	if len(f.Name) > 64 {
		return verr("name_too_long", "name is longer than 64 characters")
	}
	if len(f.Kind) > 32 {
		return verr("kind_too_long", "type is longer than 32 characters")
	}
	if len(f.Note) > 500 {
		return verr("note_too_long", "note is longer than 500 characters")
	}
	if !f.Protocol.Valid() {
		return verr("bad_protocol", "protocol must be tcp, udp or both")
	}
	if f.ListenPort < 1 || f.ListenPort > 65535 {
		return verr("bad_listen_port", "listen port must be between 1 and 65535")
	}
	if f.TargetPort < 1 || f.TargetPort > 65535 {
		return verr("bad_target_port", "target port must be between 1 and 65535")
	}
	ip, err := netip.ParseAddr(f.TargetIP)
	if err != nil || !ip.Is4() {
		return verr("bad_target_ip", "target must be a valid IPv4 address")
	}
	if ip.IsUnspecified() || ip.IsLoopback() || ip.IsMulticast() {
		return verr("bad_target_ip", "target IP %s cannot be used", ip)
	}
	f.TargetIP = ip.String()
	return nil
}

// Traffic is a pair of byte counters.
type Traffic struct {
	Up   uint64 `json:"up"`
	Down uint64 `json:"down"`
}
