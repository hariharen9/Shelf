// Shelf CLI: a local-network portal for sharing files and text notes across devices.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"

	"shelf/auth"
	"shelf/hub"
	"shelf/netutil"
	"shelf/server"
	"shelf/store"
)

func main() {
	port := flag.Int("port", 8080, "port to listen on")
	dir := flag.String("dir", "./shelf-data", "where shelf data is stored")
	guest := flag.Bool("guest-upload", true, "let other devices add files/text (=false for pull-only)")
	gdel := flag.Bool("guest-delete", false, "let other devices remove single items")
	pinFlag := flag.String("pin", "", `require a PIN on other devices ("auto" generates one)`)
	invert := flag.Bool("qr-invert", false, "invert the terminal QR colors (try this if your phone can't scan it)")
	maxFileFlag := flag.String("max-file", "", `max single file upload size (e.g. "500MB", "2GB")`)
	maxStorageFlag := flag.String("max-storage", "", `max total storage budget (e.g. "5GB")`)
	evictOldest := flag.Bool("evict-oldest", true, "evict oldest items when -max-storage is full (false rejects uploads)")
	mdnsOn := flag.Bool("mdns", true, "advertise shelf.local via mDNS/ZeroConf")
	mdnsHost := flag.String("mdns-host", "shelf", "mDNS hostname (advertises <host>.local)")
	flag.Parse()

	ui := tui{noColor: os.Getenv("NO_COLOR") != ""}

	maxFile, err := netutil.ParseBytes(*maxFileFlag)
	if err != nil {
		fmt.Println("invalid -max-file:", err)
		os.Exit(1)
	}
	maxStorage, err := netutil.ParseBytes(*maxStorageFlag)
	if err != nil {
		fmt.Println("invalid -max-storage:", err)
		os.Exit(1)
	}

	st, err := store.New(*dir)
	if err != nil {
		fmt.Println("cannot create data folder:", err)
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

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		fmt.Printf("\n  Cannot listen on port %d (%v).\n  Is Shelf already running? Try: go run ./cmd/shelf -port 9090\n\n", *port, err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	mdnsURL := ""
	if *mdnsOn {
		if err := netutil.StartMDNS(ctx, netutil.MDNSConfig{
			Host: *mdnsHost,
			IP:   net.ParseIP(netutil.PrimaryIP()),
			Port: *port,
		}); err == nil {
			mdnsURL = fmt.Sprintf("http://%s.local:%d", *mdnsHost, *port)
		}
	}
	ui.banner(*port, *dir, shareURL, mdnsURL, au.PIN(), au.GuestUpload(), au.GuestDelete(), *invert)

	events := evHub.SubscribeEvents()
	go func() {
		defer evHub.UnsubscribeEvents(events)
		for {
			select {
			case ev := <-events:
				ui.logEvent(ev)
			case <-ctx.Done():
				return
			}
		}
	}()

	srv := server.New(server.Config{
		ShareURL: shareURL,
		Store:    st,
		Hub:      evHub,
		Auth:     au,
	})
	if err := srv.Serve(ctx, ln); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Println("\n  " + ui.dim("Shelf stopped. Your items stay in "+*dir))
}
