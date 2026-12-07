package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetItemNameTTLAndPassword(t *testing.T) {
	dataDir := t.TempDir()
	s, err := New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.SaveFile("report.txt", strings.NewReader("hello"), "PC", 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Rename sanitizes and persists.
	upd, ok := s.SetItemName(it.ID, "  q3 report.txt ")
	if !ok || upd.Name != "q3 report.txt" {
		t.Fatalf("rename = %q, ok=%v", upd.Name, ok)
	}

	// TTL: set, then clear.
	if upd, ok := s.SetItemTTL(it.ID, 2*time.Hour); !ok || upd.Expires == 0 {
		t.Fatalf("set ttl = %d, ok=%v", upd.Expires, ok)
	}
	if upd, ok := s.SetItemTTL(it.ID, 0); !ok || upd.Expires != 0 {
		t.Fatalf("clear ttl = %d, ok=%v", upd.Expires, ok)
	}

	// Password: set then clear.
	if upd, ok := s.SetItemPassword(it.ID, "abc123"); !ok || !upd.Protected || upd.PasswordHash != "abc123" {
		t.Fatalf("set password = %+v, ok=%v", upd, ok)
	}
	if upd, ok := s.SetItemPassword(it.ID, ""); !ok || upd.Protected || upd.PasswordHash != "" {
		t.Fatalf("clear password = %+v, ok=%v", upd, ok)
	}

	// Changes survive a reload from disk.
	s2, err := New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s2.Get(it.ID)
	if got.Name != "q3 report.txt" {
		t.Fatalf("reloaded name = %q", got.Name)
	}
	_ = os.RemoveAll(s.Dir())
}

func TestWatchRenameSuffixThenSyncKeepsRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "build.bin")
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.WatchFile(path, "Host (Live)")
	if err != nil {
		t.Fatal(err)
	}

	// Host renames the item.
	if _, ok := s.SetItemName(it.ID, "latest-build"); !ok {
		t.Fatal("rename failed")
	}

	// A content-only save (same on-disk name) must not undo that rename.
	if err := os.WriteFile(path, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	upd, ok, err := s.RefreshWatched(it.ID)
	if err != nil || !ok {
		t.Fatalf("refresh: ok=%v err=%v", ok, err)
	}
	if upd.Name != "latest-build" {
		t.Fatalf("content-only sync clobbered rename: %q", upd.Name)
	}
	if upd.Version < 2 {
		t.Fatalf("expected version bump on sync, got v%d", upd.Version)
	}
}
