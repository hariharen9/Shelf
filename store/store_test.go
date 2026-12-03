package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shelf/hub"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	note := s.AddNote("hello world", "Mac", 0, 0)
	if note.Kind != KindNote || note.Text != "hello world" {
		t.Fatalf("unexpected note: %+v", note)
	}

	fileIt, err := s.SaveFile("photo.png", strings.NewReader("pngdata"), "iPhone", 0, 0)
	if err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	if !fileIt.Img || fileIt.Size != 7 {
		t.Fatalf("unexpected file item: %+v", fileIt)
	}

	burned, got := s.Hit(fileIt.ID)
	if burned || got.Hits != 1 {
		t.Fatalf("expected Hits=1 burned=false, got %+v (burned=%v)", got, burned)
	}

	// Reload from disk to verify persistence.
	s2, err := New(dir)
	if err != nil {
		t.Fatalf("reload New: %v", err)
	}
	if len(s2.List()) != 2 {
		t.Fatalf("expected 2 items after reload, got %d", len(s2.List()))
	}

	// Remove file and verify backing file is deleted.
	if _, ok := s2.Remove(fileIt.ID); !ok {
		t.Fatalf("expected Remove to succeed")
	}
	if _, err := os.Stat(filepath.Join(dir, "files", fileIt.ID)); !os.IsNotExist(err) {
		t.Fatalf("expected backing file to be removed")
	}

	if n := s2.Clear(); n != 1 {
		t.Fatalf("expected Clear to remove 1 item, got %d", n)
	}
}

func TestStoreSweep(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	expired := s.AddNote("old", "PC", time.Millisecond, 0)
	keep := s.AddNote("new", "PC", time.Hour, 0)

	time.Sleep(15 * time.Millisecond)
	gone := s.Sweep()
	if len(gone) != 1 || gone[0].ID != expired.ID {
		t.Fatalf("unexpected swept items: %+v", gone)
	}
	if _, ok := s.Get(keep.ID); !ok {
		t.Fatalf("expected non-expired item to remain")
	}
}

func TestStoreLimitsAndQuotas(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	s.SetLimits(Limits{MaxFileSize: 10, MaxStorage: 15, EvictOldest: false})

	if _, err := s.SaveFile("big.txt", strings.NewReader("01234567890"), "PC", 0, 0); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	f1, err := s.SaveFile("a.txt", strings.NewReader("12345678"), "PC", 0, 0)
	if err != nil {
		t.Fatalf("SaveFile a: %v", err)
	}
	time.Sleep(5 * time.Millisecond)

	// Reject when EvictOldest is false.
	if _, err := s.SaveFile("b.txt", strings.NewReader("12345678"), "PC", 0, 0); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded, got %v", err)
	}

	// Evict oldest when EvictOldest is true.
	s.SetLimits(Limits{MaxFileSize: 10, MaxStorage: 15, EvictOldest: true})
	f2, err := s.SaveFile("b.txt", strings.NewReader("12345678"), "PC", 0, 0)
	if err != nil {
		t.Fatalf("SaveFile b with eviction: %v", err)
	}
	if _, ok := s.Get(f1.ID); ok {
		t.Fatalf("expected oldest item %s to be evicted", f1.ID)
	}
	if _, ok := s.Get(f2.ID); !ok {
		t.Fatalf("expected new item %s to remain", f2.ID)
	}
}

func TestAuditLogPersistence(t *testing.T) {
	dir := t.TempDir()
	a1 := NewAuditLog(dir)
	a1.Append(hub.Event{Type: hub.EventUpload, Actor: "Phone", ItemName: "pic.jpg", Time: time.Now()})

	a2 := NewAuditLog(dir)
	list := a2.List()
	if len(list) != 1 || list[0].ItemName != "pic.jpg" {
		t.Fatalf("expected persisted audit entry, got %+v", list)
	}
}
