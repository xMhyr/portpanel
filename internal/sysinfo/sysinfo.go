// Package sysinfo reads host metrics cheaply from /proc and /sys.
package sysinfo

// Snapshot is one sample of host metrics.
type Snapshot struct {
	CPU      float64    `json:"cpu"` // percent 0-100
	MemTotal uint64     `json:"mem_total"`
	MemUsed  uint64     `json:"mem_used"`
	SwapTot  uint64     `json:"swap_total"`
	SwapUsed uint64     `json:"swap_used"`
	DiskTot  uint64     `json:"disk_total"`
	DiskUsed uint64     `json:"disk_used"`
	Load     [3]float64 `json:"load"`
	Uptime   uint64     `json:"uptime"`
	TCP      int        `json:"tcp"`
	UDP      int        `json:"udp"`
	// Connections tracked by the kernel (almost all of them forwarded ones)
	// and the table limit; new connections are dropped once it is full.
	Conns    int `json:"conns"`
	ConnsMax int `json:"conns_max"`
	// CPUAvg is the CPU use averaged over about the last minute.
	CPUAvg float64 `json:"cpu_avg"`
	Alerts []Alert `json:"alerts,omitempty"`
}

// Alert is a sign that the server is under pressure. Code is stable (the UI
// translates it); Value is the measurement that triggered it.
type Alert struct {
	Code  string  `json:"code"`
	Level string  `json:"level"` // "warn" or "crit"
	Value float64 `json:"value"`
}

// Alert codes and thresholds.
const (
	AlertConnTable = "conntrack_full" // connection table filling up (% used)
	AlertConnDrop  = "conntrack_drop" // table was full and new connections were lost
	AlertPktDrop   = "packet_drop"    // kernel dropped packets, CPU could not keep up
	AlertCPU       = "cpu_high"       // 1-minute CPU average (%)
	AlertMem       = "mem_high"       // memory used (%)
	AlertDisk      = "disk_full"      // root disk used (%)
)

// DropMemory is how long a drop alert stays visible after the last drop.
const DropMemory = 5 * 60 // seconds

// TableFullDrop reports whether the kernel's lost-connection counter grew
// because the table was full. The counter also moves now and then for other
// reasons (a packet the kernel could not track), which on its own is no cause
// for alarm, so a rise only counts when the table was at least 90% full.
func TableFullDrop(before, after uint64, conns, max int) bool {
	return after > before && max > 0 && conns*10 >= max*9
}

// alerts derives the pressure alerts of a snapshot. connDropAgo and
// pktDropAgo are seconds since the last drop (negative: none seen).
func alerts(s Snapshot, connDropAgo, pktDropAgo float64) []Alert {
	var out []Alert
	add := func(code string, v, warn, crit float64) {
		switch {
		case v >= crit:
			out = append(out, Alert{code, "crit", v})
		case v >= warn:
			out = append(out, Alert{code, "warn", v})
		}
	}
	if s.ConnsMax > 0 {
		add(AlertConnTable, pct(uint64(s.Conns), uint64(s.ConnsMax)), 80, 95)
	}
	if connDropAgo >= 0 && connDropAgo < DropMemory {
		out = append(out, Alert{AlertConnDrop, "crit", connDropAgo})
	}
	if pktDropAgo >= 0 && pktDropAgo < DropMemory {
		out = append(out, Alert{AlertPktDrop, "crit", pktDropAgo})
	}
	add(AlertCPU, s.CPUAvg, 85, 95)
	add(AlertMem, pct(s.MemUsed, s.MemTotal), 90, 96)
	add(AlertDisk, pct(s.DiskUsed, s.DiskTot), 90, 97)
	return out
}

func pct(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) * 100 / float64(b)
}

// Static is host information that does not change at runtime.
type Static struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Kernel   string `json:"kernel"`
	Arch     string `json:"arch"`
	CPUModel string `json:"cpu_model"`
	Cores    int    `json:"cores"`
}

// NetCounters are cumulative bytes of the external interfaces.
type NetCounters struct {
	RX uint64
	TX uint64
}
