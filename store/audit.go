package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"shelf/hub"
)

const maxAuditEntries = 200

// AuditLog persists the most recent Shelf activity events to disk.
type AuditLog struct {
	mu   sync.Mutex
	path string
	list []hub.Event
}

// NewAuditLog loads or initializes an AuditLog in dir/audit.json.
func NewAuditLog(dir string) *AuditLog {
	a := &AuditLog{
		path: filepath.Join(dir, "audit.json"),
	}
	if b, err := os.ReadFile(a.path); err == nil {
		_ = json.Unmarshal(b, &a.list)
	}
	return a
}

// Append records an event (newest first) and persists up to maxAuditEntries.
func (a *AuditLog) Append(ev hub.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.list = append([]hub.Event{ev}, a.list...)
	if len(a.list) > maxAuditEntries {
		a.list = a.list[:maxAuditEntries]
	}
	b, _ := json.Marshal(a.list)
	tmp := a.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, a.path)
	}
}

// List returns a copy of recorded events (newest first).
func (a *AuditLog) List() []hub.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]hub.Event, len(a.list))
	copy(out, a.list)
	return out
}
