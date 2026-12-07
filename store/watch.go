package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"shelf/netutil"
)

// WatchFile adds a local host file to Shelf (or returns the existing watched item
// for that path) and marks it for automatic live updates whenever the file changes.
func (s *Store) WatchFile(rawPath, from string) (Item, error) {
	cleanPath := filepath.Clean(rawPath)
	info, err := os.Stat(cleanPath)
	if err != nil {
		return Item{}, err
	}
	if info.IsDir() {
		return Item{}, errors.New("cannot watch a directory; choose a file")
	}

	s.mu.Lock()
	for _, it := range s.items {
		if it.Kind == KindFile && it.WatchPath == cleanPath {
			s.mu.Unlock()
			updated, _, err := s.RefreshWatched(it.ID)
			if err != nil {
				return it, nil
			}
			return updated, nil
		}
	}
	s.mu.Unlock()

	f, err := os.Open(cleanPath)
	if err != nil {
		return Item{}, err
	}
	defer f.Close()

	it, err := s.SaveFile(filepath.Base(cleanPath), f, from, 0, 0)
	if err != nil {
		return Item{}, err
	}

	s.mu.Lock()
	for i := range s.items {
		if s.items[i].ID == it.ID {
			s.items[i].WatchPath = cleanPath
			s.items[i].Watching = true
			s.items[i].SrcName = filepath.Base(cleanPath)
			s.items[i].Version = 1
			it = s.items[i]
			break
		}
	}
	s.save()
	s.mu.Unlock()
	return it, nil
}

// WatchedItems returns a snapshot of all currently watched file items.
func (s *Store) WatchedItems() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Item
	for _, it := range s.items {
		if it.Kind == KindFile && it.WatchPath != "" {
			out = append(out, it)
		}
	}
	return out
}

// Unwatch clears the watch path on an item while keeping its current file in the store.
func (s *Store) Unwatch(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id && s.items[i].WatchPath != "" {
			s.items[i].WatchPath = ""
			s.items[i].Watching = false
			s.save()
			return true
		}
	}
	return false
}

// RefreshWatched copies the latest contents of the watched file on disk into a
// temporary blob and atomically swaps it onto the existing item ID, bumping Version.
func (s *Store) RefreshWatched(id string) (Item, bool, error) {
	it, ok := s.Get(id)
	if !ok || it.Kind != KindFile || it.WatchPath == "" {
		return Item{}, false, os.ErrNotExist
	}

	src, err := os.Open(it.WatchPath)
	if err != nil {
		return Item{}, false, err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return Item{}, false, err
	}
	if s.limits.MaxFileSize > 0 && info.Size() > s.limits.MaxFileSize {
		return Item{}, false, ErrFileTooLarge
	}

	tmpPath := filepath.Join(s.filesDir, it.ID+".watchtmp")
	dst, err := os.Create(tmpPath)
	if err != nil {
		return Item{}, false, err
	}
	n, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return Item{}, false, copyErr
		}
		return Item{}, false, closeErr
	}

	targetPath := filepath.Join(s.filesDir, it.ID)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		// On Windows, Rename fails if targetPath exists only in very old Go/APIs;
		// fallback to Remove + Rename if needed.
		_ = os.Remove(targetPath)
		if err2 := os.Rename(tmpPath, targetPath); err2 != nil {
			_ = os.Remove(tmpPath)
			return Item{}, false, err2
		}
	}

	name := filepath.Base(it.WatchPath)
	_, isImg := netutil.ImageMIME(name)

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			// Only a rename of the file on disk changes the display name. A
			// content-only save keeps whatever the host last named it, so a UI
			// rename survives the next live-sync.
			adopt := s.items[i].Name == "" || s.items[i].SrcName == "" || s.items[i].SrcName != name
			s.items[i].SrcName = name
			if adopt {
				s.items[i].Name = name
			}
			s.items[i].Size = n
			s.items[i].Time = time.Now().UnixMilli()
			s.items[i].Img = isImg
			if s.items[i].Version <= 0 {
				s.items[i].Version = 1
			}
			s.items[i].Version++
			s.items[i].Watching = true
			s.save()
			return s.items[i], true, nil
		}
	}
	return Item{}, false, os.ErrNotExist
}
