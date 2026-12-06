package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"shelf/web"
)

func TestHostAndPINAuth(t *testing.T) {
	m := NewManager("1234", true, false)

	// Host request (loopback) bypasses PIN.
	hostReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	hostReq.RemoteAddr = "127.0.0.1:54321"
	if !m.IsHost(hostReq) || !m.Authed(hostReq) {
		t.Fatalf("expected loopback request to be host and authed")
	}

	// Guest request without cookie is rejected.
	guestReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	guestReq.RemoteAddr = "192.0.2.55:54321"
	if m.IsHost(guestReq) || m.Authed(guestReq) {
		t.Fatalf("expected external request without cookie to be unauthenticated")
	}

	// Login via Guard sets session cookie.
	h := m.Guard("<form>login</form>", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	loginReq := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"1234"}`))
	loginReq.RemoteAddr = "192.0.2.55:54321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, loginReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on login, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}

	authedReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	authedReq.RemoteAddr = "192.0.2.55:54321"
	authedReq.AddCookie(cookies[0])
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, authedReq)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d", rec2.Code)
	}
}

func TestPersistentSessions(t *testing.T) {
	sessPath := filepath.Join(t.TempDir(), "sessions.json")
	m1 := NewManagerWithStore("4321", true, false, sessPath)
	h := m1.Guard("<form>login</form>", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	loginReq := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"4321"}`))
	loginReq.RemoteAddr = "192.0.2.99:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, loginReq)
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}

	// Simulate server restart by loading a fresh Manager from the same sessions.json.
	m2 := NewManagerWithStore("4321", true, false, sessPath)
	guestReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	guestReq.RemoteAddr = "192.0.2.99:1234"
	guestReq.AddCookie(cookies[0])
	if !m2.Authed(guestReq) {
		t.Fatalf("expected persisted session to remain valid after restart")
	}
}

func TestRevokeSessions(t *testing.T) {
	sessPath := filepath.Join(t.TempDir(), "sessions.json")
	m := NewManagerWithStore("9999", true, false, sessPath)
	h := m.Guard("<form>login</form>", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	login := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"9999"}`))
	login.RemoteAddr = "192.0.2.77:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, login)
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected a session cookie")
	}

	guest := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		r.RemoteAddr = "192.0.2.77:5555"
		r.AddCookie(cookies[0])
		return r
	}
	if !m.Authed(guest()) {
		t.Fatalf("session should be valid before revocation")
	}

	m.SetPIN("8888")
	m.RevokeSessions()

	if m.Authed(guest()) {
		t.Fatalf("session must be invalid after RevokeSessions")
	}
	// The host bypasses PIN auth entirely and must stay connected.
	hostReq := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	hostReq.RemoteAddr = "127.0.0.1:1"
	if !m.Authed(hostReq) {
		t.Fatalf("host must remain authenticated after revocation")
	}
	// Revocation survives a restart: the persisted file was rewritten.
	m2 := NewManagerWithStore("8888", true, false, sessPath)
	guest2 := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	guest2.RemoteAddr = "192.0.2.77:5555"
	guest2.AddCookie(cookies[0])
	if m2.Authed(guest2) {
		t.Fatalf("revoked session must not come back after a restart")
	}
}

func TestLoginLockout(t *testing.T) {
	m := NewManager("2468", true, false)
	h := m.Guard("<form>login</form>", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	attempt := func(pin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"`+pin+`"}`))
		r.RemoteAddr = "198.51.100.9:3456"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	for i := 0; i < lockoutAfter; i++ {
		if rec := attempt("0000"); rec.Code != http.StatusForbidden {
			t.Fatalf("attempt %d = %d, want 403", i+1, rec.Code)
		}
	}

	// Once the threshold is reached the device is throttled, even with the right PIN.
	locked := attempt("2468")
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 while locked out, got %d", locked.Code)
	}
	if locked.Header().Get("Retry-After") == "" {
		t.Fatalf("429 response should carry Retry-After")
	}

	// A different device is unaffected.
	other := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"pin":"2468"}`))
	other.RemoteAddr = "203.0.113.4:1111"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, other)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("a different device should not be locked out, got %d", rec.Code)
	}
}

func TestPublicPathsBeforeLogin(t *testing.T) {
	m := NewManager("1111", true, false)
	h := m.Guard("<form>login</form>", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, path := range []string{"/icon.png", "/Shelf.apk"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "192.0.2.5:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d, want 200 without a session", path, rec.Code)
		}
	}

	// A path that merely starts with a public prefix must still be rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.RemoteAddr = "192.0.2.5:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/state = %d, want 401", rec.Code)
	}
}

// TestLoginPageAssetsArePublic guards against the login page requesting
// something the PIN gate rejects: anything it references locally would render
// unstyled or with fallback fonts on the very screen used to authenticate.
func TestLoginPageAssetsArePublic(t *testing.T) {
	refs := localAssetRefs(web.LoginHTML)
	if len(refs) == 0 {
		t.Fatalf("expected login.html to reference local assets")
	}
	for _, ref := range refs {
		if !publicPaths[ref] {
			t.Errorf("login.html loads %s but it is not in publicPaths; it would 401 before login", ref)
		}
	}
}

// TestFontPathsPublicButNoWildcard confirms exactly the two embedded fonts are
// public and the font route is not opened up wholesale.
func TestFontPathsPublicButNoWildcard(t *testing.T) {
	for _, name := range []string{"geist-latin.woff2", "geist-mono-latin.woff2"} {
		if !publicPaths["/fonts/"+name] {
			t.Errorf("/fonts/%s should be public for the login screen", name)
		}
	}
	for _, p := range []string{"/fonts/", "/fonts/other.woff2", "/fonts/../../index.html"} {
		if publicPaths[p] {
			t.Errorf("%s must not be public", p)
		}
	}
}

var assetRefRe = regexp.MustCompile(`(?:src|href)="(/[^"]*)"|url\("(/[^"]*)"\)`)

// localAssetRefs extracts same-origin asset paths referenced by an HTML page.
func localAssetRefs(page string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, m := range assetRefRe.FindAllStringSubmatch(page, -1) {
		ref := m[1]
		if ref == "" {
			ref = m[2]
		}
		if ref == "" || ref == "/" {
			continue
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, ref)
	}
	return out
}
