package main

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"shelf/hub"
	"shelf/netutil"
)

type tui struct {
	noColor bool
}

func (t tui) c(code, s string) string {
	if t.noColor {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (t tui) dim(s string) string { return t.c("2", s) }

func (t tui) onOff(b bool) string {
	if b {
		return t.c("32", "on")
	}
	return t.c("31", "off")
}

func (t tui) logf(at time.Time, icon, code, format string, a ...any) {
	fmt.Printf("  %s  %s  %s\n", t.dim(at.Format("15:04:05")), t.c(code, icon), fmt.Sprintf(format, a...))
}

func (t tui) banner(port int, dir, shareURL, mdnsURL, pin string, guestUpload, guestDelete, invertQR bool) {
	fmt.Println()
	fmt.Println("  " + t.c("1;36", "Shelf") + t.dim("  ·  local-network portal"))
	fmt.Println("  " + t.dim(strings.Repeat("─", 46)))
	fmt.Println()
	fmt.Printf("  %s  %s\n", t.c("1", "Phone / other devices"), t.c("4;36", shareURL))
	if mdnsURL != "" {
		fmt.Printf("  %s  %s\n", t.dim("mDNS / ZeroConf      "), t.c("36", mdnsURL))
	}
	fmt.Printf("  %s  %s\n", t.c("1", "This PC              "), t.c("36", fmt.Sprintf("http://localhost:%d", port)))
	if ips := netutil.AllIPs(); len(ips) > 1 {
		fmt.Printf("  %s  %s\n", t.dim("Other addresses      "), t.dim(strings.Join(ips, ", ")))
	}
	fmt.Printf("  %s  %s\n", t.dim("Data folder          "), t.dim(dir))
	fmt.Printf("  %s  add %s · remove %s", t.dim("Guests              "), t.onOff(guestUpload), t.onOff(guestDelete))
	if pin != "" {
		fmt.Printf(" · PIN %s", t.c("1;33", pin))
	}
	fmt.Println()
	if q, err := qrcode.New(shareURL, qrcode.Medium); err == nil {
		fmt.Println()
		for _, line := range strings.Split(strings.TrimRight(q.ToSmallString(invertQR), "\n"), "\n") {
			fmt.Println("    " + line)
		}
		fmt.Println("    " + t.dim("Scan with your phone camera"))
	}
	if runtime.GOOS == "windows" {
		fmt.Println()
		fmt.Println("  " + t.dim("Phone can't connect? Allow Shelf through Windows Firewall (Private networks)."))
	}
	fmt.Println()
	fmt.Println("  " + t.dim("── activity "+strings.Repeat("─", 35)))
}

func (t tui) logEvent(ev hub.Event) {
	switch ev.Type {
	case hub.EventUpload:
		t.logf(ev.Time, "↑", "32", "%s %s %s", ev.ItemName, t.dim(netutil.HumanSize(ev.Size)), t.dim("from "+ev.Actor))
	case hub.EventNote:
		t.logf(ev.Time, "✎", "35", "note %s %s", t.dim(fmt.Sprintf("(%d chars)", ev.Count)), t.dim("from "+ev.Actor))
	case hub.EventDownload:
		t.logf(ev.Time, "↓", "36", "%s %s", ev.ItemName, t.dim("to "+ev.Actor))
	case hub.EventZip:
		t.logf(ev.Time, "↓", "36", "everything as zip %s %s", t.dim(fmt.Sprintf("(%d files)", ev.Count)), t.dim("to "+ev.Actor))
	case hub.EventDelete:
		t.logf(ev.Time, "✕", "31", "removed %s", ev.ItemName)
	case hub.EventBurn:
		t.logf(ev.Time, "🔥", "33", "burned after pull: %s", ev.ItemName)
	case hub.EventClear:
		t.logf(ev.Time, "✕", "33", "shelf cleared %s", t.dim(fmt.Sprintf("(%d items)", ev.Count)))
	case hub.EventExpire:
		t.logf(ev.Time, "⏳", "33", "expired %s", ev.ItemName)
	case hub.EventSettings:
		t.logf(ev.Time, "⚙", "33", "%s", ev.Message)
	case hub.EventClipboard:
		t.logf(ev.Time, "📋", "36", "clipboard %s %s", t.dim(fmt.Sprintf("(%d chars)", len([]rune(ev.Message)))), t.dim("from "+ev.Actor))
	}
}
