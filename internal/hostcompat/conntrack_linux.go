//go:build linux

package hostcompat

import (
	"bufio"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Every forwarded connection needs a conntrack entry. Kernel defaults are
// sized for a desktop (often 65536 entries, 5-day idle timeout for TCP); when
// the table is full, new connections are silently dropped.
//
// TuneConntrack applies the admin's policy (Settings > Connections). In
// automatic mode it only raises the limit to fit the RAM and replaces the
// 5-day kernel default idle timeout; values set another way are left alone.
// The panel calls it on every start, so settings survive reboots whatever
// sysctl files say. Safe to call repeatedly.
const (
	pMax     = "/proc/sys/net/netfilter/nf_conntrack_max"
	pCount   = "/proc/sys/net/netfilter/nf_conntrack_count"
	pBuckets = "/sys/module/nf_conntrack/parameters/hashsize"
	pIdle    = "/proc/sys/net/netfilter/nf_conntrack_tcp_timeout_established"
)

func TuneConntrack() {
	if _, err := os.Stat(pMax); err != nil {
		_ = exec.Command("modprobe", "nf_conntrack").Run()
	}
	p := currentPolicy()
	cur := readInt(pMax)
	want := p.Max
	if want == 0 {
		want = ConntrackTarget(memMiB())
		if cur >= want { // automatic mode never lowers a limit
			want = cur
		}
	}
	if cur > 0 && cur != want && writeInt(pMax, want) {
		log.Printf("conntrack: table limit %d -> %d", cur, want)
	}
	// A hash table about a quarter of the limit keeps lookups short.
	// Resizing rehashes the live table once; it does not drop anything.
	if b := readInt(pBuckets); b > 0 && b != want/4 && (p.Max != 0 || b < want/4) {
		writeInt(pBuckets, want/4)
	}
	idle := readInt(pIdle)
	switch {
	case p.IdleTimeout != 0 && idle != p.IdleTimeout:
		if writeInt(pIdle, p.IdleTimeout) {
			log.Printf("conntrack: idle timeout %ds -> %ds", idle, p.IdleTimeout)
		}
	case p.IdleTimeout == 0 && idle == kernelDefaultTCP:
		writeInt(pIdle, autoTCPIdle)
	}
}

// ConntrackNow reads the live state of the connection table.
func ConntrackNow() ConntrackStatus {
	ram := memMiB()
	s := ConntrackStatus{
		Count: readInt(pCount), Max: readInt(pMax), Buckets: readInt(pBuckets),
		IdleTimeout: readInt(pIdle), AutoMax: ConntrackTarget(ram), RAMMiB: ram, EntryBytes: conntrackEntryB,
	}
	s.Supported = s.Max > 0
	return s
}

// MemMiB is the machine's RAM in MiB (0 if unknown).
func MemMiB() int { return memMiB() }

func memMiB() int {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			kb, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), " kB"))
			return kb / 1024
		}
	}
	return 0
}

func readInt(p string) int {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

func writeInt(p string, n int) bool {
	err := os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644)
	if err != nil {
		log.Printf("conntrack: write %s: %v", p, err)
	}
	return err == nil
}

const pLoose = "/proc/sys/net/netfilter/nf_conntrack_tcp_loose"

// StrictTCP stops the kernel from tracking TCP connections it sees mid-stream
// (it normally adopts them, e.g. after a reboot). Call the returned function
// to put the previous setting back.
func StrictTCP() (restore func()) {
	old := readInt(pLoose)
	if old == 0 {
		return func() {}
	}
	writeInt(pLoose, 0)
	return func() { writeInt(pLoose, old) }
}
