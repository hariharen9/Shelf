//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procOleInitialize      = ole32.NewProc("OleInitialize")
	procOleUninitialize    = ole32.NewProc("OleUninitialize")
	procDoDragDrop         = ole32.NewProc("DoDragDrop")
	procSHParseDisplayName = shell32.NewProc("SHParseDisplayName")
	procSHCreateDataObject = shell32.NewProc("SHCreateDataObject")
	procILFindLastID       = shell32.NewProc("ILFindLastID")
)

var (
	iidIUnknown = windows.GUID{
		Data1: 0x00000000,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	iidIDataObject = windows.GUID{
		Data1: 0x0000010e,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	iidIDropSource = windows.GUID{
		Data1: 0x00000121,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
)

const (
	sOK                       = 0x00000000
	eNoInterface              = 0x80004002
	dragDropSDrop             = 0x00040100
	dragDropSCancel           = 0x00040101
	dragDropSUseDefaultCursor = 0x00040102
	dropEffectCopy            = 1
	dropEffectMove            = 2
	mkLButton                 = 0x0001
)

type dropSourceVtbl struct {
	QueryInterface    uintptr
	AddRef            uintptr
	Release           uintptr
	QueryContinueDrag uintptr
	GiveFeedback      uintptr
}

type comDropSource struct {
	vtbl *dropSourceVtbl
}

var dropSourceVtable = dropSourceVtbl{
	QueryInterface: syscall.NewCallback(func(this uintptr, riid *windows.GUID, ppv *uintptr) uintptr {
		if ppv == nil || riid == nil {
			return eNoInterface
		}
		if *riid == iidIUnknown || *riid == iidIDropSource {
			*ppv = this
			return sOK
		}
		*ppv = 0
		return eNoInterface
	}),
	AddRef: syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
	Release: syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
	QueryContinueDrag: syscall.NewCallback(func(this, fEscapePressed, grfKeyState uintptr) uintptr {
		if fEscapePressed != 0 {
			return dragDropSCancel
		}
		if (grfKeyState & mkLButton) == 0 {
			return dragDropSDrop
		}
		return sOK
	}),
	GiveFeedback: syscall.NewCallback(func(this, dwEffect uintptr) uintptr {
		return dragDropSUseDefaultCursor
	}),
}

// dragFilesOut starts a native Windows OLE drag-and-drop operation for files
// located inside dirPath. Must be called on the UI (STA) thread.
func dragFilesOut(dirPath string, filePaths []string) error {
	if len(filePaths) == 0 {
		return nil
	}

	hr, _, _ := procOleInitialize.Call(0)
	if int32(hr) < 0 {
		return fmt.Errorf("OleInitialize failed: 0x%x", uint32(hr))
	}
	defer procOleUninitialize.Call()

	dirPtr, err := windows.UTF16PtrFromString(dirPath)
	if err != nil {
		return err
	}
	var dirPidl uintptr
	hr, _, _ = procSHParseDisplayName.Call(
		uintptr(unsafe.Pointer(dirPtr)),
		0,
		uintptr(unsafe.Pointer(&dirPidl)),
		0,
		0,
	)
	if int32(hr) < 0 || dirPidl == 0 {
		return fmt.Errorf("SHParseDisplayName(dir) failed: 0x%x", uint32(hr))
	}
	defer procCoTaskMemFree.Call(dirPidl)

	fullPidls := make([]uintptr, 0, len(filePaths))
	childPidls := make([]uintptr, 0, len(filePaths))
	defer func() {
		for _, p := range fullPidls {
			procCoTaskMemFree.Call(p)
		}
	}()

	for _, fp := range filePaths {
		pPtr, err := windows.UTF16PtrFromString(fp)
		if err != nil {
			continue
		}
		var full uintptr
		hr, _, _ = procSHParseDisplayName.Call(
			uintptr(unsafe.Pointer(pPtr)),
			0,
			uintptr(unsafe.Pointer(&full)),
			0,
			0,
		)
		if int32(hr) < 0 || full == 0 {
			continue
		}
		fullPidls = append(fullPidls, full)
		child, _, _ := procILFindLastID.Call(full)
		if child != 0 {
			childPidls = append(childPidls, child)
		}
	}
	if len(childPidls) == 0 {
		return fmt.Errorf("no valid files to drag")
	}

	var pDataObj *struct{ vtbl *[3]uintptr }
	hr, _, _ = procSHCreateDataObject.Call(
		dirPidl,
		uintptr(len(childPidls)),
		uintptr(unsafe.Pointer(&childPidls[0])),
		0,
		uintptr(unsafe.Pointer(&iidIDataObject)),
		uintptr(unsafe.Pointer(&pDataObj)),
	)
	if int32(hr) < 0 || pDataObj == nil {
		return fmt.Errorf("SHCreateDataObject failed: 0x%x", uint32(hr))
	}
	defer func() {
		_, _, _ = syscall.SyscallN(pDataObj.vtbl[2], uintptr(unsafe.Pointer(pDataObj))) // IUnknown::Release
	}()

	ds := comDropSource{vtbl: &dropSourceVtable}
	var effect uint32
	hr, _, _ = procDoDragDrop.Call(
		uintptr(unsafe.Pointer(pDataObj)),
		uintptr(unsafe.Pointer(&ds)),
		uintptr(dropEffectCopy|dropEffectMove),
		uintptr(unsafe.Pointer(&effect)),
	)
	runtime.KeepAlive(ds)
	if uint32(hr) != dragDropSDrop && uint32(hr) != dragDropSCancel && int32(hr) < 0 {
		return fmt.Errorf("DoDragDrop failed: 0x%x", uint32(hr))
	}
	return nil
}
