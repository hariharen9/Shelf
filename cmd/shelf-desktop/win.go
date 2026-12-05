//go:build windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                     = windows.NewLazySystemDLL("user32.dll")
	dwmapi                     = windows.NewLazySystemDLL("dwmapi.dll")
	comdlg32                   = windows.NewLazySystemDLL("comdlg32.dll")
	shell32                    = windows.NewLazySystemDLL("shell32.dll")
	ole32                      = windows.NewLazySystemDLL("ole32.dll")
	procShowWindow             = user32.NewProc("ShowWindow")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procSendMessageW           = user32.NewProc("SendMessageW")
	procCreateIconFromResEx    = user32.NewProc("CreateIconFromResourceEx")
	procMessageBoxW            = user32.NewProc("MessageBoxW")
	procDwmSetWindowAttr       = dwmapi.NewProc("DwmSetWindowAttribute")
	procGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
	procSHBrowseForFolderW     = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW   = shell32.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree          = ole32.NewProc("CoTaskMemFree")
)

const (
	swRestore                 = 9
	dwmwaUseImmersiveDarkMode = 20
	wmSetIcon                 = 0x0080
	iconSmall                 = 0
	iconBig                   = 1
	mbOK                      = 0x00000000
	mbIconError               = 0x00000010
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

// pickWatchFileDialog opens a native Windows Open File dialog and returns the selected path (or "").
func pickWatchFileDialog(ownerHwnd uintptr) string {
	type openFileNameW struct {
		lStructSize       uint32
		hwndOwner         uintptr
		hInstance         uintptr
		lpstrFilter       *uint16
		lpstrCustomFilter *uint16
		nMaxCustFilter    uint32
		nFilterIndex      uint32
		lpstrFile         *uint16
		nMaxFile          uint32
		lpstrFileTitle    *uint16
		nMaxFileTitle     uint32
		lpstrInitialDir   *uint16
		lpstrTitle        *uint16
		flags             uint32
		nFileOffset       uint16
		nFileExtension    uint16
		lpstrDefExt       *uint16
		lCustData         uintptr
		lpfnHook          uintptr
		lpTemplateName    *uint16
		pvReserved        unsafe.Pointer
		dwReserved        uint32
		flagsEx           uint32
	}

	buf := make([]uint16, 4096)
	filter := utf16.Encode([]rune("All Files (*.*)\x00*.*\x00\x00"))
	title, _ := windows.UTF16PtrFromString("Select file to watch for live updates")

	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   ownerHwnd,
		lpstrFilter: &filter[0],
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  title,
		flags:       0x00001000 | 0x00000800 | 0x00000008, // OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
	}

	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// pickWatchFolderDialog opens a native Windows folder browser dialog and returns the selected path (or "").
func pickWatchFolderDialog(ownerHwnd uintptr) string {
	type browseInfoW struct {
		hwndOwner      uintptr
		pidlRoot       uintptr
		pszDisplayName *uint16
		lpszTitle      *uint16
		ulFlags        uint32
		_              uint32 // amd64 alignment
		lpfn           uintptr
		lParam         uintptr
		iImage         int32
		_              int32
	}
	disp := make([]uint16, 4096)
	title, _ := windows.UTF16PtrFromString("Select a folder to auto-sync new and updated files to Shelf")
	bi := browseInfoW{
		hwndOwner:      ownerHwnd,
		pszDisplayName: &disp[0],
		lpszTitle:      title,
		ulFlags:        0x00000001 | 0x00000040, // BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer func() { _, _, _ = procCoTaskMemFree.Call(pidl) }()

	pathBuf := make([]uint16, 4096)
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(pathBuf)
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

// setWindowIcon sets both small (titlebar) and big (Alt+Tab/taskbar) icons from PNG-wrapped .ico bytes.
func setWindowIcon(hwnd uintptr, ico []byte) {
	if hwnd == 0 || len(ico) <= 22 {
		return
	}
	pngData := ico[22:] // skip 6-byte ICONDIR + 16-byte ICONDIRENTRY
	hicon, _, _ := procCreateIconFromResEx.Call(
		uintptr(unsafe.Pointer(&pngData[0])),
		uintptr(len(pngData)),
		1,          // fIcon = TRUE
		0x00030000, // dwVer
		0, 0, 0,
	)
	if hicon != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, hicon)
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, hicon)
	}
}

func showErrorBox(title, msg string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(msg)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbOK|mbIconError)
}

func runHiddenPS(script string, extraEnv ...string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return cmd.Run()
}

func showNotification(title, body string) {
	script := `
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] > $null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$t = [System.Security.SecurityElement]::Escape($env:SHELF_TITLE)
$b = [System.Security.SecurityElement]::Escape($env:SHELF_BODY)
$xml.LoadXml("<toast><visual><binding template='ToastText02'><text id='1'>$t</text><text id='2'>$b</text></binding></visual></toast>")
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('Microsoft.Windows.Explorer').Show($toast)
`
	go func() {
		_ = runHiddenPS(script, "SHELF_TITLE="+title, "SHELF_BODY="+body)
	}()
}

func copyToClipboard(text string) {
	go func() {
		_ = runHiddenPS("Set-Clipboard -Value $env:SHELF_CLIP", "SHELF_CLIP="+text)
	}()
}

// copyFileToClipboard stages the stored file under its real filename and puts it
// on the Windows clipboard as a file drop list (CF_HDROP) so Ctrl+V pastes it anywhere.
func copyFileToClipboard(srcPath, displayName string) error {
	stageDir := filepath.Join(os.TempDir(), "ShelfCopy")
	_ = os.MkdirAll(stageDir, 0o755)
	dstPath := filepath.Join(stageDir, filepath.Base(displayName))

	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}

	script := `Add-Type -AssemblyName System.Windows.Forms; $sc = New-Object System.Collections.Specialized.StringCollection; $sc.Add($env:SHELF_FILE); [System.Windows.Forms.Clipboard]::SetFileDropList($sc)`
	cmd := exec.Command("powershell", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Env = append(os.Environ(), "SHELF_FILE="+dstPath)
	return cmd.Run()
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

func sendToLinkPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		appData = cfg
	}
	return filepath.Join(appData, "Microsoft", "Windows", "SendTo", "Shelf.lnk"), nil
}

func isSendToEnabled() bool {
	p, err := sendToLinkPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

func setSendToEnabled(enable bool) error {
	p, err := sendToLinkPath()
	if err != nil {
		return err
	}
	if !enable {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	icoPath := filepath.Join(filepath.Dir(p), "..", "..", "Shelf", "Shelf.ico")
	if appData := os.Getenv("APPDATA"); appData != "" {
		icoPath = filepath.Join(appData, "Shelf", "Shelf.ico")
	}
	_ = os.MkdirAll(filepath.Dir(icoPath), 0o755)
	_ = os.WriteFile(icoPath, shelfIconICO(), 0o644)
	script := `$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut($env:SHELF_LNK); $s.TargetPath = $env:SHELF_EXE; $s.WorkingDirectory = (Split-Path $env:SHELF_EXE); $s.Arguments = '-send'; $s.IconLocation = $env:SHELF_ICO; $s.Save()`
	return runHiddenPS(script, "SHELF_LNK="+p, "SHELF_EXE="+exe, "SHELF_ICO="+icoPath)
}
