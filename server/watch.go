package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"shelf/hub"
)

type fileStamp struct {
	size    int64
	modNano int64
}

func (s *Server) handleWatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || strings.TrimSpace(in.Path) == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	it, err := s.cfg.Store.WatchFile(strings.TrimSpace(in.Path), "Host (Live)")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.cfg.Hub.Emit(hub.Event{
		Type:     hub.EventUpload,
		Actor:    it.From,
		ItemName: fmt.Sprintf("%s (watching)", it.Name),
		Size:     it.Size,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(it)
}

func (s *Server) handleUnwatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.cfg.Store.Unwatch(id) {
		http.NotFound(w, r)
		return
	}
	s.cfg.Hub.Ping()
	w.WriteHeader(http.StatusNoContent)
}

// runWatcher monitors watched host files and atomically swaps new builds into Shelf
// once their size and mtime stabilize across consecutive poll ticks.
func (s *Server) runWatcher(ctx context.Context) {
	tick := time.NewTicker(1 * time.Second)
	defer tick.Stop()

	lastSeen := make(map[string]fileStamp)
	pending := make(map[string]fileStamp)

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			watched := s.cfg.Store.WatchedItems()
			activeIDs := make(map[string]struct{}, len(watched))

			for _, it := range watched {
				activeIDs[it.ID] = struct{}{}
				info, err := os.Stat(it.WatchPath)
				if err != nil || info.IsDir() {
					continue
				}
				cur := fileStamp{size: info.Size(), modNano: info.ModTime().UnixNano()}

				prev, known := lastSeen[it.ID]
				if !known {
					// Initialize baseline from disk; if disk already differs from stored size,
					// stage it in pending so it updates cleanly on next tick.
					if cur.size == it.Size && cur.modNano <= it.Time*int64(time.Millisecond) {
						lastSeen[it.ID] = cur
					} else {
						lastSeen[it.ID] = fileStamp{size: it.Size, modNano: it.Time * int64(time.Millisecond)}
						pending[it.ID] = cur
					}
					continue
				}

				if cur == prev {
					delete(pending, it.ID)
					continue
				}

				// Require one stable tick (cur == pend) so in-progress builds finish writing.
				if pend, ok := pending[it.ID]; ok && pend == cur {
					if updated, ok, err := s.cfg.Store.RefreshWatched(it.ID); err == nil && ok {
						lastSeen[it.ID] = cur
						delete(pending, it.ID)
						s.cfg.Hub.Emit(hub.Event{
							Type:     hub.EventWatchUpdate,
							Actor:    "Live Watch",
							ItemName: fmt.Sprintf("%s (v%d)", updated.Name, updated.Version),
							Size:     updated.Size,
						})
					}
				} else {
					pending[it.ID] = cur
				}
			}

			// Prune removed items from tracking maps.
			for id := range lastSeen {
				if _, ok := activeIDs[id]; !ok {
					delete(lastSeen, id)
					delete(pending, id)
				}
			}
		}
	}
}
