//go:build windows

package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

type appWindow struct {
	mu            sync.Mutex
	open          bool
	hwnd          uintptr
	view          webview2.WebView
	url           string
	dataDir       string
	notifyEnabled *atomic.Bool
	host          host
}

func newAppWindow(url, dataDir string, notifyEnabled *atomic.Bool, h host) *appWindow {
	return &appWindow{url: url, dataDir: dataDir, notifyEnabled: notifyEnabled, host: h}
}

// IsOpen reports whether the desktop window is currently open.
func (a *appWindow) IsOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.open
}

// Show opens the native WebView2 window, or focuses it if already open.
// When closed by the user, WebView2 is destroyed so background memory stays minimal.
func (a *appWindow) Show() {
	a.mu.Lock()
	if a.open {
		hwnd := a.hwnd
		a.mu.Unlock()
		focusWindow(hwnd)
		return
	}
	a.open = true
	a.mu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  filepath.Join(a.dataDir, "webview2"),
			WindowOptions: webview2.WindowOptions{
				Title:  "Shelf",
				Width:  1160,
				Height: 780,
				Center: true,
			},
		})
		if w == nil {
			a.mu.Lock()
			a.open = false
			a.mu.Unlock()
			openBrowser(a.url)
			return
		}

		hwnd := uintptr(w.Window())
		setDarkTitleBar(hwnd)
		setWindowIcon(hwnd, shelfIconICO())

		_ = w.Bind("shelfPickWatchFile", func() string {
			return a.host.PickFile()
		})
		_ = w.Bind("shelfPickWatchFolder", func() string {
			return a.host.PickFolder()
		})
		_ = w.Bind("shelfCopyFile", func(id, name string) string {
			src := filepath.Join(a.dataDir, "files", filepath.Base(id))
			if err := a.host.CopyFile(src, name); err != nil {
				return err.Error()
			}
			return ""
		})
		_ = w.Bind("shelfDragFiles", func(items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		}) string {
			if len(items) == 0 {
				return ""
			}
			go func() {
				dragDir := filepath.Join(os.TempDir(), "ShelfDrag", fmt.Sprintf("%d", time.Now().UnixNano()))
				if err := os.MkdirAll(dragDir, 0o755); err != nil {
					return
				}
				seen := make(map[string]int)
				uniqueName := func(raw string) string {
					base := filepath.Base(raw)
					if base == "." || base == "/" || base == "" {
						base = "file"
					}
					k := seen[base]
					seen[base] = k + 1
					if k == 0 {
						return base
					}
					ext := filepath.Ext(base)
					return fmt.Sprintf("%s (%d)%s", base[:len(base)-len(ext)], k, ext)
				}
				var paths []string
				var httpClient *http.Client
				for _, it := range items {
					name := it.Name
					if it.Kind == "bundle" {
						if name == "" {
							name = "bundle"
						}
						name += ".zip"
					}
					dst := filepath.Join(dragDir, uniqueName(name))
					if it.Kind == "bundle" {
						if httpClient == nil {
							httpClient = &http.Client{
								Transport: &http.Transport{
									TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
								},
							}
						}
						resp, err := httpClient.Get(a.url + "/dl/" + it.ID + "?dl=1")
						if err != nil || resp.StatusCode >= 300 {
							if resp != nil {
								resp.Body.Close()
							}
							continue
						}
						out, err := os.Create(dst)
						if err == nil {
							_, err = io.Copy(out, resp.Body)
							_ = out.Close()
						}
						_ = resp.Body.Close()
						if err == nil {
							paths = append(paths, dst)
						}
						continue
					}
					src := filepath.Join(a.dataDir, "files", filepath.Base(it.ID))
					if err := os.Link(src, dst); err == nil {
						paths = append(paths, dst)
						continue
					}
					in, err := os.Open(src)
					if err != nil {
						continue
					}
					out, err := os.Create(dst)
					if err != nil {
						_ = in.Close()
						continue
					}
					_, copyErr := io.Copy(out, in)
					_ = in.Close()
					_ = out.Close()
					if copyErr == nil {
						paths = append(paths, dst)
					}
				}
				if len(paths) == 0 {
					return
				}
				w.Dispatch(func() {
					_ = a.host.DragFiles(dragDir, paths)
				})
			}()
			return ""
		})
		_ = w.Bind("shelfPasteClipboard", func() string {
			if _, err := pasteClipboardToShelf(a.url, a.host); err != nil {
				return err.Error()
			}
			return ""
		})
		_ = w.Bind("shelfGetDesktopSettings", func() map[string]any {
			return map[string]any{
				"isDesktop":     true,
				"startup":       a.host.StartupEnabled(),
				"sendTo":        a.host.SendToEnabled(),
				"notifications": a.notifyEnabled.Load(),
				"dataDir":       a.dataDir,
			}
		})
		_ = w.Bind("shelfSetStartup", func(on bool) string {
			if err := a.host.SetStartup(on); err != nil {
				return err.Error()
			}
			return ""
		})
		_ = w.Bind("shelfSetSendTo", func(on bool) string {
			if err := a.host.SetSendTo(on); err != nil {
				return err.Error()
			}
			return ""
		})
		_ = w.Bind("shelfSetNotifications", func(on bool) {
			a.notifyEnabled.Store(on)
		})
		_ = w.Bind("shelfOpenDataDir", func() {
			_ = exec.Command("explorer.exe", a.dataDir).Start()
		})

		a.mu.Lock()
		a.view = w
		a.hwnd = hwnd
		a.mu.Unlock()

		w.Navigate(a.url + "/?app=1")
		w.Run()
		w.Destroy()

		a.mu.Lock()
		a.view = nil
		a.hwnd = 0
		a.open = false
		a.mu.Unlock()
	}()
}

// Close terminates the active WebView2 window if open.
func (a *appWindow) Close() {
	a.mu.Lock()
	v := a.view
	a.mu.Unlock()
	if v != nil {
		v.Terminate()
	}
}
