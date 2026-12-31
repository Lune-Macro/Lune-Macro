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

type hookState struct {
	mu        sync.Mutex
	cfg       *config.Config
	liveColor int
	lastSent  map[string]time.Time
}

func (e *Engine) hookConf() (config.Config, bool) {
	e.hook.mu.Lock()
	defer e.hook.mu.Unlock()
	if e.hook.cfg == nil || (!strings.HasPrefix(e.hook.cfg.Webhook.URL, "https://") && webhook.Mirror.Load() == nil) {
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
	m := webhook.Message{Text: webhook.Stamp(time.Now(), text), Color: color, Important: ping}
	if img != nil && cfg.Webhook.Screenshots {
		m.Image, m.File = img, "screenshot.png"
	}
	if ping {
		m.Ping = cfg.Webhook.PingUser
	}
	webhook.Post(hookTarget(cfg), m)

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

func (e *Engine) HookLog(kind, text string) { e.hookLog(kind, text) }

func (e *Engine) honeyImage(honey, pollen bool) image.Image {
	if !win.IsWindow(e.Hwnd) || e.Rect.W <= 500 {
		return nil
	}
	r, off := e.Rect, max(0, e.uiOffset())
	mid, y := r.W/2, r.Y+off+18
	if !win.Shows(e.Hwnd, [2]int{r.X + mid - 290, y}, [2]int{r.X + mid - 10, y}, [2]int{r.X + mid + 10, y}, [2]int{r.X + mid + 284, y}) {
		return nil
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
