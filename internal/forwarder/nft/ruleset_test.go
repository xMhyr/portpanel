package nft

import (
	"strings"
	"testing"

	"portpanel/internal/model"
)

func TestRender(t *testing.T) {
	out, err := Render([]model.Forward{
		{ID: 1, Protocol: model.Both, ListenPort: 8443, TargetIP: "1.2.3.4", TargetPort: 443, Enabled: true},
		{ID: 7, Protocol: model.UDP, ListenPort: 53, TargetIP: "5.6.7.8", TargetPort: 5353, Enabled: true},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"delete table ip portpanel", "delete table netdev portpanel",
		"counter f1_u { }", "counter f7_d { }",
		`0x50500001 : "f1_u", 0x50500007 : "f7_u"`,
		"fib daddr type local tcp dport 8443 ct mark set 0x50500001 dnat to 1.2.3.4:443",
		"fib daddr type local udp dport 8443 ct mark set 0x50500001 dnat to 1.2.3.4:443",
		"fib daddr type local udp dport 53 ct mark set 0x50500007 dnat to 5.6.7.8:5353",
		"ct mark and 0xfff00000 == 0x50500000 masquerade",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "tcp dport 53 ") {
		t.Error("udp-only forward produced a tcp rule")
	}
	if strings.Contains(out, "flowtable") || strings.Contains(out, "table netdev portpanel {") {
		t.Error("slow mode must not create a fast path")
	}
}

func TestRenderFast(t *testing.T) {
	out, err := Render([]model.Forward{
		{ID: 1, Protocol: model.Both, ListenPort: 52242, TargetIP: "9.9.9.9", TargetPort: 52242},
		{ID: 2, Protocol: model.TCP, ListenPort: 8443, TargetIP: "1.2.3.4", TargetPort: 443},
		{ID: 3, Protocol: model.Both, ListenPort: 9443, TargetIP: "1.2.3.4", TargetPort: 443},
	}, Options{Fast: true, Devices: []string{"eth1", "eth0"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`devices = { "eth0", "eth1" }`,
		"elements = { 0x50500001 }", // only the forward with a unique target is offloaded
		"ct mark @fast meta l4proto { tcp, udp } flow add @ft return",
		`0x50500002 : "f2_u", 0x50500003 : "f3_u"`, // shared target stays on the slow path
		`9.9.9.9 . tcp . 52242 : "f1_d", 9.9.9.9 . udp . 52242 : "f1_d"`,
		`tcp . 52242 : "f1_u", udp . 52242 : "f1_u"`,
		`type filter hook ingress device "eth0" priority -10`,
		`type filter hook ingress device "eth1" priority -10`,
		"counter name ip saddr . meta l4proto . th sport map @rep return",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "counter f1_u { }") != 1 {
		t.Error("a fast forward must have exactly one pair of counters")
	}
}

func TestRenderEmpty(t *testing.T) {
	for _, o := range []Options{{}, {Fast: true, Devices: []string{"eth0"}}} {
		out, err := Render(nil, o)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "elements") {
			t.Error("empty map must not have elements")
		}
	}
}

func TestParseCounterName(t *testing.T) {
	cases := map[string]struct {
		id int64
		up bool
		ok bool
	}{
		"f1_u": {1, true, true}, "f123_d": {123, false, true},
		"f_u": {0, false, false}, "x1_u": {0, false, false}, "f1_x": {0, false, false}, "f1a_u": {0, false, false},
	}
	for in, w := range cases {
		id, up, ok := parseCounterName(in)
		if id != w.id || up != w.up || ok != w.ok {
			t.Errorf("%s: got %d %v %v", in, id, up, ok)
		}
	}
}

func TestRenderRetired(t *testing.T) {
	fw := []model.Forward{{ID: 1, Protocol: model.TCP, ListenPort: 8443, TargetIP: "1.2.3.4", TargetPort: 443}}
	out, err := Render(fw, Options{Fast: true, Devices: []string{"eth0"}, Retired: []string{"91.98.103.140", "5.6.7.8"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set retired {\n\t\ttype ipv4_addr\n\t\telements = { 5.6.7.8, 91.98.103.140 }",
		"ct original ip daddr @retired meta l4proto tcp reject with tcp reset\n\t\tct original ip daddr @retired reject\n\t\tct mark and",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// the refusal must come before the fast path takes a flow over
	if strings.Index(out, "@retired reject") > strings.Index(out, "flow add @ft") {
		t.Error("retired rules must precede the flowtable rule")
	}
	if out, _ := Render(fw, Options{}); strings.Contains(out, "retired") {
		t.Error("no retired addresses must render no retired rules")
	}
	for _, bad := range []string{"1.2.3", "::1", "1.2.3.4 } ; flush ruleset"} {
		if _, err := Render(fw, Options{Retired: []string{bad}}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
