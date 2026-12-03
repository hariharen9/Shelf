package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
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

func TestServerBundleUploadAndDownload(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("path", "docs/readme.txt")
	fw1, _ := mw.CreateFormFile("file", "readme.txt")
	_, _ = fw1.Write([]byte("hello readme"))
	_ = mw.WriteField("path", "docs/sub/info.txt")
	fw2, _ := mw.CreateFormFile("file", "info.txt")
	_, _ = fw2.Write([]byte("nested info"))
	_ = mw.Close()

	upReq := httptest.NewRequest(http.MethodPost, "/api/upload?bundle=1", &body)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.RemoteAddr = "127.0.0.1:1234"
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusNoContent {
		t.Fatalf("POST /api/upload?bundle=1 = %d (%s)", upRec.Code, upRec.Body.String())
	}

	items := srv.cfg.Store.List()
	if len(items) != 1 || items[0].Kind != store.KindBundle {
		t.Fatalf("expected 1 bundle item, got %+v", items)
	}
	b := items[0]
	if b.Name != "docs" || len(b.Files) != 2 {
		t.Fatalf("unexpected bundle metadata: %+v", b)
	}

	// Download single file from bundle.
	fReq := httptest.NewRequest(http.MethodGet, "/dl/"+b.ID+"?file="+b.Files[1].ID, nil)
	fReq.RemoteAddr = "127.0.0.1:1234"
	fRec := httptest.NewRecorder()
	h.ServeHTTP(fRec, fReq)
	if fRec.Code != http.StatusOK || fRec.Body.String() != "nested info" {
		t.Fatalf("single bundle file download failed: %d %q", fRec.Code, fRec.Body.String())
	}

	// Download entire bundle as zip.
	zReq := httptest.NewRequest(http.MethodGet, "/dl/"+b.ID, nil)
	zReq.RemoteAddr = "127.0.0.1:1234"
	zRec := httptest.NewRecorder()
	h.ServeHTTP(zRec, zReq)
	if zRec.Code != http.StatusOK {
		t.Fatalf("bundle zip download = %d", zRec.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(zRec.Body.Bytes()), int64(zRec.Body.Len()))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("expected 2 files in zip, err=%v len=%d", err, len(zr.File))
	}
	rc, _ := zr.File[0].Open()
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(data) != "hello readme" {
		t.Fatalf("unexpected first zip entry content: %q", string(data))
	}
}
