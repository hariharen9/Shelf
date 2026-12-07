// Package auth handles host detection, guest permissions, PIN verification, and session cookies.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"shelf/netutil"
)

const sessionCookieName = "shelf"

const (
	// maxPINLen bounds the login body so an oversized PIN is rejected outright.
	maxPINLen = 64
	// lockoutAfter is the number of consecutive failures before a device is throttled.
	lockoutAfter = 5
	// maxLockout caps the exponential backoff applied to a failing device.
	maxLockout = 5 * time.Minute
	// attemptTTL is how long an idle failure record is kept.
	attemptTTL = time.Hour
	// maxAttemptKeys bounds the failure map so a hostile client cannot grow it without limit.
	maxAttemptKeys = 1024
)

// publicPaths are served without authentication so the login page can render
// itself (logo and self-hosted fonts) and a guest can still download the
// companion app. Everything else requires a PIN session.
var publicPaths = map[string]bool{
	"/icon.png":                     true,
	"/Shelf.apk":                    true,
	"/fonts/geist-latin.woff2":      true,
	"/fonts/geist-mono-latin.woff2": true,
	"/manifest.webmanifest":         true,
	"/sw.js":                        true,
	"/pwa/icon-192.png":             true,
	"/pwa/icon-512.png":             true,
	"/pwa/icon-maskable-512.png":    true,
	"/pwa/apple-touch-icon.png":     true,
}

// Session represents a persisted guest authentication session.
type Session struct {
	Token     string `json:"token"`
	Device    string `json:"device,omitempty"`
	Name      string `json:"name,omitempty"`   // host-assigned label, overrides Device
	Hidden    bool   `json:"hidden,omitempty"` // host hid this device from the list
	ExpiresAt int64  `json:"expiresAt"`        // unix ms
}

// attemptState tracks consecutive failed PIN attempts for one device.
type attemptState struct {
	fails     int
	lockedTil time.Time
	last      time.Time
}

// Manager encapsulates Shelf's host/guest access control and PIN sessions.
type Manager struct {
	pinMu       sync.RWMutex
	pin         string
	localIPs    map[string]bool
	guestUpload atomic.Bool
	guestDelete atomic.Bool

	sessMu       sync.Mutex
	sessionsPath string
	sessions     map[string]Session

	attMu    sync.Mutex
	attempts map[string]*attemptState
	lastGC   time.Time
}

// NewManager creates an auth Manager. If pinFlag is "auto", a random 6-digit PIN is generated.
func NewManager(pinFlag string, guestUpload, guestDelete bool) *Manager {
	return NewManagerWithStore(pinFlag, guestUpload, guestDelete, "")
}

// NewManagerWithStore creates an auth Manager that persists PIN sessions to sessionsPath if non-empty.
func NewManagerWithStore(pinFlag string, guestUpload, guestDelete bool, sessionsPath string) *Manager {
	pin := pinFlag
	if pinFlag == "auto" {
		pin = RandomPIN()
	}
	m := &Manager{
		pin:          pin,
		localIPs:     netutil.LocalIPSet(),
		sessionsPath: sessionsPath,
		sessions:     make(map[string]Session),
		attempts:     make(map[string]*attemptState),
	}
	m.guestUpload.Store(guestUpload)
	m.guestDelete.Store(guestDelete)
	m.loadSessions()
	return m
}

// RandomPIN returns a cryptographically random 6-digit PIN.
func RandomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "000000"
	}
	return fmt.Sprintf("%06d", n.Int64())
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
func (m *Manager) PIN() string {
	m.pinMu.RLock()
	defer m.pinMu.RUnlock()
	return m.pin
}

// SetPIN updates the active PIN at runtime (empty disables PIN auth).
// It deliberately does not revoke sessions: startup restores the persisted PIN
// through this method, and callers that change the PIN interactively should
// also call RevokeSessions.
func (m *Manager) SetPIN(pin string) {
	m.pinMu.Lock()
	m.pin = pin
	m.pinMu.Unlock()
}

// RevokeSessions invalidates every persisted guest session. Host requests bypass
// PIN auth entirely, so the host stays connected.
func (m *Manager) RevokeSessions() {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	m.sessions = make(map[string]Session)
	m.saveSessionsLocked()
}

// Sessions returns a copy of all live sessions, for the host Devices view.
func (m *Manager) Sessions() []Session {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	now := time.Now().UnixMilli()
	out := make([]Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s.ExpiresAt > now {
			out = append(out, s)
		}
	}
	return out
}

// SetSessionName assigns a host label to a live session.
func (m *Manager) SetSessionName(token, name string) bool {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	s, ok := m.sessions[token]
	if !ok {
		return false
	}
	s.Name = strings.TrimSpace(name)
	m.sessions[token] = s
	m.saveSessionsLocked()
	return true
}

// SetSessionHidden marks a session hidden (or visible) in the host Devices view.
func (m *Manager) SetSessionHidden(token string, hidden bool) bool {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	s, ok := m.sessions[token]
	if !ok {
		return false
	}
	s.Hidden = hidden
	m.sessions[token] = s
	m.saveSessionsLocked()
	return true
}

// RevokeSession invalidates a single session token. Returns false if unknown.
func (m *Manager) RevokeSession(token string) bool {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	if _, ok := m.sessions[token]; !ok {
		return false
	}
	delete(m.sessions, token)
	m.saveSessionsLocked()
	return true
}

// HiddenTokens returns the set of session tokens the host has hidden.
func (m *Manager) HiddenTokens() map[string]bool {
	m.sessMu.Lock()
	defer m.sessMu.Unlock()
	out := make(map[string]bool)
	for tok, s := range m.sessions {
		if s.Hidden {
			out[tok] = true
		}
	}
	return out
}

// SessionForToken returns the current token string for the caller's cookie.
func (m *Manager) SessionForToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		return c.Value
	}
	return ""
}

// GuestUpload reports whether non-host devices may add items.
func (m *Manager) GuestUpload() bool { return m.guestUpload.Load() }

// SetGuestUpload updates whether non-host devices may add items.
func (m *Manager) SetGuestUpload(v bool) { m.guestUpload.Store(v) }

// GuestDelete reports whether non-host devices may remove individual items.
func (m *Manager) GuestDelete() bool { return m.guestDelete.Load() }

// SetGuestDelete updates whether non-host devices may remove individual items.
func (m *Manager) SetGuestDelete(v bool) { m.guestDelete.Store(v) }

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
	if m.PIN() == "" || m.IsHost(r) {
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
			if publicPaths[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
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
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || len(in.PIN) > maxPINLen {
		http.Error(w, "bad login", http.StatusBadRequest)
		return
	}

	key := clientKey(r.RemoteAddr)
	if wait, locked := m.lockoutRemaining(key); locked {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		http.Error(w, "too many attempts, try again shortly", http.StatusTooManyRequests)
		return
	}

	if subtle.ConstantTimeCompare([]byte(in.PIN), []byte(m.PIN())) != 1 {
		m.recordFailure(key)
		http.Error(w, "wrong PIN", http.StatusForbidden)
		return
	}
	m.clearFailures(key)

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

// clientKey reduces a RemoteAddr to the address used to track failed attempts.
func clientKey(remoteAddr string) string {
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return h
	}
	return remoteAddr
}

// lockoutRemaining reports how long the device must wait and whether it is locked.
func (m *Manager) lockoutRemaining(key string) (time.Duration, bool) {
	m.attMu.Lock()
	defer m.attMu.Unlock()
	st, ok := m.attempts[key]
	if !ok {
		return 0, false
	}
	wait := time.Until(st.lockedTil)
	if wait <= 0 {
		return 0, false
	}
	return wait, true
}

// recordFailure increments the failure counter and applies exponential backoff.
func (m *Manager) recordFailure(key string) {
	now := time.Now()
	m.attMu.Lock()
	defer m.attMu.Unlock()
	m.pruneAttemptsLocked(now)

	st, ok := m.attempts[key]
	if !ok {
		if len(m.attempts) >= maxAttemptKeys {
			return
		}
		st = &attemptState{}
		m.attempts[key] = st
	}
	st.fails++
	st.last = now
	if st.fails >= lockoutAfter {
		backoff := maxLockout
		// 1s, 2s, 4s, ... doubling per extra failure, capped at maxLockout.
		if shift := st.fails - lockoutAfter; shift < 30 {
			if d := time.Duration(1<<uint(shift)) * time.Second; d < maxLockout {
				backoff = d
			}
		}
		st.lockedTil = now.Add(backoff)
	}
}

// clearFailures drops the failure record for a device after a successful login.
func (m *Manager) clearFailures(key string) {
	m.attMu.Lock()
	defer m.attMu.Unlock()
	delete(m.attempts, key)
}

// pruneAttemptsLocked drops idle records and bounds the map size.
func (m *Manager) pruneAttemptsLocked(now time.Time) {
	if now.Sub(m.lastGC) < 10*time.Minute && len(m.attempts) < maxAttemptKeys {
		return
	}
	m.lastGC = now
	for k, st := range m.attempts {
		if now.Sub(st.last) > attemptTTL && now.After(st.lockedTil) {
			delete(m.attempts, k)
		}
	}
	for k := range m.attempts {
		if len(m.attempts) < maxAttemptKeys {
			break
		}
		delete(m.attempts, k)
	}
}
