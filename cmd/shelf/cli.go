package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"shelf/hub"
	"shelf/netutil"
	"shelf/store"
)

type stateResp struct {
	Me struct {
		Host        bool   `json:"host"`
		GuestUpload bool   `json:"guestUpload"`
		GuestDelete bool   `json:"guestDelete"`
		URL         string `json:"url"`
		PIN         string `json:"pin"`
	} `json:"me"`
	Items   []store.Item `json:"items"`
	Now     int64        `json:"now"`
	Storage struct {
		Used        int64 `json:"used"`
		MaxStorage  int64 `json:"maxStorage"`
		MaxFileSize int64 `json:"maxFileSize"`
		EvictOldest bool  `json:"evictOldest"`
	} `json:"storage"`
}

type cliClient struct {
	baseURL string
	http    *http.Client
}

func newCLIClient(baseURL string) *cliClient {
	if baseURL == "" {
		if env := strings.TrimSpace(os.Getenv("SHELF_URL")); env != "" {
			baseURL = env
		} else {
			baseURL = "http://127.0.0.1:7373"
		}
	}
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "http://" + baseURL
	}
	fp := strings.TrimSpace(os.Getenv("SHELF_FP"))
	if u, err := url.Parse(baseURL); err == nil {
		if qfp := u.Query().Get("fp"); qfp != "" {
			fp = qfp
			q := u.Query()
			q.Del("fp")
			u.RawQuery = q.Encode()
			baseURL = u.String()
		}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if fp != "" {
		want := strings.ToLower(fp)
		tr.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("no server certificate")
				}
				sum := sha256.Sum256(rawCerts[0])
				if hex.EncodeToString(sum[:]) != want {
					return errors.New("server certificate fingerprint mismatch")
				}
				return nil
			},
		}
	}
	return &cliClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 60 * time.Second, Transport: tr},
	}
}

func (c *cliClient) do(method, path string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Shelf at %s (is Shelf.exe or 'shelf start' running?): %w", c.baseURL, err)
	}
	return resp, nil
}

func (c *cliClient) fetchState() (stateResp, error) {
	resp, err := c.do(http.MethodGet, "/api/state", nil, "")
	if err != nil {
		return stateResp{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return stateResp{}, errors.New("PIN required on target Shelf")
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return stateResp{}, fmt.Errorf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var st stateResp
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return stateResp{}, err
	}
	return st, nil
}

func (c *cliClient) fetchAudit() ([]hub.Event, error) {
	resp, err := c.do(http.MethodGet, "/api/audit", nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("audit failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var list []hub.Event
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	return list, nil
}

func parseTTLFlag(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" {
		return 0, nil
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		return secs, nil
	}
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil || days < 0 {
			return 0, fmt.Errorf("invalid ttl %q", raw)
		}
		return days * 86400, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid ttl %q (try 10m, 1h, 24h, 7d)", raw)
	}
	return int(d.Seconds()), nil
}

func resolveItem(items []store.Item, ref string) (store.Item, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return store.Item{}, errors.New("item id or name is required")
	}
	for _, it := range items {
		if it.ID == ref {
			return it, nil
		}
	}
	var prefixMatches []store.Item
	for _, it := range items {
		if strings.HasPrefix(it.ID, ref) {
			prefixMatches = append(prefixMatches, it)
		}
	}
	if len(prefixMatches) == 1 {
		return prefixMatches[0], nil
	}
	if len(prefixMatches) > 1 {
		return store.Item{}, fmt.Errorf("ambiguous id prefix %q (%d matches)", ref, len(prefixMatches))
	}
	low := strings.ToLower(ref)
	var nameMatches []store.Item
	for _, it := range items {
		if strings.ToLower(it.Name) == low {
			return it, nil
		}
		if strings.Contains(strings.ToLower(it.Name), low) || strings.Contains(strings.ToLower(it.Text), low) {
			nameMatches = append(nameMatches, it)
		}
	}
	if len(nameMatches) == 1 {
		return nameMatches[0], nil
	}
	if len(nameMatches) > 1 {
		return store.Item{}, fmt.Errorf("multiple items match %q; use the ID from 'shelf ls'", ref)
	}
	return store.Item{}, fmt.Errorf("no item matching %q", ref)
}

func runCLI(args []string) int {
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "ls", "list":
		return cmdLS(rest)
	case "add", "push", "upload":
		return cmdAdd(rest)
	case "note":
		return cmdNote(rest)
	case "wifi":
		return cmdWifi(rest)
	case "contact", "vcard":
		return cmdContact(rest)
	case "paste", "clip":
		return cmdPaste(rest)
	case "watch":
		return cmdWatch(rest)
	case "unwatch":
		return cmdUnwatch(rest)
	case "watch-dir", "watch-folder":
		return cmdWatchDir(rest)
	case "unwatch-dir", "unwatch-folder":
		return cmdUnwatchDir(rest)
	case "pull", "get", "dl":
		return cmdPull(rest)
	case "rm", "del", "delete":
		return cmdRm(rest)
	case "clear":
		return cmdClear(rest)
	case "status", "info":
		return cmdStatus(rest)
	case "devices", "peers":
		return cmdDevices(rest)
	case "qr":
		return cmdQR(rest)
	case "open":
		return cmdOpen(rest)
	case "settings":
		return cmdSettings(rest)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\nRun 'shelf help' for usage.\n", sub)
		return 2
	}
}

func addURLFlag(fs *flag.FlagSet) *string {
	return fs.String("url", "", "Shelf server URL (default $SHELF_URL or http://127.0.0.1:7373)")
}

func cmdLS(args []string) int {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	u := addURLFlag(fs)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	st, err := newCLIClient(*u).fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(st.Items)
		return 0
	}
	if len(st.Items) == 0 {
		fmt.Println("Shelf is empty.")
		return 0
	}
	fmt.Printf("%-10s %-8s %-34s %-10s %-14s %s\n", "ID", "TYPE", "NAME", "SIZE", "FROM", "TAGS")
	for _, it := range st.Items {
		id := it.ID
		if len(id) > 8 {
			id = id[:8]
		}
		name := it.Name
		size := netutil.HumanSize(it.Size)
		if it.Kind == store.KindNote {
			line := strings.TrimSpace(strings.Split(it.Text, "\n")[0])
			if it.MaxHits > 0 && line == "" {
				line = "(one-time secret note)"
			}
			name = line
			size = fmt.Sprintf("%d chars", len([]rune(it.Text)))
		}
		if len(name) > 32 {
			name = name[:29] + "..."
		}
		var tags []string
		if it.Watching {
			v := it.Version
			if v < 1 {
				v = 1
			}
			tags = append(tags, fmt.Sprintf("LIVE v%d", v))
		}
		if it.MaxHits > 0 {
			tags = append(tags, "burn")
		}
		if it.Kind == store.KindBundle {
			tags = append(tags, fmt.Sprintf("%d files", len(it.Files)))
		}
		from := it.From
		if len(from) > 12 {
			from = from[:12]
		}
		fmt.Printf("%-10s %-8s %-34s %-10s %-14s %s\n", id, it.Kind, name, size, from, strings.Join(tags, ", "))
	}
	return 0
}

func cmdAdd(args []string) int {
	fset := flag.NewFlagSet("add", flag.ContinueOnError)
	u := addURLFlag(fset)
	ttlStr := fset.String("ttl", "0", "expiration duration (e.g. 10m, 1h, 24h, 7d)")
	burn := fset.Bool("burn", false, "burn after first download")
	bundle := fset.Bool("bundle", false, "group multiple files into a single bundle")
	bundleName := fset.String("name", "", "bundle name")
	if err := fset.Parse(args); err != nil {
		return 2
	}
	paths := fset.Args()
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "usage: shelf add [--ttl 1h] [--burn] [--bundle] <file-or-folder...>")
		return 2
	}
	ttl, err := parseTTLFlag(*ttlStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	c := newCLIClient(*u)
	maxHits := 0
	if *burn {
		maxHits = 1
	}

	if len(paths) == 1 && paths[0] == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error reading stdin:", err)
			return 1
		}
		if err := postNote(c, string(b), ttl, maxHits); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("Added note from stdin.")
		return 0
	}

	type uploadEntry struct {
		diskPath string
		relPath  string
	}
	var entries []uploadEntry
	hasDir := false
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", p, err)
			return 1
		}
		if info.IsDir() {
			hasDir = true
			base := filepath.Base(filepath.Clean(p))
			_ = filepath.WalkDir(p, func(cur string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				rel, _ := filepath.Rel(p, cur)
				entries = append(entries, uploadEntry{
					diskPath: cur,
					relPath:  filepath.ToSlash(filepath.Join(base, rel)),
				})
				return nil
			})
		} else {
			entries = append(entries, uploadEntry{diskPath: p, relPath: filepath.Base(p)})
		}
	}
	if len(entries) == 0 {
		fmt.Fprintln(os.Stderr, "no files found to upload")
		return 1
	}

	isBundle := *bundle || hasDir
	if isBundle {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func() {
			var werr error
			for _, ent := range entries {
				if werr = mw.WriteField("path", ent.relPath); werr != nil {
					break
				}
				part, err := mw.CreateFormFile("files", filepath.Base(ent.diskPath))
				if err != nil {
					werr = err
					break
				}
				f, err := os.Open(ent.diskPath)
				if err != nil {
					werr = err
					break
				}
				_, werr = io.Copy(part, f)
				_ = f.Close()
				if werr != nil {
					break
				}
			}
			_ = mw.Close()
			_ = pw.CloseWithError(werr)
		}()
		q := fmt.Sprintf("/api/upload?bundle=1&ttl=%d&maxHits=%d&name=%s", ttl, maxHits, url.QueryEscape(*bundleName))
		resp, err := c.do(http.MethodPost, q, pr, mw.FormDataContentType())
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			b, _ := io.ReadAll(resp.Body)
			fmt.Fprintf(os.Stderr, "upload failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
			return 1
		}
		fmt.Printf("Uploaded bundle (%d files).\n", len(entries))
		return 0
	}

	for _, ent := range entries {
		pr, pw := io.Pipe()
		mw := multipart.NewWriter(pw)
		go func(e uploadEntry) {
			part, err := mw.CreateFormFile("files", filepath.Base(e.diskPath))
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			f, err := os.Open(e.diskPath)
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			_, err = io.Copy(part, f)
			_ = f.Close()
			_ = mw.Close()
			_ = pw.CloseWithError(err)
		}(ent)

		q := fmt.Sprintf("/api/upload?ttl=%d&maxHits=%d", ttl, maxHits)
		resp, err := c.do(http.MethodPost, q, pr, mw.FormDataContentType())
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			fmt.Fprintf(os.Stderr, "upload failed for %s (%d): %s\n", ent.relPath, resp.StatusCode, strings.TrimSpace(string(b)))
			return 1
		}
		fmt.Printf("Added %s\n", ent.relPath)
	}
	return 0
}

func postNote(c *cliClient, text string, ttl, maxHits int) error {
	return postStructuredNote(c, text, "", false, ttl, maxHits)
}

func postStructuredNote(c *cliClient, text, subKind string, secret bool, ttl, maxHits int) error {
	payload, _ := json.Marshal(map[string]any{
		"text":    text,
		"subKind": subKind,
		"secret":  secret,
		"ttl":     ttl,
		"maxHits": maxHits,
	})
	resp, err := c.do(http.MethodPost, "/api/note", bytes.NewReader(payload), "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func cmdNote(args []string) int {
	fs := flag.NewFlagSet("note", flag.ContinueOnError)
	u := addURLFlag(fs)
	ttlStr := fs.String("ttl", "0", "expiration duration (e.g. 10m, 1h, 24h, 7d)")
	burn := fs.Bool("burn", false, "burn after first reveal")
	secret := fs.Bool("secret", false, "mask secret on screen")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ttl, err := parseTTLFlag(*ttlStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	text := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(text) == "" || text == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error reading stdin:", err)
			return 1
		}
		text = string(b)
	}
	if strings.TrimSpace(text) == "" {
		fmt.Fprintln(os.Stderr, "usage: shelf note [--burn] [--secret] [--ttl 1h] <text...>")
		return 2
	}
	maxHits := 0
	if *burn {
		maxHits = 1
	}
	if err := postStructuredNote(newCLIClient(*u), text, "", *secret, ttl, maxHits); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println("Added note.")
	return 0
}

func cmdWifi(args []string) int {
	fs := flag.NewFlagSet("wifi", flag.ContinueOnError)
	u := addURLFlag(fs)
	auth := fs.String("auth", "WPA", "security type: WPA, WEP, or nopass")
	ttlStr := fs.String("ttl", "0", "expiration duration (e.g. 10m, 1h, 24h, 7d)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf wifi [--auth WPA|WEP|nopass] [--ttl 1h] <ssid> [password]")
		return 2
	}
	ttl, err := parseTTLFlag(*ttlStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	ssid := fs.Arg(0)
	pass := ""
	if fs.NArg() > 1 {
		pass = fs.Arg(1)
	}
	if strings.EqualFold(*auth, "nopass") {
		pass = ""
	}
	text := fmt.Sprintf("WIFI:T:%s;S:%s;P:%s;;", *auth, ssid, pass)
	if err := postStructuredNote(newCLIClient(*u), text, store.SubKindWiFi, false, ttl, 0); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("Added Wi-Fi card for %q.\n", ssid)
	return 0
}

func cmdContact(args []string) int {
	fs := flag.NewFlagSet("contact", flag.ContinueOnError)
	u := addURLFlag(fs)
	phone := fs.String("phone", "", "phone number")
	email := fs.String("email", "", "email address")
	ttlStr := fs.String("ttl", "0", "expiration duration (e.g. 10m, 1h, 24h, 7d)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	name := strings.Join(fs.Args(), " ")
	if name == "" && *phone == "" && *email == "" {
		fmt.Fprintln(os.Stderr, "usage: shelf contact [--phone ...] [--email ...] [--ttl 1h] <name>")
		return 2
	}
	ttl, err := parseTTLFlag(*ttlStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	lines := []string{"BEGIN:VCARD", "VERSION:3.0"}
	if name != "" {
		lines = append(lines, "FN:"+name)
	}
	if *phone != "" {
		lines = append(lines, "TEL:"+*phone)
	}
	if *email != "" {
		lines = append(lines, "EMAIL:"+*email)
	}
	lines = append(lines, "END:VCARD")
	if err := postStructuredNote(newCLIClient(*u), strings.Join(lines, "\n"), store.SubKindVCard, false, ttl, 0); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println("Added contact card.")
	return 0
}

func cmdPaste(args []string) int {
	fs := flag.NewFlagSet("paste", flag.ContinueOnError)
	u := addURLFlag(fs)
	ttlStr := fs.String("ttl", "0", "expiration duration (e.g. 10m, 1h, 24h, 7d)")
	burn := fs.Bool("burn", false, "burn after first pull")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ttl, err := parseTTLFlag(*ttlStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
	maxHits := 0
	if *burn {
		maxHits = 1
	}
	c := newCLIClient(*u)
	kind, payload, cleanup, err := readSystemClipboard()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if cleanup != nil {
		defer cleanup()
	}
	switch kind {
	case "file":
		var addArgs []string
		if *u != "" {
			addArgs = append(addArgs, "-url", *u)
		}
		if *ttlStr != "0" {
			addArgs = append(addArgs, "--ttl", *ttlStr)
		}
		if *burn {
			addArgs = append(addArgs, "--burn")
		}
		addArgs = append(addArgs, payload...)
		return cmdAdd(addArgs)
	case "text":
		if err := postStructuredNote(c, payload[0], "", false, ttl, maxHits); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("Pasted note from clipboard.")
		return 0
	default:
		fmt.Fprintln(os.Stderr, "clipboard is empty")
		return 1
	}
}

func cmdWatch(args []string) int {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf watch <local-file-path>")
		return 2
	}
	abs, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	payload, _ := json.Marshal(map[string]string{"path": abs})
	resp, err := newCLIClient(*u).do(http.MethodPost, "/api/watch", bytes.NewReader(payload), "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "watch failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	var it store.Item
	_ = json.NewDecoder(resp.Body).Decode(&it)
	fmt.Printf("Watching %s (id=%s, v%d)\n", abs, it.ID, it.Version)
	return 0
}

func cmdUnwatch(args []string) int {
	fs := flag.NewFlagSet("unwatch", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf unwatch <id|name>")
		return 2
	}
	c := newCLIClient(*u)
	st, err := c.fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	it, err := resolveItem(st.Items, fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	resp, err := c.do(http.MethodDelete, "/api/items/"+it.ID+"/watch", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "unwatch failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	fmt.Printf("Stopped watching %s\n", it.Name)
	return 0
}

func cmdWatchDir(args []string) int {
	fset := flag.NewFlagSet("watch-dir", flag.ContinueOnError)
	u := addURLFlag(fset)
	if err := fset.Parse(args); err != nil {
		return 2
	}
	if fset.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf watch-dir <folder-path>")
		return 2
	}
	abs, err := filepath.Abs(fset.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	payload, _ := json.Marshal(map[string]string{"path": abs})
	resp, err := newCLIClient(*u).do(http.MethodPost, "/api/watch-folder", bytes.NewReader(payload), "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "watch-dir failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	var wf store.WatchedFolder
	_ = json.NewDecoder(resp.Body).Decode(&wf)
	fmt.Printf("Watching folder %s (id=%s)\n", abs, wf.ID)
	return 0
}

func cmdUnwatchDir(args []string) int {
	fset := flag.NewFlagSet("unwatch-dir", flag.ContinueOnError)
	u := addURLFlag(fset)
	if err := fset.Parse(args); err != nil {
		return 2
	}
	if fset.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf unwatch-dir <id>")
		return 2
	}
	resp, err := newCLIClient(*u).do(http.MethodDelete, "/api/watch-folder/"+fset.Arg(0), nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "unwatch-dir failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	fmt.Println("Stopped watching folder.")
	return 0
}

func cmdPull(args []string) int {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	u := addURLFlag(fs)
	all := fs.Bool("all", false, "download all files as shelf.zip")
	out := fs.String("o", "", "output file path or directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c := newCLIClient(*u)
	if *all {
		dest := *out
		if dest == "" {
			dest = "shelf.zip"
		}
		return downloadToPath(c, "/zip", dest)
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf pull <id|name> [-o dest] | shelf pull --all")
		return 2
	}
	st, err := c.fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	it, err := resolveItem(st.Items, fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if it.Kind == store.KindNote {
		if it.MaxHits > 0 {
			resp, err := c.do(http.MethodPost, "/api/items/"+it.ID+"/reveal", nil, "")
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
			defer resp.Body.Close()
			var r struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&r)
			fmt.Println(r.Text)
			return 0
		}
		fmt.Println(it.Text)
		return 0
	}

	defaultName := it.Name
	if it.Kind == store.KindBundle {
		defaultName = it.Name + ".zip"
	}
	dest := *out
	if dest == "" && fs.NArg() >= 2 {
		dest = fs.Arg(1)
	}
	if dest == "" {
		dest = defaultName
	} else if info, err := os.Stat(dest); err == nil && info.IsDir() {
		dest = filepath.Join(dest, defaultName)
	}
	return downloadToPath(c, "/dl/"+it.ID, dest)
}

func downloadToPath(c *cliClient, path, dest string) int {
	resp, err := c.do(http.MethodGet, path, nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "download failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	f, err := os.Create(dest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	n, err := io.Copy(f, resp.Body)
	_ = f.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("Saved %s (%s)\n", dest, netutil.HumanSize(n))
	return 0
}

func cmdRm(args []string) int {
	fs := flag.NewFlagSet("rm", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: shelf rm <id|name...>")
		return 2
	}
	c := newCLIClient(*u)
	st, err := c.fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	for _, ref := range fs.Args() {
		it, err := resolveItem(st.Items, ref)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		resp, err := c.do(http.MethodDelete, "/api/items/"+it.ID, nil, "")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			fmt.Fprintf(os.Stderr, "delete failed (%d)\n", resp.StatusCode)
			return 1
		}
		fmt.Printf("Removed %s (%s)\n", it.Label(), it.ID[:min(8, len(it.ID))])
	}
	return 0
}

func cmdClear(args []string) int {
	fs := flag.NewFlagSet("clear", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	resp, err := newCLIClient(*u).do(http.MethodDelete, "/api/items", nil, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "clear failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	fmt.Println("Cleared all items from Shelf.")
	return 0
}

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	st, err := newCLIClient(*u).fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	pin := "off"
	if st.Me.PIN != "" {
		pin = st.Me.PIN
	}
	stor := netutil.HumanSize(st.Storage.Used)
	if st.Storage.MaxStorage > 0 {
		stor += " / " + netutil.HumanSize(st.Storage.MaxStorage)
	}
	fmt.Printf("Shelf Status (%s)\n", st.Me.URL)
	fmt.Printf("  Items:        %d\n", len(st.Items))
	fmt.Printf("  Storage:      %s\n", stor)
	fmt.Printf("  Guest upload: %v\n", st.Me.GuestUpload)
	fmt.Printf("  Guest delete: %v\n", st.Me.GuestDelete)
	fmt.Printf("  PIN:          %s\n", pin)
	return 0
}

func cmdDevices(args []string) int {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c := newCLIClient(*u)
	st, err := c.fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	events, err := c.fetchAudit()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	type devInfo struct {
		actor  string
		count  int
		last   time.Time
		action string
	}
	byActor := map[string]*devInfo{}
	for _, ev := range events {
		actor := strings.TrimSpace(ev.Actor)
		if actor == "" {
			continue
		}
		d, ok := byActor[actor]
		if !ok {
			d = &devInfo{actor: actor}
			byActor[actor] = d
		}
		d.count++
		if ev.Time.After(d.last) {
			d.last = ev.Time
			d.action = string(ev.Type)
		}
	}
	fmt.Printf("Share URL: %s\n\n", st.Me.URL)
	if len(byActor) == 0 {
		fmt.Println("No device activity recorded yet.")
		return 0
	}
	var list []*devInfo
	for _, d := range byActor {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].last.After(list[j].last) })
	fmt.Printf("%-24s %-8s %-14s %s\n", "DEVICE", "EVENTS", "LAST ACTION", "LAST SEEN")
	for _, d := range list {
		fmt.Printf("%-24s %-8d %-14s %s\n", d.actor, d.count, d.action, d.last.Format("15:04:05"))
	}
	return 0
}

func cmdQR(args []string) int {
	fs := flag.NewFlagSet("qr", flag.ContinueOnError)
	u := addURLFlag(fs)
	invert := fs.Bool("invert", false, "invert QR colors")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	st, err := newCLIClient(*u).fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	q, err := qrcode.New(st.Me.URL, qrcode.Medium)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println(q.ToSmallString(*invert))
	fmt.Println(st.Me.URL)
	return 0
}

func cmdOpen(args []string) int {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	u := addURLFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	st, err := newCLIClient(*u).fetchState()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	openBrowser(st.Me.URL)
	fmt.Println("Opened", st.Me.URL)
	return 0
}

func cmdSettings(args []string) int {
	fs := flag.NewFlagSet("settings", flag.ContinueOnError)
	u := addURLFlag(fs)
	gu := fs.String("guest-upload", "", "true or false")
	gd := fs.String("guest-delete", "", "true or false")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	body := map[string]bool{}
	if *gu != "" {
		v, err := strconv.ParseBool(*gu)
		if err != nil {
			fmt.Fprintln(os.Stderr, "invalid -guest-upload:", *gu)
			return 2
		}
		body["guestUpload"] = v
	}
	if *gd != "" {
		v, err := strconv.ParseBool(*gd)
		if err != nil {
			fmt.Fprintln(os.Stderr, "invalid -guest-delete:", *gd)
			return 2
		}
		body["guestDelete"] = v
	}
	if len(body) == 0 {
		return cmdStatus(args)
	}
	payload, _ := json.Marshal(body)
	resp, err := newCLIClient(*u).do(http.MethodPost, "/api/settings", bytes.NewReader(payload), "application/json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "settings failed (%d): %s\n", resp.StatusCode, strings.TrimSpace(string(b)))
		return 1
	}
	fmt.Println("Updated Shelf settings.")
	return 0
}

func printCLIHelp() {
	fmt.Print(`shelf — local-network pull & push file sharing CLI

Usage:
  shelf [command] [flags]

Server:
  start              Start the Shelf server & interactive TUI (default when no command is given)

Items & Transfers:
  ls                 List active items on Shelf (-json for JSON output)
  add <path...>      Upload files or folders (--ttl 1h, --burn, --bundle, - for stdin)
  note <text...>     Add a text note, link, or secret (--ttl 1h, --burn, --secret, - for stdin)
  wifi <ssid> [pw]   Add a scannable Wi-Fi QR card (--auth WPA|WEP|nopass, --ttl 1h)
  contact <name>     Add a contact vCard (--phone ..., --email ..., --ttl 1h)
  paste              Paste files, screenshot, or text from clipboard to Shelf (--ttl 1h, --burn)
  watch <file>       Watch a local file and auto-update it in place when rebuilt
  unwatch <id|name>  Stop watching a live file
  watch-dir <dir>    Auto-sync any file added or updated in a local folder
  unwatch-dir <id>   Stop watching a live folder
  pull <id|name>     Download a file/bundle (or reveal a note); --all downloads shelf.zip
  rm <id|name...>    Remove items from Shelf
  clear              Remove all items from Shelf

Status & Controls:
  status             Show share URL, storage usage, PIN, and guest permissions
  devices            List devices seen on Shelf and their recent activity
  qr                 Print a scannable ASCII QR code in the terminal
  open               Open the Shelf web UI in your default browser
  settings           Update guest permissions (-guest-upload=true/false, -guest-delete=true/false)

Examples:
  shelf start -pin auto -watch .\dist\Shelf.apk
  shelf add .\photo.jpg --ttl 1h --burn
  shelf note "https://example.com"
  shelf ls
  shelf pull app-debug.apk
  shelf devices
`)
}
