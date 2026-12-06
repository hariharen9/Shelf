package web

import (
	"bytes"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

const privacyClaim = "100% Local"

var inlineHandlerRe = regexp.MustCompile(`(?i)\son(error|click|load|change|submit|input|keydown|mouseover|focus)\s*=`)

// markupOnly strips <script> bodies so JavaScript property assignments such as
// `xhr.onerror = ...` are not mistaken for inline HTML event attributes.
func markupOnly(page string) string {
	return regexp.MustCompile(`(?s)<script\b[^>]*>.*?</script>`).ReplaceAllString(page, "")
}

func TestNoInlineEventHandlers(t *testing.T) {
	for name, page := range map[string]string{"index.html": IndexHTML, "login.html": LoginHTML} {
		if loc := inlineHandlerRe.FindString(markupOnly(page)); loc != "" {
			t.Errorf("%s contains an inline event handler (%q); a strict CSP would block it", name, strings.TrimSpace(loc))
		}
	}
}

func TestNoExternalAssets(t *testing.T) {
	// The app UI must not reach the internet: the portal advertises itself as
	// a zero-cloud local-network tool, and a strict CSP forbids remote origins.
	for name, page := range map[string]string{"index.html": IndexHTML, "login.html": LoginHTML} {
		if strings.Contains(page, "fonts.googleapis.com") || strings.Contains(page, "fonts.gstatic.com") {
			t.Errorf("%s still loads Google Fonts", name)
		}
		if strings.Contains(page, "https://fonts.") {
			t.Errorf("%s still references an external font origin", name)
		}
	}
	if !strings.Contains(IndexHTML, privacyClaim) {
		t.Errorf("expected the UI to keep its local-only privacy claim")
	}
}

func TestFontsEmbeddedAndAllowListed(t *testing.T) {
	for _, name := range fontNames {
		b, ok := FontFile(name)
		if !ok || len(b) == 0 {
			t.Fatalf("font %s is not embedded", name)
		}
		if string(b[:4]) != "wOF2" {
			t.Fatalf("font %s is not a woff2 file", name)
		}
	}
	if _, ok := FontFile("../index.html"); ok {
		t.Fatalf("FontFile must reject names outside the allow-list")
	}
	if _, ok := FontFile("icon.png"); ok {
		t.Fatalf("FontFile must reject non-font embedded files")
	}
}

func TestInlineScriptHashes(t *testing.T) {
	hashes := InlineScriptHashes()
	if len(hashes) == 0 {
		t.Fatalf("expected at least one inline script hash")
	}
	csp := CSP()
	for _, h := range hashes {
		if !strings.Contains(csp, h) {
			t.Errorf("CSP is missing inline script hash %s", h)
		}
		if !strings.HasPrefix(h, "'sha256-") || !strings.HasSuffix(h, "'") {
			t.Errorf("hash %q is not a valid CSP source expression", h)
		}
	}
	// Every non-empty inline script in the pages must be covered.
	for name, page := range map[string]string{"index.html": IndexHTML, "login.html": LoginHTML} {
		for _, m := range inlineScriptRe.FindAllStringSubmatch(page, -1) {
			if strings.TrimSpace(m[1]) == "" {
				continue
			}
			if !strings.Contains(page, m[1]) {
				t.Errorf("%s: inline script body not found verbatim", name)
			}
		}
	}
}

func TestCSPShape(t *testing.T) {
	csp := CSP()
	for _, want := range []string{
		"default-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"font-src 'self'",
		"connect-src 'self'",
		"worker-src 'self'",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'self'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP missing %q", want)
		}
	}
	// No remote origins may be allowed anywhere.
	for _, bad := range []string{"http://", "https://", "*"} {
		if strings.Contains(csp, bad) {
			t.Errorf("CSP must not permit %q: %s", bad, csp)
		}
	}
}

func TestPWAHeadTags(t *testing.T) {
	for name, page := range map[string]string{"index.html": IndexHTML, "login.html": LoginHTML} {
		for _, want := range []string{
			`rel="manifest"`,
			`href="/manifest.webmanifest"`,
			`name="apple-mobile-web-app-capable"`,
			`name="apple-mobile-web-app-title"`,
			`rel="apple-touch-icon"`,
			`name="theme-color"`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s missing %s", name, want)
			}
		}
	}
}

func TestPWAIcons(t *testing.T) {
	want := map[string][2]int{
		"icon-192.png":          {192, 192},
		"icon-512.png":          {512, 512},
		"icon-maskable-512.png": {512, 512},
		"apple-touch-icon.png":  {180, 180},
	}
	for name, size := range want {
		b, ok := PWAIcon(name)
		if !ok || len(b) == 0 {
			t.Fatalf("%s is not embedded", name)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s is not a valid PNG: %v", name, err)
		}
		if cfg.Width != size[0] || cfg.Height != size[1] {
			t.Errorf("%s is %dx%d, want %dx%d", name, cfg.Width, cfg.Height, size[0], size[1])
		}
	}
	if _, ok := PWAIcon("../index.html"); ok {
		t.Fatalf("PWAIcon must reject names outside the allow-list")
	}
}

func TestSWBypassesDynamicRoutes(t *testing.T) {
	sw := string(ServiceWorker)
	if sw == "" {
		t.Fatalf("service worker is empty")
	}

	start := strings.Index(sw, "const SHELL = [")
	if start < 0 {
		t.Fatalf("SHELL list not found")
	}
	end := strings.Index(sw[start:], "];")
	if end < 0 {
		t.Fatalf("SHELL list is unterminated")
	}
	shell := sw[start : start+end]

	// The precache must never contain live data.
	for _, bad := range []string{"/api", "/dl/", "/zip", "/events", "/login"} {
		if strings.Contains(shell, bad) {
			t.Errorf("precache must not include %q", bad)
		}
	}
	// Those routes must be explicitly bypassed at fetch time.
	for _, want := range []string{`"/api/"`, `"/dl/"`, `"/zip"`, `"/events"`, `"/login"`} {
		if !strings.Contains(sw, want) {
			t.Errorf("service worker should bypass %s", want)
		}
	}
	if !strings.Contains(sw, "network-first") && !strings.Contains(sw, "fetch(request)") {
		t.Errorf("navigation should go to the network first")
	}
}
