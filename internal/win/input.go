//go:build windows

package win

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

var (
	pSendInput    = user32.NewProc("SendInput")
	pSetCursorPos = user32.NewProc("SetCursorPos")
)

const (
	inputMouse, inputKeyboard  = 0, 1
	keyUp, keyScan, keyExt     = 0x2, 0x8, 0x1
	mouseLeftDown, mouseLeftUp = 0x2, 0x4
	mouseWheel                 = 0x800
)

// scancodes (set 1), what Roblox reads reliably
var sc = map[string]uint16{
	"esc": 0x01, "1": 0x02, "2": 0x03, "3": 0x04, "4": 0x05, "5": 0x06, "6": 0x07, "7": 0x08, "8": 0x09,
	"9": 0x0A, "0": 0x0B, "backspace": 0x0E, "tab": 0x0F, "q": 0x10, "w": 0x11, "e": 0x12, "r": 0x13,
	"t": 0x14, "y": 0x15, "u": 0x16, "i": 0x17, "o": 0x18, "p": 0x19, "enter": 0x1C, "ctrl": 0x1D,
	"a": 0x1E, "s": 0x1F, "d": 0x20, "f": 0x21, "g": 0x22, "h": 0x23, "j": 0x24, "k": 0x25, "l": 0x26,
	"shift": 0x2A, "z": 0x2C, "x": 0x2D, "c": 0x2E, "v": 0x2F, "b": 0x30, "n": 0x31, "m": 0x32,
	",": 0x33, ".": 0x34, "/": 0x35, "space": 0x39, "pageup": 0x149, "pagedown": 0x151, "pgup": 0x149, "pgdn": 0x151, "lshift": 0x2A, "}": 0x1B, "{": 0x1A,
}

// INPUT is 40 bytes on 64-bit Windows: type(4) + pad(4) + 32-byte union.
type keyInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

type mouseInput struct {
	typ       uint32
	_         uint32
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	_         uint32
	extra     uintptr
}

var (
	heldMu sync.Mutex
	held   = map[string]bool{}
)

// ScanCode resolves a key name ("w", "space", "pgup") or a raw scancode name ("sc011", "sc149").
func ScanCode(key string) (uint16, bool) {
	k := strings.ToLower(key)
	if code, ok := sc[k]; ok {
		return code, true
	}
	if len(k) > 2 && strings.HasPrefix(k, "sc") {
		if v, err := strconv.ParseUint(k[2:], 16, 16); err == nil && v > 0 && v < 0x200 {
			return uint16(v), true
		}
	}
	return 0, false
}

func sendKey(key string, up bool) {
	code, ok := ScanCode(key)
	if !ok {
		return
	}
	in := keyInput{typ: inputKeyboard, flags: keyScan}
	if up {
		in.flags |= keyUp
	}
	if code > 0xFF {
		in.flags |= keyExt
		code &= 0xFF
	}
	in.scan = code
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func KeyDown(keys ...string) {
	heldMu.Lock()
	defer heldMu.Unlock()
	for _, k := range keys {
		sendKey(k, false)
		held[k] = true
	}
}

func KeyUp(keys ...string) {
	heldMu.Lock()
	defer heldMu.Unlock()
	for _, k := range keys {
		sendKey(k, true)
		delete(held, k)
	}
}

func Tap(key string, hold time.Duration) {
	KeyDown(key)
	time.Sleep(hold)
	KeyUp(key)
}

// Hold presses keys for d (cut short if ctx ends).
func Hold(ctx context.Context, d time.Duration, keys ...string) {
	KeyDown(keys...)
	defer KeyUp(keys...)
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// ReleaseAll lets go of every key and the mouse (used on pause/stop).
func ReleaseAll() {
	heldMu.Lock()
	keys := make([]string, 0, len(held))
	for k := range held {
		keys = append(keys, k)
	}
	heldMu.Unlock()
	KeyUp(keys...)
	MouseUp()
}

func MouseMove(x, y int) { pSetCursorPos.Call(uintptr(x), uintptr(y)) }

func mouse(flags, data uint32) {
	in := mouseInput{typ: inputMouse, flags: flags, mouseData: data}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func MouseDown() { mouse(mouseLeftDown, 0) }
func MouseUp()   { mouse(mouseLeftUp, 0) }

func Click(x, y int) {
	MouseMove(x, y)
	time.Sleep(50 * time.Millisecond)
	MouseDown()
	time.Sleep(50 * time.Millisecond)
	MouseUp()
}

// Scroll: positive = wheel up.
func Scroll(notches int) { mouse(mouseWheel, uint32(int32(120*notches))) }
