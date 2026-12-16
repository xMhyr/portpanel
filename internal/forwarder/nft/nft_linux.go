//go:build linux

package nft

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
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
	nft  string
	ct   string
}

// New returns the nftables backend.
func New() *Backend {
	return &Backend{tbl: &nftables.Table{Name: TableName, Family: nftables.TableFamilyIPv4}}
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
	script, err := Render(fwds)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	cmd := exec.CommandContext(ctx, b.nft, "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("nft: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Counters implements forwarder.Backend using netlink (no process spawn).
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
	conn := b.conn
	b.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("not initialised")
	}
	if _, err := conn.ListTableOfFamily(TableName, nftables.TableFamilyIPv4); err != nil {
		return fmt.Errorf("table missing: %w", err)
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
