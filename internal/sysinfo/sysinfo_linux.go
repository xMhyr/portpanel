//go:build linux

package sysinfo

import (
	"bufio"
	"bytes"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Sampler keeps the state needed for delta-based metrics (CPU).
type Sampler struct {
	mu        sync.Mutex
	prevIdle  uint64
	prevTotal uint64

	ifaces   map[string]bool
	ifacesAt time.Time
}

// NewSampler returns a sampler.
func NewSampler() *Sampler { return &Sampler{} }

// Sample reads current metrics.
func (s *Sampler) Sample() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out Snapshot
	out.CPU = s.cpu()
	readMem(&out)
	var st syscall.Statfs_t
	if syscall.Statfs("/", &st) == nil {
		bs := uint64(st.Bsize)
		out.DiskTot = st.Blocks * bs
		out.DiskUsed = (st.Blocks - st.Bfree) * bs
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		for i := 0; i < 3 && i < len(f); i++ {
			out.Load[i], _ = strconv.ParseFloat(f[i], 64)
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			v, _ := strconv.ParseFloat(f[0], 64)
			out.Uptime = uint64(v)
		}
	}
	out.TCP, out.UDP = sockstat()
	return out
}

func (s *Sampler) cpu() float64 {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
	line, _, _ := bytes.Cut(b, []byte{'\n'})
	f := strings.Fields(string(line))
	if len(f) < 5 || f[0] != "cpu" {
		return 0
	}
	var total, idle uint64
	// user nice system idle iowait irq softirq steal; guest time is already inside user/nice
	cols := f[1:]
	if len(cols) > 8 {
		cols = cols[:8]
	}
	for i, v := range cols {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle + iowait
			idle += n
		}
	}
	dt, di := total-s.prevTotal, idle-s.prevIdle
	first := s.prevTotal == 0
	s.prevTotal, s.prevIdle = total, idle
	if first || dt == 0 {
		return 0
	}
	return float64(dt-di) * 100 / float64(dt)
}

func readMem(out *Snapshot) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	// "Used" is computed the way htop and free(1) do: memory held by programs,
	// without buffers and reclaimable page cache (shared memory stays counted).
	var free, buffers, cached, sreclaim, shmem, swapFree uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
		n *= 1024
		switch k {
		case "MemTotal":
			out.MemTotal = n
		case "MemFree":
			free = n
		case "Buffers":
			buffers = n
		case "Cached":
			cached = n
		case "SReclaimable":
			sreclaim = n
		case "Shmem":
			shmem = n
		case "SwapTotal":
			out.SwapTot = n
		case "SwapFree":
			swapFree = n
		}
	}
	cache := cached + sreclaim
	if cache >= shmem {
		cache -= shmem
	}
	if busy := free + buffers + cache; out.MemTotal >= busy {
		out.MemUsed = out.MemTotal - busy
	}
	if out.SwapTot >= swapFree {
		out.SwapUsed = out.SwapTot - swapFree
	}
}

func sockstat() (tcp, udp int) {
	for _, p := range []string{"/proc/net/sockstat", "/proc/net/sockstat6"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 3 || f[1] != "inuse" {
				continue
			}
			n, _ := strconv.Atoi(f[2])
			switch f[0] {
			case "TCP:", "TCP6:":
				tcp += n
			case "UDP:", "UDP6:":
				udp += n
			}
		}
	}
	return
}

// Net returns cumulative bytes over the physical (external) interfaces.
// Virtual interfaces (docker, veth, bridges, tun, lo) are excluded so
// forwarded traffic is not double counted.
func (s *Sampler) Net() NetCounters {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ifaces == nil || time.Since(s.ifacesAt) > time.Minute {
		s.ifaces = physicalIfaces()
		s.ifacesAt = time.Now()
	}
	var out NetCounters
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if !s.ifaces[name] {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		out.RX += rx
		out.TX += tx
	}
	return out
}

func physicalIfaces() map[string]bool {
	ents, err := os.ReadDir("/sys/class/net")
	m := map[string]bool{}
	if err != nil {
		return m
	}
	var all []string
	for _, e := range ents {
		n := e.Name()
		if n == "lo" {
			continue
		}
		all = append(all, n)
		if _, err := os.Stat("/sys/class/net/" + n + "/device"); err == nil {
			m[n] = true
		}
	}
	if len(m) == 0 { // some VPS types expose no device link: use everything but obvious virtuals
		for _, n := range all {
			if !strings.HasPrefix(n, "docker") && !strings.HasPrefix(n, "veth") &&
				!strings.HasPrefix(n, "br-") && !strings.HasPrefix(n, "virbr") {
				m[n] = true
			}
		}
	}
	return m
}

// ReadStatic reads host information once.
func ReadStatic() Static {
	s := Static{Arch: runtime.GOARCH, Cores: runtime.NumCPU()}
	s.Hostname, _ = os.Hostname()
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		s.Kernel = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				s.OS = strings.Trim(v, `"`)
			}
		}
	}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "model name" {
				s.CPUModel = strings.TrimSpace(v)
				break
			}
		}
	}
	return s
}

// ListeningPorts returns local ports with a listening TCP socket or a bound
// UDP socket.
func ListeningPorts() (tcp, udp map[int]bool) {
	tcp, udp = map[int]bool{}, map[int]bool{}
	scan := func(path, state string, into map[int]bool) {
		b, err := os.ReadFile(path)
		if err != nil {
			return
		}
		lines := strings.Split(string(b), "\n")
		for _, l := range lines[1:] {
			f := strings.Fields(l)
			if len(f) < 4 || f[3] != state {
				continue
			}
			i := strings.LastIndexByte(f[1], ':')
			if i < 0 {
				continue
			}
			n, err := strconv.ParseUint(f[1][i+1:], 16, 32)
			if err == nil {
				into[int(n)] = true
			}
		}
	}
	scan("/proc/net/tcp", "0A", tcp)
	scan("/proc/net/tcp6", "0A", tcp)
	scan("/proc/net/udp", "07", udp)
	scan("/proc/net/udp6", "07", udp)
	return
}

// BootID identifies the current kernel boot; it changes on every reboot,
// which tells us volatile kernel counters have restarted from zero.
func BootID() string {
	b, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b))
}
