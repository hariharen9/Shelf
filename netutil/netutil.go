// Package netutil provides network discovery, filename sanitization, and formatting helpers.
package netutil

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
)

var imgTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
}

var videoTypes = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".webm": "video/webm",
	".mov":  "video/quicktime",
	".mkv":  "video/x-matroska",
}

var audioTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".flac": "audio/flac",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
	".aac":  "audio/aac",
}

var textExts = map[string]bool{
	".txt": true, ".md": true, ".json": true, ".yaml": true, ".yml": true,
	".toml": true, ".xml": true, ".csv": true, ".log": true, ".go": true,
	".js": true, ".ts": true, ".jsx": true, ".tsx": true, ".py": true,
	".rs": true, ".c": true, ".cpp": true, ".h": true, ".java": true,
	".sh": true, ".ps1": true, ".css": true, ".html": true, ".sql": true,
	".env": true, ".ini": true, ".conf": true, ".gitignore": true,
}

// ImageMIME returns the MIME type and true if filename has a supported image extension.
func ImageMIME(filename string) (string, bool) {
	ct, ok := imgTypes[strings.ToLower(filepath.Ext(filename))]
	return ct, ok
}

// InlineMIME returns the MIME type and category ("image", "video", "audio", "pdf", "text")
// for files that can be safely previewed inline in the browser.
func InlineMIME(filename string) (mimeType, category string, ok bool) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ct, found := imgTypes[ext]; found {
		return ct, "image", true
	}
	if ct, found := videoTypes[ext]; found {
		return ct, "video", true
	}
	if ct, found := audioTypes[ext]; found {
		return ct, "audio", true
	}
	if ext == ".pdf" {
		return "application/pdf", "pdf", true
	}
	if textExts[ext] {
		return "text/plain; charset=utf-8", "text", true
	}
	return "", "", false
}

// RandomHex returns a cryptographically random hex string of nBytes bytes (2*nBytes characters).
func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SanitizeFilename normalizes an uploaded filename to a safe single path component.
func SanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}

// SanitizeRelPath normalizes a relative path (e.g. from a folder upload) using forward slashes,
// removing traversal segments while preserving safe nested directory names.
func SanitizeRelPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	var parts []string
	for _, seg := range strings.Split(p, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		seg = SanitizeFilename(seg)
		parts = append(parts, seg)
	}
	if len(parts) == 0 {
		return "file"
	}
	return strings.Join(parts, "/")
}

// HumanSize formats a byte count into a human-readable string (e.g. "1.4 MB").
func HumanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	f := float64(n)
	i := -1
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// ParseBytes parses human-readable byte sizes like "500MB", "2GB", "1024", or "" (0).
func ParseBytes(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" || s == "0" {
		return 0, nil
	}
	mults := []struct {
		suf string
		val int64
	}{
		{"TB", 1 << 40},
		{"GB", 1 << 30},
		{"MB", 1 << 20},
		{"KB", 1 << 10},
		{"B", 1},
	}
	for _, m := range mults {
		if strings.HasSuffix(s, m.suf) {
			num := strings.TrimSpace(strings.TrimSuffix(s, m.suf))
			f, err := strconv.ParseFloat(num, 64)
			if err != nil || f < 0 {
				return 0, fmt.Errorf("invalid byte size: %q", s)
			}
			return int64(f * float64(m.val)), nil
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("invalid byte size: %q", s)
	}
	return v, nil
}

// DeviceName infers a friendly device label from a User-Agent string, falling back to the IP.
func DeviceName(userAgent, remoteAddr string) string {
	if _, model, ok := strings.Cut(userAgent, "Shelf-Android/"); ok {
		if m := strings.TrimSpace(model); m != "" {
			return m
		}
	}
	switch {
	case strings.Contains(userAgent, "iPhone"):
		return "iPhone"
	case strings.Contains(userAgent, "iPad"):
		return "iPad"
	case strings.Contains(userAgent, "Android"):
		return "Android"
	case strings.Contains(userAgent, "Windows"):
		return "Windows PC"
	case strings.Contains(userAgent, "Macintosh"):
		return "Mac"
	case strings.Contains(userAgent, "Linux"):
		return "Linux"
	}
	h, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return h
}

// LocalIPSet returns a set of all IP addresses assigned to local network interfaces.
func LocalIPSet() map[string]bool {
	set := make(map[string]bool)
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			set[ipn.IP.String()] = true
		}
	}
	return set
}

// AllIPs returns all non-loopback IPv4 addresses on the host.
func AllIPs() []string {
	var ips []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			ips = append(ips, ipn.IP.String())
		}
	}
	return ips
}

// PrimaryIP picks the outbound LAN IP address (no packet is actually sent).
func PrimaryIP() string {
	if c, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
		defer c.Close()
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
			return a.IP.String()
		}
	}
	if ips := AllIPs(); len(ips) > 0 {
		return ips[0]
	}
	return "localhost"
}
