package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shelf/auth"
	"shelf/hub"
	"shelf/store"
)

func newTestServer(t *testing.T, guestUpload, guestDelete bool) *Server {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return New(Config{
		ShareURL: "http://127.0.0.1:8080",
		Store:    st,
		Hub:      hub.New(),
		Auth:     auth.NewManager("", guestUpload, guestDelete),
	})
}

func TestServerNoteUploadAndDownload(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	// Add a note as host.
	req := httptest.NewRequest(http.MethodPost, "/api/note", strings.NewReader(`{"text":"hello","ttl":0}`))
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST /api/note = %d", rec.Code)
	}

	// Upload a file as guest.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "greet.txt")
	_, _ = fw.Write([]byte("hi shelf"))
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.RemoteAddr = "192.0.2.10:4321"
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusNoContent {
		t.Fatalf("POST /api/upload = %d (%s)", upRec.Code, upRec.Body.String())
	}

	// Fetch state and verify both items exist.
	stReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stReq.RemoteAddr = "127.0.0.1:1234"
	stRec := httptest.NewRecorder()
	h.ServeHTTP(stRec, stReq)
	if stRec.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d", stRec.Code)
	}
	var state struct {
		Items []store.Item `json:"items"`
	}
	if err := json.Unmarshal(stRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if len(state.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(state.Items))
	}

	// Guest cannot delete when guestDelete=false.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/items/"+state.Items[0].ID, nil)
	delReq.RemoteAddr = "192.0.2.10:4321"
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for guest delete, got %d", delRec.Code)
	}
}
