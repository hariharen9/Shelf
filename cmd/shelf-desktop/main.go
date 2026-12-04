// Shelf Desktop: lightweight Windows system tray + native WebView2 portal app.
//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"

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
	flag.Parse()

	mtx, ok := acquireSingleInstance()
	if !ok {
		// Another instance is already running; open its local UI in browser and exit.
		openBrowser(fmt.Sprintf("http://127.0.0.1:%d", *port))
		return
	}
	if mtx != 0 {
		defer windows.CloseHandle(mtx)
	}

	maxFile, _ := netutil.ParseBytes(*maxFileFlag)
	maxStorage, _ := netutil.ParseBytes(*maxStorageFlag)

	st, err := store.New(*dir)
	if err != nil {
		os.Exit(1)
	}
	st.SetLimits(store.Limits{
		MaxFileSize: maxFile,
		MaxStorage:  maxStorage,
		EvictOldest: *evictOldest,
	})

	au := auth.NewManagerWithStore(*pinFlag, *guest, *gdel, filepath.Join(*dir, "sessions.json"))
	evHub := hub.New()
	shareURL := fmt.Sprintf("http://%s:%d", netutil.PrimaryIP(), *port)
	localURL := fmt.Sprintf("http://127.0.0.1:%d", *port)

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	srv := server.New(server.Config{
		ShareURL: shareURL,
		Store:    st,
		Hub:      evHub,
		Auth:     au,
	})
	go func() {
		_ = srv.Serve(ctx, ln)
	}()

	win := newAppWindow(localURL, *dir)

	onReady := func() {
		systray.SetIcon(shelfIconICO())
		systray.SetTitle("Shelf")
		systray.SetTooltip("Shelf · " + shareURL)

		mOpen := systray.AddMenuItem("Open Shelf", "Open the Shelf desktop window")
		mBrowser := systray.AddMenuItem("Open in Browser", "Open "+localURL+" in default browser")
		mCopy := systray.AddMenuItem("Copy Share URL", "Copy "+shareURL)
		systray.AddSeparator()
		mGuestUp := systray.AddMenuItemCheckbox("Guests can upload", "Allow other devices to upload", au.GuestUpload())
		mGuestDel := systray.AddMenuItemCheckbox("Guests can delete", "Allow other devices to delete", au.GuestDelete())
		mStartup := systray.AddMenuItemCheckbox("Start with Windows", "Launch Shelf in tray at login", isStartupEnabled())
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit", "Stop Shelf and exit")

		systray.SetOnClick(func(menu systray.IMenu) { win.Show() })
		systray.SetOnDClick(func(menu systray.IMenu) { win.Show() })
		systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })

		if !*minimized {
			win.Show()
		}

		// Sync tray menu state when settings change from the Web UI.
		events := evHub.SubscribeEvents()
		go func() {
			defer evHub.UnsubscribeEvents(events)
			for {
				select {
				case ev := <-events:
					if ev.Type == hub.EventSettings {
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
					}
				case <-ctx.Done():
					return
				}
			}
		}()

		mOpen.Click(func() { win.Show() })
		mBrowser.Click(func() { openBrowser(localURL) })
		mCopy.Click(func() { copyToClipboard(shareURL) })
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

func defaultDataDir() string {
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "Shelf")
	}
	return "./shelf-data"
}
