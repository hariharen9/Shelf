package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestServerBurnAfterDownloadAndReveal(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	// Create a one-time note.
	nReq := httptest.NewRequest(http.MethodPost, "/api/note", strings.NewReader(`{"text":"secret-pin-99","maxHits":1}`))
	nReq.RemoteAddr = "127.0.0.1:1234"
	nRec := httptest.NewRecorder()
	h.ServeHTTP(nRec, nReq)
	if nRec.Code != http.StatusNoContent {
		t.Fatalf("POST /api/note = %d", nRec.Code)
	}

	// Verify /api/state redacts the one-time note text.
	stReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stReq.RemoteAddr = "127.0.0.1:1234"
	stRec := httptest.NewRecorder()
	h.ServeHTTP(stRec, stReq)
	var state struct {
		Items []store.Item `json:"items"`
	}
	_ = json.Unmarshal(stRec.Body.Bytes(), &state)
	if len(state.Items) != 1 || state.Items[0].Text != "" || state.Items[0].MaxHits != 1 {
		t.Fatalf("expected redacted one-time note, got %+v", state.Items)
	}
	noteID := state.Items[0].ID

	// Reveal the note once -> returns text and burns it.
	revReq := httptest.NewRequest(http.MethodPost, "/api/items/"+noteID+"/reveal", nil)
	revReq.RemoteAddr = "192.0.2.10:1234"
	revRec := httptest.NewRecorder()
	h.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("POST /reveal = %d", revRec.Code)
	}
	var rev struct {
		Text   string `json:"text"`
		Burned bool   `json:"burned"`
	}
	_ = json.Unmarshal(revRec.Body.Bytes(), &rev)
	if rev.Text != "secret-pin-99" || !rev.Burned {
		t.Fatalf("unexpected reveal response: %+v", rev)
	}

	// Second reveal should 404.
	rev2 := httptest.NewRecorder()
	h.ServeHTTP(rev2, httptest.NewRequest(http.MethodPost, "/api/items/"+noteID+"/reveal", nil))
	if rev2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after burn, got %d", rev2.Code)
	}

	// Upload a one-time file.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "once.txt")
	_, _ = fw.Write([]byte("one time payload"))
	_ = mw.Close()
	upReq := httptest.NewRequest(http.MethodPost, "/api/upload?maxHits=1", &body)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.RemoteAddr = "127.0.0.1:1234"
	upRec := httptest.NewRecorder()
	h.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusNoContent {
		t.Fatalf("upload = %d", upRec.Code)
	}
	fileID := srv.cfg.Store.List()[0].ID

	// First download succeeds, second download 404s.
	dl1 := httptest.NewRecorder()
	h.ServeHTTP(dl1, httptest.NewRequest(http.MethodGet, "/dl/"+fileID, nil))
	if dl1.Code != http.StatusOK || dl1.Body.String() != "one time payload" {
		t.Fatalf("first download = %d %q", dl1.Code, dl1.Body.String())
	}
	dl2 := httptest.NewRecorder()
	h.ServeHTTP(dl2, httptest.NewRequest(http.MethodGet, "/dl/"+fileID, nil))
	if dl2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on second download, got %d", dl2.Code)
	}
}

func TestServerInlinePreview(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	it, err := srv.cfg.Store.SaveFile("app.go", strings.NewReader("package main\n"), "PC", 0, 0)
	if err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/dl/"+it.ID+"?inline=1", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET inline = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("expected text/plain Content-Type, got %q", ct)
	}
	if disp := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(disp, "inline") {
		t.Fatalf("expected inline Content-Disposition, got %q", disp)
	}
}

func TestServerChunkedResumableUpload(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	// 1. Init upload for 11-byte payload.
	initReq := httptest.NewRequest(http.MethodPost, "/api/upload/init", strings.NewReader(`{"name":"big.bin","size":11}`))
	initReq.RemoteAddr = "127.0.0.1:1234"
	initRec := httptest.NewRecorder()
	h.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("init = %d (%s)", initRec.Code, initRec.Body.String())
	}
	var initResp struct {
		UploadID string `json:"uploadId"`
		Offset   int64  `json:"offset"`
	}
	_ = json.Unmarshal(initRec.Body.Bytes(), &initResp)
	if initResp.UploadID == "" || initResp.Offset != 0 {
		t.Fatalf("unexpected init response: %+v", initResp)
	}

	// 2. Upload first 5 bytes.
	c1 := httptest.NewRequest(http.MethodPut, "/api/upload/chunk/"+initResp.UploadID+"?offset=0", strings.NewReader("hello"))
	c1.RemoteAddr = "127.0.0.1:1234"
	c1Rec := httptest.NewRecorder()
	h.ServeHTTP(c1Rec, c1)
	if c1Rec.Code != http.StatusOK {
		t.Fatalf("chunk 1 = %d", c1Rec.Code)
	}

	// 3. Simulate client reconnect calling init with existing uploadId -> resumes at offset 5.
	resReq := httptest.NewRequest(http.MethodPost, "/api/upload/init", strings.NewReader(`{"uploadId":"`+initResp.UploadID+`","name":"big.bin","size":11}`))
	resReq.RemoteAddr = "127.0.0.1:1234"
	resRec := httptest.NewRecorder()
	h.ServeHTTP(resRec, resReq)
	_ = json.Unmarshal(resRec.Body.Bytes(), &initResp)
	if initResp.Offset != 5 {
		t.Fatalf("expected resume offset 5, got %d", initResp.Offset)
	}

	// 4. Upload remaining 6 bytes.
	c2 := httptest.NewRequest(http.MethodPut, "/api/upload/chunk/"+initResp.UploadID+"?offset=5", strings.NewReader(" world"))
	c2.RemoteAddr = "127.0.0.1:1234"
	c2Rec := httptest.NewRecorder()
	h.ServeHTTP(c2Rec, c2)
	if c2Rec.Code != http.StatusOK {
		t.Fatalf("chunk 2 = %d", c2Rec.Code)
	}

	// 5. Finish upload.
	finReq := httptest.NewRequest(http.MethodPost, "/api/upload/finish/"+initResp.UploadID, nil)
	finReq.RemoteAddr = "127.0.0.1:1234"
	finRec := httptest.NewRecorder()
	h.ServeHTTP(finRec, finReq)
	if finRec.Code != http.StatusNoContent {
		t.Fatalf("finish = %d (%s)", finRec.Code, finRec.Body.String())
	}

	items := srv.cfg.Store.List()
	if len(items) != 1 || items[0].Name != "big.bin" || items[0].Size != 11 {
		t.Fatalf("unexpected finalized item: %+v", items)
	}
}

func TestPullCounting(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	newBurnItem := func(name string) string {
		t.Helper()
		it, err := srv.cfg.Store.SaveFile(name, strings.NewReader("payload-bytes"), "PC", 0, 1)
		if err != nil {
			t.Fatalf("SaveFile: %v", err)
		}
		return it.ID
	}
	alive := func(id string) bool {
		_, ok := srv.cfg.Store.Get(id)
		return ok
	}
	do := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// A preview must not count, so a one-time item survives being looked at.
	previewID := newBurnItem("preview.txt")
	do(httptest.NewRequest(http.MethodGet, "/dl/"+previewID+"?inline=1", nil))
	if !alive(previewID) {
		t.Fatalf("inline preview must not burn the item")
	}
	if it, _ := srv.cfg.Store.Get(previewID); it.Hits != 0 {
		t.Fatalf("inline preview incremented Hits to %d", it.Hits)
	}

	// A HEAD probe must not count either.
	headID := newBurnItem("head.txt")
	do(httptest.NewRequest(http.MethodHead, "/dl/"+headID, nil))
	if !alive(headID) {
		t.Fatalf("HEAD must not burn the item")
	}

	// A ranged request must not count (media streaming / resume).
	rangeID := newBurnItem("range.txt")
	rangeReq := httptest.NewRequest(http.MethodGet, "/dl/"+rangeID, nil)
	rangeReq.Header.Set("Range", "bytes=0-")
	do(rangeReq)
	if !alive(rangeID) {
		t.Fatalf("ranged GET must not burn the item")
	}

	// A bare GET is a real pull, so it burns.
	bareID := newBurnItem("bare.txt")
	do(httptest.NewRequest(http.MethodGet, "/dl/"+bareID, nil))
	if alive(bareID) {
		t.Fatalf("bare GET should burn a maxHits=1 item")
	}

	// ?dl=1 counts even when the client also sends a Range.
	dlID := newBurnItem("explicit.txt")
	dlReq := httptest.NewRequest(http.MethodGet, "/dl/"+dlID+"?dl=1", nil)
	dlReq.Header.Set("Range", "bytes=0-")
	do(dlReq)
	if alive(dlID) {
		t.Fatalf("?dl=1 should burn even with a Range header")
	}
}

func TestBundleSingleFilePullCounts(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	it, err := srv.cfg.Store.AddBundle("docs", []store.BundleFile{
		{ID: "blobAAA", Name: "a.txt", Size: 3},
	}, "PC", 0, 1)
	if err != nil {
		t.Fatalf("AddBundle: %v", err)
	}
	dir := srv.cfg.Store.Dir()
	if err := os.WriteFile(filepath.Join(dir, "files", "blobAAA"), []byte("abc"), 0o644); err != nil {
		t.Fatalf("write blob: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/dl/"+it.ID+"?file=blobAAA", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bundle member download = %d", rec.Code)
	}
	if _, ok := srv.cfg.Store.Get(it.ID); ok {
		t.Fatalf("downloading a bundle member should count and burn the one-time bundle")
	}
}

func TestConditionalGET(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	it, err := srv.cfg.Store.SaveFile("cond.txt", strings.NewReader("conditional"), "PC", 0, 0)
	if err != nil {
		t.Fatalf("SaveFile: %v", err)
	}

	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/dl/"+it.ID, nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first GET = %d", first.Code)
	}
	lastMod := first.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Fatalf("expected Last-Modified to be set")
	}

	second := httptest.NewRequest(http.MethodGet, "/dl/"+it.ID, nil)
	second.Header.Set("If-Modified-Since", lastMod)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, second)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for an unchanged file, got %d", rec.Code)
	}
}

func TestPublicAssetsUnauthed(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	srv := New(Config{
		ShareURL: "http://127.0.0.1:8080",
		Store:    st,
		Hub:      hub.New(),
		Auth:     auth.NewManager("1234", true, false),
	})
	h := srv.Handler()

	// The login page needs its own logo before the guest is authenticated.
	iconReq := httptest.NewRequest(http.MethodGet, "/icon.png", nil)
	iconReq.RemoteAddr = "192.0.2.55:4321"
	iconRec := httptest.NewRecorder()
	h.ServeHTTP(iconRec, iconReq)
	if iconRec.Code != http.StatusOK {
		t.Fatalf("GET /icon.png = %d, want 200", iconRec.Code)
	}

	fontReq := httptest.NewRequest(http.MethodGet, "/fonts/geist-latin.woff2", nil)
	fontReq.RemoteAddr = "192.0.2.55:4321"
	fontRec := httptest.NewRecorder()
	h.ServeHTTP(fontRec, fontReq)
	if fontRec.Code != http.StatusOK {
		t.Fatalf("GET /fonts/geist-latin.woff2 = %d, want 200 (login page needs it before auth)", fontRec.Code)
	}

	// API routes stay protected.
	stateReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stateReq.RemoteAddr = "192.0.2.55:4321"
	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, stateReq)
	if stateRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/state = %d, want 401", stateRec.Code)
	}
}

func TestSecurityHeadersAndCSP(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatalf("expected a Content-Security-Policy header")
	}
	for _, want := range []string{"default-src 'self'", "object-src 'none'", "'sha256-"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP missing %q: %s", want, csp)
		}
	}
	if pp := rec.Header().Get("Permissions-Policy"); !strings.Contains(pp, "camera=") {
		t.Fatalf("expected Permissions-Policy, got %q", pp)
	}
}

func TestPWAEndpoints(t *testing.T) {
	srv := newTestServer(t, true, false)
	h := srv.Handler()
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	manifest := get("/manifest.webmanifest")
	if manifest.Code != http.StatusOK {
		t.Fatalf("manifest = %d", manifest.Code)
	}
	if ct := manifest.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest Content-Type = %q", ct)
	}
	if body := manifest.Body.String(); !strings.Contains(body, "\"start_url\"") || !strings.Contains(body, "icon-512.png") {
		t.Fatalf("manifest body looks wrong: %s", body)
	}

	sw := get("/sw.js")
	if sw.Code != http.StatusOK {
		t.Fatalf("sw.js = %d", sw.Code)
	}
	if ct := sw.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Fatalf("sw.js Content-Type = %q", ct)
	}
	if allowed := sw.Header().Get("Service-Worker-Allowed"); allowed != "/" {
		t.Fatalf("Service-Worker-Allowed = %q", allowed)
	}

	icon := get("/pwa/icon-192.png")
	if icon.Code != http.StatusOK || icon.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("pwa icon = %d %q", icon.Code, icon.Header().Get("Content-Type"))
	}
	if icon.Body.Len() == 0 {
		t.Fatalf("pwa icon body is empty")
	}

	if unknown := get("/pwa/../../index.html"); unknown.Code == http.StatusOK {
		t.Fatalf("unexpected 200 for a non-allow-listed PWA path")
	}
}

func TestPWAEndpointsUnauthed(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	srv := New(Config{
		ShareURL: "http://127.0.0.1:8080",
		Store:    st,
		Hub:      hub.New(),
		Auth:     auth.NewManager("1234", true, false),
	})
	h := srv.Handler()

	for _, path := range []string{
		"/manifest.webmanifest",
		"/sw.js",
		"/pwa/icon-192.png",
		"/pwa/icon-512.png",
		"/pwa/icon-maskable-512.png",
		"/pwa/apple-touch-icon.png",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "192.0.2.55:4321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200 before login", path, rec.Code)
		}
	}
}
