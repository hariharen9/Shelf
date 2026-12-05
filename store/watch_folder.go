package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shelf/netutil"
)

// WatchedFolder represents a local directory whose files auto-sync onto Shelf.
type WatchedFolder struct {
	ID    string `json:"id"`
	Path  string `json:"path,omitempty"`
	Name  string `json:"name"`
	Added int64  `json:"added"`
}

func (s *Store) saveWatchFoldersLocked() {
	b, _ := json.Marshal(s.watchFolders)
	tmp := s.watchFoldersPath + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, s.watchFoldersPath)
	}
}

// WatchFolder registers a local directory for automatic file syncing.
func (s *Store) WatchFolder(rawPath string) (WatchedFolder, error) {
	cleanPath := filepath.Clean(strings.TrimSpace(rawPath))
	info, err := os.Stat(cleanPath)
	if err != nil {
		return WatchedFolder{}, err
	}
	if !info.IsDir() {
		return WatchedFolder{}, errors.New("selected path is not a folder")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, wf := range s.watchFolders {
		if wf.Path == cleanPath {
			return wf, nil
		}
	}

	wf := WatchedFolder{
		ID:    netutil.RandomHex(6),
		Path:  cleanPath,
		Name:  filepath.Base(cleanPath),
		Added: time.Now().UnixMilli(),
	}
	s.watchFolders = append(s.watchFolders, wf)
	s.saveWatchFoldersLocked()
	return wf, nil
}

// WatchedFolders returns a snapshot of all registered watched folders.
func (s *Store) WatchedFolders() []WatchedFolder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]WatchedFolder(nil), s.watchFolders...)
}

// UnwatchFolder stops watching a directory by ID.
func (s *Store) UnwatchFolder(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, wf := range s.watchFolders {
		if wf.ID == id {
			s.watchFolders = append(s.watchFolders[:i], s.watchFolders[i+1:]...)
			s.saveWatchFoldersLocked()
			return true
		}
	}
	return false
}

// ShouldIgnoreWatchFile reports whether a filename in a watched folder is a
// temporary, partial-download, or OS metadata file that should be skipped.
func ShouldIgnoreWatchFile(name string) bool {
	low := strings.ToLower(name)
	if strings.HasPrefix(low, ".") || strings.HasPrefix(low, "~$") {
		return true
	}
	switch low {
	case "desktop.ini", "thumbs.db":
		return true
	}
	for _, ext := range []string{".tmp", ".part", ".crdownload", ".download", ".watchtmp"} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}
