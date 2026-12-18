// Package forwarder defines the pluggable data-plane engine interface.
//
// nftables is the first engine. Other engines (a userspace relay, iptables,
// an HAProxy driver, a remote node over the network, ...) only need to
// implement Backend and register themselves; the rest of the panel does not
// change.
package forwarder

import (
	"context"
	"errors"

	"portpanel/internal/model"
)

// ErrUnavailable means the engine cannot run on this host.
var ErrUnavailable = errors.New("backend unavailable")

// Backend is a forwarding engine.
type Backend interface {
	// Name is the stable identifier stored in Forward.Backend.
	Name() string
	// Init prepares the host (kernel modules, sysctl, helper rules).
	Init(ctx context.Context) error
	// Apply makes the data plane match exactly the given enabled forwards
	// owned by this backend. It must be atomic where the engine allows.
	Apply(ctx context.Context, forwards []model.Forward) error
	// Counters returns cumulative byte counters per forward ID since the
	// last Apply (engines may reset counters on Apply).
	Counters() (map[int64]model.Traffic, error)
	// DropConnections terminates established flows of a forward, so that a
	// disabled or re-targeted forward stops passing traffic immediately.
	DropConnections(ctx context.Context, id int64) error
	// Healthy reports whether the engine's state is still installed
	// (other tools such as Docker or ufw may have removed it).
	Healthy(ctx context.Context) error
	// Teardown removes everything this engine installed.
	Teardown(ctx context.Context) error
	Close() error
}

// ConnCounter is an optional capability: active connection count per forward.
type ConnCounter interface {
	ActiveConnections() (map[int64]int, error)
}

// Retirer is an optional capability: refuse forwarded traffic to some local
// addresses (old floating IPs) so clients move to the new one.
type Retirer interface {
	// SetRetired sets the addresses; they take effect on the next Apply.
	SetRetired(ips []string)
	// DropTo forgets the tracked connections opened to ip.
	DropTo(ctx context.Context, ip string) error
}

// RateLimiter is an optional capability for per-forward speed limits.
type RateLimiter interface {
	SupportsRateLimit() bool
}
