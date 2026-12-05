package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shelf/hub"
	"shelf/store"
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

func (s *Server) handleWatchFolder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || strings.TrimSpace(in.Path) == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	wf, err := s.cfg.Store.WatchFolder(in.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.syncWatchedFolderNow(wf)
	s.cfg.Hub.Ping()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(wf)
}

func (s *Server) handleUnwatchFolder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.cfg.Store.UnwatchFolder(id) {
		http.NotFound(w, r)
		return
	}
	s.cfg.Hub.Ping()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) syncWatchedFolderNow(wf store.WatchedFolder) {
	entries, err := os.ReadDir(wf.Path)
	if err != nil {
		return
	}
	existing := make(map[string]struct{})
	for _, it := range s.cfg.Store.WatchedItems() {
		existing[it.WatchPath] = struct{}{}
	}
	for _, ent := range entries {
		if ent.IsDir() || store.ShouldIgnoreWatchFile(ent.Name()) {
			continue
		}
		full := filepath.Join(wf.Path, ent.Name())
		if _, ok := existing[full]; ok {
			continue
		}
		if it, err := s.cfg.Store.WatchFile(full, "Folder: "+wf.Name); err == nil {
			s.cfg.Hub.Emit(hub.Event{
				Type:     hub.EventUpload,
				Actor:    it.From,
				ItemName: it.Name,
				Size:     it.Size,
			})
		}
	}
}

// runWatcher monitors watched host files and folders and atomically syncs changes into Shelf.
func (s *Server) runWatcher(ctx context.Context) {
	tick := time.NewTicker(1 * time.Second)
	defer tick.Stop()

	lastSeen := make(map[string]fileStamp)
	pending := make(map[string]fileStamp)
	folderPending := make(map[string]fileStamp)

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			watched := s.cfg.Store.WatchedItems()
			activeIDs := make(map[string]struct{}, len(watched))
			watchedPaths := make(map[string]struct{}, len(watched))

			for _, it := range watched {
				activeIDs[it.ID] = struct{}{}
				watchedPaths[it.WatchPath] = struct{}{}
				info, err := os.Stat(it.WatchPath)
				if err != nil || info.IsDir() {
					continue
				}
				cur := fileStamp{size: info.Size(), modNano: info.ModTime().UnixNano()}

				prev, known := lastSeen[it.ID]
				if !known {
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

			// Discover new files dropped into watched folders (stabilized across 1 tick).
			seenInFolders := make(map[string]struct{})
			for _, wf := range s.cfg.Store.WatchedFolders() {
				entries, err := os.ReadDir(wf.Path)
				if err != nil {
					continue
				}
				for _, ent := range entries {
					if ent.IsDir() || store.ShouldIgnoreWatchFile(ent.Name()) {
						continue
					}
					full := filepath.Join(wf.Path, ent.Name())
					if _, already := watchedPaths[full]; already {
						continue
					}
					info, err := ent.Info()
					if err != nil {
						continue
					}
					seenInFolders[full] = struct{}{}
					cur := fileStamp{size: info.Size(), modNano: info.ModTime().UnixNano()}
					if prev, ok := folderPending[full]; ok && prev == cur {
						delete(folderPending, full)
						if it, err := s.cfg.Store.WatchFile(full, "Folder: "+wf.Name); err == nil {
							watchedPaths[full] = struct{}{}
							s.cfg.Hub.Emit(hub.Event{
								Type:     hub.EventUpload,
								Actor:    it.From,
								ItemName: it.Name,
								Size:     it.Size,
							})
						}
					} else {
						folderPending[full] = cur
					}
				}
			}

			for p := range folderPending {
				if _, ok := seenInFolders[p]; !ok {
					delete(folderPending, p)
				}
			}
			for id := range lastSeen {
				if _, ok := activeIDs[id]; !ok {
					delete(lastSeen, id)
					delete(pending, id)
				}
			}
		}
	}
}
