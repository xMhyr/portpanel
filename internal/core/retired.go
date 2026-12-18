package core

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"portpanel/internal/events"
	"portpanel/internal/hostcompat"
)

// Retired addresses: when a floating IP is replaced, clients that are still
// connected to the old one would stay there for as long as it is on the
// server. Retiring it refuses forwarded traffic to it with a reset, so every
// client reconnects and resolves its domain again, much like a restart of a
// proxy server would make them do.

const (
	keyRetired = "retired_ips"
	maxRetired = 32
	// an address that has been off the server for this many health checks
	// (10 minutes) is dropped from the list, so the rule cannot later block
	// the same IP if it is ever assigned to this server again
	retiredGoneChecks = 20
)

// RetiredIP is an address clients are moved away from.
type RetiredIP struct {
	IP       string `json:"ip"`
	OnServer bool   `json:"on_server"` // still assigned to this server
}

func (s *Service) loadRetired(ctx context.Context) []string {
	var out []string
	for _, p := range strings.Split(s.db.Get(ctx, keyRetired, ""), ",") {
		if a, err := netip.ParseAddr(strings.TrimSpace(p)); err == nil && a.Is4() {
			out = append(out, a.String())
		}
	}
	return out
}

// localIPv4 lists the IPv4 addresses assigned to this server.
func localIPv4() map[string]bool {
	out := map[string]bool{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			out[n.IP.String()] = true
		}
	}
	return out
}

// primaryIPv4 is the address the server uses for outgoing traffic. No packet
// is sent: connecting a UDP socket only picks the route.
func primaryIPv4() string {
	c, err := net.Dial("udp4", "1.1.1.1:53")
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return ""
}

// Retired lists the retired addresses and the server's main address (which
// can never be retired).
func (s *Service) Retired(ctx context.Context) ([]RetiredIP, string) {
	s.mu.Lock()
	ips := append([]string(nil), s.retired...)
	s.mu.Unlock()
	local := localIPv4()
	out := make([]RetiredIP, len(ips))
	for i, ip := range ips {
		out[i] = RetiredIP{IP: ip, OnServer: local[ip]}
	}
	return out, primaryIPv4()
}

func (s *Service) normRetired(ips []string) ([]string, error) {
	seen := map[string]bool{}
	primary := primaryIPv4()
	out := []string{}
	for _, raw := range ips {
		a, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil || !a.Is4() {
			return nil, verr("bad_ip", "%q is not an IPv4 address", raw)
		}
		if !a.IsGlobalUnicast() {
			return nil, verr("bad_ip", "%s is not a public address", a)
		}
		ip := a.String()
		if ip == primary {
			return nil, verr("primary_ip", "%s is the server's main address; retiring it would cut every forward", ip)
		}
		if !seen[ip] {
			seen[ip] = true
			out = append(out, ip)
		}
	}
	if len(out) > maxRetired {
		return nil, verr("too_many", "at most %d retired addresses", maxRetired)
	}
	sort.Strings(out)
	return out, nil
}

// SetRetired stores the retired addresses and applies them. Clients on a
// newly retired address are cut at once; returns how many tracked
// connections were removed.
func (s *Service) SetRetired(ctx context.Context, ips []string) (int, error) {
	ips, err := s.normRetired(ips)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := map[string]bool{}
	for _, ip := range s.retired {
		old[ip] = true
	}
	var added []string
	for _, ip := range ips {
		if !old[ip] {
			added = append(added, ip)
		}
	}
	if err := s.setRetiredLocked(ctx, ips); err != nil {
		return 0, err
	}
	if len(added) == 0 {
		return 0, nil
	}
	before := hostcompat.ConntrackNow().Count
	// While strict, a packet of a forgotten connection is not adopted again
	// mid-stream: the client gets a reset at once instead of on its next send.
	restore := hostcompat.StrictTCP()
	var errs []string
	for _, ip := range added {
		if err := s.mgr.DropTo(ctx, ip); err != nil {
			errs = append(errs, err.Error())
		}
	}
	go func() { time.Sleep(8 * time.Second); restore() }()
	n := before - hostcompat.ConntrackNow().Count
	if n < 0 {
		n = 0
	}
	s.bus.Publish(events.Event{Type: events.IPsRetired, Message: fmt.Sprintf("%s: %d connections cut", strings.Join(added, ", "), n)})
	if len(errs) > 0 {
		return n, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return n, nil
}

func (s *Service) setRetiredLocked(ctx context.Context, ips []string) error {
	if err := s.db.Set(ctx, map[string]string{keyRetired: strings.Join(ips, ",")}); err != nil {
		return err
	}
	s.retired = ips
	s.mgr.SetRetired(ips)
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return err
	}
	if err := s.applyLocked(ctx, all); err != nil {
		return fmt.Errorf("apply: %w", err)
	}
	return nil
}

// pruneRetired drops addresses that have been off the server for a while.
// Called from the health loop.
func (s *Service) pruneRetired(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.retired) == 0 {
		return
	}
	local := localIPv4()
	if len(local) == 0 {
		return // cannot read the addresses: decide nothing
	}
	if s.retiredGone == nil {
		s.retiredGone = map[string]int{}
	}
	keep := make([]string, 0, len(s.retired))
	var gone []string
	for _, ip := range s.retired {
		if local[ip] {
			s.retiredGone[ip] = 0
		} else {
			s.retiredGone[ip]++
		}
		if s.retiredGone[ip] >= retiredGoneChecks {
			gone = append(gone, ip)
			delete(s.retiredGone, ip)
			continue
		}
		keep = append(keep, ip)
	}
	if len(gone) == 0 {
		return
	}
	if err := s.setRetiredLocked(ctx, keep); err != nil {
		s.log.Error("retired cleanup", "err", err)
		return
	}
	msg := strings.Join(gone, ", ")
	s.db.Audit(ctx, "", "retired_removed_auto", msg)
	s.bus.Publish(events.Event{Type: events.RetiredRemoved, Message: msg + " is no longer on this server"})
}
