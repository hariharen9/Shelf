// Package store manages Shelf items (files and notes) and their disk persistence.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"shelf/netutil"
)

var (
	ErrFileTooLarge  = errors.New("file exceeds max file size limit")
	ErrQuotaExceeded = errors.New("storage quota exceeded")
)

// Limits configures optional per-file and total disk storage caps.
type Limits struct {
	MaxFileSize int64 `json:"maxFileSize,omitempty"`
	MaxStorage  int64 `json:"maxStorage,omitempty"`
	EvictOldest bool  `json:"evictOldest,omitempty"`
}

const (
	KindFile   = "file"
	KindNote   = "note"
	KindBundle = "bundle"
	MaxTTL     = 30 * 24 * time.Hour

	SubKindURL    = "url"
	SubKindWiFi   = "wifi"
	SubKindVCard  = "vcard"
	SubKindSecret = "secret"
)

// BundleFile represents a single file inside a bundle item.
type BundleFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Img  bool   `json:"img,omitempty"`
}

// Item represents a single shared file, text note, or multi-file bundle on the shelf.
type Item struct {
	ID        string       `json:"id"`
	Kind      string       `json:"kind"` // "file" | "note" | "bundle"
	SubKind   string       `json:"subKind,omitempty"`
	Secret    bool         `json:"secret,omitempty"`
	Name      string       `json:"name,omitempty"`
	Text      string       `json:"text,omitempty"`
	Size      int64        `json:"size,omitempty"`
	Time      int64        `json:"time"`              // unix ms
	Expires   int64        `json:"expires,omitempty"` // unix ms, 0 = never
	From      string       `json:"from,omitempty"`
	Hits      int          `json:"hits,omitempty"`
	MaxHits   int          `json:"maxHits,omitempty"`
	Img       bool         `json:"img,omitempty"`
	Files     []BundleFile `json:"files,omitempty"`
	WatchPath string       `json:"watchPath,omitempty"`
	Watching  bool         `json:"watching,omitempty"`
	// SrcName is the last filename seen on disk for a watched file. Used to
	// detect real renames vs. content-only saves so the display Name can be
	// renamed by the host without the watcher overwriting it.
	SrcName string `json:"srcName,omitempty"`
	Version int    `json:"version,omitempty"`
	// Protected is true when a per-item password gates remote downloads.
	// The password itself (PasswordHash) is never serialized to clients.
	Protected bool `json:"protected,omitempty"`
	// PasswordHash is the SHA-256 hex of the item password. Never sent to clients.
	PasswordHash string `json:"passwordHash,omitempty"`
	SHA256       string `json:"sha256,omitempty"`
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
	mu               sync.Mutex
	dir              string
	filesDir         string
	indexPath        string
	watchFoldersPath string
	items            []Item
	watchFolders     []WatchedFolder
	limits           Limits
	lastUploadGC     time.Time
}

// New initializes a Store rooted at dir, creating the files directory and loading existing items.
func New(dir string) (*Store, error) {
	filesDir := filepath.Join(dir, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:              dir,
		filesDir:         filesDir,
		indexPath:        filepath.Join(dir, "index.json"),
		watchFoldersPath: filepath.Join(dir, "watch_folders.json"),
	}
	s.load()
	// Clear chunked-upload leftovers from a previous run that never finished.
	s.SweepUploads(StaleUploadAge)
	return s, nil
}

// Dir returns the root data directory.
func (s *Store) Dir() string { return s.dir }

// SetLimits configures upload and storage quota limits.
func (s *Store) SetLimits(l Limits) {
	s.mu.Lock()
	s.limits = l
	s.mu.Unlock()
}

// Limits returns the active upload and storage quota limits.
func (s *Store) Limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limits
}

// UsedBytes returns the total size of all stored files and bundles in bytes.
func (s *Store) UsedBytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usedBytesLocked()
}

// TmpBytes returns the disk used by in-flight chunked uploads. It is reported
// for visibility only and is deliberately excluded from the storage quota, so an
// upload cannot reject itself while it is being received.
func (s *Store) TmpBytes() int64 {
	entries, err := os.ReadDir(s.tmpDir())
	if err != nil {
		return 0
	}
	var total int64
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".part") {
			continue
		}
		if info, err := ent.Info(); err == nil {
			total += info.Size()
		}
	}
	return total
}

func (s *Store) usedBytesLocked() int64 {
	var total int64
	for _, it := range s.items {
		total += it.Size
	}
	return total
}

// ensureSpaceLocked checks MaxStorage and evicts oldest items if EvictOldest is true.
func (s *Store) ensureSpaceLocked(needed int64) error {
	if s.limits.MaxStorage <= 0 {
		return nil
	}
	if needed > s.limits.MaxStorage {
		return ErrQuotaExceeded
	}
	for s.usedBytesLocked()+needed > s.limits.MaxStorage {
		if !s.limits.EvictOldest || len(s.items) == 0 {
			return ErrQuotaExceeded
		}
		oldestIdx := 0
		for i := 1; i < len(s.items); i++ {
			if s.items[i].Time < s.items[oldestIdx].Time {
				oldestIdx = i
			}
		}
		evicted := s.items[oldestIdx]
		s.items = append(s.items[:oldestIdx], s.items[oldestIdx+1:]...)
		s.removeItemBlobs(evicted)
	}
	return nil
}

func (s *Store) load() {
	if b, err := os.ReadFile(s.indexPath); err == nil {
		_ = json.Unmarshal(b, &s.items)
	}
	keep := s.items[:0]
	for _, it := range s.items {
		switch it.Kind {
		case KindFile:
			if _, err := os.Stat(filepath.Join(s.filesDir, it.ID)); err != nil {
				continue
			}
		case KindBundle:
			valid := it.Files[:0]
			for _, f := range it.Files {
				if _, err := os.Stat(filepath.Join(s.filesDir, f.ID)); err == nil {
					valid = append(valid, f)
				}
			}
			if len(valid) == 0 {
				continue
			}
			it.Files = valid
		}
		keep = append(keep, it)
	}
	s.items = keep
	if b, err := os.ReadFile(s.watchFoldersPath); err == nil {
		_ = json.Unmarshal(b, &s.watchFolders)
	}
}

func (s *Store) removeItemBlobs(it Item) {
	switch it.Kind {
	case KindFile:
		_ = os.Remove(filepath.Join(s.filesDir, it.ID))
	case KindBundle:
		for _, f := range it.Files {
			_ = os.Remove(filepath.Join(s.filesDir, f.ID))
		}
	}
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

// OpenBundleFile opens a specific file inside a bundle item.
func (s *Store) OpenBundleFile(bundleID, fileID string) (*os.File, BundleFile, error) {
	it, ok := s.Get(bundleID)
	if !ok || it.Kind != KindBundle {
		return nil, BundleFile{}, os.ErrNotExist
	}
	for _, bf := range it.Files {
		if bf.ID == fileID {
			f, err := os.Open(filepath.Join(s.filesDir, bf.ID))
			if err != nil {
				return nil, BundleFile{}, err
			}
			return f, bf, nil
		}
	}
	return nil, BundleFile{}, os.ErrNotExist
}

// WriteBlob streams r to a new random blob file in filesDir and returns its ID and byte size.
// Enforces Limits.MaxFileSize if configured.
func (s *Store) WriteBlob(r io.Reader) (string, int64, error) {
	id, n, _, err := s.WriteBlobHash(r)
	return id, n, err
}

// WriteBlobHash streams r to a new random blob file in filesDir and returns its ID, byte size, and SHA-256 hex.
func (s *Store) WriteBlobHash(r io.Reader) (string, int64, string, error) {
	maxFile := s.Limits().MaxFileSize
	if maxFile > 0 {
		r = io.LimitReader(r, maxFile+1)
	}
	id := netutil.RandomHex(6)
	path := filepath.Join(s.filesDir, id)
	dst, err := os.Create(path)
	if err != nil {
		return "", 0, "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), r)
	if closeErr := dst.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", 0, "", err
	}
	if maxFile > 0 && n > maxFile {
		_ = os.Remove(path)
		return "", 0, "", ErrFileTooLarge
	}
	return id, n, hex.EncodeToString(h.Sum(nil)), nil
}

// DeleteBlob removes an unreferenced blob file by ID.
func (s *Store) DeleteBlob(id string) {
	_ = os.Remove(filepath.Join(s.filesDir, id))
}

// SaveFile streams r to disk and records a new file item in the store.
func (s *Store) SaveFile(rawName string, r io.Reader, from string, ttl time.Duration, maxHits int) (Item, error) {
	id, n, sum, err := s.WriteBlobHash(r)
	if err != nil {
		return Item{}, err
	}
	name := netutil.SanitizeFilename(rawName)
	_, isImg := netutil.ImageMIME(name)
	now := time.Now()
	if maxHits < 0 {
		maxHits = 0
	}
	it := Item{
		ID:      id,
		Kind:    KindFile,
		Name:    name,
		Size:    n,
		Time:    now.UnixMilli(),
		From:    from,
		MaxHits: maxHits,
		Img:     isImg,
		SHA256:  sum,
	}
	if ttl > 0 {
		it.Expires = now.Add(ttl).UnixMilli()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSpaceLocked(n); err != nil {
		_ = os.Remove(filepath.Join(s.filesDir, id))
		return Item{}, err
	}
	s.items = append(s.items, it)
	s.save()
	return it, nil
}

// AddBundle records a multi-file bundle item whose blobs have already been written via WriteBlob.
func (s *Store) AddBundle(rawName string, files []BundleFile, from string, ttl time.Duration, maxHits int) (Item, error) {
	var total int64
	for _, f := range files {
		total += f.Size
	}
	name := netutil.SanitizeFilename(rawName)
	if name == "file" && len(files) > 0 {
		name = "Bundle"
	}
	if maxHits < 0 {
		maxHits = 0
	}
	now := time.Now()
	it := Item{
		ID:      netutil.RandomHex(6),
		Kind:    KindBundle,
		Name:    name,
		Size:    total,
		Time:    now.UnixMilli(),
		From:    from,
		MaxHits: maxHits,
		Files:   files,
	}
	if ttl > 0 {
		it.Expires = now.Add(ttl).UnixMilli()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSpaceLocked(total); err != nil {
		s.removeItemBlobs(it)
		return Item{}, err
	}
	s.items = append(s.items, it)
	s.save()
	return it, nil
}

// DetectNoteSubKind infers a structured note subKind ("url", "wifi", "vcard") from note text.
func DetectNoteSubKind(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "wifi:") && strings.Contains(trimmed, ";") {
		return SubKindWiFi
	}
	if strings.HasPrefix(strings.ToUpper(trimmed), "BEGIN:VCARD") {
		return SubKindVCard
	}
	if !strings.ContainsAny(trimmed, "\r\n \t") &&
		(strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) {
		return SubKindURL
	}
	return ""
}

// AddNote records a new text note item in the store.
func (s *Store) AddNote(text, from string, ttl time.Duration, maxHits int) Item {
	return s.AddStructuredNote(text, "", false, from, ttl, maxHits)
}

// AddStructuredNote records a new text or structured action-card note in the store.
func (s *Store) AddStructuredNote(text, subKind string, secret bool, from string, ttl time.Duration, maxHits int) Item {
	if maxHits < 0 {
		maxHits = 0
	}
	if subKind == "" && !secret {
		subKind = DetectNoteSubKind(text)
	}
	if secret && subKind == "" {
		subKind = SubKindSecret
	}
	if subKind == SubKindSecret {
		secret = true
	}
	now := time.Now()
	it := Item{
		ID:      netutil.RandomHex(6),
		Kind:    KindNote,
		SubKind: subKind,
		Secret:  secret,
		Text:    text,
		Time:    now.UnixMilli(),
		From:    from,
		MaxHits: maxHits,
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

// Remove deletes an item by ID and removes any backing files.
func (s *Store) Remove(id string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, it := range s.items {
		if it.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			s.removeItemBlobs(it)
			s.save()
			return it, true
		}
	}
	return Item{}, false
}

// SetItemName renames an item. The most recent change wins, so after a live
// watched file syncs and re-exposes its on-disk name, a host rename still sticks.
func (s *Store) SetItemName(id, name string) (Item, bool) {
	clean := netutil.SanitizeFilename(strings.TrimSpace(name))
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			if clean != "" {
				s.items[i].Name = clean
			}
			s.save()
			return s.items[i], true
		}
	}
	return Item{}, false
}

// SetItemTTL sets the expiration for an item. Only the current TTL is changed;
// the new window is measured from now (not from the original creation time).
// A ttl of 0 removes the expiration so the item never auto-expires.
func (s *Store) SetItemTTL(id string, ttl time.Duration) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID != id {
			continue
		}
		if ttl > 0 {
			s.items[i].Expires = time.Now().Add(ttl).UnixMilli()
		} else {
			s.items[i].Expires = 0
		}
		s.save()
		return s.items[i], true
	}
	return Item{}, false
}

// SetItemPassword protects (or, with an empty hash, unprotects) an item. The
// caller hashes the password before calling; short throwaway item passwords
// gain nothing from bcrypt Argon2-class hashing beyond this.
func (s *Store) SetItemPassword(id, sha256Hex string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID != id {
			continue
		}
		if sha256Hex == "" {
			s.items[i].PasswordHash = ""
			s.items[i].Protected = false
		} else {
			s.items[i].PasswordHash = sha256Hex
			s.items[i].Protected = true
		}
		s.save()
		return s.items[i], true
	}
	return Item{}, false
}

// Clear removes all items and backing files, returning the number of items removed.
func (s *Store) Clear() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.items)
	for _, it := range s.items {
		s.removeItemBlobs(it)
	}
	s.items = nil
	s.save()
	return n
}

// Hit increments the pull counter for the item with the given ID.
// If MaxHits > 0 and Hits reaches MaxHits, the item and its blobs are removed and burned=true is returned.
func (s *Store) Hit(id string) (burned bool, it Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].Hits++
			it = s.items[i]
			if it.MaxHits > 0 && it.Hits >= it.MaxHits {
				s.items = append(s.items[:i], s.items[i+1:]...)
				s.removeItemBlobs(it)
				burned = true
			}
			s.save()
			return burned, it
		}
	}
	return false, Item{}
}

// Sweep removes all expired items and returns them. Upload-leftover collection is
// rate-limited to once an hour so the frequent sweeper tick stays cheap.
func (s *Store) Sweep() []Item {
	s.mu.Lock()
	now := time.Now().UnixMilli()
	var gone []Item
	keep := s.items[:0]
	for _, it := range s.items {
		if it.Expires > 0 && it.Expires <= now {
			gone = append(gone, it)
			s.removeItemBlobs(it)
			continue
		}
		keep = append(keep, it)
	}
	s.items = keep
	if len(gone) > 0 {
		s.save()
	}
	due := time.Since(s.lastUploadGC) >= time.Hour
	if due {
		s.lastUploadGC = time.Now()
	}
	s.mu.Unlock()

	if due {
		s.SweepUploads(StaleUploadAge)
	}
	return gone
}

// SweepUploads deletes chunked-upload leftovers older than olderThan: a stale
// .part and its .json metadata, plus orphaned halves with no counterpart.
// A .part is considered live while it keeps receiving bytes, because
// AppendChunk rewrites it on every chunk.
func (s *Store) SweepUploads(olderThan time.Duration) int {
	entries, err := os.ReadDir(s.tmpDir())
	if err != nil {
		return 0
	}
	now := time.Now()
	type pair struct {
		partMod time.Time
		jsonMod time.Time
		hasPart bool
		hasJSON bool
	}
	files := make(map[string]*pair)
	get := func(base string) *pair {
		p, ok := files[base]
		if !ok {
			p = &pair{}
			files[base] = p
		}
		return p
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		info, err := ent.Info()
		if err != nil {
			continue
		}
		switch {
		case strings.HasSuffix(name, ".part"):
			p := get(strings.TrimSuffix(name, ".part"))
			p.hasPart, p.partMod = true, info.ModTime()
		case strings.HasSuffix(name, ".json"):
			p := get(strings.TrimSuffix(name, ".json"))
			p.hasJSON, p.jsonMod = true, info.ModTime()
		}
	}

	removed := 0
	for base, p := range files {
		partPath := filepath.Join(s.tmpDir(), base+".part")
		jsonPath := filepath.Join(s.tmpDir(), base+".json")
		switch {
		case p.hasPart && p.hasJSON:
			if now.Sub(p.partMod) <= olderThan {
				continue
			}
		case p.hasPart || p.hasJSON:
			// Orphaned half: use the newest timestamp of whichever half exists.
			newest := p.jsonMod
			if p.hasPart {
				newest = p.partMod
			}
			if now.Sub(newest) <= olderThan {
				continue
			}
		default:
			continue
		}
		if p.hasPart {
			_ = os.Remove(partPath)
			removed++
		}
		if p.hasJSON {
			_ = os.Remove(jsonPath)
		}
	}
	return removed
}
