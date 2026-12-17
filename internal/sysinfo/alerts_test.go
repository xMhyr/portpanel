package sysinfo

import "testing"

func TestAlerts(t *testing.T) {
	calm := Snapshot{CPUAvg: 40, MemTotal: 100, MemUsed: 50, DiskTot: 100, DiskUsed: 50, Conns: 1000, ConnsMax: 262144}
	if a := alerts(calm, -1, -1); len(a) != 0 {
		t.Fatalf("calm server got alerts: %+v", a)
	}

	busy := Snapshot{CPUAvg: 96, MemTotal: 100, MemUsed: 91, DiskTot: 100, DiskUsed: 98, Conns: 220000, ConnsMax: 262144}
	got := map[string]string{}
	for _, a := range alerts(busy, 10, DropMemory+1) {
		got[a.Code] = a.Level
	}
	want := map[string]string{AlertConnTable: "warn", AlertConnDrop: "crit", AlertCPU: "crit", AlertMem: "warn", AlertDisk: "crit"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got[AlertPktDrop]; ok {
		t.Error("a drop older than DropMemory must not alert")
	}
}

func TestTableFullDrop(t *testing.T) {
	cases := []struct {
		before, after uint64
		conns, max    int
		want          bool
	}{
		{11, 12, 26496, 524288, false},  // stray drop, table nearly empty
		{11, 11, 520000, 524288, false}, // full but nothing lost
		{11, 40, 480000, 524288, true},  // 91% full and losing connections
		{11, 40, 262144, 262144, true},  // completely full
		{11, 40, 1000, 0, false},        // limit unknown
	}
	for _, c := range cases {
		if got := TableFullDrop(c.before, c.after, c.conns, c.max); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}
