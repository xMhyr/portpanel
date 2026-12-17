//go:build !linux

package hostcompat

import "os"

// Outside Linux there is no connection table; with PORTPANEL_DEMO=1 a
// fake one reflects the policy so the settings page can be reviewed.

func TuneConntrack() {}

func ConntrackNow() ConntrackStatus {
	if os.Getenv("PORTPANEL_DEMO") != "1" {
		return ConntrackStatus{}
	}
	p := currentPolicy()
	s := ConntrackStatus{Supported: true, Count: 165216, Max: 262144, IdleTimeout: 7200,
		AutoMax: ConntrackTarget(2048), RAMMiB: 2048, EntryBytes: conntrackEntryB}
	if p.Max != 0 {
		s.Max = p.Max
	}
	if p.IdleTimeout != 0 {
		s.IdleTimeout = p.IdleTimeout
	}
	s.Buckets = s.Max / 4
	return s
}

func MemMiB() int {
	if os.Getenv("PORTPANEL_DEMO") == "1" {
		return 2048
	}
	return 0
}

func StrictTCP() (restore func()) { return func() {} }
