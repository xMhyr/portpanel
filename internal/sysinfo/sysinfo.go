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
