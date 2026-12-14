package main

import (
	"context"
	"errors"
)

var errUnsupported = errors.New("not supported on this platform")

type clipboardPayload struct {
	Kind  string // "file" | "image" | "text" | "empty"
	Paths []string
	Text  string
}

type capabilities struct {
	NativeWindow bool
	Pickers      bool
	Clipboard    bool
	SendTo       bool
	Startup      bool
}

type host interface {
	Caps() capabilities
	TrayIcon() []byte
	ShowWindow()
	OpenURL(url string)
	CloseWindow()
	WindowOpen() bool
	PickFile() string
	PickFolder() string
	CopyFile(srcPath, displayName string) error
	DragFiles(dirPath string, filePaths []string) error
	CopyText(text string)
	ReadClipboard() (clipboardPayload, error)
	RegisterPasteHotkey(ctx context.Context, fn func())
	StartupLabel() string
	StartupEnabled() bool
	SetStartup(bool) error
	SendToEnabled() bool
	SetSendTo(bool) error
	Notify(title, body string)
	ErrorBox(title, msg string)
	DumpIcon(path string) error
}
