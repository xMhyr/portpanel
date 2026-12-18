//go:build linux

package nft

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/google/nftables"

	"portpanel/internal/forwarder"
	"portpanel/internal/hostcompat"
	"portpanel/internal/model"
)

// Backend is the nftables engine.
type Backend struct {
	mu   sync.Mutex
	conn *nftables.Conn // lasting netlink socket, reused for counter reads
	tbl  *nftables.Table
	ntbl *nftables.Table
	nft  string
	ip   string
	ct   string
	// fast path state: wanted unless PORTPANEL_FASTPATH=0; disabled after the
	// kernel refuses it once (old kernel, missing module).
	fastOff bool
	fastOn  bool
	retired []string // see Options.Retired; applied on the next Apply
}

// SetRetired implements forwarder.Retirer.
func (b *Backend) SetRetired(ips []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.retired = append([]string(nil), ips...)
}

// DropTo implements forwarder.Retirer: it forgets every tracked connection
// opened to ip, fast-path entries included.
func (b *Backend) DropTo(ctx context.Context, ip string) error {
	if b.ct == "" {
		return fmt.Errorf("conntrack tool not found (apt install conntrack)")
	}
	out, err := exec.CommandContext(ctx, b.ct, "-D", "--orig-dst", ip).CombinedOutput()
	if err != nil && !bytes.Contains(out, []byte("0 flow entries")) {
		return fmt.Errorf("conntrack: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// New returns the nftables backend.
func New() *Backend {
	return &Backend{
		tbl:     &nftables.Table{Name: TableName, Family: nftables.TableFamilyIPv4},
		ntbl:    &nftables.Table{Name: TableName, Family: nftables.TableFamilyNetdev},
		fastOff: os.Getenv("PORTPANEL_FASTPATH") == "0",
	}
}

// Name implements forwarder.Backend.
func (b *Backend) Name() string { return model.DefaultBackend }

// Init implements forwarder.Backend.
func (b *Backend) Init(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, err := exec.LookPath("nft")
	if err != nil {
		return fmt.Errorf("%w: nft binary not found (apt install nftables)", forwarder.ErrUnavailable)
	}
	b.nft = p
	b.ct, _ = exec.LookPath("conntrack") // optional
	b.ip, _ = exec.LookPath("ip")
	if b.conn == nil {
		c, err := nftables.New(nftables.AsLasting())
		if err != nil {
			return fmt.Errorf("netlink: %w", err)
		}
		b.conn = c
	}
	return hostcompat.Ensure(ctx, MarkBase, MarkMask)
}

// Apply implements forwarder.Backend.
func (b *Backend) Apply(ctx context.Context, fwds []model.Forward) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	opt := Options{Retired: b.retired}
	if !b.fastOff {
		opt.Fast, opt.Devices = true, b.devices(ctx, fwds)
	}
	script, err := Render(fwds, opt)
	if err != nil {
		return err
	}
	err = b.run(ctx, script)
	if err != nil && opt.Fast {
		// The kernel refused the fast path: keep forwarding on the plain path.
		log.Printf("nft: fast path unavailable, using the standard path: %v", err)
		b.fastOff = true
		if script, err = Render(fwds, Options{Retired: b.retired}); err != nil {
			return err
		}
		err = b.run(ctx, script)
		opt.Fast = false
	}
	if err == nil && opt.Fast != b.fastOn {
		b.fastOn = opt.Fast
		log.Printf("nft: fast path %s", map[bool]string{true: "on (" + strings.Join(opt.Devices, ", ") + ")", false: "off"}[opt.Fast])
	}
	return err
}

func (b *Backend) run(ctx context.Context, script string) error {
	cmd := exec.CommandContext(ctx, b.nft, "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("nft: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// devices returns the interfaces traffic of the forwards can enter or leave
// by: every physical NIC, the default-route devices and the devices that
// lead to each target. The fast path and its counters cover exactly these.
func (b *Backend) devices(ctx context.Context, fwds []model.Forward) []string {
	set := map[string]bool{}
	if ents, err := os.ReadDir("/sys/class/net"); err == nil {
		for _, e := range ents {
			n := e.Name()
			if _, err := os.Stat(filepath.Join("/sys/class/net", n, "device")); err == nil {
				set[n] = true
			}
		}
	}
	if b.ip != "" {
		parse := func(out []byte) {
			f := strings.Fields(string(out))
			for i := 0; i+1 < len(f); i++ {
				if f[i] == "dev" {
					set[f[i+1]] = true
				}
			}
		}
		if out, err := exec.CommandContext(ctx, b.ip, "-o", "-4", "route", "show", "default").Output(); err == nil {
			parse(out)
		}
		seen := map[string]bool{}
		for _, f := range fwds {
			if seen[f.TargetIP] {
				continue
			}
			seen[f.TargetIP] = true
			if out, err := exec.CommandContext(ctx, b.ip, "-o", "-4", "route", "get", f.TargetIP).Output(); err == nil {
				parse(out)
			}
		}
	}
	delete(set, "lo")
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// Counters implements forwarder.Backend using netlink (no process spawn).
// Slow-path counters live in the ip table, fast-path ones in the netdev table;
// a forward has counters in exactly one of them.
func (b *Backend) Counters() (map[int64]model.Traffic, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil {
		return nil, fmt.Errorf("not initialised")
	}
	objs, err := b.conn.GetObjects(b.tbl)
	if err != nil {
		return nil, err
	}
	if b.fastOn {
		nobjs, err := b.conn.GetObjects(b.ntbl)
		if err != nil {
			return nil, err
		}
		objs = append(objs, nobjs...)
	}
	out := make(map[int64]model.Traffic, len(objs)/2)
	for _, o := range objs {
		c, ok := o.(*nftables.CounterObj)
		if !ok {
			continue
		}
		id, up, ok := parseCounterName(c.Name)
		if !ok {
			continue
		}
		t := out[id]
		if up {
			t.Up = c.Bytes
		} else {
			t.Down = c.Bytes
		}
		out[id] = t
	}
	return out, nil
}

// DropConnections implements forwarder.Backend.
func (b *Backend) DropConnections(ctx context.Context, id int64) error {
	if b.ct == "" {
		return nil
	}
	out, err := exec.CommandContext(ctx, b.ct, "-D", "--mark", fmt.Sprintf("%d", Mark(id))).CombinedOutput()
	if err != nil && !bytes.Contains(out, []byte("0 flow entries")) {
		return fmt.Errorf("conntrack: %v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// ActiveConnections implements forwarder.ConnCounter (future UI feature).
func (b *Backend) ActiveConnections() (map[int64]int, error) {
	return nil, fmt.Errorf("not implemented")
}

// Healthy implements forwarder.Backend.
func (b *Backend) Healthy(ctx context.Context) error {
	b.mu.Lock()
	conn, fast := b.conn, b.fastOn
	b.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("not initialised")
	}
	if _, err := conn.ListTableOfFamily(TableName, nftables.TableFamilyIPv4); err != nil {
		return fmt.Errorf("table missing: %w", err)
	}
	if fast {
		if _, err := conn.ListTableOfFamily(TableName, nftables.TableFamilyNetdev); err != nil {
			return fmt.Errorf("counting table missing: %w", err)
		}
	}
	return hostcompat.Check(ctx, MarkBase, MarkMask)
}

// Teardown implements forwarder.Backend.
func (b *Backend) Teardown(ctx context.Context) error {
	nft := b.nft
	if nft == "" {
		nft = "nft"
	}
	_ = exec.CommandContext(ctx, nft, "delete", "table", "ip", TableName).Run()
	_ = exec.CommandContext(ctx, nft, "delete", "table", "netdev", TableName).Run()
	return hostcompat.Remove(ctx, MarkBase, MarkMask)
}

// Close implements forwarder.Backend.
func (b *Backend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil {
		err := b.conn.CloseLasting()
		b.conn = nil
		return err
	}
	return nil
}
