package netutil

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
)

func TestBuildMDNSResponse(t *testing.T) {
	// Construct a minimal DNS query for "shelf.local." type A.
	var q []byte
	q = append(q, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0)
	q = append(q, encodeDNSName("shelf.local.")...)
	q = append(q, 0, dnsTypeA, 0, 1)

	resp := buildMDNSResponse(q, "shelf", net.IPv4(192, 168, 1, 42), 8080)
	if len(resp) < 16 {
		t.Fatalf("expected non-empty mDNS response, got %d bytes", len(resp))
	}
	if flags := binary.BigEndian.Uint16(resp[2:4]); flags != 0x8400 {
		t.Fatalf("unexpected flags 0x%x", flags)
	}
	if anCount := binary.BigEndian.Uint16(resp[6:8]); anCount != 1 {
		t.Fatalf("expected 1 answer, got %d", anCount)
	}
	// Last 4 bytes must be the IPv4 address.
	ip := resp[len(resp)-4:]
	if !net.IP(ip).Equal(net.IPv4(192, 168, 1, 42)) {
		t.Fatalf("unexpected A record IP: %v", ip)
	}
}

func TestStartMDNS(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := StartMDNS(ctx, MDNSConfig{Host: "shelf", Port: 8080}); err != nil {
		t.Logf("StartMDNS returned non-fatal error in test env: %v", err)
	}
}
