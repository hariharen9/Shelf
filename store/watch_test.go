package store

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWatchFileLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "app-debug.apk")

	if err := os.WriteFile(srcPath, []byte("v1-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := New(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	it, err := st.WatchFile(srcPath, "Host (Live)")
	if err != nil {
		t.Fatalf("WatchFile failed: %v", err)
	}
	if !it.Watching || it.Version != 1 || it.Size != 8 {
		t.Fatalf("unexpected watched item: %+v", it)
	}

	// Update source file and verify RefreshWatched preserves ID and bumps Version.
	if err := os.WriteFile(srcPath, []byte("v2-updated-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	updated, ok, err := st.RefreshWatched(it.ID)
	if err != nil || !ok {
		t.Fatalf("RefreshWatched failed: ok=%v err=%v", ok, err)
	}
	if updated.ID != it.ID || updated.Version != 2 || updated.Size != 16 {
		t.Fatalf("unexpected updated item: %+v", updated)
	}

	f, _, err := st.OpenFile(it.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if string(got) != "v2-updated-bytes" {
		t.Fatalf("stored bytes = %q, want %q", string(got), "v2-updated-bytes")
	}

	if !st.Unwatch(it.ID) {
		t.Fatal("expected Unwatch to return true")
	}
	if len(st.WatchedItems()) != 0 {
		t.Fatalf("expected 0 watched items after Unwatch")
	}
}

func TestWatchFolderLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	watchDir := t.TempDir()

	st, err := New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	wf, err := st.WatchFolder(watchDir)
	if err != nil {
		t.Fatalf("WatchFolder failed: %v", err)
	}
	if wf.Name != filepath.Base(watchDir) || len(st.WatchedFolders()) != 1 {
		t.Fatalf("unexpected WatchedFolder: %+v", wf)
	}
	if !ShouldIgnoreWatchFile(".DS_Store") || !ShouldIgnoreWatchFile("download.crdownload") || ShouldIgnoreWatchFile("Shelf.apk") {
		t.Fatal("ShouldIgnoreWatchFile returned unexpected result")
	}
	if !st.UnwatchFolder(wf.ID) || len(st.WatchedFolders()) != 0 {
		t.Fatal("expected UnwatchFolder to remove folder")
	}
}
