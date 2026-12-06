// Shelf Desktop: lightweight Windows system tray + native WebView2 portal app.
//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/rand"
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
	"golang.org/x/sys/windows"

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
	useTLS := flag.Bool("tls", true, "serve HTTPS on LAN with auto-generated self-signed cert")
	dumpIcon := flag.String("dump-icon", "", "write Shelf.ico to path and exit")
	flag.Parse()

	if *dumpIcon != "" {
		if err := os.WriteFile(*dumpIcon, shelfIconICO(), 0o644); err != nil {
			os.Exit(1)
		}
		return
	}

	localURL := fmt.Sprintf("http://127.0.0.1:%d", *port)

	mtx, ok := acquireSingleInstance()
	if !ok {
		if *sendMode && flag.NArg() > 0 {
			if err := sendPaths(localURL, flag.Args()); err != nil {
				showErrorBox("Shelf", "Could not send files to Shelf: "+err.Error())
			} else {
				showNotification("Sent to Shelf", fmt.Sprintf("Added %d item(s) to your shelf", flag.NArg()))
			}
			return
		}
		openBrowser(localURL)
		return
	}
	if mtx != 0 {
		defer windows.CloseHandle(mtx)
	}

	maxFile, _ := netutil.ParseBytes(*maxFileFlag)
	maxStorage, _ := netutil.ParseBytes(*maxStorageFlag)

	st, err := store.New(*dir)
	if err != nil {
		showErrorBox("Shelf", fmt.Sprintf("Cannot open data folder %q:\n%v", *dir, err))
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
	var notifyEnabled atomic.Bool
	notifyEnabled.Store(true)
	evHub := hub.New()
	lanIP := netutil.PrimaryIP()
	scheme := "http"
	var tlsCfg *tls.Config
	var certFP string
	if *useTLS {
		if tc, fp, err := netutil.LoadOrCreateTLS(filepath.Join(*dir, "tls"), lanIP); err == nil {
			tlsCfg = tc
			certFP = fp
			scheme = "https"
		}
	}
	shareURL := fmt.Sprintf("%s://%s:%d", scheme, lanIP, *port)

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		showErrorBox("Shelf", fmt.Sprintf("Port %d is already in use.\nClose the other Shelf instance or launch with -port <number>.", *port))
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
				showNotification("Sent to Shelf", fmt.Sprintf("Added %d item(s) to your shelf", flag.NArg()))
			}
		}()
	}

	win := newAppWindow(localURL, *dir, &notifyEnabled)

	onReady := func() {
		systray.SetIcon(shelfIconICO())
		systray.SetTitle("Shelf")
		systray.SetTooltip("Shelf · " + shareURL)

		mOpen := systray.AddMenuItem("Open Shelf", "Open the Shelf desktop window")
		mBrowser := systray.AddMenuItem("Open in Browser", "Open "+localURL+" in default browser")
		mCopy := systray.AddMenuItem("Copy Share URL", "Copy "+shareURL)
		mPaste := systray.AddMenuItem("Paste Clipboard to Shelf (Ctrl+Alt+V)", "Drop clipboard files, screenshot, or text onto Shelf")
		systray.AddSeparator()
		mPIN := systray.AddMenuItemCheckbox(pinMenuTitle(au.PIN()), "Require a PIN on other devices", au.PIN() != "")
		mGuestUp := systray.AddMenuItemCheckbox("Guests can upload", "Allow other devices to upload", au.GuestUpload())
		mGuestDel := systray.AddMenuItemCheckbox("Guests can delete", "Allow other devices to delete", au.GuestDelete())
		systray.AddSeparator()
		mSendTo := systray.AddMenuItemCheckbox("Send to Shelf (Explorer)", "Add Shelf to Windows Explorer's Send to menu", isSendToEnabled())
		mStartup := systray.AddMenuItemCheckbox("Start with Windows", "Launch Shelf in tray at login", isStartupEnabled())
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit", "Stop Shelf and exit")

		systray.SetOnClick(func(menu systray.IMenu) { win.Show() })
		systray.SetOnDClick(func(menu systray.IMenu) { win.Show() })
		systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })

		if !*minimized {
			win.Show()
		}

		// Sync tray menu state and pop native notifications on guest uploads when minimized.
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
						if notifyEnabled.Load() && !win.IsOpen() && ev.Actor != "Windows PC" {
							showNotification("New file on Shelf", fmt.Sprintf("%s uploaded %s (%s)", ev.Actor, ev.ItemName, netutil.HumanSize(ev.Size)))
						}
					case hub.EventNote:
						if notifyEnabled.Load() && !win.IsOpen() && ev.Actor != "Windows PC" {
							showNotification("New note on Shelf", fmt.Sprintf("%s added a note (%d chars)", ev.Actor, ev.Count))
						}
					}
				case <-ctx.Done():
					return
				}
			}
		}()

		mOpen.Click(func() { win.Show() })
		mBrowser.Click(func() { openBrowser(localURL) })
		mCopy.Click(func() { copyToClipboard(shareURL) })
		triggerPaste := func() {
			summary, err := pasteClipboardToShelf(localURL)
			if err != nil {
				showNotification("Shelf Clipboard", err.Error())
			} else {
				showNotification("Shelved from Clipboard", summary)
			}
		}
		mPaste.Click(triggerPaste)
		registerPasteHotKey(ctx, triggerPaste)
		mPIN.Click(func() {
			if au.PIN() == "" {
				pin := randomPIN()
				au.SetPIN(pin)
				mPIN.SetTitle(pinMenuTitle(pin))
				mPIN.Check()
				evHub.Emit(hub.Event{Type: hub.EventSettings, Message: "PIN enabled: " + pin})
				showNotification("Shelf PIN Enabled", "PIN for other devices: "+pin)
			} else {
				au.SetPIN("")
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
		mSendTo.Click(func() {
			next := !isSendToEnabled()
			if err := setSendToEnabled(next); err != nil {
				showErrorBox("Shelf", "Could not update Send to Shelf shortcut:\n"+err.Error())
				return
			}
			if next {
				mSendTo.Check()
				showNotification("Send to Shelf enabled", "Right-click any file or folder → Send to → Shelf")
			} else {
				mSendTo.Uncheck()
			}
		})
		mStartup.Click(func() {
			next := !isStartupEnabled()
			if setStartupEnabled(next) == nil {
				if next {
					mStartup.Check()
				} else {
					mStartup.Uncheck()
				}
			}
		})
		mQuit.Click(func() {
			win.Close()
			cancel()
			systray.Quit()
		})
	}

	onExit := func() {
		win.Close()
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
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%04d", (int(b[0])<<8|int(b[1]))%10000)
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

func pasteClipboardToShelf(baseURL string) (string, error) {
	clip, err := readWindowsClipboard()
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
