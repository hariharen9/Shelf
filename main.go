// Shelf: a local-network portal. Run it on your PC, scan the QR code with your phone.
// Anything on the shelf can be pulled by any device on the network until it is removed or expires.
//
//	go mod tidy && go run .
//	go run . -pin auto            # require a PIN on other devices
//	go run . -guest-upload=false  # pull-only for other devices
package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// ---------- model & store ----------

type Item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // "file" | "note"
	Name    string `json:"name,omitempty"`
	Text    string `json:"text,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Time    int64  `json:"time"`              // unix ms
	Expires int64  `json:"expires,omitempty"` // unix ms, 0 = never
	From    string `json:"from,omitempty"`
	Hits    int    `json:"hits,omitempty"`
	Img     bool   `json:"img,omitempty"`
}

type Store struct {
	mu    sync.Mutex
	items []Item
}

var (
	store     = &Store{}
	filesDir  string
	indexPath string
)

func (s *Store) load() {
	if b, err := os.ReadFile(indexPath); err == nil {
		json.Unmarshal(b, &s.items)
	}
	keep := s.items[:0]
	for _, it := range s.items {
		if it.Kind == "file" {
			if _, err := os.Stat(filepath.Join(filesDir, it.ID)); err != nil {
				continue
			}
		}
		keep = append(keep, it)
	}
	s.items = keep
}

func (s *Store) save() { // caller holds lock
	b, _ := json.Marshal(s.items)
	tmp := indexPath + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, indexPath)
	}
}

func (s *Store) list() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Item{}, s.items...)
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func (s *Store) add(it Item) {
	s.mu.Lock()
	s.items = append(s.items, it)
	s.save()
	s.mu.Unlock()
}

func (s *Store) get(id string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func (s *Store) remove(id string) (Item, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, it := range s.items {
		if it.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			if it.Kind == "file" {
				os.Remove(filepath.Join(filesDir, it.ID))
			}
			s.save()
			return it, true
		}
	}
	return Item{}, false
}

func (s *Store) clear() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.items)
	for _, it := range s.items {
		if it.Kind == "file" {
			os.Remove(filepath.Join(filesDir, it.ID))
		}
	}
	s.items = nil
	s.save()
	return n
}

func (s *Store) hit(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.items {
		if s.items[i].ID == id {
			s.items[i].Hits++
			s.save()
			return
		}
	}
}

func (s *Store) sweep() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	var gone []Item
	keep := s.items[:0]
	for _, it := range s.items {
		if it.Expires > 0 && it.Expires <= now {
			gone = append(gone, it)
			if it.Kind == "file" {
				os.Remove(filepath.Join(filesDir, it.ID))
			}
			continue
		}
		keep = append(keep, it)
	}
	s.items = keep
	if len(gone) > 0 {
		s.save()
	}
	return gone
}

// ---------- live updates (SSE) ----------

type Hub struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

var hub = &Hub{subs: map[chan struct{}]struct{}{}}

func (h *Hub) sub() chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}
func (h *Hub) unsub(ch chan struct{}) { h.mu.Lock(); delete(h.subs, ch); h.mu.Unlock() }
func (h *Hub) ping() {
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	h.mu.Unlock()
}

func handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := hub.sub()
	defer hub.unsub(ch)
	fmt.Fprint(w, "retry: 2000\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ch:
			fmt.Fprint(w, "data: u\n\n")
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// ---------- roles, PIN, gates ----------

var (
	guestUpload, guestDelete atomic.Bool
	pin                      string
	localIPs                 = map[string]bool{}
	sessMu                   sync.Mutex
	sessions                 = map[string]bool{}
	shareURL                 string
	noColor                  bool
)

func initLocalIPs() {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			localIPs[ipn.IP.String()] = true
		}
	}
}

// The host is whoever connects from this machine (localhost or one of its own LAN IPs).
func isHost(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || localIPs[ip.String()])
}

func gate(ok func(*http.Request) bool, msg string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) {
			http.Error(w, msg, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func hostOnly(n http.HandlerFunc) http.HandlerFunc {
	return gate(isHost, "only the host can do this", n)
}
func addGate(n http.HandlerFunc) http.HandlerFunc {
	return gate(func(r *http.Request) bool { return isHost(r) || guestUpload.Load() }, "adding is turned off by the host", n)
}
func delGate(n http.HandlerFunc) http.HandlerFunc {
	return gate(func(r *http.Request) bool { return isHost(r) || guestDelete.Load() }, "only the host can remove items", n)
}

func authed(r *http.Request) bool {
	if pin == "" || isHost(r) {
		return true
	}
	c, err := r.Cookie("shelf")
	if err != nil {
		return false
	}
	sessMu.Lock()
	defer sessMu.Unlock()
	return sessions[c.Value]
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PIN string `json:"pin"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in)
	if subtle.ConstantTimeCompare([]byte(in.PIN), []byte(pin)) != 1 {
		time.Sleep(time.Second)
		http.Error(w, "wrong PIN", http.StatusForbidden)
		return
	}
	tok := rnd(16)
	sessMu.Lock()
	sessions[tok] = true
	sessMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "shelf", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 7 * 86400})
	w.WriteHeader(204)
}

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/login" && r.Method == "POST" {
			handleLogin(w, r)
			return
		}
		if !authed(r) {
			if r.URL.Path == "/" {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				io.WriteString(w, loginPage)
				return
			}
			http.Error(w, "PIN required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- helpers ----------

var imgTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp"}

func rnd(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func sanitize(name string) string {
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

func ttlDur(sec int) time.Duration {
	if sec <= 0 {
		return 0
	}
	if sec > 30*86400 {
		sec = 30 * 86400
	}
	return time.Duration(sec) * time.Second
}

func deviceName(r *http.Request) string {
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "Windows"):
		return "Windows PC"
	case strings.Contains(ua, "Macintosh"):
		return "Mac"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	}
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}

func human(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	u := []string{"KB", "MB", "GB", "TB"}
	f := float64(n)
	i := -1
	for f >= 1024 && i < 3 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, u[i])
}

func label(it Item) string {
	if it.Kind == "note" {
		return "note"
	}
	return it.Name
}

func allIPs() []string {
	var ips []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			ips = append(ips, ipn.IP.String())
		}
	}
	return ips
}

// Picks the address your router sees you as (no packet is actually sent).
func primaryIP() string {
	if c, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
		defer c.Close()
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
			return a.IP.String()
		}
	}
	if ips := allIPs(); len(ips) > 0 {
		return ips[0]
	}
	return "localhost"
}

// ---------- terminal UI ----------

func c(code, s string) string {
	if noColor {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
func dim(s string) string { return c("2", s) }

func logf(icon, code, format string, a ...any) {
	fmt.Printf("  %s  %s  %s\n", dim(time.Now().Format("15:04:05")), c(code, icon), fmt.Sprintf(format, a...))
}

func onOff(b bool) string {
	if b {
		return c("32", "on")
	}
	return c("31", "off")
}

func banner(port int, dir string, invert bool) {
	fmt.Println()
	fmt.Println("  " + c("1;36", "Shelf") + dim("  ·  local-network portal"))
	fmt.Println("  " + dim(strings.Repeat("─", 46)))
	fmt.Println()
	fmt.Printf("  %s  %s\n", c("1", "Phone / other devices"), c("4;36", shareURL))
	fmt.Printf("  %s  %s\n", c("1", "This PC              "), c("36", fmt.Sprintf("http://localhost:%d", port)))
	if ips := allIPs(); len(ips) > 1 {
		fmt.Printf("  %s  %s\n", dim("Other addresses      "), dim(strings.Join(ips, ", ")))
	}
	fmt.Printf("  %s  %s\n", dim("Data folder          "), dim(dir))
	fmt.Printf("  %s  add %s · remove %s", dim("Guests              "), onOff(guestUpload.Load()), onOff(guestDelete.Load()))
	if pin != "" {
		fmt.Printf(" · PIN %s", c("1;33", pin))
	}
	fmt.Println()
	if q, err := qrcode.New(shareURL, qrcode.Medium); err == nil {
		fmt.Println()
		for _, line := range strings.Split(strings.TrimRight(q.ToSmallString(invert), "\n"), "\n") {
			fmt.Println("    " + line)
		}
		fmt.Println("    " + dim("Scan with your phone camera"))
	}
	if runtime.GOOS == "windows" {
		fmt.Println()
		fmt.Println("  " + dim("Phone can't connect? Allow Shelf through Windows Firewall (Private networks)."))
	}
	fmt.Println()
	fmt.Println("  " + dim("── activity "+strings.Repeat("─", 35)))
}

// ---------- handlers ----------

func handleState(w http.ResponseWriter, r *http.Request) {
	me := map[string]any{"host": isHost(r), "guestUpload": guestUpload.Load(), "guestDelete": guestDelete.Load(), "url": shareURL}
	if isHost(r) && pin != "" {
		me["pin"] = pin
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"me": me, "items": store.list(), "now": time.Now().UnixMilli()})
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	secs, _ := strconv.Atoi(r.URL.Query().Get("ttl"))
	ttl := ttlDur(secs)
	from := deviceName(r)
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if part.FileName() == "" {
			continue
		}
		id, name := rnd(6), sanitize(part.FileName())
		path := filepath.Join(filesDir, id)
		dst, err := os.Create(path)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		n, err := io.Copy(dst, part)
		dst.Close()
		if err != nil {
			os.Remove(path)
			http.Error(w, err.Error(), 500)
			return
		}
		_, isImg := imgTypes[strings.ToLower(filepath.Ext(name))]
		it := Item{ID: id, Kind: "file", Name: name, Size: n, Time: time.Now().UnixMilli(), From: from, Img: isImg}
		if ttl > 0 {
			it.Expires = time.Now().Add(ttl).UnixMilli()
		}
		store.add(it)
		logf("↑", "32", "%s %s %s", name, dim(human(n)), dim("from "+from))
		hub.ping()
	}
	w.WriteHeader(204)
}

func handleNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
		TTL  int    `json:"ttl"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		http.Error(w, "bad note", 400)
		return
	}
	it := Item{ID: rnd(6), Kind: "note", Text: in.Text, Time: time.Now().UnixMilli(), From: deviceName(r)}
	if d := ttlDur(in.TTL); d > 0 {
		it.Expires = time.Now().Add(d).UnixMilli()
	}
	store.add(it)
	logf("✎", "35", "note %s %s", dim(fmt.Sprintf("(%d chars)", len([]rune(in.Text)))), dim("from "+it.From))
	hub.ping()
	w.WriteHeader(204)
}

func handleDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, ok := store.get(id)
	if !ok || it.Kind != "file" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(filesDir, it.ID))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, _ := f.Stat()
	ct, isImg := imgTypes[strings.ToLower(filepath.Ext(it.Name))]
	if isImg && r.URL.Query().Get("inline") == "1" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": it.Name}))
		if rg := r.Header.Get("Range"); rg == "" || strings.HasPrefix(rg, "bytes=0-") {
			store.hit(id)
			logf("↓", "36", "%s %s", it.Name, dim("to "+deviceName(r)))
			hub.ping()
		}
	}
	http.ServeContent(w, r, it.Name, info.ModTime(), f) // range/resume supported
}

func handleZip(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="shelf.zip"`)
	zw := zip.NewWriter(w)
	defer zw.Close()
	seen := map[string]int{}
	n := 0
	for _, it := range store.list() {
		if it.Kind != "file" {
			continue
		}
		name := it.Name
		if k := seen[name]; k > 0 {
			ext := filepath.Ext(name)
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), k, ext)
		}
		seen[it.Name]++
		f, err := os.Open(filepath.Join(filesDir, it.ID))
		if err != nil {
			continue
		}
		zh, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.UnixMilli(it.Time)})
		if err == nil {
			io.Copy(zh, f)
			n++
		}
		f.Close()
	}
	logf("↓", "36", "everything as zip %s %s", dim(fmt.Sprintf("(%d files)", n)), dim("to "+deviceName(r)))
}

func handleDelete(w http.ResponseWriter, r *http.Request) {
	if it, ok := store.remove(r.PathValue("id")); ok {
		logf("✕", "31", "removed %s", label(it))
		hub.ping()
	}
	w.WriteHeader(204)
}

func handleClear(w http.ResponseWriter, r *http.Request) {
	n := store.clear()
	logf("✕", "33", "shelf cleared %s", dim(fmt.Sprintf("(%d items)", n)))
	hub.ping()
	w.WriteHeader(204)
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GuestUpload *bool `json:"guestUpload"`
		GuestDelete *bool `json:"guestDelete"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	if in.GuestUpload != nil {
		guestUpload.Store(*in.GuestUpload)
		logf("⚙", "33", "guests can add: %s", onOff(*in.GuestUpload))
	}
	if in.GuestDelete != nil {
		guestDelete.Store(*in.GuestDelete)
		logf("⚙", "33", "guests can remove: %s", onOff(*in.GuestDelete))
	}
	hub.ping()
	w.WriteHeader(204)
}

func handleQR(w http.ResponseWriter, r *http.Request) {
	png, err := qrcode.Encode(shareURL, qrcode.Medium, 360)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Write(png)
}

// ---------- main ----------

func main() {
	port := flag.Int("port", 8080, "port to listen on")
	dir := flag.String("dir", "./shelf-data", "where shelf data is stored")
	guest := flag.Bool("guest-upload", true, "let other devices add files/text (=false for pull-only)")
	gdel := flag.Bool("guest-delete", false, "let other devices remove single items")
	pinFlag := flag.String("pin", "", `require a PIN on other devices ("auto" generates one)`)
	invert := flag.Bool("qr-invert", false, "invert the terminal QR colors (try this if your phone can't scan it)")
	flag.Parse()

	noColor = os.Getenv("NO_COLOR") != ""
	guestUpload.Store(*guest)
	guestDelete.Store(*gdel)
	if *pinFlag == "auto" {
		b := make([]byte, 2)
		rand.Read(b)
		pin = fmt.Sprintf("%04d", (int(b[0])<<8|int(b[1]))%10000)
	} else {
		pin = *pinFlag
	}
	initLocalIPs()

	filesDir = filepath.Join(*dir, "files")
	indexPath = filepath.Join(*dir, "index.json")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		fmt.Println("cannot create data folder:", err)
		os.Exit(1)
	}
	store.load()
	shareURL = fmt.Sprintf("http://%s:%d", primaryIP(), *port)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		io.WriteString(w, page)
	})
	mux.HandleFunc("GET /api/state", handleState)
	mux.HandleFunc("GET /api/events", handleEvents)
	mux.HandleFunc("POST /api/upload", addGate(handleUpload))
	mux.HandleFunc("POST /api/note", addGate(handleNote))
	mux.HandleFunc("POST /api/settings", hostOnly(handleSettings))
	mux.HandleFunc("DELETE /api/items/{id}", delGate(handleDelete))
	mux.HandleFunc("DELETE /api/items", hostOnly(handleClear))
	mux.HandleFunc("GET /dl/{id}", handleDownload)
	mux.HandleFunc("GET /zip", handleZip)
	mux.HandleFunc("GET /qr.png", handleQR)

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		fmt.Printf("\n  Cannot listen on port %d (%v).\n  Is Shelf already running? Try: go run . -port 9090\n\n", *port, err)
		os.Exit(1)
	}

	banner(*port, *dir, *invert)

	go func() { // expire items
		for range time.Tick(20 * time.Second) {
			if gone := store.sweep(); len(gone) > 0 {
				for _, it := range gone {
					logf("⏳", "33", "expired %s", label(it))
				}
				hub.ping()
			}
		}
	}()
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt)
		<-ch
		fmt.Println("\n  " + dim("Shelf stopped. Your items stay in "+*dir))
		os.Exit(0)
	}()

	srv := &http.Server{Handler: guard(mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Println(err)
	}
}

// ---------- web UI ----------

const loginPage = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Shelf</title>
<style>:root{color-scheme:dark light}body{margin:0;min-height:100vh;display:grid;place-items:center;font:16px system-ui,sans-serif;background:#0d0f14;color:#e9ebf2}
form{background:#161922;border:1px solid #252a37;border-radius:18px;padding:28px;width:min(320px,86vw);text-align:center}
h1{margin:0 0 6px;font-size:22px}p{margin:0 0 18px;color:#8a90a5;font-size:14px}
input{width:100%;box-sizing:border-box;padding:14px;border-radius:12px;border:1px solid #252a37;background:#0d0f14;color:inherit;font-size:22px;text-align:center;letter-spacing:6px}
button{margin-top:12px;width:100%;padding:13px;border:0;border-radius:12px;background:linear-gradient(135deg,#5b6cff,#18c4d8);color:#fff;font-size:16px;font-weight:600}
#e{color:#e5484d;font-size:13px;min-height:18px;margin-top:10px}</style></head><body>
<form id="f"><h1>Shelf</h1><p>Enter the PIN shown on the host PC</p><input id="p" inputmode="numeric" autocomplete="off" autofocus><button>Open</button><div id="e"></div></form>
<script>f.onsubmit=async e=>{e.preventDefault();const r=await fetch('/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({pin:p.value})});if(r.ok)location.reload();else{e_.textContent='Wrong PIN';p.value=''}};const e_=document.getElementById('e');</script></body></html>`

const page = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Shelf</title>
<style>
:root{color-scheme:light dark;--bg:#f4f5f9;--card:#fff;--fg:#14161c;--mute:#6b7184;--line:#e4e7ef;--acc:#5b6cff;--acc2:#18c4d8;--bad:#e5484d;--ok:#2fb344;--sh:0 1px 2px #0001,0 10px 30px #0000000c}
@media(prefers-color-scheme:dark){:root{--bg:#0d0f14;--card:#161922;--fg:#e9ebf2;--mute:#8a90a5;--line:#252a37;--sh:0 1px 2px #0006,0 10px 30px #0004}}
*{box-sizing:border-box}[hidden]{display:none!important}
body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif}
header{position:sticky;top:0;z-index:5;display:flex;justify-content:space-between;align-items:center;padding:12px 18px;background:color-mix(in srgb,var(--bg) 85%,transparent);backdrop-filter:blur(12px);border-bottom:1px solid var(--line)}
.logo{font-size:20px;font-weight:700;background:linear-gradient(135deg,var(--acc),var(--acc2));-webkit-background-clip:text;background-clip:text;color:transparent}
.chips{display:flex;gap:8px}.chip{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:99px;background:var(--card);border:1px solid var(--line);font-size:12px;color:var(--mute)}
#live i{width:8px;height:8px;border-radius:50%;background:var(--ok);box-shadow:0 0 0 3px #2fb34429}#live.off i{background:var(--bad);box-shadow:none}
main{max-width:760px;margin:0 auto;padding:16px 16px 80px;display:grid;gap:14px}
.card{background:var(--card);border:1px solid var(--line);border-radius:18px;padding:16px;box-shadow:var(--sh)}
.share{display:flex;gap:16px;align-items:center}.share img{border-radius:12px;background:#fff;padding:6px;flex:none}
h2,h3{margin:0}h3{font-size:16px}.mute{color:var(--mute);font-size:13px;margin:4px 0 8px}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
code{background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:5px 9px;font-size:13px;word-break:break-all}
.btn{border:1px solid var(--line);background:var(--card);color:var(--fg);border-radius:10px;padding:8px 14px;font:inherit;font-size:14px;cursor:pointer;text-decoration:none;display:inline-flex;align-items:center}
.btn:hover{border-color:var(--acc)}.btn.primary{background:linear-gradient(135deg,var(--acc),var(--acc2));color:#fff;border:0;font-weight:600}
.btn.danger{color:var(--bad)}.btn.ghost{border-color:transparent;color:var(--bad)}
select,textarea{width:100%;background:var(--bg);color:var(--fg);border:1px solid var(--line);border-radius:12px;padding:10px;font:inherit}
select{width:auto;padding:7px 10px}textarea{height:84px;resize:vertical;margin:10px 0 8px}
.drop{margin-top:12px;border:2px dashed var(--line);border-radius:14px;padding:26px 12px;text-align:center;color:var(--mute);cursor:pointer;transition:.15s}
.drop:hover{border-color:var(--acc);color:var(--acc)}.drop b{color:var(--fg)}
.up{margin-top:8px;font-size:13px}.up .n{word-break:break-all}.bar{height:6px;background:var(--line);border-radius:3px;margin-top:4px;overflow:hidden}.bar i{display:block;height:100%;width:0;background:linear-gradient(90deg,var(--acc),var(--acc2));transition:width .1s}
.bar2{display:flex;gap:18px;flex-wrap:wrap;padding:12px 16px}
.sw{display:inline-flex;gap:8px;align-items:center;font-size:14px;cursor:pointer}.sw input{accent-color:var(--acc);width:18px;height:18px}
.listhead{display:flex;justify-content:space-between;align-items:center;margin-top:6px}
.item{display:flex;gap:12px;align-items:center;background:var(--card);border:1px solid var(--line);border-radius:16px;padding:12px;margin-bottom:10px;box-shadow:var(--sh)}
.ico,.thumb{width:48px;height:48px;border-radius:12px;flex:none;display:grid;place-items:center;font-size:24px;background:var(--bg)}.thumb{object-fit:cover}
.body{flex:1;min-width:0}.name{font-weight:600;word-break:break-all}
.body pre{margin:0;white-space:pre-wrap;word-break:break-word;font:inherit;max-height:9em;overflow:auto}
.meta{color:var(--mute);font-size:12px;margin-top:2px}.meta span+span::before{content:"·";margin:0 6px}
.acts{display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end}
.empty{text-align:center;color:var(--mute);padding:40px 10px}.empty .big{font-size:42px;margin-bottom:6px}
#veil{position:fixed;inset:0;z-index:20;display:none;place-items:center;background:#5b6cffcc;color:#fff;font-size:24px;font-weight:700;backdrop-filter:blur(4px)}#veil.on{display:grid}
#toasts{position:fixed;left:0;right:0;bottom:18px;display:grid;gap:8px;justify-items:center;pointer-events:none;z-index:30}
.toast{background:#14161c;color:#fff;padding:10px 16px;border-radius:12px;font-size:14px;box-shadow:var(--sh)}.toast.bad{background:var(--bad)}
@media(max-width:560px){.item{flex-wrap:wrap}.acts{width:100%;justify-content:flex-start}.share{flex-direction:column;text-align:center}}
</style></head><body>
<div id="veil">Drop to add to the shelf</div>
<header><div class="logo">Shelf</div><div class="chips"><span id="role" class="chip"></span><span id="live" class="chip"><i></i><span>live</span></span></div></header>
<main>
<section id="share" class="card share" hidden>
  <img src="/qr.png" alt="QR code" width="140" height="140">
  <div><h3>Open on your phone</h3><p class="mute">Scan the code, or type the address, on any device on this network.</p>
  <div class="row"><code id="url"></code><button id="copyurl" class="btn">Copy</button></div>
  <p id="pinline" class="mute"></p></div>
</section>
<section id="add" class="card" hidden>
  <div class="row"><span class="mute" style="margin:0">Keep for</span>
  <select id="ttl"><option value="0">Until removed</option><option value="600">10 minutes</option><option value="3600">1 hour</option><option value="86400">24 hours</option><option value="604800">7 days</option></select></div>
  <div id="drop" class="drop"><b>Drop files here</b> or tap to choose<input id="pick" type="file" multiple hidden></div>
  <div id="ups"></div>
  <textarea id="txt" placeholder="Or type / paste some text (Ctrl+Enter to add)"></textarea>
  <button id="addtxt" class="btn primary">Add text</button>
</section>
<section id="hostbar" class="card bar2" hidden>
  <label class="sw"><input type="checkbox" id="gu"> Other devices can add</label>
  <label class="sw"><input type="checkbox" id="gd"> Other devices can remove</label>
</section>
<div class="listhead"><h2 id="count">Shelf</h2><div class="row"><a id="zip" class="btn" href="/zip" hidden>Download all</a><button id="clear" class="btn danger" hidden>Clear all</button></div></div>
<div id="list"></div>
</main>
<div id="toasts"></div>
<script>
const $=s=>document.querySelector(s);
const h=(t,c,...k)=>{const e=document.createElement(t);if(c)e.className=c;for(const x of k.flat())if(x!=null&&x!==false)e.append(x.nodeType?x:document.createTextNode(x));return e};
let S=null,skew=0,sig='';
const now=()=>Date.now()+skew;
const human=n=>{if(n<1024)return n+' B';const u=['KB','MB','GB','TB'];let i=-1;while(n>=1024&&i<3){n/=1024;i++}return n.toFixed(1)+' '+u[i]};
const ago=ms=>{const s=Math.max(0,Math.round(ms/1000));if(s<10)return 'just now';if(s<60)return s+'s ago';const m=Math.round(s/60);if(m<60)return m+'m ago';const hr=Math.round(m/60);return hr<24?hr+'h ago':Math.round(hr/24)+'d ago'};
const left=ms=>{const s=Math.max(0,Math.round(ms/1000));if(s<60)return s+'s';const m=Math.round(s/60);if(m<60)return m+'m';const hr=Math.round(m/60);return hr<24?hr+'h':Math.round(hr/24)+'d'};
const icon=n=>{const e=(n.split('.').pop()||'').toLowerCase();
 if(/^(png|jpe?g|gif|webp|avif|bmp|svg|heic)$/.test(e))return '🖼️';
 if(/^(mp4|mkv|mov|webm|avi)$/.test(e))return '🎬';
 if(/^(mp3|wav|flac|m4a|ogg)$/.test(e))return '🎵';
 if(/^(zip|rar|7z|tar|gz)$/.test(e))return '🗜️';
 if(e==='pdf')return '📕';
 if(/^(apk|exe|msi|dmg)$/.test(e))return '📦';
 return '📄'};
function toast(m,bad){const t=h('div','toast'+(bad?' bad':''),m);$('#toasts').append(t);setTimeout(()=>t.remove(),3200)}
async function api(method,url,body){
  const r=await fetch(url,{method,headers:body?{'Content-Type':'application/json'}:{},body:body?JSON.stringify(body):undefined});
  if(r.status===401){location.reload();return r}
  if(!r.ok)toast((await r.text()).trim()||'Request failed',true);
  return r}
function copy(t,btn){
  const done=()=>{const o=btn.textContent;btn.textContent='Copied';setTimeout(()=>btn.textContent=o,1200)};
  if(navigator.clipboard&&window.isSecureContext){navigator.clipboard.writeText(t).then(done);return}
  const ta=document.createElement('textarea');ta.value=t;document.body.append(ta);ta.select();
  try{document.execCommand('copy');done()}catch(e){toast('Copy failed',true)}ta.remove()}

async function refresh(){
  try{
    const r=await fetch('/api/state',{cache:'no-store'});
    if(r.status===401){location.reload();return}
    const s=await r.json();skew=s.now-Date.now();
    const k=JSON.stringify([s.me,s.items]);if(k===sig)return;sig=k;S=s;render();
  }catch(e){}}

function upload(file){
  if(!(S&&(S.me.host||S.me.guestUpload))){toast('Adding is turned off by the host',true);return}
  const bar=h('i');const row=h('div','up',h('span','n',file.name),h('div','bar',bar));$('#ups').append(row);
  const fd=new FormData();fd.append('file',file,file.name||'file');
  const x=new XMLHttpRequest();x.open('POST','/api/upload?ttl='+$('#ttl').value);
  x.upload.onprogress=e=>{if(e.lengthComputable)bar.style.width=(e.loaded/e.total*100)+'%'};
  x.onload=()=>{row.remove();if(x.status>=300)toast(x.responseText.trim()||'Upload failed',true);else refresh()};
  x.onerror=()=>{row.remove();toast('Upload failed: '+file.name,true)};
  x.send(fd)}

function row(it,me){
  const m=h('div','meta');
  const add=(txt,d)=>{const s=h('span',null,txt);if(d)Object.assign(s.dataset,d);m.append(s)};
  if(it.kind==='file')add(human(it.size));
  if(it.from)add('from '+it.from);
  add(ago(now()-it.time),{t:it.time});
  if(it.hits)add(it.hits+(it.hits>1?' downloads':' download'));
  if(it.expires)add('expires in '+left(it.expires-now()),{e:it.expires});
  let lead;
  if(it.kind==='note')lead=h('div','ico','📝');
  else if(it.img){const a=h('a');a.href='/dl/'+it.id+'?inline=1';a.target='_blank';const i=h('img','thumb');i.loading='lazy';i.alt='';i.src=a.href;i.onerror=()=>a.replaceWith(h('div','ico','🖼️'));a.append(i);lead=a}
  else lead=h('div','ico',icon(it.name));
  const body=h('div','body',it.kind==='note'?h('pre',null,it.text):h('div','name',it.name),m);
  const acts=h('div','acts');
  if(it.kind==='file'){const a=h('a','btn primary','Download');a.href='/dl/'+it.id;acts.append(a)}
  else{const b=h('button','btn','Copy');b.onclick=()=>copy(it.text,b);acts.append(b)}
  if(me.host||me.guestDelete){const d=h('button','btn ghost','Remove');d.onclick=async()=>{await api('DELETE','/api/items/'+it.id);refresh()};acts.append(d)}
  return h('article','item',lead,body,acts)}

function render(){
  const {me,items}=S;const canAdd=me.host||me.guestUpload;
  $('#role').textContent=me.host?'Host · this PC':'Guest';
  $('#share').hidden=!me.host;$('#add').hidden=!canAdd;$('#hostbar').hidden=!me.host;
  $('#clear').hidden=!me.host||!items.length;
  $('#zip').hidden=items.filter(i=>i.kind==='file').length<2;
  if(me.host){$('#url').textContent=me.url;$('#gu').checked=me.guestUpload;$('#gd').checked=me.guestDelete;
    $('#pinline').textContent=me.pin?'PIN for other devices: '+me.pin:'No PIN set: anyone on your network can open this.'}
  $('#count').textContent=items.length?items.length+(items.length>1?' items':' item'):'Shelf';
  const L=$('#list');L.replaceChildren();
  if(!items.length)L.append(h('div','empty',h('div','big','🗄️'),h('div',null,me.host?'Nothing on the shelf yet.':'Nothing is shared right now.'),canAdd?h('div','mute','Drop a file or paste some text above.'):null));
  for(const it of items)L.append(row(it,me))}

function tick(){
  document.querySelectorAll('[data-t]').forEach(s=>s.textContent=ago(now()-s.dataset.t));
  document.querySelectorAll('[data-e]').forEach(s=>s.textContent='expires in '+left(s.dataset.e-now()))}
setInterval(tick,15000);

$('#drop').onclick=()=>$('#pick').click();
$('#pick').onchange=e=>{[...e.target.files].forEach(upload);e.target.value=''};
$('#addtxt').onclick=async()=>{const text=$('#txt').value;if(!text.trim())return;
  const r=await api('POST','/api/note',{text,ttl:+$('#ttl').value});if(r.ok){$('#txt').value='';refresh()}};
$('#txt').onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey))$('#addtxt').click()};
$('#copyurl').onclick=e=>copy(S.me.url,e.target);
$('#gu').onchange=e=>api('POST','/api/settings',{guestUpload:e.target.checked}).then(refresh);
$('#gd').onchange=e=>api('POST','/api/settings',{guestDelete:e.target.checked}).then(refresh);
$('#clear').onclick=async()=>{if(confirm('Remove everything from the shelf?')){await api('DELETE','/api/items');refresh()}};

let dc=0;const veil=$('#veil');
addEventListener('dragenter',e=>{if(e.dataTransfer&&[...e.dataTransfer.types].includes('Files')){dc++;veil.classList.add('on')}});
addEventListener('dragleave',()=>{if(--dc<=0){dc=0;veil.classList.remove('on')}});
addEventListener('dragover',e=>e.preventDefault());
addEventListener('drop',e=>{e.preventDefault();dc=0;veil.classList.remove('on');[...(e.dataTransfer.files||[])].forEach(upload)});
addEventListener('paste',e=>{const fs=[...(e.clipboardData?.files||[])];if(fs.length){e.preventDefault();fs.forEach(upload)}});

function live(on){$('#live').classList.toggle('off',!on);$('#live span').textContent=on?'live':'offline'}
function connect(){const es=new EventSource('/api/events');es.onopen=()=>{live(true);refresh()};es.onmessage=refresh;es.onerror=()=>live(false)}
refresh();connect();
</script></body></html>`
