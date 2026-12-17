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
