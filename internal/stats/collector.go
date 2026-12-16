// Package stats turns raw engine counters into live rates and persistent
// totals, and streams them to viewers.
package stats

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"portpanel/internal/db"
	"portpanel/internal/model"
	"portpanel/internal/sysinfo"
)

const (
	fastTick   = time.Second     // while someone is watching
	slowTick   = 5 * time.Second // otherwise: only totals are kept
	flushEvery = 30 * time.Second

	keyServerRX      = "server_rx"
	keyServerTX      = "server_tx"
	keyServerResetAt = "server_reset_at"
	keySnapshot      = "counter_snapshot"
)

// Source provides cumulative counters per forward.
type Source interface {
	Counters() (map[int64]model.Traffic, error)
}

// Collector keeps traffic accounting.
//
// Kernel counters are volatile (reset on reboot and on every rule reload),
// so only deltas are accumulated: total = base (persisted) + pending
// (not yet flushed to disk).
type Collector struct {
	mu      sync.Mutex
	db      *db.DB
	src     Source
	sampler *sysinfo.Sampler
	hub     *Hub
	log     *slog.Logger

	last    map[int64]model.Traffic
	base    map[int64]model.Traffic
	pending map[int64]model.Traffic
	rate    map[int64]model.Traffic
	lastAt  time.Time

	netInit    bool
	netLast    sysinfo.NetCounters
	netBase    model.Traffic // Up = TX, Down = RX
	netPending model.Traffic
	netRate    model.Traffic
	netResetAt int64

	lastFlush time.Time
}

// New creates a collector.
func New(d *db.DB, src Source, sampler *sysinfo.Sampler, hub *Hub, log *slog.Logger) *Collector {
	c := &Collector{
		db: d, src: src, sampler: sampler, hub: hub, log: log,
		last: map[int64]model.Traffic{}, base: map[int64]model.Traffic{},
		pending: map[int64]model.Traffic{}, rate: map[int64]model.Traffic{},
		lastFlush: time.Now(),
	}
	ctx := context.Background()
	c.netBase.Down = uint64(d.GetInt(ctx, keyServerRX, 0))
	c.netBase.Up = uint64(d.GetInt(ctx, keyServerTX, 0))
	c.netResetAt = d.GetInt(ctx, keyServerResetAt, 0)
	c.loadSnapshot(ctx)
	return c
}

// snapshot is the last raw kernel counters already accounted for. Kernel
// counters survive a panel restart (but not a reboot), so without it the
// first read after a restart would count everything again.
type snapshot struct {
	Boot string              `json:"boot"`
	FW   map[int64][2]uint64 `json:"fw"`
	Net  [2]uint64           `json:"net"` // rx, tx
}

func (c *Collector) loadSnapshot(ctx context.Context) {
	var s snapshot
	if json.Unmarshal([]byte(c.db.Get(ctx, keySnapshot, "")), &s) != nil {
		return
	}
	if s.Boot == "" || s.Boot != sysinfo.BootID() {
		return // rebooted: kernel counters started from zero
	}
	for id, v := range s.FW {
		c.last[id] = model.Traffic{Up: v[0], Down: v[1]}
	}
	c.netLast = sysinfo.NetCounters{RX: s.Net[0], TX: s.Net[1]}
	c.netInit = true
}

func (c *Collector) snapshotLocked() string {
	s := snapshot{Boot: sysinfo.BootID(), FW: make(map[int64][2]uint64, len(c.last)),
		Net: [2]uint64{c.netLast.RX, c.netLast.TX}}
	for id, t := range c.last {
		s.FW[id] = [2]uint64{t.Up, t.Down}
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// SetForwards refreshes the known forwards and their persisted totals.
func (c *Collector) SetForwards(fwds []model.Forward) {
	c.mu.Lock()
	defer c.mu.Unlock()
	nb := make(map[int64]model.Traffic, len(fwds))
	for _, f := range fwds {
		nb[f.ID] = model.Traffic{Up: uint64(f.Upload), Down: uint64(f.Download)}
	}
	for id := range c.pending {
		if _, ok := nb[id]; !ok {
			delete(c.pending, id)
			delete(c.last, id)
			delete(c.rate, id)
		}
	}
	c.base = nb
}

// Checkpoint reads counters, then runs apply (which may reset the engine's
// counters) without losing any bytes in between.
func (c *Collector) Checkpoint(apply func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readLocked(time.Now())
	if err := apply(); err != nil {
		return err
	}
	// The engine's counters restarted from zero: persist totals and the new
	// (empty) snapshot right away so a crash cannot mix old and new counters.
	c.last = map[int64]model.Traffic{}
	c.flushLocked(context.Background())
	return nil
}

func (c *Collector) readLocked(now time.Time) {
	cur, err := c.src.Counters()
	if err != nil {
		c.log.Debug("read counters", "err", err)
	}
	dt := now.Sub(c.lastAt).Seconds()
	c.lastAt = now
	for id := range c.base {
		n := cur[id]
		p := c.last[id]
		d := model.Traffic{Up: delta(n.Up, p.Up), Down: delta(n.Down, p.Down)}
		c.last[id] = n
		if d.Up != 0 || d.Down != 0 {
			pd := c.pending[id]
			pd.Up += d.Up
			pd.Down += d.Down
			c.pending[id] = pd
		}
		if dt > 0 && dt < 60 {
			c.rate[id] = model.Traffic{Up: uint64(float64(d.Up) / dt), Down: uint64(float64(d.Down) / dt)}
		} else {
			c.rate[id] = model.Traffic{}
		}
	}

	n := c.sampler.Net()
	if c.netInit {
		d := model.Traffic{Up: delta(n.TX, c.netLast.TX), Down: delta(n.RX, c.netLast.RX)}
		c.netPending.Up += d.Up
		c.netPending.Down += d.Down
		if dt > 0 && dt < 60 {
			c.netRate = model.Traffic{Up: uint64(float64(d.Up) / dt), Down: uint64(float64(d.Down) / dt)}
		}
	}
	c.netLast, c.netInit = n, true
}

// delta handles counter resets (reboot, rule reload): a smaller value means
// the counter restarted from zero.
func delta(cur, prev uint64) uint64 {
	if cur >= prev {
		return cur - prev
	}
	return cur
}

// Totals returns persisted+pending totals per forward.
func (c *Collector) Totals() map[int64]model.Traffic {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[int64]model.Traffic, len(c.base))
	for id, b := range c.base {
		p := c.pending[id]
		out[id] = model.Traffic{Up: b.Up + p.Up, Down: b.Down + p.Down}
	}
	return out
}

// ResetForward zeroes totals of one forward (or all when id == 0).
// persist is called under the lock so no delta slips in between.
func (c *Collector) ResetForward(id int64, persist func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := persist(); err != nil {
		return err
	}
	if id == 0 {
		for k := range c.base {
			c.base[k] = model.Traffic{}
		}
		c.pending = map[int64]model.Traffic{}
		return nil
	}
	if _, ok := c.base[id]; ok {
		c.base[id] = model.Traffic{}
	}
	delete(c.pending, id)
	return nil
}

// ResetServer zeroes the server-wide interface totals.
func (c *Collector) ResetServer(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().Unix()
	if err := c.db.Set(ctx, map[string]string{keyServerRX: "0", keyServerTX: "0",
		keyServerResetAt: strconv.FormatInt(now, 10)}); err != nil {
		return err
	}
	c.netBase, c.netPending, c.netResetAt = model.Traffic{}, model.Traffic{}, now
	return nil
}

// Flush persists pending deltas.
func (c *Collector) Flush(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.flushLocked(ctx)
}

func (c *Collector) flushLocked(ctx context.Context) {
	c.lastFlush = time.Now()
	if len(c.pending) > 0 {
		if err := c.db.AddTraffic(ctx, c.pending); err != nil {
			c.log.Error("flush traffic", "err", err)
			return
		}
		for id, p := range c.pending {
			b := c.base[id]
			b.Up += p.Up
			b.Down += p.Down
			c.base[id] = b
		}
		c.pending = map[int64]model.Traffic{}
	}
	// server totals and the raw-counter snapshot are written together
	nb := model.Traffic{Up: c.netBase.Up + c.netPending.Up, Down: c.netBase.Down + c.netPending.Down}
	if err := c.db.Set(ctx, map[string]string{
		keyServerRX: strconv.FormatUint(nb.Down, 10),
		keyServerTX: strconv.FormatUint(nb.Up, 10),
		keySnapshot: c.snapshotLocked(),
	}); err != nil {
		c.log.Error("flush server traffic", "err", err)
		return
	}
	c.netBase, c.netPending = nb, model.Traffic{}
}

// Frame is one live update sent to the browser.
// Per-forward values are compact arrays: [upRate, downRate, upTotal, downTotal].
type Frame struct {
	T       int64                `json:"t"`
	Sys     *sysinfo.Snapshot    `json:"sys,omitempty"`
	Net     [4]uint64            `json:"net"` // txRate, rxRate, txTotal, rxTotal
	NetFrom int64                `json:"net_from"`
	FW      map[string][4]uint64 `json:"fw"`
	FWTotal [4]uint64            `json:"fw_total"`
}

func (c *Collector) frameLocked(now time.Time, withSys bool) Frame {
	f := Frame{T: now.UnixMilli(), FW: make(map[string][4]uint64, len(c.base)), NetFrom: c.netResetAt}
	if withSys {
		s := c.sampler.Sample()
		f.Sys = &s
	}
	f.Net = [4]uint64{c.netRate.Up, c.netRate.Down,
		c.netBase.Up + c.netPending.Up, c.netBase.Down + c.netPending.Down}
	for id, b := range c.base {
		p, r := c.pending[id], c.rate[id]
		v := [4]uint64{r.Up, r.Down, b.Up + p.Up, b.Down + p.Down}
		f.FW[strconv.FormatInt(id, 10)] = v
		for i := range v {
			f.FWTotal[i] += v[i]
		}
	}
	return f
}

// Run is the collection loop. It ends (with a final flush) when ctx is done.
func (c *Collector) Run(ctx context.Context) {
	c.mu.Lock()
	c.readLocked(time.Now()) // establish baselines
	c.sampler.Sample()       // prime CPU delta
	c.mu.Unlock()

	timer := time.NewTimer(slowTick)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			c.Flush(context.Background())
			return
		case <-timer.C:
		case <-c.hub.wake:
		}
		now := time.Now()
		viewers := c.hub.Count() > 0

		c.mu.Lock()
		c.readLocked(now)
		var msg []byte
		if viewers {
			msg, _ = json.Marshal(c.frameLocked(now, true))
		}
		if now.Sub(c.lastFlush) >= flushEvery {
			c.flushLocked(ctx)
		}
		c.mu.Unlock()

		if msg != nil {
			c.hub.Broadcast(msg)
		}
		next := slowTick
		if viewers {
			next = fastTick
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(next)
	}
}
