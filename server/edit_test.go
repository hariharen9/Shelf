package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shelf/auth"
	"shelf/hub"
	"shelf/store"
)

// newPinServer builds a server whose PIN requires a session for guests.
func newPinServer(t *testing.T, pin string) (*Server, *auth.Manager) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	au := auth.NewManager(pin, true, false)
	return New(Config{ShareURL: "http://127.0.0.1:8080", Store: st, Hub: hub.New(), Auth: au}), au
}

func uploadFileAs(t *testing.T, srv *Server, remoteAddr string, cookies ...*http.Cookie) store.Item {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "secret.txt")
	_, _ = fw.Write([]byte("top secret"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = remoteAddr
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("upload = %d (%s)", rec.Code, rec.Body.String())
	}
	items := srv.cfg.Store.List()
	if len(items) == 0 {
		t.Fatal("upload created no item")
	}
	return items[0]
}

// guestCookie logs in as a guest and returns the session cookie.
func guestCookie(t *testing.T, srv *Server, remoteAddr, pin string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"`+pin+`"}`))
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("login = %d", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "shelf" {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestItemPasswordGate(t *testing.T) {
	srv, _ := newPinServer(t, "9999")
	it := uploadFileAs(t, srv, "127.0.0.1:1")

	// Host sets a password.
	req := httptest.NewRequest(http.MethodPost, "/api/items/"+it.ID+"/password", strings.NewReader(`{"password":"hunter2"}`))
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("set password = %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "passwordHash") {
		t.Fatal("password response leaked the hash")
	}

	// The hash is never exposed in /api/state.
	stateReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stateReq.RemoteAddr = "127.0.0.1:1"
	stateRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(stateRec, stateReq)
	if strings.Contains(stateRec.Body.String(), "passwordHash") {
		t.Fatal("state leaked passwordHash")
	}

	guestAddr := "192.0.2.7:5000"
	gc := guestCookie(t, srv, guestAddr, "9999")

	// A guest without the item cookie is blocked.
	dl := httptest.NewRequest(http.MethodGet, "/dl/"+it.ID, nil)
	dl.RemoteAddr = guestAddr
	dl.AddCookie(gc)
	dlRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(dlRec, dl)
	if dlRec.Code != http.StatusUnauthorized {
		t.Fatalf("password-protected download = %d, want 401", dlRec.Code)
	}

	// Wrong password is rejected.
	bad := httptest.NewRequest(http.MethodPost, "/api/items/"+it.ID+"/unlock", strings.NewReader(`{"password":"nope"}`))
	bad.RemoteAddr = guestAddr
	bad.AddCookie(gc)
	badRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("wrong unlock = %d, want 403", badRec.Code)
	}

	// Correct password sets a scoped cookie, after which the download works.
	ok := httptest.NewRequest(http.MethodPost, "/api/items/"+it.ID+"/unlock", strings.NewReader(`{"password":"hunter2"}`))
	ok.RemoteAddr = guestAddr
	ok.AddCookie(gc)
	okRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(okRec, ok)
	if okRec.Code != http.StatusNoContent {
		t.Fatalf("unlock = %d (%s)", okRec.Code, okRec.Body.String())
	}
	var unlock *http.Cookie
	for _, c := range okRec.Result().Cookies() {
		if c.Name == "shelf_unlock_"+it.ID {
			unlock = c
		}
	}
	if unlock == nil {
		t.Fatal("unlock set no cookie")
	}
	dl2 := httptest.NewRequest(http.MethodGet, "/dl/"+it.ID, nil)
	dl2.RemoteAddr = guestAddr
	dl2.AddCookie(gc)
	dl2.AddCookie(unlock)
	dl2Rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(dl2Rec, dl2)
	if dl2Rec.Code != http.StatusOK {
		t.Fatalf("unlocked download = %d", dl2Rec.Code)
	}
}

func TestModifyItemRenameAndTTLHostOnly(t *testing.T) {
	srv, _ := newPinServer(t, "")
	it := uploadFileAs(t, srv, "127.0.0.1:1")

	body := `{"name":"quarterly.pdf","ttl":3600}`
	req := httptest.NewRequest(http.MethodPatch, "/api/items/"+it.ID, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch = %d (%s)", rec.Code, rec.Body.String())
	}
	got, _ := srv.cfg.Store.Get(it.ID)
	if got.Name != "quarterly.pdf" || got.Expires == 0 {
		t.Fatalf("after patch: name=%q expires=%d", got.Name, got.Expires)
	}

	// A guest cannot rename even with guest upload enabled.
	guest := httptest.NewRequest(http.MethodPatch, "/api/items/"+it.ID, strings.NewReader(`{"name":"hacked"}`))
	guest.RemoteAddr = "192.0.2.9:5000"
	grec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(grec, guest)
	if grec.Code != http.StatusForbidden {
		t.Fatalf("guest patch = %d, want 403", grec.Code)
	}
}

func TestRevokeDevice(t *testing.T) {
	srv, au := newPinServer(t, "4242")
	addr := "192.0.2.20:6000"
	gc := guestCookie(t, srv, addr, "4242")

	sessions := au.Sessions()
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	tok := sessions[0].Token

	rev := httptest.NewRequest(http.MethodDelete, "/api/devices/"+tok, nil)
	rev.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, rev)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke = %d", rec.Code)
	}
	if len(au.Sessions()) != 0 {
		t.Fatal("session not revoked")
	}

	// The revoked cookie no longer authenticates.
	st := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	st.RemoteAddr = addr
	st.AddCookie(gc)
	srec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(srec, st)
	if srec.Code != http.StatusUnauthorized {
		t.Fatalf("state after revoke = %d, want 401", srec.Code)
	}
}
