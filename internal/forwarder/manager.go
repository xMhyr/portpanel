package forwarder

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"portpanel/internal/model"
)

// Manager routes forwards to their backends.
type Manager struct {
	backends map[string]Backend
	order    []string
}

// NewManager creates a manager with the given backends; the first is default.
func NewManager(bs ...Backend) *Manager {
	m := &Manager{backends: map[string]Backend{}}
	for _, b := range bs {
		m.backends[b.Name()] = b
		m.order = append(m.order, b.Name())
	}
	return m
}

// Names lists registered backends.
func (m *Manager) Names() []string { return append([]string(nil), m.order...) }

// Has reports whether a backend is registered.
func (m *Manager) Has(name string) bool { _, ok := m.backends[name]; return ok }

// Get returns a backend by name.
func (m *Manager) Get(name string) (Backend, bool) { b, ok := m.backends[name]; return b, ok }

// Init initialises all backends.
func (m *Manager) Init(ctx context.Context) error {
	var errs []error
	for _, n := range m.order {
		if err := m.backends[n].Init(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
		}
	}
	return errors.Join(errs...)
}

// Apply pushes the full desired state: every backend receives exactly its
// enabled forwards (possibly none, which clears it).
func (m *Manager) Apply(ctx context.Context, all []model.Forward) error {
	per := map[string][]model.Forward{}
	for _, f := range all {
		if !f.Enabled {
			continue
		}
		if _, ok := m.backends[f.Backend]; !ok {
			return fmt.Errorf("forward %d: unknown backend %q", f.ID, f.Backend)
		}
		per[f.Backend] = append(per[f.Backend], f)
	}
	var errs []error
	for _, n := range m.order {
		fw := per[n]
		sort.Slice(fw, func(i, j int) bool { return fw[i].ID < fw[j].ID })
		if err := m.backends[n].Apply(ctx, fw); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
		}
	}
	return errors.Join(errs...)
}

// Counters merges counters of all backends.
func (m *Manager) Counters() (map[int64]model.Traffic, error) {
	out := map[int64]model.Traffic{}
	var errs []error
	for _, n := range m.order {
		c, err := m.backends[n].Counters()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for id, t := range c {
			out[id] = t
		}
	}
	return out, errors.Join(errs...)
}

// DropConnections terminates flows of a forward on its backend.
func (m *Manager) DropConnections(ctx context.Context, f model.Forward) error {
	b, ok := m.backends[f.Backend]
	if !ok {
		return nil
	}
	return b.DropConnections(ctx, f.ID)
}

// SetRetired passes the retired addresses to every backend that supports
// them; call Apply afterwards.
func (m *Manager) SetRetired(ips []string) {
	for _, n := range m.order {
		if r, ok := m.backends[n].(Retirer); ok {
			r.SetRetired(ips)
		}
	}
}

// DropTo forgets connections opened to ip on every backend that can.
func (m *Manager) DropTo(ctx context.Context, ip string) error {
	var errs []error
	for _, n := range m.order {
		if r, ok := m.backends[n].(Retirer); ok {
			errs = append(errs, r.DropTo(ctx, ip))
		}
	}
	return errors.Join(errs...)
}

// Healthy checks every backend.
func (m *Manager) Healthy(ctx context.Context) error {
	var errs []error
	for _, n := range m.order {
		if err := m.backends[n].Healthy(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
		}
	}
	return errors.Join(errs...)
}

// Teardown removes all installed state.
func (m *Manager) Teardown(ctx context.Context) error {
	var errs []error
	for _, n := range m.order {
		errs = append(errs, m.backends[n].Teardown(ctx))
	}
	return errors.Join(errs...)
}

// Close releases resources.
func (m *Manager) Close() {
	for _, b := range m.backends {
		_ = b.Close()
	}
}
