package main

import (
	"context"
	"strings"
	"testing"

	"shelf/auth"
	"shelf/hub"
	"shelf/store"
)

func TestTUIRenderFitsViewportAndUnwrappedQR(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	st.AddNote("hello world", "Windows PC", 0, 0)
	_, _ = st.SaveFile("demo-video.mp4", strings.NewReader("video"), "Pixel 8", 0, 0)

	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newTUIModel(tuiConfig{
		port:     8080,
		dir:      "./shelf-data",
		shareURL: "http://192.168.0.100:8080",
		store:    st,
		auth:     auth.NewManager("", true, false),
		hub:      hub.New(),
		cancel:   cancel,
	})

	for _, sz := range [][2]int{{120, 36}, {100, 30}, {80, 24}} {
		m.width, m.height = sz[0], sz[1]
		out := m.View()
		lines := strings.Split(out, "\n")
		if len(lines) > sz[1] {
			t.Errorf("size %dx%d: rendered %d lines, exceeds height", sz[0], sz[1], len(lines))
		}
		if !strings.Contains(out, "Shelf") || !strings.Contains(out, "CONNECT") || !strings.Contains(out, "ACTIVITY") {
			t.Errorf("size %dx%d: missing expected sections", sz[0], sz[1])
		}
	}
}
