//go:build windows

package engine

import (
	"image"
	"image/draw"
	"strings"
	"sync"
	"time"

	"lune/internal/config"
	"lune/internal/webhook"
	"lune/internal/win"
)

// Discord status messages, the way Natro Macro posts them (Status.ahk): every step of the run as
// "[HH:MM:SS] State: objective", coloured by kind, with the in-game Honey/Pollen bars attached to
// gathering and converting messages, and one "Current Honey/Pollen" message kept up to date while
// gathering or converting.

type hookState struct {
	mu        sync.Mutex
	cfg       *config.Config // the run's settings; nil when not running
	liveColor int            // colour of the live honey message; 0 = none
	lastSent  map[string]time.Time
}

func (e *Engine) hookConf() (config.Config, bool) {
	e.hook.mu.Lock()
	defer e.hook.mu.Unlock()
	if e.hook.cfg == nil || !strings.HasPrefix(e.hook.cfg.Webhook.URL, "https://") {
		return config.Config{}, false
	}
	return *e.hook.cfg, true
}

func (e *Engine) hookStart(cfg config.Config) {
	e.hook.mu.Lock()
	e.hook.cfg, e.hook.liveColor, e.hook.lastSent = &cfg, 0, map[string]time.Time{}
	e.hook.mu.Unlock()
	webhook.EndLive()
}

func (e *Engine) hookEnd() {
	e.hook.mu.Lock()
	e.hook.cfg, e.hook.liveColor = nil, 0
	e.hook.mu.Unlock()
	webhook.EndLive()
}

// status posts "State: objective" (and detail lines) to Discord. img may be nil.
func (e *Engine) status(state, objective, detail string, img image.Image, ping bool) {
	cfg, ok := e.hookConf()
	if !ok {
		return
	}
	text := state + ": " + objective
	if detail != "" {
		text += "\n" + detail
	}
	color := webhook.ColorFor(state, objective)
	m := webhook.Message{Text: webhook.Stamp(time.Now(), text), Color: color}
	if img != nil && cfg.Webhook.Screenshots {
		m.Image, m.File = img, "screenshot.png"
	}
	if ping {
		m.Ping = cfg.Webhook.PingUser
	}
	webhook.Post(hookTarget(cfg), m)

	// the live honey message: one per gathering / converting stretch (Natro's HoneyUpdate)
	live := (state == "Gathering" && objective != "Ended") || (state == "Converting" && !strings.Contains(objective, "Emptied"))
	e.hook.mu.Lock()
	was := e.hook.liveColor
	if live {
		e.hook.liveColor = color
	} else {
		e.hook.liveColor = 0
	}
	e.hook.mu.Unlock()
	if was != 0 && (!live || was != color) {
		webhook.EndLive()
	}
}

// hookLog forwards Lune's warnings and errors to Discord while the macro runs. The same text
// within 5 minutes is sent once.
func (e *Engine) hookLog(kind, text string) {
	if kind != "warn" && kind != "error" {
		return
	}
	if _, ok := e.hookConf(); !ok {
		return
	}
	text = strings.SplitN(text, "\n", 2)[0]
	e.hook.mu.Lock()
	if t, seen := e.hook.lastSent[kind+text]; seen && time.Since(t) < 5*time.Minute {
		e.hook.mu.Unlock()
		return
	}
	e.hook.lastSent[kind+text] = time.Now()
	e.hook.mu.Unlock()
	if kind == "error" {
		var shot image.Image
		if win.IsWindow(e.Hwnd) {
			shot = win.CaptureGame(e.Rect, 0, 0, 0, 0)
		}
		e.status("Error", text, "", shot, true)
		return
	}
	e.status("Warning", text, "", nil, false)
}

// HookLog is called with every line Lune logs (the app passes them on).
func (e *Engine) HookLog(kind, text string) { e.hookLog(kind, text) }

// honeyImage crops the in-game Honey box and the Pollen (backpack) bar from the top of the screen
// and stacks them, like Natro's CreateHoneyBitmap. nil if Roblox isn't showing them.
func (e *Engine) honeyImage(honey, pollen bool) image.Image {
	if !win.IsWindow(e.Hwnd) || e.Rect.W <= 500 {
		return nil
	}
	r, off := e.Rect, max(0, e.uiOffset())
	mid, y := r.W/2, r.Y+off+18
	if !win.Shows(e.Hwnd, [2]int{r.X + mid - 290, y}, [2]int{r.X + mid - 10, y}, [2]int{r.X + mid + 10, y}, [2]int{r.X + mid + 284, y}) {
		return nil // covered (often by Lune itself): a crop would show the wrong window
	}
	h := 0
	if honey {
		h += 36
	}
	if pollen {
		h += 35
	}
	if h == 0 {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, 294, h))
	at := 0
	if honey {
		draw.Draw(out, image.Rect(0, 0, 294, 36), win.CaptureGame(r, mid-300, off, 294, 36), image.Point{}, draw.Src)
		at = 36
	}
	if pollen {
		draw.Draw(out, image.Rect(0, at, 294, at+35), win.CaptureGame(r, mid, off, 294, 35), image.Point{}, draw.Src)
	}
	return out
}

// hookLive edits the "Current Honey/Pollen" message every few seconds while gathering or
// converting (Natro refreshes it the same way).
func (e *Engine) hookLive(done <-chan struct{}) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		cfg, ok := e.hookConf()
		if !ok || !cfg.Webhook.Screenshots || e.paused() {
			continue
		}
		e.hook.mu.Lock()
		color := e.hook.liveColor
		e.hook.mu.Unlock()
		if color == 0 {
			continue
		}
		if img := e.honeyImage(true, true); img != nil {
			webhook.Live(hookTarget(cfg), webhook.Message{Text: webhook.Stamp(time.Now(), "Current Honey/Pollen"), Color: color, Image: img, File: "honey.png"})
		}
	}
}
