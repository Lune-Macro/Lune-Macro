//go:build windows

// Package win wraps the few Windows APIs Lune needs: finding/focusing Roblox and capturing it.
package win

import (
	"image"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pEnumWindows         = user32.NewProc("EnumWindows")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pGetClassNameW       = user32.NewProc("GetClassNameW")
	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
	pIsWindow            = user32.NewProc("IsWindow")
	pIsIconic            = user32.NewProc("IsIconic")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pClientToScreen      = user32.NewProc("ClientToScreen")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pWindowFromPoint     = user32.NewProc("WindowFromPoint")
	pGetAncestor         = user32.NewProc("GetAncestor")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pKeybdEvent          = user32.NewProc("keybd_event")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pSetDpiCtx           = user32.NewProc("SetProcessDpiAwarenessContext")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")

	pGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
)

// Rect is a screen-space rectangle (the game area of the Roblox window).
type Rect struct{ X, Y, W, H int }

func (r Rect) Ok() bool { return r.W > 0 && r.H > 0 }

type rect32 struct{ Left, Top, Right, Bottom int32 }
type point32 struct{ X, Y int32 }

func init() {
	// real pixel coordinates on scaled (125%/150%) displays
	if pSetDpiCtx.Find() == nil {
		pSetDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
}

func text(h uintptr, proc *syscall.LazyProc) string {
	buf := make([]uint16, 256)
	proc.Call(h, uintptr(unsafe.Pointer(&buf[0])), 256)
	return syscall.UTF16ToString(buf)
}

// FindRoblox returns the Roblox player window handle, or 0.
func FindRoblox() uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(h); v != 0 &&
			text(h, pGetWindowTextW) == "Roblox" && text(h, pGetClassNameW) == "WINDOWSCLIENT" {
			found = h
			return 0
		}
		return 1
	})
	pEnumWindows.Call(cb, 0)
	return found
}

// Shows reports whether the window h is what's on screen at every one of the points (screen
// coordinates), i.e. nothing (Lune's own window, a browser...) is covering them.
func Shows(h uintptr, pts ...[2]int) bool {
	for _, p := range pts {
		// WindowFromPoint takes a POINT by value: on 64-bit Windows that's one 64-bit argument
		w, _, _ := pWindowFromPoint.Call(uintptr(uint32(int32(p[0]))) | uintptr(uint32(int32(p[1])))<<32)
		if w == 0 {
			return false
		}
		if root, _, _ := pGetAncestor.Call(w, 2); root != 0 { // GA_ROOT
			w = root
		}
		if w != h {
			return false
		}
	}
	return true
}

func IsWindow(h uintptr) bool { r, _, _ := pIsWindow.Call(h); return h != 0 && r != 0 }

// ClientRect is where the game is drawn, in screen pixels.
func ClientRect(h uintptr) Rect {
	if h == 0 {
		return Rect{}
	}
	var r rect32
	if ok, _, _ := pGetClientRect.Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return Rect{}
	}
	var p point32
	pClientToScreen.Call(h, uintptr(unsafe.Pointer(&p)))
	return Rect{int(p.X), int(p.Y), int(r.Right - r.Left), int(r.Bottom - r.Top)}
}

// Activate brings the window to the front so key presses reach it.
func Activate(h uintptr) bool {
	if h == 0 {
		return false
	}
	if fg, _, _ := pGetForegroundWindow.Call(); fg == h {
		return true
	}
	if ic, _, _ := pIsIconic.Call(h); ic != 0 {
		pShowWindow.Call(h, 9) // SW_RESTORE
	}
	// Windows only lets the foreground app hand over focus; a harmless Alt tap unlocks it
	pKeybdEvent.Call(0x12, 0, 0, 0)
	pKeybdEvent.Call(0x12, 0, 2, 0)
	pSetForegroundWindow.Call(h)
	for i := 0; i < 20; i++ {
		if fg, _, _ := pGetForegroundWindow.Call(); fg == h {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

type bitmapInfoHeader struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}

// Capture grabs a screen region as an RGBA image.
func Capture(x, y, w, h int) *image.RGBA { return capture(x, y, w, h, 0x40000000) }

// CaptureFast is Capture without CAPTUREBLT, which makes Windows sync with the compositor on every
// grab; for strips read many times a second (the buff bar while walking), like Natro's BitBlt.
func CaptureFast(x, y, w, h int) *image.RGBA { return capture(x, y, w, h, 0) }

func capture(x, y, w, h int, flags uintptr) *image.RGBA {
	if w <= 0 || h <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), 0x00CC0020|flags) // SRCCOPY (|CAPTUREBLT)
	pSelectObject.Call(mem, old)

	bi := bitmapInfoHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	for i := 0; i < len(img.Pix); i += 4 { // BGRA -> RGBA, opaque
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		img.Pix[i+3] = 255
	}
	return img
}

// CaptureGame grabs part of the game; x/y/w/h are relative to its top-left (w/h <= 0 = to the edge).
func CaptureGame(r Rect, x, y, w, h int) *image.RGBA {
	if w <= 0 {
		w = r.W - x
	}
	if h <= 0 {
		h = r.H - y
	}
	return Capture(r.X+x, r.Y+y, w, h)
}

func currentThreadID() uint32 { id, _, _ := pGetCurrentThreadId.Call(); return uint32(id) }
