// Package nft implements the nftables (kernel DNAT) forwarding backend.
package nft

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"portpanel/internal/model"
)

const (
	// TableName is the name of the dedicated nftables tables (one "ip" table
	// for NAT and one "netdev" table for fast-path counting); nothing outside
	// them is touched.
	TableName = "portpanel"
	// MarkBase/MarkMask tag conntrack entries of our forwards:
	// ct mark = MarkBase | forwardID. IDs up to 0xFFFFF are supported.
	MarkBase uint32 = 0x50500000
	MarkMask uint32 = 0xFFF00000
	MaxID    int64  = 0x000FFFFF
)

// Mark returns the conntrack mark of a forward.
func Mark(id int64) uint32 { return MarkBase | uint32(id) }

func upName(id int64) string   { return fmt.Sprintf("f%d_u", id) }
func downName(id int64) string { return fmt.Sprintf("f%d_d", id) }

// Options tune the generated ruleset.
type Options struct {
	// Fast enables the flowtable fast path on Devices: after a connection is
	// set up, its packets bypass most of netfilter, which roughly halves the
	// per-packet CPU cost. Counting then happens at ingress on those devices.
	Fast    bool
	Devices []string
	// Retired are local IPv4 addresses clients must leave (an old floating
	// IP): forwarded traffic to them is refused with a reset, so clients
	// reconnect and resolve their domain again. Traffic to the server itself
	// (SSH, the panel) is not forwarded and stays untouched.
	Retired []string
}

// normRetired validates and sorts the retired addresses.
func normRetired(ips []string) ([]string, error) {
	out := make([]string, 0, len(ips))
	for _, s := range ips {
		a, err := netip.ParseAddr(s)
		if err != nil || !a.Is4() {
			return nil, fmt.Errorf("retired address %q is not an IPv4 address", s)
		}
		out = append(out, a.String())
	}
	sort.Strings(out)
	return out, nil
}

// Render builds a complete, atomic nft script for the given enabled forwards.
//
// Data path:
//   - prerouting (nat): packets to a local address on a forwarded port get a
//     conntrack mark and are DNAT-ed to the target. First packet of a flow only.
//   - postrouting (nat): marked flows are masqueraded so replies come back.
//   - slow path counting, forward (filter): per-packet byte counting via an
//     O(1) map lookup on the conntrack mark, split by direction.
//   - fast path (Options.Fast): forward hands marked flows to a flowtable.
//     Offloaded packets skip the forward hook, so those forwards are counted
//     at netdev ingress instead, by O(1) tuple lookups:
//     reply  = from target ip:port            -> download counter
//     original = to a forwarded port          -> upload counter
//     Reply lookups run first, so a reply that happens to target a port equal
//     to some listen port is never counted as upload.
//     Forwards that share a target ip:port with another forward cannot be told
//     apart by tuple, so they stay on the slow path.
func Render(fwds []model.Forward, opt Options) (string, error) {
	for _, f := range fwds {
		if f.ID <= 0 || f.ID > MaxID {
			return "", fmt.Errorf("forward id %d out of range", f.ID)
		}
	}
	retired, err := normRetired(opt.Retired)
	if err != nil {
		return "", err
	}
	fast := opt.Fast && len(opt.Devices) > 0
	var quick, slow []model.Forward
	if fast {
		quick, slow = splitShared(fwds)
	} else {
		slow = fwds
	}

	var b strings.Builder
	// "add + delete + define" in one file is applied as a single transaction,
	// so the data plane is never half-configured.
	fmt.Fprintf(&b, "add table ip %[1]s\ndelete table ip %[1]s\nadd table netdev %[1]s\ndelete table netdev %[1]s\n", TableName)

	fmt.Fprintf(&b, "table ip %s {\n", TableName)
	for _, f := range slow {
		fmt.Fprintf(&b, "\tcounter %s { }\n\tcounter %s { }\n", upName(f.ID), downName(f.ID))
	}
	writeMarkMap(&b, "cnt_up", slow, upName)
	writeMarkMap(&b, "cnt_down", slow, downName)

	if fast {
		fmt.Fprintf(&b, "\tflowtable ft {\n\t\thook ingress priority 0; devices = { %s };\n\t}\n", devList(opt.Devices))
		b.WriteString("\tset fast {\n\t\ttype mark\n")
		writeElems(&b, len(quick), func(i int) string { return fmt.Sprintf("0x%08x", Mark(quick[i].ID)) })
		b.WriteString("\t}\n")
	}
	if len(retired) > 0 {
		b.WriteString("\tset retired {\n\t\ttype ipv4_addr\n")
		writeElems(&b, len(retired), func(i int) string { return retired[i] })
		b.WriteString("\t}\n")
	}

	b.WriteString("\tchain prerouting {\n\t\ttype nat hook prerouting priority -100; policy accept;\n")
	for _, f := range fwds {
		for _, p := range protos(f.Protocol) {
			fmt.Fprintf(&b, "\t\tfib daddr type local %s dport %d ct mark set 0x%08x dnat to %s:%d\n",
				p, f.ListenPort, Mark(f.ID), f.TargetIP, f.TargetPort)
		}
	}
	b.WriteString("\t}\n")

	fmt.Fprintf(&b, "\tchain postrouting {\n\t\ttype nat hook postrouting priority 100; policy accept;\n"+
		"\t\tct mark and 0x%08x == 0x%08x masquerade\n\t}\n", MarkMask, MarkBase)

	b.WriteString("\tchain forward {\n\t\ttype filter hook forward priority -150; policy accept;\n")
	if len(retired) > 0 {
		// Both directions of a flow opened to a retired address are refused,
		// before the fast path can take it over: the client gets a TCP reset
		// (or ICMP for UDP) and reconnects to the address its domain has now.
		b.WriteString("\t\tct original ip daddr @retired meta l4proto tcp reject with tcp reset\n" +
			"\t\tct original ip daddr @retired reject\n")
	}
	fmt.Fprintf(&b, "\t\tct mark and 0x%08x != 0x%08x return\n", MarkMask, MarkBase)
	if fast && len(quick) > 0 {
		b.WriteString("\t\tct mark @fast meta l4proto { tcp, udp } flow add @ft return\n")
	}
	b.WriteString("\t\tct direction original counter name ct mark map @cnt_up\n" +
		"\t\tct direction reply counter name ct mark map @cnt_down\n\t}\n}\n")

	if fast {
		renderIngress(&b, quick, opt.Devices)
	}
	return b.String(), nil
}

// renderIngress writes the netdev table that counts fast-path forwards.
func renderIngress(b *strings.Builder, quick []model.Forward, devs []string) {
	fmt.Fprintf(b, "table netdev %s {\n", TableName)
	for _, f := range quick {
		fmt.Fprintf(b, "\tcounter %s { }\n\tcounter %s { }\n", upName(f.ID), downName(f.ID))
	}
	type kv struct{ k, v string }
	var rep, orig []kv
	for _, f := range quick {
		for _, p := range protos(f.Protocol) {
			rep = append(rep, kv{fmt.Sprintf("%s . %s . %d", f.TargetIP, p, f.TargetPort), downName(f.ID)})
			orig = append(orig, kv{fmt.Sprintf("%s . %d", p, f.ListenPort), upName(f.ID)})
		}
	}
	b.WriteString("\tmap rep {\n\t\ttype ipv4_addr . inet_proto . inet_service : counter\n")
	writeElems(b, len(rep), func(i int) string { return fmt.Sprintf("%s : \"%s\"", rep[i].k, rep[i].v) })
	b.WriteString("\t}\n\tmap orig {\n\t\ttype inet_proto . inet_service : counter\n")
	writeElems(b, len(orig), func(i int) string { return fmt.Sprintf("%s : \"%s\"", orig[i].k, orig[i].v) })
	b.WriteString("\t}\n")
	// One base chain per device: multi-device netdev chains need kernel 5.5+.
	for i, d := range devs {
		fmt.Fprintf(b, "\tchain in%d {\n\t\ttype filter hook ingress device %q priority -10; policy accept;\n"+
			"\t\tmeta protocol != ip return\n"+
			"\t\tcounter name ip saddr . meta l4proto . th sport map @rep return\n"+
			"\t\tcounter name meta l4proto . th dport map @orig\n\t}\n", i, d)
	}
	b.WriteString("}\n")
}

// splitShared separates forwards whose target endpoint is unique (fast path)
// from those sharing ip:port+protocol with another forward (slow path).
func splitShared(fwds []model.Forward) (quick, slow []model.Forward) {
	seen := map[string]int{}
	key := func(f model.Forward, p string) string { return fmt.Sprintf("%s|%d|%s", f.TargetIP, f.TargetPort, p) }
	for _, f := range fwds {
		for _, p := range protos(f.Protocol) {
			seen[key(f, p)]++
		}
	}
	for _, f := range fwds {
		shared := false
		for _, p := range protos(f.Protocol) {
			if seen[key(f, p)] > 1 {
				shared = true
			}
		}
		if shared {
			slow = append(slow, f)
		} else {
			quick = append(quick, f)
		}
	}
	return quick, slow
}

func writeMarkMap(b *strings.Builder, name string, fwds []model.Forward, nameFn func(int64) string) {
	fmt.Fprintf(b, "\tmap %s {\n\t\ttype mark : counter\n", name)
	writeElems(b, len(fwds), func(i int) string {
		return fmt.Sprintf("0x%08x : \"%s\"", Mark(fwds[i].ID), nameFn(fwds[i].ID))
	})
	b.WriteString("\t}\n")
}

func writeElems(b *strings.Builder, n int, el func(int) string) {
	if n == 0 {
		return
	}
	b.WriteString("\t\telements = { ")
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(el(i))
	}
	b.WriteString(" }\n")
}

func devList(devs []string) string {
	d := append([]string(nil), devs...)
	sort.Strings(d)
	q := make([]string, len(d))
	for i, s := range d {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, ", ")
}

func protos(p model.Protocol) []string {
	var out []string
	if p.HasTCP() {
		out = append(out, "tcp")
	}
	if p.HasUDP() {
		out = append(out, "udp")
	}
	return out
}

// parseCounterName maps "f12_u" -> (12, true, ok).
func parseCounterName(n string) (id int64, up bool, ok bool) {
	if len(n) < 4 || n[0] != 'f' || n[len(n)-2] != '_' {
		return 0, false, false
	}
	var v int64
	for _, c := range n[1 : len(n)-2] {
		if c < '0' || c > '9' {
			return 0, false, false
		}
		v = v*10 + int64(c-'0')
	}
	switch n[len(n)-1] {
	case 'u':
		return v, true, true
	case 'd':
		return v, false, true
	}
	return 0, false, false
}
