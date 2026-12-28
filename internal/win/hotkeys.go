//go:build windows

package win

import (
	"runtime"
	"strconv"
	"strings"
	"unsafe"
)

var (
	pRegisterHotKey     = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pPostThreadMessageW = user32.NewProc("PostThreadMessageW")
)

type msg struct {
	hwnd    uintptr
	message uint32
	_       uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	_       uint32
}

// Hotkeys runs global F-key hotkeys (they work while Roblox is focused).
type Hotkeys struct {
	tid    uint32
	done   chan struct{}
	Failed []string // keys another program already uses
}

// StartHotkeys registers e.g. {"F1": start, "F2": pause}.
func StartHotkeys(bind map[string]func()) *Hotkeys {
	hk := &Hotkeys{done: make(chan struct{})}
	ready := make(chan struct{})
	go func() {
		defer close(hk.done)
		runtime.LockOSThread() // hotkey messages go to the thread that registered them
		hk.tid = currentThreadID()
		ids := map[uintptr]func(){}
		n := uintptr(1)
		for key, cb := range bind {
			k := strings.ToUpper(key)
			if !strings.HasPrefix(k, "F") {
				continue
			}
			f, err := strconv.Atoi(k[1:])
			if err != nil || f < 1 || f > 12 {
				continue
			}
			if ok, _, _ := pRegisterHotKey.Call(0, n, 0x4000, uintptr(0x6F+f)); ok != 0 { // MOD_NOREPEAT
				ids[n] = cb
			} else {
				hk.Failed = append(hk.Failed, k)
			}
			n++
		}
		close(ready)
		var m msg
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if m.message == 0x0312 { // WM_HOTKEY
				if cb, ok := ids[m.wParam]; ok {
					go cb()
				}
			}
		}
		for id := range ids {
			pUnregisterHotKey.Call(0, id)
		}
	}()
	<-ready
	return hk
}

// Stop unregisters the keys and waits for the hotkey thread to exit (so keys can be re-registered).
func (h *Hotkeys) Stop() {
	if h != nil && h.tid != 0 {
		pPostThreadMessageW.Call(uintptr(h.tid), 0x0012, 0, 0) // WM_QUIT
		<-h.done
		h.tid = 0
	}
}
