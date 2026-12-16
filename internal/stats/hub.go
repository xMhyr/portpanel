package stats

import "sync"

// Hub fans a pre-encoded message out to live viewers (SSE clients).
type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
	wake chan struct{}
}

// NewHub creates a hub.
func NewHub() *Hub {
	return &Hub{subs: map[chan []byte]struct{}{}, wake: make(chan struct{}, 1)}
}

// Subscribe registers a viewer; call the returned func to leave.
func (h *Hub) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	select { // let the collector switch to fast ticks right away
	case h.wake <- struct{}{}:
	default:
	}
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

// Count returns the number of viewers.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Broadcast sends msg to every viewer; slow viewers skip a frame.
func (h *Hub) Broadcast(msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
			select { // replace the stale frame with the newest
			case <-ch:
			default:
			}
			select {
			case ch <- msg:
			default:
			}
		}
	}
}
