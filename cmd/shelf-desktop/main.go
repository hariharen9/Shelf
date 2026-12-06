// Shelf Desktop: system tray host for the Shelf server. Windows adds a native
// WebView2 window; macOS and Linux open the portal in the default browser.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/energye/systray"

	"shelf/auth"
	"shelf/hub"
	"shelf/netutil"
	"shelf/server"
	"shelf/store"
)

func main() {
	port := flag.Int("port", 7373, "port to listen on")
	dir := flag.String("dir", defaultDataDir(), "where shelf data is stored")
	guest := flag.Bool("guest-upload", true, "let other devices add files/text")
	gdel := flag.Bool("guest-delete", false, "let other devices remove single items")
	pinFlag := flag.String("pin", "", `require a PIN on other devices ("auto" generates one)`)
	maxFileFlag := flag.String("max-file", "", `max single file upload size (e.g. "500MB", "2GB")`)
	maxStorageFlag := flag.String("max-storage", "", `max total storage budget (e.g. "5GB")`)
	evictOldest := flag.Bool("evict-oldest", true, "evict oldest items when -max-storage is full")
	minimized := flag.Bool("minimized", false, "start silently in the system tray")
	sendMode := flag.Bool("send", false, "upload the given files/folders to Shelf")
	useTLS := flag.Bool("tls", true, "serve HTTPS on LAN")
	certPath := flag.String("cert", "", "TLS certificate PEM (default: auto-generated self-signed)")
	keyPath := flag.String("key", "", "TLS private key PEM")
	dumpIcon := flag.String("dump-icon", "", "write the tray icon to path and exit")
	flag.Parse()

	var notifyEnabled atomic.Bool
	notifyEnabled.Store(true)

	h := newHost(*dir, fmt.Sprintf("http://127.0.0.1:%d", *port), &notifyEnabled)

	if *dumpIcon != "" {
		if err := h.DumpIcon(*dumpIcon); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	localURL := fmt.Sprintf("http://127.0.0.1:%d", *port)

	release, first := acquireInstance(*dir)
	if !first {
		if *sendMode && flag.NArg() > 0 {
			if err := sendPaths(localURL, flag.Args()); err != nil {
				h.ErrorBox("Shelf", "Could not send files to Shelf: "+err.Error())
			} else {
				h.Notify("Sent to Shelf", fmt.Sprintf("Added %d item(s) to your shelf", flag.NArg()))
			}
			return
		}
		h.ShowWindow()
		return
	}
	if release != nil {
		defer release()
	}

	maxFile, _ := netutil.ParseBytes(*maxFileFlag)
	maxStorage, _ := netutil.ParseBytes(*maxStorageFlag)

	st, err := store.New(*dir)
	if err != nil {
		h.ErrorBox("Shelf", fmt.Sprintf("Cannot open data folder %q:\n%v", *dir, err))
		os.Exit(1)
	}
	st.SetLimits(store.Limits{
		MaxFileSize: maxFile,
		MaxStorage:  maxStorage,
		EvictOldest: *evictOldest,
	})

	au := auth.NewManagerWithStore(*pinFlag, *guest, *gdel, filepath.Join(*dir, "sessions.json"))
	if ps, ok := st.LoadSettings(); ok {
		lim := st.Limits()
		if *maxFileFlag == "" && ps.MaxFileSize != nil {
			lim.MaxFileSize = *ps.MaxFileSize
		}
		if *maxStorageFlag == "" && ps.MaxStorage != nil {
			lim.MaxStorage = *ps.MaxStorage
		}
		if ps.EvictOldest != nil {
			lim.EvictOldest = *ps.EvictOldest
		}
		st.SetLimits(lim)
		if ps.GuestUpload != nil {
			au.SetGuestUpload(*ps.GuestUpload)
		}
		if ps.GuestDelete != nil {
			au.SetGuestDelete(*ps.GuestDelete)
		}
		if *pinFlag == "" && ps.PIN != nil {
			au.SetPIN(*ps.PIN)
		}
	}
	evHub := hub.New()
	lanIP := netutil.PrimaryIP()
	scheme := "http"
	var tlsCfg *tls.Config
	var certFP string
	if *useTLS {
		if (*certPath == "") != (*keyPath == "") {
			h.ErrorBox("Shelf", "-cert and -key must be provided together")
			os.Exit(1)
		}
		if *certPath != "" {
			if tc, fp, err := netutil.LoadTLS(*certPath, *keyPath); err == nil {
				tlsCfg, certFP, scheme = tc, fp, "https"
			} else {
				h.ErrorBox("Shelf", "Cannot load the provided TLS certificate:\n"+err.Error())
				os.Exit(1)
			}
		} else if tc, fp, err := netutil.LoadOrCreateTLS(filepath.Join(*dir, "tls"), lanIP); err == nil {
			tlsCfg, certFP, scheme = tc, fp, "https"
		}
	}
	shareURL := fmt.Sprintf("%s://%s:%d", scheme, lanIP, *port)

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		h.ErrorBox("Shelf", fmt.Sprintf("Port %d is already in use.\nClose the other Shelf instance or launch with -port <number>.", *port))
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	srv := server.New(server.Config{
		ShareURL:    shareURL,
		TLSConfig:   tlsCfg,
		Fingerprint: certFP,
		Store:       st,
		Hub:         evHub,
		Auth:        au,
	})
	go func() {
		_ = srv.Serve(ctx, ln)
	}()

	if *sendMode && flag.NArg() > 0 {
		go func() {
			if err := sendPaths(localURL, flag.Args()); err == nil {
				h.Notify("Sent to Shelf", fmt.Sprintf("Added %d item(s) to your shelf", flag.NArg()))
			}
		}()
	}

	caps := h.Caps()

	onReady := func() {
		systray.SetIcon(h.TrayIcon())
		systray.SetTitle("Shelf")
		systray.SetTooltip("Shelf · " + shareURL)

		mOpen := systray.AddMenuItem("Open Shelf", "Open the Shelf portal")
		mBrowser := systray.AddMenuItem("Open in Browser", "Open "+localURL+" in your default browser")
		mCopy := systray.AddMenuItem("Copy Share URL", "Copy "+shareURL)
		var mPaste *systray.MenuItem
		if caps.Clipboard {
			mPaste = systray.AddMenuItem("Paste Clipboard to Shelf", "Drop clipboard files, screenshot, or text onto Shelf")
		}
		systray.AddSeparator()
		mPIN := systray.AddMenuItemCheckbox(pinMenuTitle(au.PIN()), "Require a PIN on other devices", au.PIN() != "")
		mGuestUp := systray.AddMenuItemCheckbox("Guests can upload", "Allow other devices to upload", au.GuestUpload())
		mGuestDel := systray.AddMenuItemCheckbox("Guests can delete", "Allow other devices to delete", au.GuestDelete())
		systray.AddSeparator()

		var mSendTo *systray.MenuItem
		if caps.SendTo {
			mSendTo = systray.AddMenuItemCheckbox("Send to Shelf (Explorer)", "Add Shelf to Windows Explorer's Send to menu", h.SendToEnabled())
		}
		var mStartup *systray.MenuItem
		if caps.Startup {
			mStartup = systray.AddMenuItemCheckbox(h.StartupLabel(), "Launch Shelf at login", h.StartupEnabled())
		}
		if mSendTo != nil || mStartup != nil {
			systray.AddSeparator()
		}
		mQuit := systray.AddMenuItem("Quit", "Stop Shelf and exit")

		systray.SetOnClick(func(menu systray.IMenu) { h.ShowWindow() })
		systray.SetOnDClick(func(menu systray.IMenu) { h.ShowWindow() })
		systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })

		if !*minimized {
			h.ShowWindow()
		}

		events := evHub.SubscribeEvents()
		go func() {
			defer evHub.UnsubscribeEvents(events)
			for {
				select {
				case ev := <-events:
					switch ev.Type {
					case hub.EventSettings:
						mPIN.SetTitle(pinMenuTitle(au.PIN()))
						if au.PIN() != "" {
							mPIN.Check()
						} else {
							mPIN.Uncheck()
						}
						if au.GuestUpload() {
							mGuestUp.Check()
						} else {
							mGuestUp.Uncheck()
						}
						if au.GuestDelete() {
							mGuestDel.Check()
						} else {
							mGuestDel.Uncheck()
						}
					case hub.EventUpload:
						if notifyEnabled.Load() && !h.WindowOpen() && ev.Actor != "Windows PC" {
							h.Notify("New file on Shelf", fmt.Sprintf("%s uploaded %s (%s)", ev.Actor, ev.ItemName, netutil.HumanSize(ev.Size)))
						}
					case hub.EventNote:
						if notifyEnabled.Load() && !h.WindowOpen() && ev.Actor != "Windows PC" {
							h.Notify("New note on Shelf", fmt.Sprintf("%s added a note (%d chars)", ev.Actor, ev.Count))
						}
					}
				case <-ctx.Done():
					return
				}
			}
		}()

		mOpen.Click(func() { h.ShowWindow() })
		mBrowser.Click(func() { h.OpenURL(localURL) })
		mCopy.Click(func() { h.CopyText(shareURL) })
		if mPaste != nil {
			triggerPaste := func() {
				summary, err := pasteClipboardToShelf(localURL, h)
				if err != nil {
					h.Notify("Shelf Clipboard", err.Error())
				} else {
					h.Notify("Shelved from Clipboard", summary)
				}
			}
			mPaste.Click(triggerPaste)
			h.RegisterPasteHotkey(ctx, triggerPaste)
		}
		mPIN.Click(func() {
			if au.PIN() == "" {
				pin := randomPIN()
				au.SetPIN(pin)
				au.RevokeSessions()
				mPIN.SetTitle(pinMenuTitle(pin))
				mPIN.Check()
				evHub.Emit(hub.Event{Type: hub.EventSettings, Message: "PIN enabled: " + pin})
				h.Notify("Shelf PIN Enabled", "PIN for other devices: "+pin)
			} else {
				au.SetPIN("")
				au.RevokeSessions()
				mPIN.SetTitle(pinMenuTitle(""))
				mPIN.Uncheck()
				evHub.Emit(hub.Event{Type: hub.EventSettings, Message: "PIN disabled"})
			}
		})
		mGuestUp.Click(func() {
			next := !au.GuestUpload()
			au.SetGuestUpload(next)
			if next {
				mGuestUp.Check()
			} else {
				mGuestUp.Uncheck()
			}
			evHub.Emit(hub.Event{Type: hub.EventSettings, Message: fmt.Sprintf("guests can add: %v", next)})
		})
		mGuestDel.Click(func() {
			next := !au.GuestDelete()
			au.SetGuestDelete(next)
			if next {
				mGuestDel.Check()
			} else {
				mGuestDel.Uncheck()
			}
			evHub.Emit(hub.Event{Type: hub.EventSettings, Message: fmt.Sprintf("guests can remove: %v", next)})
		})
		if mSendTo != nil {
			mSendTo.Click(func() {
				next := !h.SendToEnabled()
				if err := h.SetSendTo(next); err != nil {
					h.ErrorBox("Shelf", "Could not update Send to Shelf shortcut:\n"+err.Error())
					return
				}
				if next {
					mSendTo.Check()
					h.Notify("Send to Shelf enabled", "Right-click any file or folder → Send to → Shelf")
				} else {
					mSendTo.Uncheck()
				}
			})
		}
		if mStartup != nil {
			mStartup.Click(func() {
				next := !h.StartupEnabled()
				if h.SetStartup(next) == nil {
					if next {
						mStartup.Check()
					} else {
						mStartup.Uncheck()
					}
				}
			})
		}
		mQuit.Click(func() {
			h.CloseWindow()
			cancel()
			systray.Quit()
		})
	}

	onExit := func() {
		h.CloseWindow()
		cancel()
	}

	systray.Run(onReady, onExit)
}

func pinMenuTitle(pin string) string {
	if pin == "" {
		return "Require PIN"
	}
	return "Require PIN (" + pin + ")"
}

func randomPIN() string {
	return auth.RandomPIN()
}

func defaultDataDir() string {
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "Shelf")
	}
	return "./shelf-data"
}

// sendPaths uploads files or folders to a running Shelf instance on baseURL.
func sendPaths(baseURL string, paths []string) error {
	sent := 0
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := uploadFolder(baseURL, p); err != nil {
				return err
			}
		} else {
			if err := uploadSingleFile(baseURL, p); err != nil {
				return err
			}
		}
		sent++
	}
	if sent == 0 {
		return fmt.Errorf("no files selected")
	}
	return nil
}

func uploadSingleFile(baseURL, path string) error {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer pw.Close()
		defer mw.Close()
		f, err := os.Open(path)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		defer f.Close()
		part, err := mw.CreateFormFile("file", filepath.Base(path))
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, f); err != nil {
			_ = pw.CloseWithError(err)
		}
	}()
	resp, err := http.Post(baseURL+"/api/upload", mw.FormDataContentType(), pr)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("upload failed (%s)", resp.Status)
	}
	return nil
}

func uploadFolder(baseURL, root string) error {
	folderName := filepath.Base(root)
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer pw.Close()
		defer mw.Close()
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			_ = mw.WriteField("path", folderName+"/"+filepath.ToSlash(rel))
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			part, err := mw.CreateFormFile("file", filepath.Base(path))
			if err == nil {
				_, err = io.Copy(part, f)
			}
			_ = f.Close()
			return err
		})
		if err != nil {
			_ = pw.CloseWithError(err)
		}
	}()
	u := baseURL + "/api/upload?bundle=1&name=" + url.QueryEscape(folderName)
	resp, err := http.Post(u, mw.FormDataContentType(), pr)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("bundle upload failed (%s)", resp.Status)
	}
	return nil
}

func pasteClipboardToShelf(baseURL string, h host) (string, error) {
	clip, err := h.ReadClipboard()
	if err != nil {
		return "", err
	}
	switch clip.Kind {
	case "file":
		if err := sendPaths(baseURL, clip.Paths); err != nil {
			return "", err
		}
		return fmt.Sprintf("Added %d file(s) from clipboard", len(clip.Paths)), nil
	case "image":
		defer func() {
			for _, p := range clip.Paths {
				_ = os.Remove(p)
			}
		}()
		if err := sendPaths(baseURL, clip.Paths); err != nil {
			return "", err
		}
		return "Added screenshot from clipboard", nil
	case "text":
		if strings.TrimSpace(clip.Text) == "" {
			return "", fmt.Errorf("clipboard is empty")
		}
		body, _ := json.Marshal(map[string]any{"text": clip.Text})
		resp, err := http.Post(baseURL+"/api/note", "application/json", bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			return "", fmt.Errorf("note upload failed (%s)", resp.Status)
		}
		return fmt.Sprintf("Added note (%d chars)", len([]rune(clip.Text))), nil
	default:
		return "", fmt.Errorf("clipboard is empty")
	}
}
