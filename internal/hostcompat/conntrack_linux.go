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
// the table is full, new connections are silently dropped. TuneConntrack
// raises the limit to fit the machine's RAM (256 entries per MiB, about 8%
// of RAM if the table were ever full) and shortens the idle timeout of
// established TCP connections to 6 hours. Values an admin set higher (or a
// timeout set to anything but the kernel default) are left alone.
const (
	defaultTCPEstablished = 432000 // kernel default, 5 days
	tunedTCPEstablished   = 21600  // 6 hours
)

// TuneConntrack is safe to call repeatedly.
func TuneConntrack() {
	if _, err := os.Stat("/proc/sys/net/netfilter/nf_conntrack_max"); err != nil {
		_ = exec.Command("modprobe", "nf_conntrack").Run()
	}
	want := ConntrackTarget(memMiB())
	if cur := readInt("/proc/sys/net/netfilter/nf_conntrack_max"); cur > 0 && cur < want {
		if writeInt("/proc/sys/net/netfilter/nf_conntrack_max", want) {
			log.Printf("conntrack: table limit raised from %d to %d", cur, want)
		}
	}
	// A hash table about a quarter of the limit keeps lookups short.
	if cur := readInt("/sys/module/nf_conntrack/parameters/hashsize"); cur > 0 && cur < want/4 {
		writeInt("/sys/module/nf_conntrack/parameters/hashsize", want/4)
	}
	if readInt("/proc/sys/net/netfilter/nf_conntrack_tcp_timeout_established") == defaultTCPEstablished {
		writeInt("/proc/sys/net/netfilter/nf_conntrack_tcp_timeout_established", tunedTCPEstablished)
	}
}

// ConntrackTarget is the table limit for a machine with the given RAM.
func ConntrackTarget(mib int) int {
	n := mib * 256
	if n < 65536 {
		n = 65536
	}
	if n > 1048576 {
		n = 1048576
	}
	return n
}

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
	return os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644) == nil
}
