//go:build windows

package main

import (
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	dwmapi                  = windows.NewLazySystemDLL("dwmapi.dll")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procDwmSetWindowAttr    = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	swRestore                 = 9
	dwmwaUseImmersiveDarkMode = 20
	startupRegPath            = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupRegName            = "Shelf"
)

// acquireSingleInstance acquires a named Windows mutex so only one Shelf desktop instance runs.
func acquireSingleInstance() (windows.Handle, bool) {
	name, _ := windows.UTF16PtrFromString(`Local\ShelfDesktopMutex`)
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if err == windows.ERROR_ALREADY_EXISTS {
			if h != 0 {
				_ = windows.CloseHandle(h)
			}
			return 0, false
		}
		return 0, true
	}
	return h, true
}

func focusWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(hwnd, swRestore)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
}

func setDarkTitleBar(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	val := int32(1)
	_, _, _ = procDwmSetWindowAttr.Call(
		hwnd,
		dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&val)),
		unsafe.Sizeof(val),
	)
}

func copyToClipboard(text string) {
	_ = exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", "Set-Clipboard -Value $args[0]", text).Start()
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func isStartupEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, startupRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(startupRegName)
	return err == nil
}

func setStartupEnabled(enable bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, startupRegPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		err := k.DeleteValue(startupRegName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(startupRegName, `"`+exe+`" -minimized`)
}
