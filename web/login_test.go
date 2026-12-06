package web

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

// TestLoginCSPHashMatchesServedPage guards the case the running-server check
// cannot reach from a host machine: the login page is only served to a guest,
// so its CSP hash must be validated directly against the embedded HTML.
func TestLoginCSPHashMatchesServedPage(t *testing.T) {
	csp := CSP()
	scripts := inlineScriptRe.FindAllStringSubmatch(LoginHTML, -1)
	if len(scripts) == 0 {
		t.Fatalf("login.html has no inline script; expected one")
	}
	for _, m := range scripts {
		if strings.TrimSpace(m[1]) == "" {
			continue
		}
		sum := sha256.Sum256([]byte(m[1]))
		token := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !strings.Contains(csp, token) {
			t.Fatalf("login.html inline script hash %s missing from CSP", token)
		}
	}
	// The login page must not reference a remote font origin either.
	if strings.Contains(LoginHTML, "googleapis") || strings.Contains(LoginHTML, "gstatic") {
		t.Fatalf("login.html still references Google Fonts")
	}
	if !strings.Contains(LoginHTML, "/fonts/geist-latin.woff2") {
		t.Fatalf("login.html should load the local Geist font")
	}
	// The 429 path added to the login form must be present.
	if !regexp.MustCompile(`Retry-After`).MatchString(LoginHTML) {
		t.Fatalf("login.html should surface the lockout Retry-After")
	}
}
