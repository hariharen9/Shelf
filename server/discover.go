package server

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	// DiscoveryPort is the UDP port used for LAN auto-discovery by Shelf mobile clients.
	DiscoveryPort = 7374
	// DiscoveryMagic is the probe payload sent by clients on the local network.
	DiscoveryMagic = "SHELF_DISCOVER_V1"
)

type discoveryResponse struct {
	Proto       string `json:"proto"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Port        int    `json:"port"`
	PinRequired bool   `json:"pinRequired"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// runDiscovery listens on UDP DiscoveryPort and replies to LAN discovery probes
// with this Shelf instance's hostname, ShareURL, and PIN status.
func (s *Server) runDiscovery(ctx context.Context) {
	if s.cfg.ShareURL == "" {
		return
	}
	pc, err := net.ListenPacket("udp4", ":"+strconv.Itoa(DiscoveryPort))
	if err != nil {
		// Non-fatal: another instance or firewall may hold the UDP port.
		return
	}
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()

	hostName, _ := os.Hostname()
	if hostName == "" {
		hostName = "Shelf PC"
	}
	port := 7373
	if u, err := url.Parse(s.cfg.ShareURL); err == nil {
		if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
			port = p
		}
	}

	buf := make([]byte, 256)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if strings.TrimSpace(string(buf[:n])) != DiscoveryMagic {
			continue
		}
		resp := discoveryResponse{
			Proto:       "shelf-discover-v1",
			Name:        hostName,
			URL:         strings.TrimRight(s.cfg.ShareURL, "/"),
			Port:        port,
			PinRequired: s.cfg.Auth != nil && s.cfg.Auth.PIN() != "",
			Fingerprint: s.cfg.Fingerprint,
		}
		if payload, err := json.Marshal(resp); err == nil {
			_, _ = pc.WriteTo(payload, addr)
		}
	}
}
