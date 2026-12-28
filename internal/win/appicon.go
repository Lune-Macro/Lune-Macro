//go:build windows

package win

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

var (
	pGetWindowThreadProcessIdApp = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisibleApp          = user32.NewProc("IsWindowVisible")
	pSendMessageWApp             = user32.NewProc("SendMessageW")
	pCreateIconFromResourceEx    = user32.NewProc("CreateIconFromResourceEx")
	pDestroyIconApp              = user32.NewProc("DestroyIcon")
	pGetCurrentProcessIdApp      = kernel32.NewProc("GetCurrentProcessId")
)

var (
	lastIcons [2]uintptr
	iconMu    sync.Mutex
)

var (
	ownWnd   uintptr
	ownFound uintptr
	ownPID   uintptr
	// created once: Windows allows only a limited number of callbacks per process
	ownCB = syscall.NewCallback(func(h, _ uintptr) uintptr {
		var wp uint32
		pGetWindowThreadProcessIdApp.Call(h, uintptr(unsafe.Pointer(&wp)))
		if uintptr(wp) == ownPID {
			if v, _, _ := pIsWindowVisibleApp.Call(h); v != 0 {
				ownFound = h
				return 0 // stop
			}
		}
		return 1
	})
)

// OwnWindow returns this process's visible top-level window (Lune's main window), cached once found.
func OwnWindow() uintptr {
	iconMu.Lock()
	defer iconMu.Unlock()
	if ownWnd != 0 && IsWindow(ownWnd) {
		return ownWnd
	}
	ownPID, _, _ = pGetCurrentProcessIdApp.Call()
	ownFound = 0
	pEnumWindows.Call(ownCB, 0)
	ownWnd = ownFound
	return ownWnd
}

// SetWindowIconPNG sets the window + taskbar icon from PNG bytes (Windows accepts PNG icon images).
func SetWindowIconPNG(hwnd uintptr, png []byte) error {
	iconMu.Lock()
	defer iconMu.Unlock()
	if hwnd == 0 || len(png) == 0 {
		return errors.New("no window")
	}
	mk := func(size int) uintptr {
		h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, uintptr(size), uintptr(size), 0)
		return h
	}
	big, small := mk(256), mk(32)
	if big == 0 || small == 0 {
		return errors.New("couldn't create the icon")
	}
	const wmSetIcon = 0x0080
	pSendMessageWApp.Call(hwnd, wmSetIcon, 1, big)   // ICON_BIG (taskbar, Alt+Tab)
	pSendMessageWApp.Call(hwnd, wmSetIcon, 0, small) // ICON_SMALL (title bar)
	for _, old := range lastIcons {
		if old != 0 {
			pDestroyIconApp.Call(old)
		}
	}
	lastIcons = [2]uintptr{big, small}
	return nil
}
