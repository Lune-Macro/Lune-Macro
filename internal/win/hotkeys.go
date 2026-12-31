//go:build windows

package win

// Global Start/Pause/Stop hotkeys.
//
// Lune uses a low-level keyboard hook, the same way AutoHotkey does, instead of RegisterHotKey:
// a key that another program (Natro, Discord, a game) has already registered can't be registered
// again, but a hook still sees it, because hooks run before other programs' hotkeys. If the hook
// can't be installed, Lune falls back to RegisterHotKey.

import (
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	pRegisterHotKey     = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	pSetWindowsHookExW  = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHook  = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx     = user32.NewProc("CallNextHookEx")
	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pFindWindowW        = user32.NewProc("FindWindowW")
)

var LuneIdle atomic.Bool

var natroTitle, _ = syscall.UTF16PtrFromString("Natro Macro")

func natroOpen() bool {
	h, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(natroTitle)))
	return h != 0
}

func yieldToNatro() bool { return LuneIdle.Load() && natroOpen() }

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

type kbdll struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}

// Hotkeys runs global F-key hotkeys (they work while Roblox is focused).
type Hotkeys struct {
	tid    uint32
	done   chan struct{}
	Failed []string // keys that couldn't be set up (only possible in the fallback mode)
	Hook   bool     // true when the keyboard hook is in use
}

// the hook callback is created once per process (Windows callbacks are a limited resource); it
// reads the current bindings from here
var (
	hookMu   sync.Mutex
	hookKeys map[uint32]func() // virtual-key code -> action
	hookDown = map[uint32]bool{}
	hookProc = syscall.NewCallback(func(code int, wParam, lParam uintptr) uintptr {
		if code == 0 {
			k := (*kbdll)(unsafe.Pointer(lParam))
			injected := k.flags&0x10 != 0 // keys Lune (or anything else) sends aren't hotkeys
			hookMu.Lock()
			cb, ok := hookKeys[k.vk]
			if ok && !injected {
				switch wParam {
				case 0x100, 0x104: // key down
					if !hookDown[k.vk] && yieldToNatro() {
						break
					}
					first := !hookDown[k.vk]
					hookDown[k.vk] = true
					hookMu.Unlock()
					if first {
						go safeCall(cb)
					}
					return 1 // swallow it, like Natro's hotkeys
				case 0x101, 0x105: // key up
					if hookDown[k.vk] {
						delete(hookDown, k.vk)
						hookMu.Unlock()
						return 1
					}
				}
			}
			hookMu.Unlock()
		}
		r, _, _ := pCallNextHookEx.Call(0, uintptr(code), wParam, lParam)
		return r
	})
)

func fkey(key string) (uint32, bool) {
	k := strings.ToUpper(strings.TrimSpace(key))
	if !strings.HasPrefix(k, "F") {
		return 0, false
	}
	f, err := strconv.Atoi(k[1:])
	if err != nil || f < 1 || f > 12 {
		return 0, false
	}
	return uint32(0x6F + f), true // VK_F1 = 0x70
}

// StartHotkeys sets up e.g. {"F1": start, "F2": pause}.
func StartHotkeys(bind map[string]func()) *Hotkeys {
	hk := &Hotkeys{done: make(chan struct{})}
	keys := map[uint32]func(){}
	names := map[uint32]string{}
	for key, cb := range bind {
		if vk, ok := fkey(key); ok {
			keys[vk] = cb
			names[vk] = strings.ToUpper(key)
		}
	}
	ready := make(chan struct{})
	go func() {
		defer close(hk.done)
		runtime.LockOSThread() // hook and hotkey messages go to the thread that set them up
		hk.tid = currentThreadID()

		var hook uintptr
		ids := map[uintptr]func(){}
		mod, _, _ := pGetModuleHandleW.Call(0)
		if h, _, _ := pSetWindowsHookExW.Call(13, hookProc, mod, 0); h != 0 { // WH_KEYBOARD_LL
			hook = h
			hk.Hook = true
			hookMu.Lock()
			hookKeys, hookDown = keys, map[uint32]bool{}
			hookMu.Unlock()
		} else {
			n := uintptr(1)
			for vk, cb := range keys {
				if ok, _, _ := pRegisterHotKey.Call(0, n, 0x4000, uintptr(vk)); ok != 0 { // MOD_NOREPEAT
					ids[n] = cb
				} else {
					hk.Failed = append(hk.Failed, names[vk])
				}
				n++
			}
		}
		close(ready)

		var m msg // the hook needs this thread to keep pumping messages
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if m.message == 0x0312 { // WM_HOTKEY
				if cb, ok := ids[m.wParam]; ok {
					go safeCall(cb)
				}
			}
		}
		if hook != 0 {
			hookMu.Lock()
			hookKeys = nil
			hookMu.Unlock()
			pUnhookWindowsHook.Call(hook)
		}
		for id := range ids {
			pUnregisterHotKey.Call(0, id)
		}
	}()
	<-ready
	return hk
}

// Stop removes the keys and waits for the hotkey thread to exit (so keys can be set up again).
func (h *Hotkeys) Stop() {
	if h != nil && h.tid != 0 {
		pPostThreadMessageW.Call(uintptr(h.tid), 0x0012, 0, 0) // WM_QUIT
		<-h.done
		h.tid = 0
	}
}

// safeCall runs a hotkey action without letting a panic close the app.
func safeCall(f func()) {
	defer func() { _ = recover() }()
	f()
}
