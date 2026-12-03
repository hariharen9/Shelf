// Package hub broadcasts live state change notifications and structured activity events.
package hub

import (
	"encoding/json"
	"sync"
	"time"
)

// EventType identifies the kind of activity emitted by Shelf.
type EventType string

const (
	EventUpload    EventType = "upload"
	EventNote      EventType = "note"
	EventDownload  EventType = "download"
	EventZip       EventType = "zip"
	EventDelete    EventType = "delete"
	EventBurn      EventType = "burn"
	EventClear     EventType = "clear"
	EventExpire    EventType = "expire"
	EventSettings  EventType = "settings"
	EventClipboard EventType = "clipboard"
)

// SSESignal is a single message pushed over /api/events.
type SSESignal struct {
	Name string
	Data string
}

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

// Hub fans out lightweight SSE signals and rich Events (for in-process consumers).
type Hub struct {
	mu     sync.Mutex
	pings  map[chan SSESignal]struct{}
	events map[chan Event]struct{}
}

// New creates a new Hub.
func New() *Hub {
	return &Hub{
		pings:  make(map[chan SSESignal]struct{}),
		events: make(map[chan Event]struct{}),
	}
}

// Subscribe registers a channel that receives SSE signals whenever state changes.
func (h *Hub) Subscribe() chan SSESignal {
	ch := make(chan SSESignal, 8)
	h.mu.Lock()
	h.pings[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

// Unsubscribe removes an SSE signal channel.
func (h *Hub) Unsubscribe(ch chan SSESignal) {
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

// Ping notifies all SSE subscribers of a state refresh.
func (h *Hub) Ping() {
	sig := SSESignal{Data: "u"}
	h.mu.Lock()
	for ch := range h.pings {
		select {
		case ch <- sig:
		default:
		}
	}
	h.mu.Unlock()
}

// Emit broadcasts a structured Event to event subscribers and triggers an SSE signal.
func (h *Hub) Emit(ev Event) {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	sig := SSESignal{Data: "u"}
	if ev.Type == EventClipboard {
		b, _ := json.Marshal(map[string]any{
			"text": ev.Message,
			"from": ev.Actor,
			"time": ev.Time.UnixMilli(),
		})
		sig = SSESignal{Name: "clip", Data: string(b)}
	}
	h.mu.Lock()
	for ch := range h.pings {
		select {
		case ch <- sig:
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
