package netutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// LoadTLS loads a user-provided certificate and key and returns the config plus
// the lowercase hex SHA-256 of the leaf, matching the self-signed path so QR and
// client pinning keep working.
func LoadTLS(certPath, keyPath string) (*tls.Config, string, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, "", err
	}
	if len(cert.Certificate) == 0 {
		return nil, "", errors.New("certificate file contains no certificates")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, "", err
	}
	cert.Leaf = leaf
	sum := sha256.Sum256(leaf.Raw)
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, hex.EncodeToString(sum[:]), nil
}

// LoadOrCreateTLS loads a persisted self-signed ECDSA TLS certificate from dir,
// or generates a new one covering localhost, loopback, and all current LAN IPs.
// It returns the tls.Config and the lowercase hex SHA-256 leaf fingerprint.
func LoadOrCreateTLS(dir string, extraIPs ...string) (*tls.Config, string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	certPath := filepath.Join(dir, "tls-cert.pem")
	keyPath := filepath.Join(dir, "tls-key.pem")

	wantIPs := collectLocalIPs(extraIPs)

	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil && len(cert.Certificate) > 0 {
		if leaf, err := x509.ParseCertificate(cert.Certificate[0]); err == nil {
			if time.Now().Add(30*24*time.Hour).Before(leaf.NotAfter) && hasAllIPs(leaf.IPAddresses, wantIPs) {
				cert.Leaf = leaf
				sum := sha256.Sum256(leaf.Raw)
				return &tls.Config{
					Certificates: []tls.Certificate{cert},
					MinVersion:   tls.VersionTLS12,
				}, hex.EncodeToString(sum[:]), nil
			}
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, "", err
	}
	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "Shelf LAN",
			Organization: []string{"Shelf"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           wantIPs,
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, "", err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, "", err
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, "", err
	}
	leaf, _ := x509.ParseCertificate(der)
	cert.Leaf = leaf
	sum := sha256.Sum256(der)
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, hex.EncodeToString(sum[:]), nil
}

func collectLocalIPs(extra []string) []net.IP {
	seen := make(map[string]net.IP)
	add := func(ip net.IP) {
		if ip == nil {
			return
		}
		seen[ip.String()] = ip
	}
	add(net.ParseIP("127.0.0.1"))
	add(net.ParseIP("::1"))
	for _, s := range extra {
		add(net.ParseIP(s))
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				add(ipNet.IP)
			}
		}
	}
	out := make([]net.IP, 0, len(seen))
	for _, ip := range seen {
		out = append(out, ip)
	}
	return out
}

func hasAllIPs(have, want []net.IP) bool {
	set := make(map[string]struct{}, len(have))
	for _, ip := range have {
		set[ip.String()] = struct{}{}
	}
	for _, ip := range want {
		if _, ok := set[ip.String()]; !ok {
			return false
		}
	}
	return true
}
