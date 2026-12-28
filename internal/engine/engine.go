//go:build windows

// Package engine runs the macro: start / pause / stop, with the routine on its own goroutine.
package engine

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime/debug"
	"sync"
	"time"

	"lune/internal/config"
	"lune/internal/ocr"
	"lune/internal/vision"
	"lune/internal/webhook"
	"lune/internal/win"
)

// ErrStopped is returned from Check/Sleep when the user stops the macro.
var ErrStopped = errors.New("stopped")

type State string

const (
	Stopped State = "stopped"
	Running State = "running"
	Paused  State = "paused"
)

type Engine struct {
	GetConfig func() config.Config
	Log       func(kind, text string)
	OnState   func(State)
	OnHoney   func(total, perHour int64)

	mu      sync.Mutex
	state   State
	cancel  context.CancelFunc
	ctx     context.Context
	resume  chan struct{} // closed while running, open (blocking) while paused
	resumes int           // counts resumes, so loops can re-press the mouse after a pause

	Hwnd       uintptr
	Rect       win.Rect
	startedAt  time.Time
	honeyStart int64
}

func New(get func() config.Config, log func(kind, text string)) *Engine {
	r := make(chan struct{})
	close(r)
	return &Engine{GetConfig: get, Log: log, OnState: func(State) {}, OnHoney: func(int64, int64) {}, state: Stopped, resume: r}
}

func (e *Engine) State() State { e.mu.Lock(); defer e.mu.Unlock(); return e.state }

func (e *Engine) paused() bool { return e.State() == Paused }

func (e *Engine) resumeCount() int { e.mu.Lock(); defer e.mu.Unlock(); return e.resumes }

// setState is called with e.mu held; OnState only emits an event, so calling it here keeps events in order.
func (e *Engine) setState(s State) {
	e.state = s
	e.OnState(s)
}

// Start begins a run (or resumes when paused).
func (e *Engine) Start() {
	e.mu.Lock()
	switch e.state {
	case Paused:
		e.mu.Unlock()
		e.Pause()
		return
	case Running:
		e.mu.Unlock()
		return
	}
	e.ctx, e.cancel = context.WithCancel(context.Background())
	r := make(chan struct{})
	close(r)
	e.resume = r
	e.setState(Running)
	ctx := e.ctx
	e.mu.Unlock()
	go e.run(ctx)
}

// Pause toggles pause/resume.
func (e *Engine) Pause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch e.state {
	case Running:
		e.resume = make(chan struct{})
		win.ReleaseAll()
		e.setState(Paused)
		e.Log("info", "Paused")
	case Paused:
		close(e.resume)
		e.resumes++
		e.setState(Running)
		e.Log("info", "Resumed")
	}
}

func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state == Stopped {
		return
	}
	if e.cancel != nil {
		e.cancel()
	}
	select {
	case <-e.resume:
	default:
		close(e.resume)
	}
	win.ReleaseAll()
	e.setState(Stopped)
	e.Log("info", "Stopped")
}

// Check returns ErrStopped when stopped and blocks while paused. Call it often.
func (e *Engine) Check(ctx context.Context) error {
	if ctx.Err() != nil {
		return ErrStopped
	}
	e.mu.Lock()
	r := e.resume
	e.mu.Unlock()
	select {
	case <-r:
	case <-ctx.Done():
	}
	if ctx.Err() != nil {
		return ErrStopped
	}
	return nil
}

// Sleep waits d, still reacting to pause/stop.
func (e *Engine) Sleep(ctx context.Context, d time.Duration) error {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if err := e.Check(ctx); err != nil {
			return err
		}
		time.Sleep(min(50*time.Millisecond, time.Until(end)))
	}
	return e.Check(ctx)
}

// Attach finds Roblox, focuses it and refreshes the game rectangle.
func (e *Engine) Attach() bool {
	e.Hwnd = win.FindRoblox()
	if e.Hwnd == 0 {
		return false
	}
	e.Rect = win.ClientRect(e.Hwnd)
	win.Activate(e.Hwnd)
	return e.Rect.Ok()
}

// ReadHoney reads the honey counter in the top bar.
func (e *Engine) ReadHoney() int64 {
	if !e.Rect.Ok() {
		return 0
	}
	x := max(0, e.Rect.W/2-320)
	off := topOffset(e.Rect)
	img := win.CaptureGame(e.Rect, x, max(0, off), 320, 50)
	// the honey digits are yellow with a dark outline: keep only the yellow, then read it
	if h := ocr.Number(vision.Ink(img, vision.HoneyText), 3); h > 0 {
		return h
	}
	return ocr.Number(win.CaptureGame(e.Rect, x, 0, 320, 70), 3)
}

// topOffset is where Roblox's UI starts below its top bar (Natro's GetYOffset), found from the
// "Pollen" label on the honey/pollen bar. Natro's picture is tried first, then the label's shape.
func topOffset(r win.Rect) int {
	w := r.W
	for i := 0; i < 20; i++ {
		img := win.CaptureGame(r, w/2, 0, 60, 100)
		if p, ok := vision.Find(img, vision.MustLoad("toppollen"), image.Rectangle{}, 20); ok {
			if !vision.Has(img, vision.MustLoad("toppollenfill"), image.Rect(p.X, p.Y, p.X+41, p.Y+10), 20) {
				return p.Y - 14
			}
		}
		if p, _, ok := vision.FindShape(win.CaptureGame(r, w/2-60, 0, 260, 160), vision.LoadShape("pollenlabel", vision.DarkText), 0.85); ok {
			return p.Y - 11
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0
}

func (e *Engine) run(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			e.Log("error", fmt.Sprintf("Crashed: %v\n%s", r, debug.Stack()))
		}
		win.ReleaseAll()
		e.mu.Lock()
		if e.state != Stopped {
			e.setState(Stopped)
		}
		e.mu.Unlock()
	}()
	cfg := e.GetConfig()
	e.Log("info", "Starting Lune...")
	if !e.Attach() {
		e.Log("error", "Roblox isn't open. Open Bee Swarm Simulator and press Start again.")
		return
	}
	e.Log("info", fmt.Sprintf("Found Roblox (%dx%d)", e.Rect.W, e.Rect.H))
	e.startedAt = time.Now()
	e.honeyStart = e.ReadHoney()
	msg := ""
	if e.honeyStart > 0 {
		e.OnHoney(e.honeyStart, 0)
		msg = "Honey: " + Commas(e.honeyStart)
		e.Log("info", msg)
	}
	webhook.Send(hookTarget(cfg), "Macro started", msg, "info", nil, "")
	if err := e.routine(ctx, cfg); err != nil && !errors.Is(err, ErrStopped) {
		e.Log("error", err.Error())
	}
}

// routine runs the gather loop, with honey reports to Discord on a timer alongside it.
func (e *Engine) routine(ctx context.Context, cfg config.Config) error {
	rctx, stopReports := context.WithCancel(ctx)
	defer stopReports()
	go e.honeyReports(rctx, cfg)
	return e.gatherLoop(ctx, cfg)
}

// honeyReports reads honey every few minutes, updates the dashboard and posts to the webhook.
func (e *Engine) honeyReports(ctx context.Context, cfg config.Config) {
	every := time.Duration(max(1, cfg.Webhook.EveryMin)) * time.Minute
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if e.paused() || !win.IsWindow(e.Hwnd) {
			continue
		}
		honey := e.ReadHoney()
		msg := "Honey: couldn't read"
		if honey > 0 {
			msg = "Honey: " + Commas(honey)
			var rate int64
			if hrs := time.Since(e.startedAt).Hours(); e.honeyStart > 0 && hrs > 0.01 {
				rate = int64(float64(honey-e.honeyStart) / hrs)
			}
			e.OnHoney(honey, rate)
			if gained := honey - e.honeyStart; e.honeyStart > 0 && gained > 0 {
				msg += fmt.Sprintf(" (+%s in %.0f min)", Commas(gained), time.Since(e.startedAt).Minutes())
			}
		}
		e.Log("info", msg)
		if cfg.Webhook.Screenshots {
			webhook.Send(hookTarget(cfg), "Honey update", msg, "info", win.CaptureGame(e.Rect, 0, 0, 0, 0), cfg.Webhook.PingUser)
		} else {
			webhook.Send(hookTarget(cfg), "Honey update", msg, "info", nil, "")
		}
	}
}

func hookTarget(cfg config.Config) webhook.Target {
	u, n, a := cfg.WebhookTarget()
	return webhook.Target{URL: u, Name: n, Avatar: a}
}

// Commas formats 1234567 as "1,234,567".
func Commas(n int64) string {
	s := fmt.Sprint(n)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
