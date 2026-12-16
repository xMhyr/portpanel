// Package nft implements the nftables (kernel DNAT) forwarding backend.
package nft

import (
	"fmt"
	"strings"

	"portpanel/internal/model"
)

const (
	// TableName is the dedicated nftables table; nothing outside it is touched.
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

// Render builds a complete, atomic nft script for the given enabled forwards.
//
// Data path:
//   - prerouting (nat): packets to a local address on a forwarded port get a
//     conntrack mark and are DNAT-ed to the target. Runs only for the first
//     packet of each flow.
//   - postrouting (nat): marked flows are masqueraded so replies come back.
//   - forward (filter, early priority): per-packet byte counting via an O(1)
//     map lookup on the conntrack mark, split by direction.
func Render(fwds []model.Forward) (string, error) {
	var b strings.Builder
	// "add + delete + define" in one file is applied as a single transaction,
	// so the data plane is never half-configured.
	fmt.Fprintf(&b, "add table ip %s\ndelete table ip %s\ntable ip %s {\n", TableName, TableName, TableName)

	for _, f := range fwds {
		if f.ID <= 0 || f.ID > MaxID {
			return "", fmt.Errorf("forward id %d out of range", f.ID)
		}
		fmt.Fprintf(&b, "\tcounter %s { }\n\tcounter %s { }\n", upName(f.ID), downName(f.ID))
	}

	writeMap := func(name string, nameFn func(int64) string) {
		fmt.Fprintf(&b, "\tmap %s {\n\t\ttype mark : counter\n", name)
		if len(fwds) > 0 {
			b.WriteString("\t\telements = { ")
			for i, f := range fwds {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "0x%08x : \"%s\"", Mark(f.ID), nameFn(f.ID))
			}
			b.WriteString(" }\n")
		}
		b.WriteString("\t}\n")
	}
	writeMap("cnt_up", upName)
	writeMap("cnt_down", downName)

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

	fmt.Fprintf(&b, "\tchain forward {\n\t\ttype filter hook forward priority -150; policy accept;\n"+
		"\t\tct mark and 0x%08x != 0x%08x return\n"+
		"\t\tct direction original counter name ct mark map @cnt_up\n"+
		"\t\tct direction reply counter name ct mark map @cnt_down\n\t}\n", MarkMask, MarkBase)

	b.WriteString("}\n")
	return b.String(), nil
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
