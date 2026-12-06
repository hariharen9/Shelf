//go:build windows

package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func readSystemClipboard() (string, []string, func(), error) {
	stageDir := filepath.Join(os.TempDir(), "ShelfCopy")
	_ = os.MkdirAll(stageDir, 0o755)
	imgPath := filepath.Join(stageDir, "screenshot-"+time.Now().Format("20060102-150405")+".png")

	script := `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
if ([System.Windows.Forms.Clipboard]::ContainsFileDropList()) {
  Write-Output "FILE"
  foreach ($f in [System.Windows.Forms.Clipboard]::GetFileDropList()) { Write-Output $f }
} elseif ([System.Windows.Forms.Clipboard]::ContainsImage()) {
  $img = [System.Windows.Forms.Clipboard]::GetImage()
  $img.Save($env:SHELF_IMG, [System.Drawing.Imaging.ImageFormat]::Png)
  Write-Output "IMAGE"
  Write-Output $env:SHELF_IMG
} elseif ([System.Windows.Forms.Clipboard]::ContainsText()) {
  $t = [System.Windows.Forms.Clipboard]::GetText()
  $b = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($t))
  Write-Output "TEXT"
  Write-Output $b
} else {
  Write-Output "EMPTY"
}
`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", script)
	cmd.Env = append(os.Environ(), "SHELF_IMG="+imgPath)
	out, err := cmd.Output()
	if err != nil {
		return "", nil, nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return "empty", nil, nil, nil
	}
	switch strings.TrimSpace(lines[0]) {
	case "FILE":
		var paths []string
		for _, l := range lines[1:] {
			if p := strings.TrimSpace(l); p != "" {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			return "empty", nil, nil, nil
		}
		return "file", paths, nil, nil
	case "IMAGE":
		if len(lines) < 2 {
			return "empty", nil, nil, nil
		}
		p := strings.TrimSpace(lines[1])
		return "file", []string{p}, func() { _ = os.Remove(p) }, nil
	case "TEXT":
		if len(lines) < 2 {
			return "empty", nil, nil, nil
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[1]))
		if err != nil {
			return "", nil, nil, err
		}
		return "text", []string{string(raw)}, nil, nil
	default:
		return "empty", nil, nil, nil
	}
}
