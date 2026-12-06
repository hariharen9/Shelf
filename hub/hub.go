// Package hub broadcasts live state change notifications and structured activity events.
package hub

import (
	"sync"
	"time"
)

// EventType identifies the kind of activity emitted by Shelf.
type EventType string

const (
	EventUpload      EventType = "upload"
	EventNote        EventType = "note"
	EventDownload    EventType = "download"
	EventZip         EventType = "zip"
	EventDelete      EventType = "delete"
	EventBurn        EventType = "burn"
	EventClear       EventType = "clear"
	EventExpire      EventType = "expire"
	EventSettings    EventType = "settings"
	EventWatchUpdate EventType = "watch_update"
)

// Event represents a single activity or state-change event in Shelf.
type Event struct {
	Type     EventType `json:"type"`
	Time     time.Time `json:"time"`
	Actor    string    `json:"actor,omitempty"`
	ItemName string    `json:"itemName,omitempty"`
	Size     int64     `json:"size,omitempty"`
	Count    int       `json:"count,omitempty"`
	Message  string    `json:"message,omitempty"`
}

// Hub fans out lightweight ping signals (for SSE clients) and rich Events (for in-process consumers).
type Hub struct {
	mu     sync.Mutex
	pings  map[chan struct{}]struct{}
	events map[chan Event]struct{}
}

// New creates a new Hub.
func New() *Hub {
	return &Hub{
		pings:  make(map[chan struct{}]struct{}),
		events: make(map[chan Event]struct{}),
	}
}

// Subscribe registers a channel that receives a signal whenever state changes.
func (h *Hub) Subscribe() chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.pings[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe removes a ping channel.
func (h *Hub) Unsubscribe(ch chan struct{}) {
	h.mu.Lock()
	delete(h.pings, ch)
	h.mu.Unlock()
}

// SubscribeEvents registers a buffered channel that receives structured activity events.
func (h *Hub) SubscribeEvents() chan Event {
	ch := make(chan Event, 32)
	h.mu.Lock()
	h.events[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// UnsubscribeEvents removes a structured event channel.
func (h *Hub) UnsubscribeEvents(ch chan Event) {
	h.mu.Lock()
	delete(h.events, ch)
	h.mu.Unlock()
}

// Ping notifies all ping subscribers non-blockingly.
func (h *Hub) Ping() {
	h.mu.Lock()
	for ch := range h.pings {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	h.mu.Unlock()
}

// Emit broadcasts a structured Event to event subscribers and triggers a Ping for SSE clients.
func (h *Hub) Emit(ev Event) {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	h.mu.Lock()
	for ch := range h.pings {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	for ch := range h.events {
		select {
		case ch <- ev:
		default:
		}
	}
	h.mu.Unlock()
}
