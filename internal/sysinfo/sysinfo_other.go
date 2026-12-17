//go:build !linux

package sysinfo

import (
	"math"
	"os"
	"runtime"
	"sync"
	"time"
)

// Sampler is a no-op outside Linux (development builds only). With
// PORTPANEL_DEMO=1 it returns synthetic values for UI review.
type Sampler struct {
	mu   sync.Mutex
	net  NetCounters
	last time.Time
}

func NewSampler() *Sampler { return &Sampler{} }

func demo() bool { return os.Getenv("PORTPANEL_DEMO") == "1" }

func wave(period, phase float64) float64 {
	return (math.Sin(float64(time.Now().UnixMilli())/period+phase) + 1) / 2
}

func (s *Sampler) Sample() Snapshot {
	if !demo() {
		return Snapshot{}
	}
	const gb = 1 << 30
	out := Snapshot{
		CPU: 8 + 30*wave(7000, 0), MemTotal: 2 * gb, MemUsed: uint64(0.55*gb + 0.2*gb*wave(20000, 1)),
		SwapTot: 1 * gb, SwapUsed: 120 << 20, DiskTot: 40 * gb, DiskUsed: 33 * gb,
		Load: [3]float64{0.42, 0.31, 0.28}, Uptime: 3*86400 + 7*3600 + 1260, TCP: 214, UDP: 9,
		Conns: 15550 + int(2000*wave(11000, 0)), ConnsMax: 262144,
	}
	out.CPUAvg = 22
	connDrop, pktDrop := -1.0, -1.0
	if os.Getenv("PORTPANEL_DEMO_ALERTS") == "1" { // every alert, for UI review
		out.Conns, out.CPUAvg, out.CPU = 252000, 97, 98
		connDrop, pktDrop = 40, 130
	}
	out.Alerts = alerts(out, connDrop, pktDrop)
	return out
}

func (s *Sampler) Net() NetCounters {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !demo() {
		return NetCounters{}
	}
	now := time.Now()
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 10 {
		dt = 1
	}
	s.last = now
	s.net.RX += uint64(dt * (6e6 + 5e6*wave(9000, 0.4)))
	s.net.TX += uint64(dt * (1.1e6 + 9e5*wave(6000, 2)))
	return s.net
}

func ListeningPorts() (tcp, udp map[int]bool) { return map[int]bool{}, map[int]bool{} }

// BootID is unknown outside Linux.
func BootID() string { return "" }

func ReadStatic() Static {
	h, _ := os.Hostname()
	return Static{Hostname: h, OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
}
