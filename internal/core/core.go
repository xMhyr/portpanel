// Package core is the service layer: every change to forwards goes through
// here, whether it comes from the web API, the CLI, or (later) a remote
// master panel or a policy such as quota/expiry.
package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"portpanel/internal/db"
	"portpanel/internal/events"
	"portpanel/internal/forwarder"
	"portpanel/internal/hostcompat"
	"portpanel/internal/model"
	"portpanel/internal/stats"
	"portpanel/internal/sysinfo"
)

const healthEvery = 30 * time.Second

// Service owns forwards and keeps the data plane in sync with the database.
type Service struct {
	mu   sync.Mutex
	db   *db.DB
	mgr  *forwarder.Manager
	col  *stats.Collector
	bus  *events.Bus
	log  *slog.Logger
	data string // data directory (for automatic backups)

	panelPort int

	retired     []string       // see retired.go; guarded by mu
	retiredGone map[string]int // health checks each retired IP has been off the server

	engMu    sync.RWMutex
	engErr   string
	engReady bool
}

// New creates the service.
func New(d *db.DB, mgr *forwarder.Manager, col *stats.Collector, bus *events.Bus, log *slog.Logger, dataDir string, panelPort int) *Service {
	return &Service{db: d, mgr: mgr, col: col, bus: bus, log: log, data: dataDir, panelPort: panelPort}
}

// Start initialises engines, applies the stored forwards and starts the
// self-healing loop. Engine failures do not stop the panel: they are shown
// in the UI instead.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fwds, err := s.db.ListForwards(ctx)
	if err != nil {
		return err
	}
	s.col.SetForwards(fwds)
	s.retired = s.loadRetired(ctx)
	s.mgr.SetRetired(s.retired)
	if err := s.mgr.Init(ctx); err != nil {
		s.setEngine(err)
		s.log.Error("engine init", "err", err)
	} else if err := s.applyLocked(ctx, fwds); err != nil {
		s.setEngine(err)
		s.log.Error("apply", "err", err)
	} else {
		s.setEngine(nil)
	}
	go s.healthLoop(ctx)
	return nil
}

func (s *Service) setEngine(err error) {
	s.engMu.Lock()
	defer s.engMu.Unlock()
	if err != nil {
		s.engErr, s.engReady = err.Error(), false
	} else {
		s.engErr, s.engReady = "", true
	}
}

// EngineStatus returns whether the data plane is healthy and the last error.
func (s *Service) EngineStatus() (bool, string) {
	s.engMu.RLock()
	defer s.engMu.RUnlock()
	return s.engReady, s.engErr
}

// healthLoop repairs our rules if another tool (Docker restart, ufw reload,
// a manual "nft flush ruleset") removed them.
func (s *Service) healthLoop(ctx context.Context) {
	t := time.NewTicker(healthEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.pruneRetired(ctx)
		if err := s.mgr.Healthy(ctx); err == nil {
			ready, _ := s.EngineStatus()
			if ready {
				continue
			}
		} else {
			s.log.Warn("engine unhealthy, repairing", "err", err)
		}
		s.mu.Lock()
		err := s.mgr.Init(ctx)
		if err == nil {
			var fwds []model.Forward
			if fwds, err = s.db.ListForwards(ctx); err == nil {
				err = s.applyLocked(ctx, fwds)
			}
		}
		s.mu.Unlock()
		s.setEngine(err)
		if err != nil {
			s.bus.Publish(events.Event{Type: events.EngineError, Message: err.Error()})
		} else {
			s.bus.Publish(events.Event{Type: events.EngineRepaired})
		}
	}
}

func (s *Service) applyLocked(ctx context.Context, fwds []model.Forward) error {
	return s.col.Checkpoint(func() error { return s.mgr.Apply(ctx, fwds) })
}

// List returns all forwards with live totals.
func (s *Service) List(ctx context.Context) ([]model.Forward, error) {
	fwds, err := s.db.ListForwards(ctx)
	if err != nil {
		return nil, err
	}
	tot := s.col.Totals()
	for i := range fwds {
		if t, ok := tot[fwds[i].ID]; ok {
			fwds[i].Upload, fwds[i].Download = int64(t.Up), int64(t.Down)
		}
	}
	return fwds, nil
}

// Get returns one forward with live totals.
func (s *Service) Get(ctx context.Context, id int64) (model.Forward, error) {
	f, err := s.db.GetForward(ctx, id)
	if err != nil {
		return f, err
	}
	if t, ok := s.col.Totals()[id]; ok {
		f.Upload, f.Download = int64(t.Up), int64(t.Down)
	}
	return f, nil
}

func verr(code, format string, a ...any) error {
	return &model.ValidationError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

// validateLocked checks f against other forwards and the host.
// force skips the "port already used by a local program" check.
func (s *Service) validateLocked(f *model.Forward, all []model.Forward, force bool) error {
	if err := f.Normalize(); err != nil {
		return err
	}
	if !s.mgr.Has(f.Backend) {
		return verr("bad_backend", "unknown backend %q", f.Backend)
	}
	if f.Protocol.HasTCP() && f.ListenPort == s.panelPort {
		return verr("panel_port", "port %d is used by the panel itself", f.ListenPort)
	}
	for _, o := range all {
		if o.ID != f.ID && o.ListenPort == f.ListenPort && o.Protocol.Overlaps(f.Protocol) {
			return verr("port_taken", "port %d is already forwarded by %q", f.ListenPort, label(o))
		}
	}
	if !force && f.Enabled {
		// Our DNAT has no socket, so any listener on the port is another
		// program (sshd, xray, nginx...). DNAT would silently hijack it.
		tcp, udp := sysinfo.ListeningPorts()
		if (f.Protocol.HasTCP() && tcp[f.ListenPort]) || (f.Protocol.HasUDP() && udp[f.ListenPort]) {
			return verr("port_in_use", "port %d is in use by a program on this server; forwarding it would take it over", f.ListenPort)
		}
	}
	return nil
}

func label(f model.Forward) string {
	if f.Name != "" {
		return f.Name
	}
	return fmt.Sprintf("#%d", f.ID)
}

// Create adds a forward.
func (s *Service) Create(ctx context.Context, f model.Forward, force bool) (model.Forward, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return f, err
	}
	f.ID = 0
	f.Upload, f.Download = 0, 0
	if err := s.validateLocked(&f, all, force); err != nil {
		return f, err
	}
	if err := s.db.CreateForward(ctx, &f); err != nil {
		return f, err
	}
	all = append(all, f)
	s.col.SetForwards(all)
	if err := s.applyLocked(ctx, all); err != nil {
		_ = s.db.DeleteForward(ctx, f.ID)
		s.col.SetForwards(all[:len(all)-1])
		return f, fmt.Errorf("apply: %w", err)
	}
	s.bus.Publish(events.Event{Type: events.ForwardCreated, ForwardID: f.ID, Message: label(f)})
	return f, nil
}

// Update edits a forward. Traffic counters are kept.
func (s *Service) Update(ctx context.Context, f model.Forward, force bool) (model.Forward, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateLocked(ctx, f, force)
}

func (s *Service) updateLocked(ctx context.Context, f model.Forward, force bool) (model.Forward, error) {
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return f, err
	}
	idx := -1
	for i, o := range all {
		if o.ID == f.ID {
			idx = i
		}
	}
	if idx < 0 {
		return f, db.ErrNotFound
	}
	old := all[idx]
	// unchanged enabled forward on a busy port: no need to re-check listeners
	if old.Enabled && old.ListenPort == f.ListenPort && old.Protocol == model.Protocol(f.Protocol) {
		force = true
	}
	if err := s.validateLocked(&f, all, force); err != nil {
		return f, err
	}
	if err := s.db.UpdateForward(ctx, &f); err != nil {
		return f, err
	}
	all[idx] = f
	if err := s.applyLocked(ctx, all); err != nil {
		_ = s.db.UpdateForward(ctx, &old)
		return f, fmt.Errorf("apply: %w", err)
	}
	if old.Enabled && !old.SameRoute(f) {
		if err := s.mgr.DropConnections(ctx, old); err != nil {
			s.log.Warn("drop connections", "id", old.ID, "err", err)
		}
	}
	typ := events.ForwardUpdated
	if old.Enabled != f.Enabled {
		typ = map[bool]events.Type{true: events.ForwardEnabled, false: events.ForwardDisabled}[f.Enabled]
	}
	s.bus.Publish(events.Event{Type: typ, ForwardID: f.ID, Message: label(f)})
	return s.withTotals(f), nil
}

func (s *Service) withTotals(f model.Forward) model.Forward {
	if t, ok := s.col.Totals()[f.ID]; ok {
		f.Upload, f.Download = int64(t.Up), int64(t.Down)
	}
	return f
}

// SetEnabled toggles a forward.
func (s *Service) SetEnabled(ctx context.Context, id int64, enabled bool, force bool) (model.Forward, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.db.GetForward(ctx, id)
	if err != nil {
		return f, err
	}
	if f.Enabled == enabled {
		return s.withTotals(f), nil
	}
	f.Enabled = enabled
	return s.updateLocked(ctx, f, force)
}

// Delete removes a forward and cuts its connections.
func (s *Service) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return err
	}
	var old *model.Forward
	rest := all[:0:0]
	for i := range all {
		if all[i].ID == id {
			old = &all[i]
		} else {
			rest = append(rest, all[i])
		}
	}
	if old == nil {
		return db.ErrNotFound
	}
	if err := s.applyLocked(ctx, rest); err != nil {
		return fmt.Errorf("apply: %w", err)
	}
	if err := s.db.DeleteForward(ctx, id); err != nil {
		_ = s.applyLocked(ctx, all)
		return err
	}
	s.col.SetForwards(rest)
	if old.Enabled {
		_ = s.mgr.DropConnections(ctx, *old)
	}
	s.bus.Publish(events.Event{Type: events.ForwardDeleted, ForwardID: id, Message: label(*old)})
	return nil
}

// ResetTraffic zeroes one forward's totals, or all forwards when id == 0.
func (s *Service) ResetTraffic(ctx context.Context, id int64) error {
	err := s.col.ResetForward(id, func() error { return s.db.ResetTraffic(ctx, id) })
	if err == nil {
		s.bus.Publish(events.Event{Type: events.TrafficReset, ForwardID: id})
	}
	return err
}

// ResetServerTraffic zeroes the server-wide totals.
func (s *Service) ResetServerTraffic(ctx context.Context) error {
	return s.col.ResetServer(ctx)
}

// IsNotFound reports a missing forward.
func IsNotFound(err error) bool { return errors.Is(err, db.ErrNotFound) }

// RestartForwarding cuts every forwarded connection and reloads the rules,
// like restarting the forwarding service; clients reconnect at once.
// Returns how many tracked connections were removed.
func (s *Service) RestartForwarding(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.db.ListForwards(ctx)
	if err != nil {
		return 0, err
	}
	before := hostcompat.ConntrackNow().Count
	// While strict, packets of a forgotten connection are not picked up again
	// mid-stream: the client gets a reset and opens a new connection.
	restore := hostcompat.StrictTCP()
	for _, f := range all {
		if f.Enabled {
			_ = s.mgr.DropConnections(ctx, f)
		}
	}
	err = s.applyLocked(ctx, all)
	go func() { time.Sleep(8 * time.Second); restore() }()
	if err != nil {
		return 0, fmt.Errorf("apply: %w", err)
	}
	n := before - hostcompat.ConntrackNow().Count
	if n < 0 {
		n = 0
	}
	s.bus.Publish(events.Event{Type: events.ForwardingRestarted, Message: fmt.Sprintf("%d connections cut", n)})
	return n, nil
}
