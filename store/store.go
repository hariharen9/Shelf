// Package store manages Shelf items (files and notes) and their disk persistence.
package store

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"shelf/netutil"
)

const (
	KindFile = "file"
	KindNote = "note"
	MaxTTL   = 30 * 24 * time.Hour
)

// Item represents a single shared file or text note on the shelf.
type Item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // "file" | "note"
	Name    string `json:"name,omitempty"`
	Text    string `json:"text,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Time    int64  `json:"time"`              // unix ms
	Expires int64  `json:"expires,omitempty"` // unix ms, 0 = never
	From    string `json:"from,omitempty"`
	Hits    int    `json:"hits,omitempty"`
	Img     bool   `json:"img,omitempty"`
}

// Label returns a human-friendly display name for the item.
func (it Item) Label() string {
	if it.Kind == KindNote {
		return KindNote
	}
	return it.Name
}

// ParseTTL converts a duration in seconds to a clamped time.Duration (0 means never expire).
func ParseTTL(sec int) time.Duration {
	if sec <= 0 {
		return 0
	}
	d := time.Duration(sec) * time.Second
	if d > MaxTTL {
		return MaxTTL
	}
	return d
}

// Store is a thread-safe, disk-backed repository of Shelf items.
type Store struct {
	mu        sync.Mutex
	dir       string
	filesDir  string
	indexPath string
	items     []Item
}

// New initializes a Store rooted at dir, creating the files directory and loading existing items.
func New(dir string) (*Store, error) {
	filesDir := filepath.Join(dir, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:       dir,
		filesDir:  filesDir,
		indexPath: filepath.Join(dir, "index.json"),
	}
	s.load()
	return s, nil
}

// Dir returns the root data directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) load() {
	if b, err := os.ReadFile(s.indexPath); err == nil {
		_ = json.Unmarshal(b, &s.items)
	}
	keep := s.items[:0]
	for _, it := range s.items {
		if it.Kind == KindFile {
			if _, err := os.Stat(filepath.Join(s.filesDir, it.ID)); err != nil {
				continue
			}
		}
		keep = append(keep, it)
	}
	s.items = keep
}

// save persists the item index atomically; caller must hold s.mu.
func (s *Store) save() {
	b, _ := json.Marshal(s.items)
	tmp := s.indexPath + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, s.indexPath)
	}
}

// List returns a snapshot of all items sorted newest-first.
func (s *Store) List() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Item{}, s.items...)
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

// Get returns the item with the given ID if it exists.
func (s *Store) Get(id string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// OpenFile opens the backing file for a file item.
func (s *Store) OpenFile(id string) (*os.File, Item, error) {
	it, ok := s.Get(id)
	if !ok || it.Kind != KindFile {
		return nil, Item{}, os.ErrNotExist
	}
	f, err := os.Open(filepath.Join(s.filesDir, it.ID))
	if err != nil {
		return nil, Item{}, err
	}
	return f, it, nil
}

// SaveFile streams r to disk and records a new file item in the store.
func (s *Store) SaveFile(rawName string, r io.Reader, from string, ttl time.Duration) (Item, error) {
	id := netutil.RandomHex(6)
	name := netutil.SanitizeFilename(rawName)
	path := filepath.Join(s.filesDir, id)

	dst, err := os.Create(path)
	if err != nil {
		return Item{}, err
	}
	n, err := io.Copy(dst, r)
	if closeErr := dst.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return Item{}, err
	}

	_, isImg := netutil.ImageMIME(name)
	now := time.Now()
	it := Item{
		ID:   id,
		Kind: KindFile,
		Name: name,
		Size: n,
		Time: now.UnixMilli(),
		From: from,
		Img:  isImg,
	}
	if ttl > 0 {
		it.Expires = now.Add(ttl).UnixMilli()
	}

	s.mu.Lock()
	s.items = append(s.items, it)
	s.save()
	s.mu.Unlock()
	return it, nil
}

// AddNote records a new text note item in the store.
func (s *Store) AddNote(text, from string, ttl time.Duration) Item {
	now := time.Now()
	it := Item{
		ID:   netutil.RandomHex(6),
		Kind: KindNote,
		Text: text,
		Time: now.UnixMilli(),
		From: from,
	}
	if ttl > 0 {
		it.Expires = now.Add(ttl).UnixMilli()
	}
	s.mu.Lock()
	s.items = append(s.items, it)
	s.save()
	s.mu.Unlock()
	return it
}

// Remove deletes an item by ID and removes any backing file.
func (s *Store) Remove(id string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, it := range s.items {
		if it.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			if it.Kind == KindFile {
				_ = os.Remove(filepath.Join(s.filesDir, it.ID))
			}
			s.save()
			return it, true
		}
	}
	return Item{}, false
}

// Clear removes all items and backing files, returning the number of items removed.
func (s *Store) Clear() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.items)
	for _, it := range s.items {
		if it.Kind == KindFile {
			_ = os.Remove(filepath.Join(s.filesDir, it.ID))
		}
	}
	s.items = nil
	s.save()
	return n
}

// Hit increments the download counter for the item with the given ID.
func (s *Store) Hit(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].Hits++
			s.save()
			return
		}
	}
}

// Sweep removes all expired items and returns them.
func (s *Store) Sweep() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	var gone []Item
	keep := s.items[:0]
	for _, it := range s.items {
		if it.Expires > 0 && it.Expires <= now {
			gone = append(gone, it)
			if it.Kind == KindFile {
				_ = os.Remove(filepath.Join(s.filesDir, it.ID))
			}
			continue
		}
		keep = append(keep, it)
	}
	s.items = keep
	if len(gone) > 0 {
		s.save()
	}
	return gone
}
