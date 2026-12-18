// Package events is a tiny in-process publish/subscribe bus.
//
// Notifiers (Telegram bot, webhooks, ...) and policies (quota, expiry) plug
// in here without the core knowing about them.
package events

import (
	"sync"
	"time"
)

// Type of an event.
type Type string

const (
	ForwardCreated      Type = "forward.created"
	ForwardUpdated      Type = "forward.updated"
	ForwardDeleted      Type = "forward.deleted"
	ForwardEnabled      Type = "forward.enabled"
	ForwardDisabled     Type = "forward.disabled"
	TrafficReset        Type = "traffic.reset"
	BackupRestored      Type = "backup.restored"
	LoginSuccess        Type = "auth.login"
	LoginFailed         Type = "auth.failed"
	EngineRepaired      Type = "engine.repaired"
	EngineError         Type = "engine.error"
	ForwardingRestarted Type = "forwarding.restarted"
	IPsRetired          Type = "ips.retired"
	RetiredRemoved      Type = "ips.retired_removed"
)

// Event is something that happened.
type Event struct {
	Type      Type      `json:"type"`
	Time      time.Time `json:"time"`
	ForwardID int64     `json:"forward_id,omitempty"`
	Message   string    `json:"message,omitempty"`
}

// Bus delivers events to handlers asynchronously.
type Bus struct {
	mu       sync.RWMutex
	handlers []func(Event)
}

// Subscribe registers a handler. Handlers must not block for long.
func (b *Bus) Subscribe(h func(Event)) {
	b.mu.Lock()
	b.handlers = append(b.handlers, h)
	b.mu.Unlock()
}

// Publish sends an event to all handlers.
func (b *Bus) Publish(e Event) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	b.mu.RLock()
	hs := b.handlers
	b.mu.RUnlock()
	for _, h := range hs {
		go h(e)
	}
}
