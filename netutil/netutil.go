// Package netutil provides network discovery, filename sanitization, and formatting helpers.
package netutil

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"path/filepath"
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

// ImageMIME returns the MIME type and true if filename has a supported image extension.
func ImageMIME(filename string) (string, bool) {
	ct, ok := imgTypes[strings.ToLower(filepath.Ext(filename))]
	return ct, ok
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

// DeviceName infers a friendly device label from a User-Agent string, falling back to the IP.
func DeviceName(userAgent, remoteAddr string) string {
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
