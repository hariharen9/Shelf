// Package server implements Shelf's HTTP API, SSE stream, and lifecycle management.
package server

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"shelf/auth"
	"shelf/hub"
	"shelf/netutil"
	"shelf/store"
	"shelf/web"
)

// Config holds the dependencies and settings required by Server.
type Config struct {
	Addr          string
	ShareURL      string
	TLSConfig     *tls.Config
	Fingerprint   string
	Store         *store.Store
	Hub           *hub.Hub
	Auth          *auth.Manager
	SweepInterval time.Duration
}

// Server serves Shelf's web UI, REST API, and SSE event stream.
type Server struct {
	cfg     Config
	audit   *store.AuditLog
	handler http.Handler
	stopCh  chan struct{}
	peersMu sync.Mutex
	peers   map[string]*peerEntry
}

// New constructs a Server with all routes wired.
func New(cfg Config) *Server {
	if cfg.SweepInterval <= 0 {
		cfg.SweepInterval = 20 * time.Second
	}
	s := &Server{
		cfg:    cfg,
		audit:  store.NewAuditLog(cfg.Store.Dir()),
		stopCh: make(chan struct{}),
	}
	// The CSP is computed once: the inline-script hashes are derived from the
	// embedded pages, which never change at runtime.
	s.handler = securityHeaders(web.CSP(), cfg.Auth.Guard(web.LoginHTML, s.routes()))
	return s
}

func securityHeaders(csp string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(self), clipboard-write=(self)")
		next.ServeHTTP(w, r)
	})
}

// Handler returns the root http.Handler (including auth middleware).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// Serve runs the HTTP server on ln and the expiration sweeper until ctx is canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	bgCtx, cancelBg := context.WithCancel(ctx)
	defer cancelBg()
	go s.runSweeper(bgCtx)
	go s.runAuditRecorder(bgCtx)
	go s.runDiscovery(bgCtx)
	go s.runWatcher(bgCtx)

	httpSrv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveLn := ln
	if s.cfg.TLSConfig != nil {
		serveLn = newSmartTLSListener(ln, s.cfg.TLSConfig, s.cfg.ShareURL)
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(serveLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		close(s.stopCh)
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) runAuditRecorder(ctx context.Context) {
	ch := s.cfg.Hub.SubscribeEvents()
	defer s.cfg.Hub.UnsubscribeEvents(ch)
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			s.audit.Append(ev)
		}
	}
}

func (s *Server) runSweeper(ctx context.Context) {
	tick := time.NewTicker(s.cfg.SweepInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if gone := s.cfg.Store.Sweep(); len(gone) > 0 {
				for _, it := range gone {
					s.cfg.Hub.Emit(hub.Event{
						Type:     hub.EventExpire,
						ItemName: it.Label(),
					})
				}
			}
		}
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/audit", s.cfg.Auth.HostOnly(s.handleAudit))
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("POST /api/upload", s.cfg.Auth.AddGate(s.handleUpload))
	mux.HandleFunc("POST /api/upload/init", s.cfg.Auth.AddGate(s.handleUploadInit))
	mux.HandleFunc("PUT /api/upload/chunk/{id}", s.cfg.Auth.AddGate(s.handleUploadChunk))
	mux.HandleFunc("POST /api/upload/finish/{id}", s.cfg.Auth.AddGate(s.handleUploadFinish))
	mux.HandleFunc("POST /api/note", s.cfg.Auth.AddGate(s.handleNote))
	mux.HandleFunc("POST /api/watch", s.cfg.Auth.HostOnly(s.handleWatch))
	mux.HandleFunc("DELETE /api/items/{id}/watch", s.cfg.Auth.HostOnly(s.handleUnwatch))
	mux.HandleFunc("POST /api/watch-folder", s.cfg.Auth.HostOnly(s.handleWatchFolder))
	mux.HandleFunc("DELETE /api/watch-folder/{id}", s.cfg.Auth.HostOnly(s.handleUnwatchFolder))
	mux.HandleFunc("POST /api/settings", s.cfg.Auth.HostOnly(s.handleSettings))
	mux.HandleFunc("POST /api/items/{id}/reveal", s.handleReveal)
	mux.HandleFunc("PATCH /api/items/{id}", s.cfg.Auth.HostOnly(s.handleModifyItem))
	mux.HandleFunc("POST /api/items/{id}/password", s.cfg.Auth.HostOnly(s.handleItemPassword))
	mux.HandleFunc("POST /api/items/{id}/unlock", s.handleItemUnlock)
	mux.HandleFunc("POST /api/devices/revoke-all", s.cfg.Auth.HostOnly(s.handleRevokeAllDevices))
	mux.HandleFunc("POST /api/devices/{token}", s.cfg.Auth.HostOnly(s.handleDevice))
	mux.HandleFunc("DELETE /api/devices/{token}", s.cfg.Auth.HostOnly(s.handleRevokeDevice))
	mux.HandleFunc("GET /api/items/{id}/qr.png", s.handleItemQR)
	mux.HandleFunc("DELETE /api/items/{id}", s.cfg.Auth.DelGate(s.handleDelete))
	mux.HandleFunc("DELETE /api/items", s.cfg.Auth.HostOnly(s.handleClear))
	mux.HandleFunc("GET /dl/{id}", s.handleDownload)
	mux.HandleFunc("GET /zip", s.handleZip)
	mux.HandleFunc("GET /qr.png", s.handleQR)
	mux.HandleFunc("GET /icon.png", s.handleIcon)
	mux.HandleFunc("GET /manifest.webmanifest", s.handleManifest)
	mux.HandleFunc("GET /sw.js", s.handleServiceWorker)
	mux.HandleFunc("GET /pwa/{name}", s.handlePWAIcon)
	mux.HandleFunc("GET /fonts/{name}", s.handleFont)
	mux.HandleFunc("GET /Shelf.apk", s.handleAPK)
	return mux
}

// handleFont serves the embedded self-hosted fonts. The filename is checked
// against an allow-list inside web.FontFile, so the path cannot be used to read
// arbitrary embedded files.
func (s *Server) handleFont(w http.ResponseWriter, r *http.Request) {
	b, ok := web.FontFile(r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(b)
}

func (s *Server) handleAPK(w http.ResponseWriter, r *http.Request) {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "Shelf.apk"))
	}
	if s.cfg.Store != nil {
		candidates = append(candidates, filepath.Join(s.cfg.Store.Dir(), "Shelf.apk"))
	}
	candidates = append(candidates, filepath.Join("dist", "Shelf.apk"))
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			w.Header().Set("Content-Disposition", `attachment; filename="Shelf.apk"`)
			http.ServeFile(w, r, p)
			return
		}
	}
	http.Redirect(w, r, "https://github.com/hariharen9/Shelf/releases/latest/download/Shelf.apk", http.StatusFound)
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(web.IconPNG)
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(web.Manifest)
}

func (s *Server) handleServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	_, _ = w.Write(web.ServiceWorker)
}

func (s *Server) handlePWAIcon(w http.ResponseWriter, r *http.Request) {
	b, ok := web.PWAIcon(r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(b)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(w, web.IndexHTML)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	isHost := s.cfg.Auth.IsHost(r)
	me := map[string]any{
		"host":        isHost,
		"guestUpload": s.cfg.Auth.GuestUpload(),
		"guestDelete": s.cfg.Auth.GuestDelete(),
		"url":         s.cfg.ShareURL,
	}
	if isHost && s.cfg.Auth.PIN() != "" {
		me["pin"] = s.cfg.Auth.PIN()
	}
	items := s.cfg.Store.List()
	for i := range items {
		if items[i].Kind == store.KindNote && items[i].MaxHits > 0 {
			items[i].Text = ""
		}
		items[i].Watching = items[i].WatchPath != ""
		items[i].PasswordHash = "" // never expose the item password hash
		if !isHost {
			items[i].WatchPath = ""
			items[i].SrcName = ""
		}
	}
	folders := s.cfg.Store.WatchedFolders()
	if !isHost {
		for i := range folders {
			folders[i].Path = ""
		}
	}
	lim := s.cfg.Store.Limits()
	// Device labels are only meaningful to the host, which is also the only
	// one allowed to change them.
	var devices []auth.Session
	if isHost {
		devices = s.cfg.Auth.Sessions()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"me":           me,
		"items":        items,
		"watchFolders": folders,
		"peers":        s.activePeers(),
		"devices":      devices,
		"now":          time.Now().UnixMilli(),
		"storage": map[string]any{
			"used":        s.cfg.Store.UsedBytes(),
			"tmp":         s.cfg.Store.TmpBytes(),
			"maxStorage":  lim.MaxStorage,
			"maxFileSize": lim.MaxFileSize,
			"evictOldest": lim.EvictOldest,
		},
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(s.audit.List())
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")

	ch := s.cfg.Hub.Subscribe()
	defer s.cfg.Hub.Unsubscribe(ch)
	defer s.registerPeer(r)()

	_, _ = fmt.Fprint(w, "retry: 2000\n\n")
	fl.Flush()

	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ch:
			_, _ = fmt.Fprint(w, "data: u\n\n")
			fl.Flush()
		case <-tick.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case <-s.stopCh:
			return
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	secs, _ := strconv.Atoi(r.URL.Query().Get("ttl"))
	ttl := store.ParseTTL(secs)
	maxHits, _ := strconv.Atoi(r.URL.Query().Get("maxHits"))
	bundle := r.URL.Query().Get("bundle") == "1"
	bundleName := strings.TrimSpace(r.URL.Query().Get("name"))
	from := netutil.DeviceName(r.UserAgent(), r.RemoteAddr)

	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var bundleFiles []store.BundleFile
	var lastPath string
	cleanupBundle := func() {
		for _, bf := range bundleFiles {
			s.cfg.Store.DeleteBlob(bf.ID)
		}
	}

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			cleanupBundle()
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if part.FileName() == "" {
			if part.FormName() == "path" {
				b, _ := io.ReadAll(io.LimitReader(part, 1024))
				lastPath = string(b)
			}
			continue
		}

		if !bundle {
			it, err := s.cfg.Store.SaveFile(part.FileName(), part, from, ttl, maxHits)
			if err != nil {
				writeUploadError(w, err)
				return
			}
			s.cfg.Hub.Emit(hub.Event{
				Type:     hub.EventUpload,
				Actor:    from,
				ItemName: it.Name,
				Size:     it.Size,
			})
			continue
		}

		rel := lastPath
		lastPath = ""
		if rel == "" {
			rel = part.FileName()
		}
		rel = netutil.SanitizeRelPath(rel)
		id, n, err := s.cfg.Store.WriteBlob(part)
		if err != nil {
			cleanupBundle()
			writeUploadError(w, err)
			return
		}
		_, isImg := netutil.ImageMIME(rel)
		bundleFiles = append(bundleFiles, store.BundleFile{
			ID:   id,
			Name: rel,
			Size: n,
			Img:  isImg,
		})
	}

	if bundle && len(bundleFiles) > 0 {
		if bundleName == "" {
			if first, _, ok := strings.Cut(bundleFiles[0].Name, "/"); ok && first != "" {
				bundleName = first
			} else {
				bundleName = fmt.Sprintf("Bundle (%d files)", len(bundleFiles))
			}
		}
		it, err := s.cfg.Store.AddBundle(bundleName, bundleFiles, from, ttl, maxHits)
		if err != nil {
			writeUploadError(w, err)
			return
		}
		s.cfg.Hub.Emit(hub.Event{
			Type:     hub.EventUpload,
			Actor:    from,
			ItemName: fmt.Sprintf("%s (%d files)", it.Name, len(it.Files)),
			Size:     it.Size,
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeUploadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrFileTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, store.ErrQuotaExceeded):
		http.Error(w, err.Error(), http.StatusInsufficientStorage)
	case errors.Is(err, store.ErrUploadNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UploadID string `json:"uploadId"`
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		TTL      int    `json:"ttl"`
		MaxHits  int    `json:"maxHits"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || strings.TrimSpace(in.Name) == "" {
		http.Error(w, "bad upload init", http.StatusBadRequest)
		return
	}
	from := netutil.DeviceName(r.UserAgent(), r.RemoteAddr)
	sess, off, err := s.cfg.Store.InitUpload(in.UploadID, in.Name, in.Size, from, in.TTL, in.MaxHits)
	if err != nil {
		writeUploadError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"uploadId":  sess.ID,
		"offset":    off,
		"chunkSize": store.DefaultChunkSize,
	})
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	off, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || off < 0 {
		http.Error(w, "bad offset", http.StatusBadRequest)
		return
	}
	newOff, err := s.cfg.Store.AppendChunk(id, off, r.Body)
	if errors.Is(err, store.ErrOffsetMismatch) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"offset": newOff})
		return
	}
	if err != nil {
		writeUploadError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"offset": newOff})
}

func (s *Server) handleUploadFinish(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, err := s.cfg.Store.FinishUpload(id)
	if err != nil {
		if errors.Is(err, store.ErrOffsetMismatch) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		writeUploadError(w, err)
		return
	}
	s.cfg.Hub.Emit(hub.Event{
		Type:     hub.EventUpload,
		Actor:    it.From,
		ItemName: it.Name,
		Size:     it.Size,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text    string `json:"text"`
		SubKind string `json:"subKind"`
		Secret  bool   `json:"secret"`
		TTL     int    `json:"ttl"`
		MaxHits int    `json:"maxHits"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		http.Error(w, "bad note", http.StatusBadRequest)
		return
	}
	from := netutil.DeviceName(r.UserAgent(), r.RemoteAddr)
	it := s.cfg.Store.AddStructuredNote(in.Text, in.SubKind, in.Secret, from, store.ParseTTL(in.TTL), in.MaxHits)
	s.cfg.Hub.Emit(hub.Event{
		Type:  hub.EventNote,
		Actor: it.From,
		Count: len([]rune(in.Text)),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, ok := s.cfg.Store.Get(id)
	if !ok || it.Kind != store.KindNote {
		http.NotFound(w, r)
		return
	}
	burned, _ := s.cfg.Store.Hit(id)
	actor := netutil.DeviceName(r.UserAgent(), r.RemoteAddr)
	if burned {
		s.cfg.Hub.Emit(hub.Event{
			Type:     hub.EventBurn,
			Actor:    actor,
			ItemName: it.Label(),
		})
	} else {
		s.cfg.Hub.Emit(hub.Event{
			Type:     hub.EventDownload,
			Actor:    actor,
			ItemName: it.Label(),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"text":   it.Text,
		"burned": burned,
	})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, ok := s.cfg.Store.Get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if it.PasswordHash != "" && !s.cfg.Auth.IsHost(r) && !s.itemUnlocked(r, id) {
		http.Error(w, "item is password protected", http.StatusUnauthorized)
		return
	}

	if it.Kind == store.KindBundle {
		if fid := r.URL.Query().Get("file"); fid != "" {
			f, bf, err := s.cfg.Store.OpenBundleFile(id, fid)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			if s.serveFileContent(w, r, f, filepath.Base(bf.Name)) {
				s.recordPullHit(r, id, filepath.Base(bf.Name))
			}
			return
		}
		s.serveBundleZip(w, r, it)
		return
	}

	f, _, err := s.cfg.Store.OpenFile(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	isDownload := s.serveFileContent(w, r, f, it.Name)
	_ = f.Close()
	if isDownload {
		s.recordPullHit(r, id, it.Name)
	}
}

// serveFileContent streams a stored file and reports whether the request counts as
// a pull. Only a full, non-previewing GET counts: previews, HEAD probes, and ranged
// or resumed transfers must never burn a one-time item.
func (s *Server) serveFileContent(w http.ResponseWriter, r *http.Request, f io.ReadSeeker, name string) (counts bool) {
	var modTime time.Time
	if osf, ok := f.(*os.File); ok {
		if info, err := osf.Stat(); err == nil {
			modTime = info.ModTime()
		}
	}
	explicit := r.URL.Query().Get("dl") == "1"
	inline := r.URL.Query().Get("inline") == "1"
	counts = r.Method == http.MethodGet && (explicit || (r.Header.Get("Range") == "" && !inline))

	if ct, _, ok := netutil.InlineMIME(name); ok && inline {
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	}
	http.ServeContent(w, r, name, modTime, f)
	return counts
}

func (s *Server) recordPullHit(r *http.Request, id, name string) {
	burned, _ := s.cfg.Store.Hit(id)
	actor := netutil.DeviceName(r.UserAgent(), r.RemoteAddr)
	if burned {
		s.cfg.Hub.Emit(hub.Event{
			Type:     hub.EventBurn,
			Actor:    actor,
			ItemName: name,
		})
		return
	}
	s.cfg.Hub.Emit(hub.Event{
		Type:     hub.EventDownload,
		Actor:    actor,
		ItemName: name,
	})
}

func (s *Server) serveBundleZip(w http.ResponseWriter, r *http.Request, it store.Item) {
	type openEntry struct {
		name string
		f    io.ReadCloser
	}
	entries := make([]openEntry, 0, len(it.Files))
	closeEntries := func() {
		for _, e := range entries {
			_ = e.f.Close()
		}
	}

	seen := make(map[string]int)
	for _, bf := range it.Files {
		f, _, err := s.cfg.Store.OpenBundleFile(it.ID, bf.ID)
		if err != nil {
			closeEntries()
			http.Error(w, "bundle file unavailable", http.StatusInternalServerError)
			return
		}
		entries = append(entries, openEntry{
			name: uniqueZipName(bf.Name, seen),
			f:    f,
		})
	}
	defer closeEntries()

	zipName := netutil.SanitizeFilename(it.Name) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": zipName}))
	zw := zip.NewWriter(w)

	var writeErr error
	for _, e := range entries {
		zh, err := zw.CreateHeader(&zip.FileHeader{
			Name:     e.name,
			Method:   zip.Store,
			Modified: time.UnixMilli(it.Time),
		})
		if err != nil {
			writeErr = err
			break
		}
		if _, err := io.Copy(zh, e.f); err != nil {
			writeErr = err
			break
		}
	}
	if err := zw.Close(); err != nil && writeErr == nil {
		writeErr = err
	}
	if writeErr == nil {
		s.recordPullHit(r, it.ID, zipName)
	}
}

func uniqueZipName(name string, seen map[string]int) string {
	k := seen[name]
	seen[name] = k + 1
	if k == 0 {
		return name
	}
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), k, ext)
}

func (s *Server) handleZip(w http.ResponseWriter, r *http.Request) {
	var filter map[string]bool
	if raw := strings.TrimSpace(r.URL.Query().Get("ids")); raw != "" {
		filter = make(map[string]bool)
		for _, id := range strings.Split(raw, ",") {
			if id = strings.TrimSpace(id); id != "" {
				filter[id] = true
			}
		}
	}
	zipName := "shelf.zip"
	if filter != nil {
		zipName = "shelf-selected.zip"
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, zipName))
	zw := zip.NewWriter(w)
	defer zw.Close()

	seen := make(map[string]int)
	n := 0
	for _, it := range s.cfg.Store.List() {
		if filter != nil && !filter[it.ID] {
			continue
		}
		switch it.Kind {
		case store.KindFile:
			name := uniqueZipName(it.Name, seen)
			f, _, err := s.cfg.Store.OpenFile(it.ID)
			if err != nil {
				continue
			}
			zh, err := zw.CreateHeader(&zip.FileHeader{
				Name:     name,
				Method:   zip.Store,
				Modified: time.UnixMilli(it.Time),
			})
			if err == nil {
				_, _ = io.Copy(zh, f)
				n++
			}
			_ = f.Close()
		case store.KindBundle:
			for _, bf := range it.Files {
				name := uniqueZipName(it.Name+"/"+bf.Name, seen)
				f, _, err := s.cfg.Store.OpenBundleFile(it.ID, bf.ID)
				if err != nil {
					continue
				}
				zh, err := zw.CreateHeader(&zip.FileHeader{
					Name:     name,
					Method:   zip.Store,
					Modified: time.UnixMilli(it.Time),
				})
				if err == nil {
					_, _ = io.Copy(zh, f)
					n++
				}
				_ = f.Close()
			}
		}
	}
	s.cfg.Hub.Emit(hub.Event{
		Type:  hub.EventZip,
		Actor: netutil.DeviceName(r.UserAgent(), r.RemoteAddr),
		Count: n,
	})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	if it, ok := s.cfg.Store.Remove(r.PathValue("id")); ok {
		s.cfg.Hub.Emit(hub.Event{
			Type:     hub.EventDelete,
			ItemName: it.Label(),
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

// itemUnlocked reports whether the caller already proved knowledge of an
// item's password. The proof is the credential half of an item-specific
// cookie, so a single item password never grants access to other items.
func (s *Server) itemUnlocked(r *http.Request, id string) bool {
	c, err := r.Cookie("shelf_unlock_" + id)
	if err != nil {
		return false
	}
	it, ok := s.cfg.Store.Get(id)
	return ok && c.Value != "" && c.Value == it.PasswordHash
}

// handleItemPassword sets or clears an item password. Only the host may do this.
func (s *Server) handleItemPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.cfg.Store.Get(id); !ok {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Password *string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var hash string
	if in.Password != nil && strings.TrimSpace(*in.Password) != "" {
		sum := sha256.Sum256([]byte(strings.TrimSpace(*in.Password)))
		hash = hex.EncodeToString(sum[:])
	}
	it, _ := s.cfg.Store.SetItemPassword(id, hash)
	s.cfg.Hub.Emit(hub.Event{Type: hub.EventSettings, Message: "item password updated"})
	writeItemJSON(w, it)
}

// handleItemUnlock checks an item password and, on success, sets a scoped
// cookie so the caller can download that one item.
func (s *Server) handleItemUnlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, ok := s.cfg.Store.Get(id)
	if !ok || it.PasswordHash == "" {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sum := sha256.Sum256([]byte(in.Password))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(it.PasswordHash)) != 1 {
		http.Error(w, "wrong password", http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "shelf_unlock_" + id,
		Value:    it.PasswordHash,
		Path:     "/dl/" + id,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   3600,
	})
	w.WriteHeader(http.StatusNoContent)
}

// handleModifyItem renames an item and/or changes its TTL. Host only.
func (s *Server) handleModifyItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.cfg.Store.Get(id); !ok {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Name *string `json:"name"`
		TTL  *int    `json:"ttl"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if in.Name != nil {
		it, _ := s.cfg.Store.SetItemName(id, *in.Name)
		if it.ID != "" {
			s.cfg.Hub.Emit(hub.Event{Type: hub.EventSettings, Message: "item renamed"})
		}
	}
	if in.TTL != nil {
		ttl := store.ParseTTL(*in.TTL)
		it, _ := s.cfg.Store.SetItemTTL(id, ttl)
		if it.ID != "" {
			s.cfg.Hub.Emit(hub.Event{Type: hub.EventSettings, Message: "item expiry updated"})
		}
	}
	if it, ok := s.cfg.Store.Get(id); ok {
		it.PasswordHash = ""
		writeItemJSON(w, it)
		return
	}
	http.NotFound(w, r)
}

// handleDevice renames or hides a device session in the host's Devices view.
func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	var in struct {
		Name   *string `json:"name"`
		Hidden *bool   `json:"hidden"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ok := true
	if in.Name != nil {
		ok = s.cfg.Auth.SetSessionName(tok, *in.Name) && ok
	}
	if in.Hidden != nil {
		ok = s.cfg.Auth.SetSessionHidden(tok, *in.Hidden) && ok
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.cfg.Hub.Ping()
	w.WriteHeader(http.StatusNoContent)
}

// handleRevokeDevice revokes one guest session ("sign out this device").
func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Auth.RevokeSession(r.PathValue("token")) {
		http.NotFound(w, r)
		return
	}
	s.cfg.Hub.Ping()
	w.WriteHeader(http.StatusNoContent)
}

// handleRevokeAllDevices revokes every guest PIN session.
func (s *Server) handleRevokeAllDevices(w http.ResponseWriter, r *http.Request) {
	s.cfg.Auth.RevokeSessions()
	s.cfg.Hub.Ping()
	w.WriteHeader(http.StatusNoContent)
}

func writeItemJSON(w http.ResponseWriter, it store.Item) {
	it.PasswordHash = ""
	it.SrcName = ""
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(it)
}

func (s *Server) handleClear(w http.ResponseWriter, r *http.Request) {
	n := s.cfg.Store.Clear()
	s.cfg.Hub.Emit(hub.Event{
		Type:  hub.EventClear,
		Count: n,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GuestUpload *bool   `json:"guestUpload"`
		GuestDelete *bool   `json:"guestDelete"`
		PIN         *string `json:"pin"`
		MaxStorage  *int64  `json:"maxStorage"`
		MaxFileSize *int64  `json:"maxFileSize"`
		EvictOldest *bool   `json:"evictOldest"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ps, _ := s.cfg.Store.LoadSettings()

	if in.GuestUpload != nil {
		s.cfg.Auth.SetGuestUpload(*in.GuestUpload)
		ps.GuestUpload = in.GuestUpload
		state := "off"
		if *in.GuestUpload {
			state = "on"
		}
		s.cfg.Hub.Emit(hub.Event{
			Type:    hub.EventSettings,
			Message: "guests can add: " + state,
		})
	}
	if in.GuestDelete != nil {
		s.cfg.Auth.SetGuestDelete(*in.GuestDelete)
		ps.GuestDelete = in.GuestDelete
		state := "off"
		if *in.GuestDelete {
			state = "on"
		}
		s.cfg.Hub.Emit(hub.Event{
			Type:    hub.EventSettings,
			Message: "guests can remove: " + state,
		})
	}
	if in.PIN != nil {
		pin := strings.TrimSpace(*in.PIN)
		if pin == "auto" {
			pin = auth.RandomPIN()
		}
		s.cfg.Auth.SetPIN(pin)
		// Re-keying or clearing the PIN must invalidate guest sessions, or a lost
		// device stays authenticated for up to seven days.
		s.cfg.Auth.RevokeSessions()
		ps.PIN = &pin
		msg := "PIN disabled"
		if pin != "" {
			msg = "PIN enabled: " + pin
		}
		s.cfg.Hub.Emit(hub.Event{
			Type:    hub.EventSettings,
			Message: msg,
		})
	}

	lim := s.cfg.Store.Limits()
	limChanged := false
	if in.MaxStorage != nil && *in.MaxStorage >= 0 {
		lim.MaxStorage = *in.MaxStorage
		ps.MaxStorage = in.MaxStorage
		limChanged = true
	}
	if in.MaxFileSize != nil && *in.MaxFileSize >= 0 {
		lim.MaxFileSize = *in.MaxFileSize
		ps.MaxFileSize = in.MaxFileSize
		limChanged = true
	}
	if in.EvictOldest != nil {
		lim.EvictOldest = *in.EvictOldest
		ps.EvictOldest = in.EvictOldest
		limChanged = true
	}
	if limChanged {
		s.cfg.Store.SetLimits(lim)
		s.cfg.Hub.Emit(hub.Event{
			Type:    hub.EventSettings,
			Message: "storage limits updated",
		})
	}

	_ = s.cfg.Store.SaveSettings(ps)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	qrURL := s.cfg.ShareURL
	if s.cfg.Fingerprint != "" {
		qrURL += "?fp=" + s.cfg.Fingerprint
	}
	q, err := qrcode.New(qrURL, qrcode.Medium)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	q.DisableBorder = true
	png, err := q.PNG(360)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(png)
}

func (s *Server) handleItemQR(w http.ResponseWriter, r *http.Request) {
	it, ok := s.cfg.Store.Get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	payload := s.cfg.ShareURL + "/dl/" + it.ID
	if it.Kind == store.KindNote {
		if it.MaxHits > 0 {
			http.Error(w, "one-time notes cannot be exported as QR", http.StatusForbidden)
			return
		}
		payload = it.Text
	}
	q, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	q.DisableBorder = true
	png, err := q.PNG(320)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
