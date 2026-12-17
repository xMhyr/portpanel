//go:build linux

package sysinfo

import (
	"bufio"
	"bytes"
	"math"
	"os"
	"os/exec"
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

	// pressure tracking
	cpuAvg      float64
	sampledAt   time.Time
	connDrops   uint64
	connPeak    int // fullest table since the drop counter last changed
	connDropAt  time.Time
	pktDrops    uint64
	pktDropAt   time.Time
	dropsPrimed bool
	ctBin       string // conntrack tool, for drop statistics
	ctStatAt    time.Time
	ctStatLast  uint64
}

// NewSampler returns a sampler.
func NewSampler() *Sampler {
	p, _ := exec.LookPath("conntrack")
	return &Sampler{ctBin: p}
}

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
	out.Conns = readInt("/proc/sys/net/netfilter/nf_conntrack_count")
	out.ConnsMax = readInt("/proc/sys/net/netfilter/nf_conntrack_max")

	// Time-weighted 1-minute CPU average. Samples come every 1-5 seconds,
	// or after a longer pause when nobody watched; a long gap simply gives
	// the new sample more weight.
	now := time.Now()
	if s.sampledAt.IsZero() {
		s.cpuAvg = out.CPU
	} else {
		k := 1 - math.Exp(-now.Sub(s.sampledAt).Seconds()/60)
		s.cpuAvg += (out.CPU - s.cpuAvg) * k
	}
	s.sampledAt = now
	out.CPUAvg = s.cpuAvg

	cd, pd := s.conntrackDrops(now), softnetDrops()
	// the drop statistics are read only every few seconds, so judge them
	// against the fullest the table was since the last reading
	if out.Conns > s.connPeak {
		s.connPeak = out.Conns
	}
	if s.dropsPrimed {
		if TableFullDrop(s.connDrops, cd, s.connPeak, out.ConnsMax) {
			s.connDropAt = now
		}
		if pd > s.pktDrops {
			s.pktDropAt = now
		}
	}
	if cd != s.connDrops {
		s.connPeak = out.Conns
	}
	s.connDrops, s.pktDrops, s.dropsPrimed = cd, pd, true
	ago := func(t time.Time) float64 {
		if t.IsZero() {
			return -1
		}
		return now.Sub(t).Seconds()
	}
	out.Alerts = alerts(out, ago(s.connDropAt), ago(s.pktDropAt))
	return out
}

func readInt(p string) int {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

// conntrackDrops counts connections lost because the connection table was
// full, summed over all CPUs: entries evicted to make room ("early_drop") plus
// refused ones. The kernel's "drop" counter also includes harmless insert
// clashes (two packets of a new UDP flow racing), counted in "insert_failed",
// so those are subtracted.
//
// The numbers come from /proc/net/stat/nf_conntrack where the kernel has it;
// Ubuntu kernels leave it out, so otherwise "conntrack -S" (netlink) is used,
// at most every 10 seconds.
func (s *Sampler) conntrackDrops(now time.Time) uint64 {
	if st, ok := procConntrackStats(); ok {
		return lostConns(st)
	}
	if s.ctBin == "" || now.Sub(s.ctStatAt) < 10*time.Second {
		return s.ctStatLast
	}
	s.ctStatAt = now
	out, err := exec.Command(s.ctBin, "-S").Output()
	if err != nil {
		return s.ctStatLast
	}
	st := map[string]uint64{}
	for _, f := range strings.Fields(string(out)) {
		if k, v, ok := strings.Cut(f, "="); ok {
			n, _ := strconv.ParseUint(v, 10, 64)
			st[k] += n
		}
	}
	s.ctStatLast = lostConns(st)
	return s.ctStatLast
}

func lostConns(st map[string]uint64) uint64 {
	n := st["early_drop"]
	if d, f := st["drop"], st["insert_failed"]; d > f {
		n += d - f
	}
	return n
}

func procConntrackStats() (map[string]uint64, bool) {
	b, err := os.ReadFile("/proc/net/stat/nf_conntrack")
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 2 {
		return nil, false
	}
	head := strings.Fields(lines[0])
	st := map[string]uint64{}
	for _, l := range lines[1:] {
		for i, v := range strings.Fields(l) {
			if i < len(head) {
				n, _ := strconv.ParseUint(v, 16, 64)
				st[head[i]] += n
			}
		}
	}
	return st, true
}

// softnetDrops sums packets dropped because the per-CPU input queue was full,
// i.e. the CPU could not process incoming packets fast enough.
func softnetDrops() uint64 {
	b, err := os.ReadFile("/proc/net/softnet_stat")
	if err != nil {
		return 0
	}
	var sum uint64
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 {
			v, _ := strconv.ParseUint(f[1], 16, 64)
			sum += v
		}
	}
	return sum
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
