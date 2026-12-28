//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmApp             = 0x8000
	wmTrayCallback    = wmApp + 1
	wmDestroy         = 0x0002
	wmCommand         = 0x0111
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205
	wmContextMenu     = 0x007B
	nimAdd            = 0x00000000
	nimModify         = 0x00000001
	nimDelete         = 0x00000002
	nifMessage        = 0x00000001
	nifIcon           = 0x00000002
	nifTip            = 0x00000004
	mfString          = 0x00000000
	mfSeparator       = 0x00000800
	tpmBottomAlign    = 0x0020
	tpmLeftAlign      = 0x0000
	tpmRightButton    = 0x0002
	cmdTrayOpen       = 1001
	cmdTrayLibrary    = 1002
	cmdTrayRescan     = 1003
	cmdTrayQuit       = 1004
	appIconResourceID = 3 // matches Wails winc.AppIconID and rsrc_windows_amd64.syso
	imageIcon         = 1
	lrDefaultSize     = 0x00000040
	smCxSmIcon        = 49
	smCySmIcon        = 50
)

var (
	modUser32               = windows.NewLazySystemDLL("user32.dll")
	modShell32              = windows.NewLazySystemDLL("shell32.dll")
	modKernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClassExW    = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW      = modUser32.NewProc("DefWindowProcW")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procTranslateMessage    = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = modUser32.NewProc("DispatchMessageW")
	procPostMessageW        = modUser32.NewProc("PostMessageW")
	procPostQuitMessage     = modUser32.NewProc("PostQuitMessage")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	procCreatePopupMenu     = modUser32.NewProc("CreatePopupMenu")
	procDestroyMenu         = modUser32.NewProc("DestroyMenu")
	procAppendMenuW         = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu      = modUser32.NewProc("TrackPopupMenu")
	procGetCursorPos        = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
	procLoadImageW          = modUser32.NewProc("LoadImageW")
	procGetSystemMetrics    = modUser32.NewProc("GetSystemMetrics")
	procDestroyIcon         = modUser32.NewProc("DestroyIcon")
	procShellNotifyIconW    = modShell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW    = modKernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

type systemTray struct {
	mu       sync.Mutex
	hwnd     uintptr
	icon     uintptr
	closed   bool
	onOpen   func()
	onLib    func()
	onRescan func()
	onQuit   func()
}

var (
	activeTrayMu sync.Mutex
	activeTray   *systemTray
)

func startSystemTray(onOpen, onLib, onRescan, onQuit func()) *systemTray {
	t := &systemTray{
		onOpen:   onOpen,
		onLib:    onLib,
		onRescan: onRescan,
		onQuit:   onQuit,
	}
	activeTrayMu.Lock()
	activeTray = t
	activeTrayMu.Unlock()

	go t.run()
	return t
}

func (t *systemTray) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("OharaCompanionTrayClass")
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(trayWndProc),
		hInstance:     hInst,
		lpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0, 0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}

	icon := loadOharaTrayIcon(hInst)

	t.mu.Lock()
	t.hwnd = hwnd
	t.icon = icon
	t.mu.Unlock()

	t.notify(nimAdd, "Ohara Companion")

	var m msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	t.notify(nimDelete, "")
	if icon != 0 {
		_, _, _ = procDestroyIcon.Call(icon)
	}
}

func (t *systemTray) SetTooltip(tip string) {
	if t == nil {
		return
	}
	t.notify(nimModify, tip)
}

func (t *systemTray) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	hwnd := t.hwnd
	t.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
	}
}

func (t *systemTray) notify(action uint32, tip string) {
	t.mu.Lock()
	hwnd := t.hwnd
	icon := t.icon
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = icon
	if tip != "" {
		u16, _ := syscall.UTF16FromString(tip)
		copy(nid.szTip[:len(nid.szTip)-1], u16)
	}
	_, _, _ = procShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(&nid)))
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	activeTrayMu.Lock()
	t := activeTray
	activeTrayMu.Unlock()

	switch msg {
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			if t != nil && t.onOpen != nil {
				go t.onOpen()
			}
		case wmRButtonUp, wmContextMenu:
			showTrayMenu(hwnd)
		}
		return 0
	case wmCommand:
		if t != nil {
			switch uint16(wParam & 0xFFFF) {
			case cmdTrayOpen:
				if t.onOpen != nil {
					go t.onOpen()
				}
			case cmdTrayLibrary:
				if t.onLib != nil {
					go t.onLib()
				}
			case cmdTrayRescan:
				if t.onRescan != nil {
					go t.onRescan()
				}
			case cmdTrayQuit:
				if t.onQuit != nil {
					go t.onQuit()
				}
			}
		}
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendMenu := func(flags, id uintptr, label string) {
		var ptr uintptr
		if label != "" {
			u16, _ := syscall.UTF16PtrFromString(label)
			ptr = uintptr(unsafe.Pointer(u16))
		}
		_, _, _ = procAppendMenuW.Call(menu, flags, id, ptr)
	}
	appendMenu(mfString, cmdTrayOpen, "Open Ohara Companion")
	appendMenu(mfString, cmdTrayLibrary, "Open Web Library")
	appendMenu(mfString, cmdTrayRescan, "Rescan Folders")
	appendMenu(mfSeparator, 0, "")
	appendMenu(mfString, cmdTrayQuit, "Quit Ohara")

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	_, _, _ = procTrackPopupMenu.Call(
		menu,
		tpmBottomAlign|tpmLeftAlign|tpmRightButton,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)
}

// loadOharaTrayIcon loads the embedded Ohara favicon resource linked via rsrc_windows_amd64.syso.
func loadOharaTrayIcon(hInst uintptr) uintptr {
	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	flags := uintptr(0)
	if cx == 0 || cy == 0 {
		flags = lrDefaultSize
	}
	icon, _, _ := procLoadImageW.Call(hInst, appIconResourceID, imageIcon, cx, cy, flags)
	return icon
}
