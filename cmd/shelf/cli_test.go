package main

import (
	"net/http/httptest"
	"testing"

	"shelf/auth"
	"shelf/hub"
	"shelf/server"
	"shelf/store"
)

func TestParseTTLFlag(t *testing.T) {
	cases := map[string]int{
		"":     0,
		"0":    0,
		"10m":  600,
		"1h":   3600,
		"7d":   604800,
		"120":  120,
	}
	for in, want := range cases {
		got, err := parseTTLFlag(in)
		if err != nil || got != want {
			t.Fatalf("parseTTLFlag(%q) = (%d, %v), want (%d, nil)", in, got, err, want)
		}
	}
}

func TestResolveItemAndClient(t *testing.T) {
	items := []store.Item{
		{ID: "abc12345", Kind: store.KindFile, Name: "Shelf.apk"},
		{ID: "def67890", Kind: store.KindNote, Text: "hello world"},
	}
	if it, err := resolveItem(items, "abc1"); err != nil || it.ID != "abc12345" {
		t.Fatalf("resolveItem prefix failed: %+v, err=%v", it, err)
	}
	if it, err := resolveItem(items, "shelf.apk"); err != nil || it.ID != "abc12345" {
		t.Fatalf("resolveItem name failed: %+v, err=%v", it, err)
	}

	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(server.Config{
		ShareURL: "http://127.0.0.1:7373",
		Store:    st,
		Hub:      hub.New(),
		Auth:     auth.NewManager("", true, false),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	c := newCLIClient(ts.URL)
	if err := postNote(c, "cli test note", 0, 0); err != nil {
		t.Fatalf("postNote failed: %v", err)
	}
	state, err := c.fetchState()
	if err != nil || len(state.Items) != 1 || state.Items[0].Text != "cli test note" {
		t.Fatalf("fetchState mismatch: %+v, err=%v", state, err)
	}
}
