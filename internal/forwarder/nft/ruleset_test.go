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
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"delete table ip portpanel",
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
}

func TestRenderEmpty(t *testing.T) {
	out, err := Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "elements") {
		t.Error("empty map must not have elements")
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
