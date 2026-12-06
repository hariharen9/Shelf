// Package web embeds Shelf's HTML UI pages, icons, and self-hosted fonts.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"regexp"
	"strings"
)

//go:embed index.html
var IndexHTML string

//go:embed login.html
var LoginHTML string

//go:embed icon.png
var IconPNG []byte

//go:embed manifest.webmanifest
var Manifest []byte

//go:embed sw.js
var ServiceWorker []byte

//go:embed pwa/*.png
var pwaIcons embed.FS

var pwaIconNames = []string{
	"icon-192.png",
	"icon-512.png",
	"icon-maskable-512.png",
	"apple-touch-icon.png",
}

// PWAIcon returns an allow-listed PWA icon file.
func PWAIcon(name string) ([]byte, bool) {
	for _, allowed := range pwaIconNames {
		if name == allowed {
			b, err := pwaIcons.ReadFile("pwa/" + name)
			return b, err == nil
		}
	}
	return nil, false
}

// Fonts holds the self-hosted Geist woff2 files. The UI must not reach a CDN:
// Shelf advertises itself as a zero-cloud local-network tool.
//
//go:embed fonts/*.woff2
var Fonts embed.FS

// fontNames is the allow-list served by the /fonts/ route.
var fontNames = []string{
	"geist-latin.woff2",
	"geist-mono-latin.woff2",
}

// FontFile returns the bytes of an allow-listed font file.
func FontFile(name string) ([]byte, bool) {
	for _, allowed := range fontNames {
		if name == allowed {
			b, err := Fonts.ReadFile("fonts/" + name)
			return b, err == nil
		}
	}
	return nil, false
}

var inlineScriptRe = regexp.MustCompile(`(?s)<script\b[^>]*>(.*?)</script>`)

// InlineScriptHashes returns deduplicated CSP sha256 tokens for the non-empty
// inline scripts in the embedded pages. A nonce would have to be threaded
// through the auth middleware for a page it does not own, so hashes are
// simpler and equally strict.
func InlineScriptHashes() []string {
	seen := make(map[string]struct{})
	var out []string
	for _, page := range []string{IndexHTML, LoginHTML} {
		for _, m := range inlineScriptRe.FindAllStringSubmatch(page, -1) {
			body := m[1]
			if strings.TrimSpace(body) == "" {
				continue
			}
			sum := sha256.Sum256([]byte(body))
			token := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
			if _, dup := seen[token]; dup {
				continue
			}
			seen[token] = struct{}{}
			out = append(out, token)
		}
	}
	return out
}

// CSP builds the Content-Security-Policy header value for the app pages.
func CSP() string {
	scriptSrc := "'self' " + strings.Join(InlineScriptHashes(), " ")
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + scriptSrc,
		// Inline <style> and style= attributes are used throughout; styles cannot
		// execute script, unlike the script-src above.
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"media-src 'self' blob:",
		"font-src 'self'",
		"connect-src 'self'",
		"frame-src 'self'",
		"worker-src 'self'",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'self'",
	}, "; ")
}
