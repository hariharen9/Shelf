package store

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// PersistedSettings holds host settings saved to settings.json across restarts.
type PersistedSettings struct {
	MaxFileSize *int64  `json:"maxFileSize,omitempty"`
	MaxStorage  *int64  `json:"maxStorage,omitempty"`
	EvictOldest *bool   `json:"evictOldest,omitempty"`
	GuestUpload *bool   `json:"guestUpload,omitempty"`
	GuestDelete *bool   `json:"guestDelete,omitempty"`
	PIN         *string `json:"pin,omitempty"`
}

func (s *Store) settingsPath() string {
	return filepath.Join(s.dir, "settings.json")
}

// LoadSettings reads persisted settings from disk if present.
func (s *Store) LoadSettings() (PersistedSettings, bool) {
	b, err := os.ReadFile(s.settingsPath())
	if err != nil {
		return PersistedSettings{}, false
	}
	var ps PersistedSettings
	if json.Unmarshal(b, &ps) != nil {
		return PersistedSettings{}, false
	}
	return ps, true
}

// SaveSettings writes persisted settings atomically to settings.json.
func (s *Store) SaveSettings(ps PersistedSettings) error {
	b, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.settingsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.settingsPath())
}
