// Shelf CLI: a local-network portal for sharing files and text notes across devices.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"

	"shelf/auth"
	"shelf/hub"
	"shelf/netutil"
	"shelf/server"
	"shelf/store"
)

func main() {
	if len(os.Args) > 1 {
		arg := os.Args[1]
		switch arg {
		case "-h", "--help", "help":
			printCLIHelp()
			return
		case "start":
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		default:
			if !strings.HasPrefix(arg, "-") {
				os.Exit(runCLI(os.Args[1:]))
			}
		}
	}

	port := flag.Int("port", 7373, "port to listen on")
	dir := flag.String("dir", "./shelf-data", "where shelf data is stored")
	guest := flag.Bool("guest-upload", true, "let other devices add files/text (=false for pull-only)")
	gdel := flag.Bool("guest-delete", false, "let other devices remove single items")
	pinFlag := flag.String("pin", "", `require a PIN on other devices ("auto" generates one)`)
	invert := flag.Bool("qr-invert", false, "invert the terminal QR colors (try this if your phone can't scan it)")
	maxFileFlag := flag.String("max-file", "", `max single file upload size (e.g. "500MB", "2GB")`)
	maxStorageFlag := flag.String("max-storage", "", `max total storage budget (e.g. "5GB")`)
	evictOldest := flag.Bool("evict-oldest", true, "evict oldest items when -max-storage is full (false rejects uploads)")
	openOnStart := flag.Bool("open", true, "automatically open http://localhost:<port> in your browser on startup")
	plain := flag.Bool("plain", false, "use plain scrolling log output instead of the interactive TUI")
	useTLS := flag.Bool("tls", true, "serve HTTPS on LAN with auto-generated self-signed cert")
	certPath := flag.String("cert", "", "TLS certificate PEM (default: auto-generated self-signed)")
	keyPath := flag.String("key", "", "TLS private key PEM")
	watchFlag := flag.String("watch", "", "local file path to watch and auto-update in place on Shelf")
	watchDirFlag := flag.String("watch-dir", "", "local folder path to auto-sync new and updated files to Shelf")
	flag.Parse()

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
	if *watchFlag != "" {
		if _, err := st.WatchFile(*watchFlag, "Host (Live)"); err != nil {
			fmt.Println("cannot watch file:", err)
			os.Exit(1)
		}
	}
	if *watchDirFlag != "" {
		if _, err := st.WatchFolder(*watchDirFlag); err != nil {
			fmt.Println("cannot watch folder:", err)
			os.Exit(1)
		}
	}

	au := auth.NewManagerWithStore(*pinFlag, *guest, *gdel, filepath.Join(*dir, "sessions.json"))
	evHub := hub.New()
	lanIP := netutil.PrimaryIP()
	scheme := "http"
	var tlsCfg *tls.Config
	var certFP string
	if *useTLS {
		if (*certPath == "") != (*keyPath == "") {
			fmt.Println("error: -cert and -key must be provided together")
			os.Exit(1)
		}
		if *certPath != "" {
			tc, fp, err := netutil.LoadTLS(*certPath, *keyPath)
			if err != nil {
				fmt.Println("cannot load TLS certificate:", err)
				os.Exit(1)
			}
			tlsCfg, certFP, scheme = tc, fp, "https"
		} else if tc, fp, err := netutil.LoadOrCreateTLS(filepath.Join(*dir, "tls"), lanIP); err == nil {
			tlsCfg = tc
			certFP = fp
			scheme = "https"
		}
	}
	shareURL := fmt.Sprintf("%s://%s:%d", scheme, lanIP, *port)

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		fmt.Printf("\n  Cannot listen on port %d (%v).\n  Is Shelf already running? Try: go run ./cmd/shelf -port 9090\n\n", *port, err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := server.New(server.Config{
		ShareURL:    shareURL,
		TLSConfig:   tlsCfg,
		Fingerprint: certFP,
		Store:       st,
		Hub:         evHub,
		Auth:        au,
	})

	if *openOnStart {
		openBrowser(fmt.Sprintf("http://localhost:%d", *port))
	}

	isTTY := isatty.IsTerminal(os.Stdout.Fd()) || isatty.IsCygwinTerminal(os.Stdout.Fd())
	if *plain || !isTTY {
		ui := plainUI{noColor: os.Getenv("NO_COLOR") != ""}
		ui.banner(*port, *dir, shareURL, au.PIN(), au.GuestUpload(), au.GuestDelete(), *invert)

		sigCh := make(chan os.Signal, 2)
		signal.Notify(sigCh, os.Interrupt)
		go func() {
			<-sigCh
			fmt.Println("\n  " + ui.dim("Stopping Shelf… (press Ctrl+C again to force quit)"))
			cancel()
			<-sigCh
			os.Exit(1)
		}()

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

		if err := srv.Serve(ctx, ln); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("\n  " + ui.dim("Shelf stopped. Your items stay in "+*dir))
		return
	}

	srvErr := make(chan error, 1)
	go func() {
		srvErr <- srv.Serve(ctx, ln)
	}()

	m := newTUIModel(tuiConfig{
		port:     *port,
		dir:      *dir,
		shareURL: shareURL,
		invertQR: *invert,
		store:    st,
		auth:     au,
		hub:      evHub,
		cancel:   cancel,
	})
	defer evHub.UnsubscribeEvents(m.eventsCh)

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("TUI error:", err)
	}
	cancel()
	if err := <-srvErr; err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Println("  Shelf stopped. Your items stay in " + *dir)
}
