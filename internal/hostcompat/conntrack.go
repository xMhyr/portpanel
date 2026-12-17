package hostcompat

import (
	"fmt"
	"sync"
)

// ConntrackPolicy is what the admin chose for the kernel's connection table.
// Zero means automatic.
type ConntrackPolicy struct {
	// Max is the number of connections the kernel tracks at once; new
	// connections are dropped when the table is full.
	Max int `json:"max"`
	// IdleTimeout is how long, in seconds, an established TCP connection that
	// passes no packets is kept before it is forgotten.
	IdleTimeout int `json:"idle_timeout"`
}

// ConntrackStatus is the live state of the connection table.
type ConntrackStatus struct {
	Supported   bool `json:"supported"`
	Count       int  `json:"count"`
	Max         int  `json:"max"`
	Buckets     int  `json:"buckets"`
	IdleTimeout int  `json:"idle_timeout"`
	AutoMax     int  `json:"auto_max"` // what automatic mode picks on this machine
	RAMMiB      int  `json:"ram_mib"`
	// EntryBytes is the memory one tracked connection takes, for estimates.
	EntryBytes int `json:"entry_bytes"`
}

// Limits for admin-chosen values.
const (
	MinConntrackMax  = 16384
	MaxConntrackMax  = 4194304
	MinIdleTimeout   = 300    // 5 minutes
	MaxIdleTimeout   = 432000 // 5 days, the kernel default
	conntrackEntryB  = 330    // slab object (~320 B) + its share of the hash table
	maxConntrackRAM  = 0.5    // a full table may use at most half the RAM
	autoTCPIdle      = 21600  // automatic idle timeout replaces the 5-day default
	kernelDefaultTCP = 432000
)

var (
	policyMu sync.Mutex
	policy   ConntrackPolicy
)

// SetConntrackPolicy sets the policy used by TuneConntrack.
func SetConntrackPolicy(p ConntrackPolicy) {
	policyMu.Lock()
	policy = p
	policyMu.Unlock()
}

func currentPolicy() ConntrackPolicy {
	policyMu.Lock()
	defer policyMu.Unlock()
	return policy
}

// Validate checks a policy against the machine's memory (ramMiB, 0 = unknown).
func (p ConntrackPolicy) Validate(ramMiB int) error {
	if p.Max != 0 {
		if p.Max < MinConntrackMax || p.Max > MaxConntrackMax {
			return fmt.Errorf("the connection limit must be between %d and %d", MinConntrackMax, MaxConntrackMax)
		}
		if ramMiB > 0 && float64(p.Max)*conntrackEntryB > float64(ramMiB)*1048576*maxConntrackRAM {
			return fmt.Errorf("%d connections would need about %d MB when full, more than half of this server's %d MB of RAM",
				p.Max, p.Max*conntrackEntryB/1000000, ramMiB)
		}
	}
	if p.IdleTimeout != 0 && (p.IdleTimeout < MinIdleTimeout || p.IdleTimeout > MaxIdleTimeout) {
		return fmt.Errorf("the idle timeout must be between %d and %d seconds", MinIdleTimeout, MaxIdleTimeout)
	}
	return nil
}

// ConntrackTarget is the automatic table limit for a machine with the given
// RAM: 256 entries per MiB (about 8% of RAM if the table were ever full).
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
