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
	sort.Slice(out, func(i, j int) bool {
		if out[i].ConnectedAt != out[j].ConnectedAt {
			return out[i].ConnectedAt < out[j].ConnectedAt
		}
		return out[i].Name < out[j].Name
	})
	return out
}
