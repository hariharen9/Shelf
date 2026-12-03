package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
