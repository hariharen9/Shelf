//go:build windows

package main

import (
	"context"
	"os"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

type winHost struct {
	win    *appWindow
	notify *atomic.Bool
}

func newHost(dataDir, localURL string, notify *atomic.Bool) host {
	h := &winHost{notify: notify}
	h.win = newAppWindow(localURL, dataDir, notify, h)
	return h
}

func (h *winHost) Caps() capabilities {
	return capabilities{NativeWindow: true, Pickers: true, Clipboard: true, SendTo: true, Startup: true}
}

func (h *winHost) TrayIcon() []byte { return shelfIconICO() }

func (h *winHost) ShowWindow() { h.win.Show() }

func (h *winHost) OpenURL(url string) { openBrowser(url) }

func (h *winHost) CloseWindow() { h.win.Close() }

func (h *winHost) WindowOpen() bool { return h.win.IsOpen() }

func (h *winHost) PickFile() string { return pickWatchFileDialog(0) }

func (h *winHost) PickFolder() string { return pickWatchFolderDialog(0) }

func (h *winHost) CopyFile(srcPath, displayName string) error {
	return copyFileToClipboard(srcPath, displayName)
}

func (h *winHost) DragFiles(dirPath string, filePaths []string) error {
	return dragFilesOut(dirPath, filePaths)
}

func (h *winHost) CopyText(text string) { copyToClipboard(text) }

func (h *winHost) ReadClipboard() (clipboardPayload, error) { return readWindowsClipboard() }

func (h *winHost) RegisterPasteHotkey(ctx context.Context, fn func()) {
	registerPasteHotKey(ctx, fn)
}

func (h *winHost) StartupLabel() string { return "Start with Windows" }

func (h *winHost) StartupEnabled() bool { return isStartupEnabled() }

func (h *winHost) SetStartup(v bool) error { return setStartupEnabled(v) }

func (h *winHost) SendToEnabled() bool { return isSendToEnabled() }

func (h *winHost) SetSendTo(v bool) error { return setSendToEnabled(v) }

func (h *winHost) Notify(title, body string) { showNotification(title, body) }

func (h *winHost) ErrorBox(title, msg string) { showErrorBox(title, msg) }

func (h *winHost) DumpIcon(path string) error {
	return os.WriteFile(path, shelfIconICO(), 0o644)
}

func acquireInstance(string) (release func(), first bool) {
	mtx, ok := acquireSingleInstance()
	if !ok {
		return nil, false
	}
	if mtx == 0 {
		return nil, true
	}
	return func() { _ = windows.CloseHandle(mtx) }, true
}
