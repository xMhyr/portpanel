//go:build !linux

package sysinfo

import (
	"os"
	"runtime"
)

// Sampler is a no-op outside Linux (development builds only).
type Sampler struct{}

func NewSampler() *Sampler                    { return &Sampler{} }
func (s *Sampler) Sample() Snapshot           { return Snapshot{} }
func (s *Sampler) Net() NetCounters           { return NetCounters{} }
func ListeningPorts() (tcp, udp map[int]bool) { return map[int]bool{}, map[int]bool{} }

func ReadStatic() Static {
	h, _ := os.Hostname()
	return Static{Hostname: h, OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
}

// BootID is unknown outside Linux.
func BootID() string { return "" }
