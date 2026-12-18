//go:build !linux

package nft

import (
	"context"
	"math"
	"os"
	"sync"
	"time"

	"portpanel/internal/forwarder"
	"portpanel/internal/model"
)

// Backend is unavailable outside Linux; this stub lets the project build and
// the UI be developed on other systems. With PORTPANEL_DEMO=1 it produces
// synthetic traffic so the live views can be reviewed.
type Backend struct {
	mu    sync.Mutex
	ids   []int64
	total map[int64]model.Traffic
	last  time.Time
}

// New returns the stub backend.
func New() *Backend { return &Backend{total: map[int64]model.Traffic{}} }

func demo() bool { return os.Getenv("PORTPANEL_DEMO") == "1" }

func (b *Backend) Name() string { return model.DefaultBackend }
func (b *Backend) Init(context.Context) error {
	if demo() {
		return nil
	}
	return forwarder.ErrUnavailable
}

func (b *Backend) Apply(_ context.Context, fwds []model.Forward) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ids = b.ids[:0]
	for _, f := range fwds {
		b.ids = append(b.ids, f.ID)
	}
	b.total = map[int64]model.Traffic{}
	return nil
}

func (b *Backend) Counters() (map[int64]model.Traffic, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !demo() {
		return map[int64]model.Traffic{}, nil
	}
	now := time.Now()
	dt := now.Sub(b.last).Seconds()
	if b.last.IsZero() || dt > 10 {
		dt = 1
	}
	b.last = now
	out := make(map[int64]model.Traffic, len(b.ids))
	for i, id := range b.ids {
		if i%4 == 3 { // some forwards idle
			out[id] = b.total[id]
			continue
		}
		w := math.Sin(float64(now.UnixMilli())/9000+float64(i)) + 1.3
		t := b.total[id]
		t.Down += uint64(dt * w * float64(2+i%3) * 1.8e6)
		t.Up += uint64(dt * w * float64(1+i%2) * 2.4e5)
		b.total[id] = t
		out[id] = t
	}
	return out, nil
}

func (b *Backend) DropConnections(context.Context, int64) error { return nil }
func (b *Backend) SetRetired([]string)                          {}
func (b *Backend) DropTo(context.Context, string) error         { return nil }
func (b *Backend) Healthy(context.Context) error                { return nil }
func (b *Backend) Teardown(context.Context) error               { return nil }
func (b *Backend) Close() error                                 { return nil }
