//go:build darwin || linux

package main

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

type browserHost struct {
	localURL string
	dataDir  string
	notify   *atomic.Bool
}

func newHost(dataDir, localURL string, notify *atomic.Bool) host {
	return &browserHost{localURL: localURL, dataDir: dataDir, notify: notify}
}

func (h *browserHost) Caps() capabilities {
	return capabilities{Clipboard: true, Startup: true}
}

func (h *browserHost) TrayIcon() []byte { return shelfIconPNG() }

func (h *browserHost) ShowWindow() { openURL(h.localURL) }

func (h *browserHost) OpenURL(u string) { openURL(u) }

func (h *browserHost) CloseWindow() {}

// WindowOpen reports true so desktop notifications stay quiet: the portal lives
// in an external browser tab, so "is the window open" cannot be observed.
func (h *browserHost) WindowOpen() bool { return true }

func (h *browserHost) PickFile() string { return "" }

func (h *browserHost) PickFolder() string { return "" }

func (h *browserHost) CopyFile(string, string) error { return errUnsupported }

func (h *browserHost) DragFiles(string, []string) error { return errUnsupported }

func (h *browserHost) CopyText(text string) { copyText(text) }

func (h *browserHost) ReadClipboard() (clipboardPayload, error) { return readClipboard() }

func (h *browserHost) RegisterPasteHotkey(context.Context, func()) {}

func (h *browserHost) StartupLabel() string { return "Launch at login" }

func (h *browserHost) SendToEnabled() bool { return false }

func (h *browserHost) SetSendTo(bool) error { return errUnsupported }

func (h *browserHost) Notify(title, body string) { notify(title, body) }

func (h *browserHost) ErrorBox(title, msg string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, msg)
}

func (h *browserHost) DumpIcon(path string) error {
	return os.WriteFile(path, shelfIconPNG(), 0o644)
}

func acquireInstance(dataDir string) (release func(), first bool) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, true
	}
	f, err := os.OpenFile(filepath.Join(dataDir, ".shelf.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, true
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		_ = f.Close()
	}, true
}

func openURL(u string) {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	_ = exec.Command(name, u).Start()
}

func copyText(text string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("pbcopy")
	} else if _, err := exec.LookPath("wl-copy"); err == nil {
		cmd = exec.Command("wl-copy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = strings.NewReader(text)
	_ = cmd.Run()
}

func readClipboard() (clipboardPayload, error) {
	if out, err := clipRead("text/uri-list"); err == nil {
		if paths := parseURIList(out); len(paths) > 0 {
			return clipboardPayload{Kind: "file", Paths: paths}, nil
		}
	}
	out, err := clipRead("text/plain")
	if err != nil {
		return clipboardPayload{}, err
	}
	if strings.TrimSpace(out) == "" {
		return clipboardPayload{Kind: "empty"}, nil
	}
	return clipboardPayload{Kind: "text", Text: out}, nil
}

func clipRead(mime string) (string, error) {
	if runtime.GOOS == "darwin" {
		if mime != "text/plain" {
			return "", errUnsupported
		}
		out, err := exec.Command("pbpaste").Output()
		return string(out), err
	}
	if _, err := exec.LookPath("wl-paste"); err == nil {
		out, err := exec.Command("wl-paste", "--no-newline", "--type", mime).Output()
		return string(out), err
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		out, err := exec.Command("xclip", "-o", "-selection", "clipboard", "-t", mime).Output()
		return string(out), err
	}
	return "", fmt.Errorf("no clipboard tool found (install wl-clipboard or xclip)")
}

func parseURIList(raw string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "file://") {
			if u, err := url.Parse(line); err == nil && u.Path != "" {
				out = append(out, u.Path)
			}
			continue
		}
		if filepath.IsAbs(line) {
			out = append(out, line)
		}
	}
	return out
}

func notify(title, body string) {
	if runtime.GOOS == "darwin" {
		script := fmt.Sprintf("display notification %s with title %s", appleString(body), appleString(title))
		_ = exec.Command("osascript", "-e", script).Run()
		return
	}
	if _, err := exec.LookPath("notify-send"); err == nil {
		_ = exec.Command("notify-send", title, body).Run()
	}
}

func appleString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

func startupFilePath() string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "LaunchAgents", "net.shelf.app.plist")
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		cfg = filepath.Join(home, ".config")
	}
	return filepath.Join(cfg, "autostart", "shelf.desktop")
}

func (h *browserHost) StartupEnabled() bool {
	_, err := os.Stat(startupFilePath())
	return err == nil
}

func (h *browserHost) SetStartup(on bool) error {
	path := startupFilePath()
	if !on {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>net.shelf.app</string>
<key>ProgramArguments</key><array><string>` + exe + `</string><string>-minimized</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`
		return os.WriteFile(path, []byte(plist), 0o644)
	}
	entry := "[Desktop Entry]\nType=Application\nName=Shelf\nExec=\"" + exe + "\" -minimized\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(path, []byte(entry), 0o644)
}
