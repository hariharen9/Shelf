package server

import (
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"shelf/netutil"
)

// Peer represents a device currently connected to Shelf's live SSE stream.
type Peer struct {
	Name        string `json:"name"`
	IP          string `json:"ip"`
	Kind        string `json:"kind"` // "app" | "web"
	ConnectedAt int64  `json:"connectedAt"`
	// Local is true for the host's own browser/desktop clients (loopback).
	Local bool `json:"local,omitempty"`
	// Token identifies the guest session behind this peer, so the host can
	// rename or revoke it later. Empty for anonymous or local peers.
	Token string `json:"token,omitempty"`
}

type peerEntry struct {
	peer  Peer
	conns int
}

func (s *Server) registerPeer(r *http.Request) func() {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if ip == "127.0.0.1" || ip == "::1" {
		return func() {}
	}
	ua := r.UserAgent()
	kind := "web"
	if strings.Contains(ua, "Shelf-Android/") {
		kind = "app"
	}
	name := netutil.DeviceName(ua, r.RemoteAddr)
	token := s.cfg.Auth.SessionForToken(r)
	key := ip + "|" + name + "|" + kind

	s.peersMu.Lock()
	if s.peers == nil {
		s.peers = make(map[string]*peerEntry)
	}
	ent, ok := s.peers[key]
	if !ok {
		ent = &peerEntry{
			peer: Peer{
				Name:        name,
				IP:          ip,
				Kind:        kind,
				ConnectedAt: time.Now().UnixMilli(),
				Token:       token,
			},
		}
		s.peers[key] = ent
	}
	ent.conns++
	first := !ok
	s.peersMu.Unlock()

	if first {
		s.cfg.Hub.Ping()
	}

	return func() {
		s.peersMu.Lock()
		removed := false
		if cur, ok := s.peers[key]; ok {
			cur.conns--
			if cur.conns <= 0 {
				delete(s.peers, key)
				removed = true
			}
		}
		s.peersMu.Unlock()
		if removed {
			s.cfg.Hub.Ping()
		}
	}
}

func (s *Server) activePeers() []Peer {
	s.peersMu.Lock()
	defer s.peersMu.Unlock()
	out := make([]Peer, 0, len(s.peers))
	for _, ent := range s.peers {
		out = append(out, ent.peer)
	}
	// Apply the host's device labels and treat host-side loopback clients as
	// local. A live session that the host renamed keeps that label here, and a
	// session the host hid is dropped from the visible list.
	names := map[string]string{}
	for _, sess := range s.cfg.Auth.Sessions() {
		if sess.Token != "" && sess.Name != "" {
			names[sess.Token] = sess.Name
		}
	}
	hidden := s.cfg.Auth.HiddenTokens()
	visible := out[:0]
	for i := range out {
		if out[i].Token != "" {
			if n, ok := names[out[i].Token]; ok {
				out[i].Name = n
			}
			if hidden[out[i].Token] {
				continue
			}
		}
		if ip := net.ParseIP(out[i].IP); ip != nil && ip.IsLoopback() {
			out[i].Local = true
		}
		visible = append(visible, out[i])
	}
	out = visible
	sort.Slice(out, func(i, j int) bool {
		if out[i].ConnectedAt != out[j].ConnectedAt {
			return out[i].ConnectedAt < out[j].ConnectedAt
		}
		return out[i].Name < out[j].Name
	})
	return out
}
