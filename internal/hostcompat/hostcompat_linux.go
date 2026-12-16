//go:build linux

// Package hostcompat makes forwarding work next to Docker, ufw and other
// firewalls without taking them over.
//
// Docker and ufw set the iptables FORWARD policy to DROP. A packet is only
// forwarded if every netfilter base chain accepts it, so our own nftables
// table alone is not enough: we add one narrow ACCEPT rule that matches only
// connections carrying our conntrack mark.
package hostcompat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const comment = "portpanel"

func ruleArgs(chain string, base, mask uint32) []string {
	return []string{chain, "-m", "connmark", "--mark", fmt.Sprintf("0x%08x/0x%08x", base, mask),
		"-m", "comment", "--comment", comment, "-j", "ACCEPT"}
}

func chains(ctx context.Context, ipt string) []string {
	cs := []string{"FORWARD"}
	if exec.CommandContext(ctx, ipt, "-w", "-n", "-L", "DOCKER-USER").Run() == nil {
		cs = append(cs, "DOCKER-USER")
	}
	return cs
}

// Ensure enables IPv4 forwarding and installs the ACCEPT rules if missing.
func Ensure(ctx context.Context, base, mask uint32) error {
	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1"), 0o644); err != nil {
		return fmt.Errorf("enable ip_forward: %w", err)
	}
	TuneConntrack()
	ipt, err := exec.LookPath("iptables")
	if err != nil {
		return nil // no iptables at all: nothing can drop our packets there
	}
	var errs []error
	for _, c := range chains(ctx, ipt) {
		if exec.CommandContext(ctx, ipt, append([]string{"-w", "-C"}, ruleArgs(c, base, mask)...)...).Run() == nil {
			continue
		}
		args := append([]string{"-w", "-I"}, ruleArgs(c, base, mask)...)
		// insert at position 1
		args = append(args[:3], append([]string{"1"}, args[3:]...)...)
		if out, err := exec.CommandContext(ctx, ipt, args...).CombinedOutput(); err != nil {
			errs = append(errs, fmt.Errorf("iptables %s: %v: %s", c, err, out))
		}
	}
	return errors.Join(errs...)
}

// Check reports whether forwarding and the ACCEPT rules are still in place.
func Check(ctx context.Context, base, mask uint32) error {
	if b, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward"); err == nil && len(b) > 0 && b[0] != '1' {
		return errors.New("ip_forward disabled")
	}
	ipt, err := exec.LookPath("iptables")
	if err != nil {
		return nil
	}
	for _, c := range chains(ctx, ipt) {
		if exec.CommandContext(ctx, ipt, append([]string{"-w", "-C"}, ruleArgs(c, base, mask)...)...).Run() != nil {
			return fmt.Errorf("iptables %s accept rule missing", c)
		}
	}
	return nil
}

// Remove deletes the ACCEPT rules (used on uninstall).
func Remove(ctx context.Context, base, mask uint32) error {
	ipt, err := exec.LookPath("iptables")
	if err != nil {
		return nil
	}
	for _, c := range []string{"FORWARD", "DOCKER-USER"} {
		for i := 0; i < 10; i++ {
			if exec.CommandContext(ctx, ipt, append([]string{"-w", "-D"}, ruleArgs(c, base, mask)...)...).Run() != nil {
				break
			}
		}
	}
	return nil
}
