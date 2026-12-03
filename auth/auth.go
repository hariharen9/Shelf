// Package auth handles host detection, guest permissions, PIN verification, and session cookies.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"shelf/netutil"
)

const sessionCookieName = "shelf"

// Session represents a persisted guest authentication session.
type Session struct {
	Token     string `json:"token"`
	Device    string `json:"device,omitempty"`
	ExpiresAt int64  `json:"expiresAt"` // unix ms
}

// Manager encapsulates Shelf's host/guest access control and PIN sessions.
type Manager struct {
	pin           string
	localIPs      map[string]bool
	guestUpload   atomic.Bool
	guestDelete   atomic.Bool
	clipboardSync atomic.Bool

	sessMu       sync.Mutex
	sessionsPath string
	sessions     map[string]Session
}

// NewManager creates an auth Manager. If pinFlag is "auto", a random 4-digit PIN is generated.
func NewManager(pinFlag string, guestUpload, guestDelete bool) *Manager {
	return NewManagerWithStore(pinFlag, guestUpload, guestDelete, "")
}

// NewManagerWithStore creates an auth Manager that persists PIN sessions to sessionsPath if non-empty.
func NewManagerWithStore(pinFlag string, guestUpload, guestDelete bool, sessionsPath string) *Manager {
	pin := pinFlag
	if pinFlag == "auto" {
		b := make([]byte, 2)
		_, _ = rand.Read(b)
		pin = fmt.Sprintf("%04d", (int(b[0])<<8|int(b[1]))%10000)
	}
	m := &Manager{
		pin:          pin,
		localIPs:     netutil.LocalIPSet(),
		sessionsPath: sessionsPath,
		sessions:     make(map[string]Session),
	}
	m.guestUpload.Store(guestUpload)
	m.guestDelete.Store(guestDelete)
	m.loadSessions()
	return m
}

func (m *Manager) loadSessions() {
	if m.sessionsPath == "" {
		return
	}
	b, err := os.ReadFile(m.sessionsPath)
	if err != nil {
		return
	}
	var list []Session
	if json.Unmarshal(b, &list) != nil {
		return
	}
	now := time.Now().UnixMilli()
	for _, s := range list {
		if s.ExpiresAt > now {
			m.sessions[s.Token] = s
		}
	}
}

func (m *Manager) saveSessionsLocked() {
	if m.sessionsPath == "" {
		return
	}
	now := time.Now().UnixMilli()
	list := make([]Session, 0, len(m.sessions))
	for tok, s := range m.sessions {
		if s.ExpiresAt <= now {
			delete(m.sessions, tok)
			continue
		}
		list = append(list, s)
	}
	b, _ := json.Marshal(list)
	tmp := m.sessionsPath + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, m.sessionsPath)
	}
}

// PIN returns the active PIN (empty if disabled).
func (m *Manager) PIN() string { return m.pin }

// GuestUpload reports whether non-host devices may add items.
func (m *Manager) GuestUpload() bool { return m.guestUpload.Load() }

// SetGuestUpload updates whether non-host devices may add items.
func (m *Manager) SetGuestUpload(v bool) { m.guestUpload.Store(v) }

// GuestDelete reports whether non-host devices may remove individual items.
func (m *Manager) GuestDelete() bool { return m.guestDelete.Load() }

// SetGuestDelete updates whether non-host devices may remove individual items.
func (m *Manager) SetGuestDelete(v bool) { m.guestDelete.Store(v) }

// ClipboardSync reports whether live clipboard sync mode is enabled.
func (m *Manager) ClipboardSync() bool { return m.clipboardSync.Load() }

// SetClipboardSync updates whether live clipboard sync mode is enabled.
func (m *Manager) SetClipboardSync(v bool) { m.clipboardSync.Store(v) }

// IsHost reports whether r originates from the host machine (loopback or local LAN IP).
func (m *Manager) IsHost(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || m.localIPs[ip.String()])
}

// Authed reports whether r is authorized to access Shelf.
func (m *Manager) Authed(r *http.Request) bool {
	if m.pin == "" || m.IsHost(r) {
		return true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	s, ok := m.sessions[c.Value]
	return ok && s.ExpiresAt > time.Now().UnixMilli()
}

// Gate wraps next with a predicate check, returning 403 Forbidden with msg when false.
func Gate(ok func(*http.Request) bool, msg string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) {
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// HostOnly restricts a handler to requests from the host machine.
func (m *Manager) HostOnly(next http.HandlerFunc) http.HandlerFunc {
	return Gate(m.IsHost, "only the host can do this", next)
}

// AddGate restricts a handler to the host or guests when guestUpload is enabled.
func (m *Manager) AddGate(next http.HandlerFunc) http.HandlerFunc {
	return Gate(func(r *http.Request) bool {
		return m.IsHost(r) || m.guestUpload.Load()
	}, "adding is turned off by the host", next)
}

// DelGate restricts a handler to the host or guests when guestDelete is enabled.
func (m *Manager) DelGate(next http.HandlerFunc) http.HandlerFunc {
	return Gate(func(r *http.Request) bool {
		return m.IsHost(r) || m.guestDelete.Load()
	}, "only the host can remove items", next)
}

// Guard enforces X-Content-Type-Options, handles POST /login, and gates unauthenticated requests.
func (m *Manager) Guard(loginHTML string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/login" && r.Method == http.MethodPost {
			m.handleLogin(w, r)
			return
		}
		if !m.Authed(r) {
			if r.URL.Path == "/" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, loginHTML)
				return
			}
			http.Error(w, "PIN required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PIN string `json:"pin"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in)
	if subtle.ConstantTimeCompare([]byte(in.PIN), []byte(m.pin)) != 1 {
		time.Sleep(time.Second)
		http.Error(w, "wrong PIN", http.StatusForbidden)
		return
	}
	tok := netutil.RandomHex(16)
	m.sessMu.Lock()
	m.sessions[tok] = Session{
		Token:     tok,
		Device:    netutil.DeviceName(r.UserAgent(), r.RemoteAddr),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour).UnixMilli(),
	}
	m.saveSessionsLocked()
	m.sessMu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 86400,
	})
	w.WriteHeader(http.StatusNoContent)
}
