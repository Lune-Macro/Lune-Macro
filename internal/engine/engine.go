//go:build windows

package engine

import (
	"context"
	"errors"
	"fmt"
	"image"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lune/internal/config"
	"lune/internal/ocr"
	"lune/internal/quests"
	"lune/internal/vision"
	"lune/internal/webhook"
	"lune/internal/win"
)

var ErrStopped = errors.New("stopped")

type State string

const (
	Stopped  State = "stopped"
	Starting State = "starting"
	Running  State = "running"
	Paused   State = "paused"
	Stopping State = "stopping"
	Error    State = "error"
)

func (s State) Idle() bool { return s == Stopped || s == Error }

type Engine struct {
	GetConfig func() config.Config
	Log       func(kind, text string)
	OnState   func(State, string)
	OnHoney   func(HoneyInfo)
	OnQuests  func([]quests.Quest)
	OnField   func(field, why string)

	mu      sync.Mutex
	state   State
	cancel  context.CancelFunc
	ctx     context.Context
	resume  chan struct{}
	resumes int

	Hwnd       uintptr
	Rect       win.Rect
	startedAt  time.Time
	honeyStart int64
	slotIdx    int

	questVisit map[quests.Giver]time.Time
	questsDone int
	questMu    sync.Mutex
	questNow   []quests.Quest
	idle       atomic.Bool
	runDone    chan struct{}
	lastErr    string

	honey honeyTrack
	hook  hookState

	offMu     sync.Mutex
	offRect   win.Rect
	offVal    int
	offAt     time.Time
	coveredAt time.Time
}

func New(get func() config.Config, log func(kind, text string)) *Engine {
	r := make(chan struct{})
	close(r)
	return &Engine{GetConfig: get, Log: log, OnState: func(State, string) {}, OnHoney: func(HoneyInfo) {}, OnQuests: func([]quests.Quest) {}, OnField: func(string, string) {}, state: Stopped, resume: r}
}

func (e *Engine) State() State { e.mu.Lock(); defer e.mu.Unlock(); return e.state }

func (e *Engine) paused() bool { return e.State() == Paused }

func (e *Engine) resumeCount() int { e.mu.Lock(); defer e.mu.Unlock(); return e.resumes }

func (e *Engine) setState(s State) {
	e.state = s
	if s != Error {
		e.lastErr = ""
	}
	e.OnState(s, e.lastErr)
	hs := "stopped"
	if s == Running || s == Paused {
		hs = string(s)
	}
	e.honey.setState(hs)
	e.OnHoney(e.honey.info())
}

func (e *Engine) Start() {
	e.mu.Lock()
	switch e.state {
	case Paused:
		e.mu.Unlock()
		e.Pause()
		return
	case Running, Starting:
		e.mu.Unlock()
		return
	}
	e.ctx, e.cancel = context.WithCancel(context.Background())
	r := make(chan struct{})
	close(r)
	e.resume = r
	e.honey.begin()
	e.setState(Starting)
	ctx := e.ctx
	prev, done := e.runDone, make(chan struct{})
	e.runDone = done
	e.mu.Unlock()
	go func() {
		defer close(done)
		if prev != nil {
			select {
			case <-prev:
			case <-time.After(15 * time.Second):
				e.Log("warn", "The last run took a long time to stop. Starting anyway.")
			}
		}
		if ctx.Err() != nil {
			e.mu.Lock()
			if e.ctx == ctx && e.state == Stopping {
				e.setState(Stopped)
			}
			e.mu.Unlock()
			return
		}
		e.run(ctx)
	}()
}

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
	switch e.state {
	case Stopped, Stopping:
		return
	case Error:
		e.setState(Stopped)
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
	e.setState(Stopping)
	e.Log("info", "Stopping")
}

func (e *Engine) LastError() string { e.mu.Lock(); defer e.mu.Unlock(); return e.lastErr }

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

func (e *Engine) Attach() bool {
	e.Hwnd = win.FindRoblox()
	if e.Hwnd == 0 {
		return false
	}
	e.Rect = win.ClientRect(e.Hwnd)
	win.Activate(e.Hwnd)
	return e.Rect.Ok()
}

func (e *Engine) setQuests(qs map[quests.Giver]quests.Quest) {
	var list []quests.Quest
	for _, g := range quests.All {
		if q, ok := qs[g]; ok {
			list = append(list, q)
		}
	}
	e.questMu.Lock()
	e.questNow = list
	e.questMu.Unlock()
	e.OnQuests(list)
}

func (e *Engine) Quests() []quests.Quest {
	e.questMu.Lock()
	defer e.questMu.Unlock()
	return append([]quests.Quest(nil), e.questNow...)
}

const stuckAfter = 5 * time.Minute

func (e *Engine) watchdog(ctx context.Context, cancel context.CancelFunc, stuck *atomic.Bool) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	var lastHoney, lastPollen int64 = -1, -1
	quiet := time.Duration(0)
	prev := time.Now()
	unread := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		step := now.Sub(prev)
		prev = now
		if e.paused() || !win.IsWindow(e.Hwnd) || e.idle.Load() {
			quiet = 0
			continue
		}
		honey, pollen := e.ReadHoney(), e.ReadPollen()
		e.noteHoney(honey)
		if honey <= 0 && pollen < 0 {
			if unread++; unread == 6 {
				e.Log("warn", "Can't read honey or pollen, so the stuck check is off until they can be read.")
			}
			continue
		}
		unread = 0
		changed := (honey > 0 && honey != lastHoney) || (pollen >= 0 && pollen != lastPollen)
		if honey > 0 {
			lastHoney = honey
		}
		if pollen >= 0 {
			lastPollen = pollen
		}
		if changed {
			quiet = 0
			continue
		}
		if quiet += step; quiet >= stuckAfter {
			stuck.Store(true)
			cancel()
			return
		}
	}
}

var pollenRe = regexp.MustCompile(`([0-9][0-9,.]*)\s*/\s*([0-9][0-9,.]*)`)

func (e *Engine) ReadPollen() int64 {
	if !e.Rect.Ok() {
		return -1
	}
	off := e.uiOffset()
	img := win.CaptureGame(e.Rect, e.Rect.W/2+58, max(0, off+2), 262, 34)
	white := func(r, g, b uint8) bool { return min(r, g, b) > 200 }
	m := pollenRe.FindStringSubmatch(strings.NewReplacer("O", "0", "o", "0", "l", "1", "I", "1", " ", "").Replace(ocr.Text(vision.Ink(img, white), 3)))
	if m == nil {
		return -1
	}
	var v int64
	for _, c := range m[1] {
		if c >= '0' && c <= '9' {
			v = v*10 + int64(c-'0')
		}
	}
	return v
}

func (e *Engine) ReadHoney() int64 {
	if !e.Rect.Ok() {
		return 0
	}
	h, covered := readHoney(e.Hwnd, e.Rect, e.uiOffset())
	if covered {
		e.noteCovered()
	}
	return h
}

func readHoney(hwnd uintptr, r win.Rect, off int) (honey int64, covered bool) {
	x := max(0, r.W/2-320)
	y := r.Y + max(0, off) + 25
	if !win.Shows(hwnd, [2]int{r.X + x + 10, y}, [2]int{r.X + x + 160, y}, [2]int{r.X + x + 310, y}) {
		return 0, true
	}
	img := win.CaptureGame(r, x, max(0, off), 320, 50)
	if h := ocr.Number(vision.Ink(img, vision.HoneyText), 3); h > 0 {
		return h, false
	}
	return ocr.Number(win.CaptureGame(r, x, 0, 320, 70), 3), false
}

func (e *Engine) noteCovered() {
	e.offMu.Lock()
	due := time.Since(e.coveredAt) > 5*time.Minute
	if due {
		e.coveredAt = time.Now()
	}
	e.offMu.Unlock()
	if due {
		e.Log("warn", "The honey counter is covered by another window (often Lune itself), so honey isn't read until it's visible. Move Lune off the top middle of the screen.")
	}
}

func (e *Engine) uiOffset() int {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	if e.offRect == e.Rect && time.Since(e.offAt) < 30*time.Second {
		return e.offVal
	}
	e.offVal, e.offRect, e.offAt = topOffset(e.Rect), e.Rect, time.Now()
	return e.offVal
}

func topOffset(r win.Rect) int {
	for i := 0; i < 20; i++ {
		if off, ok := pollenLabel(r); ok {
			return off
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0
}

func pollenLabel(r win.Rect) (off int, ok bool) {
	w := r.W
	img := win.CaptureGame(r, w/2, 0, 60, 100)
	if p, ok := vision.Find(img, vision.MustLoad("toppollen"), image.Rectangle{}, 20); ok {
		if !vision.Has(img, vision.MustLoad("toppollenfill"), image.Rect(p.X, p.Y, p.X+41, p.Y+10), 20) {
			return p.Y - 14, true
		}
	}
	if p, _, ok := vision.FindShape(win.CaptureGame(r, w/2-60, 0, 260, 160), vision.LoadShape("pollenlabel", vision.DarkText), 0.85); ok {
		return p.Y - 11, true
	}
	return 0, false
}

func (e *Engine) run(ctx context.Context) {
	failed := ""
	defer func() {
		if r := recover(); r != nil {
			e.Log("error", fmt.Sprintf("Crashed: %v\n%s", r, debug.Stack()))
			failed = fmt.Sprintf("Lune hit a bug: %v", r)
		}
		win.ReleaseAll()
		e.OnField("", "")
		if failed == "" {
			e.status("End", "Macro", fmt.Sprintf("Ran for %s", clock(time.Since(e.startedAt))), nil, false)
		}
		defer e.hookEnd()
		if win.IsWindow(e.Hwnd) {
			e.noteHoney(e.ReadHoney())
		}
		e.mu.Lock()
		if e.ctx == ctx && !e.state.Idle() {
			if failed != "" && e.state != Stopping {
				e.lastErr = failed
				e.setState(Error)
			} else {
				e.setState(Stopped)
				if failed == "" {
					e.Log("info", "Stopped")
				}
			}
		}
		e.mu.Unlock()
	}()
	cfg := e.GetConfig()
	e.hookStart(cfg)
	e.Log("info", "Starting Lune...")
	if !e.Attach() {
		failed = "Roblox isn't open. Open Bee Swarm Simulator and press Start again."
		e.Log("error", failed)
		return
	}
	e.Log("info", fmt.Sprintf("Found Roblox (%dx%d)", e.Rect.W, e.Rect.H))
	e.startedAt, e.honeyStart = time.Now(), 0
	e.mu.Lock()
	if e.ctx == ctx && e.state == Starting {
		e.setState(Running)
	}
	e.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
	began := time.Now().UnixMilli()
	for i := 0; i < 6 && ctx.Err() == nil; i++ {
		e.noteHoney(e.ReadHoney())
		if h := e.honey.info(); h.At >= began {
			e.honeyStart = h.Total
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	msg := ""
	if e.honeyStart > 0 {
		msg = "Honey: " + Commas(e.honeyStart)
		e.Log("info", msg)
	}
	e.status("Begin", "Macro", msg, e.honeyImage(true, true), false)
	if err := e.routine(ctx, cfg); err != nil && !errors.Is(err, ErrStopped) {
		e.Log("error", err.Error())
		failed = err.Error()
	}
}

func (e *Engine) routine(ctx context.Context, cfg config.Config) error {
	rctx, stopReports := context.WithCancel(ctx)
	defer stopReports()
	go Safe(e.Log, "honey reports", func() { e.honeyReports(rctx, cfg) })
	go Safe(e.Log, "honey counter", func() { e.honeyLive(rctx) })
	go Safe(e.Log, "Discord honey message", func() { e.hookLive(rctx.Done()) })
	e.slotIdx = 0
	if e.questVisit == nil {
		e.questVisit = map[quests.Giver]time.Time{}
	}
	for {
		cctx, cancel := context.WithCancel(ctx)
		var stuck atomic.Bool
		go Safe(e.Log, "stuck check", func() { e.watchdog(cctx, cancel, &stuck) })
		err := e.gatherLoop(cctx, cfg)
		cancel()
		if ctx.Err() != nil {
			return ErrStopped
		}
		if !stuck.Load() {
			return err
		}
		win.ReleaseAll()
		e.Log("warn", fmt.Sprintf("No honey or pollen made in %d minutes, so Lune looks stuck. Resetting.", int(stuckAfter.Minutes())))
	}
}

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
		honey := e.noteHoney(e.ReadHoney())
		msg := "Honey: couldn't read"
		if honey > 0 {
			msg = "Honey: " + Commas(honey)
			if gained := e.honey.info().Session; gained > 0 {
				msg += fmt.Sprintf(" (+%s in %.0f min)", Commas(gained), time.Since(e.startedAt).Minutes())
			}
		}
		e.Log("info", msg)
		e.status("Reporting", "Honey", msg, e.honeyImage(true, true), false)
	}
}

func hookTarget(cfg config.Config) webhook.Target {
	u, n, a := cfg.WebhookTarget()
	return webhook.Target{URL: u, Name: n, Avatar: a}
}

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

func Safe(log func(kind, text string), what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			log("error", fmt.Sprintf("Something went wrong in %s: %v\n%s", what, r, debug.Stack()))
		}
	}()
	f()
}

func (e *Engine) honeyLive(ctx context.Context) {
	t := time.NewTicker(honeyEvery)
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
		e.noteHoney(e.ReadHoney())
	}
}

func (e *Engine) WatchHoney(ctx context.Context) {
	t := time.NewTicker(honeyEvery)
	defer t.Stop()
	var hwnd uintptr
	for {
		if st := e.State(); st == Paused {
			if win.IsWindow(e.Hwnd) {
				e.noteHoney(e.ReadHoney())
			}
		} else if st.Idle() {
			if !win.IsWindow(hwnd) {
				hwnd = win.FindRoblox()
			}
			if h := idleHoney(hwnd); h > 0 && e.State().Idle() && e.honey.noteIdle(h, time.Now()) {
				e.OnHoney(e.honey.info())
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func idleHoney(hwnd uintptr) int64 {
	r := win.ClientRect(hwnd)
	if hwnd == 0 || r.W < 500 || r.H < 200 || !win.Shows(hwnd, [2]int{r.X + r.W/2 - 200, r.Y + 40}, [2]int{r.X + r.W/2 + 20, r.Y + 40}) {
		return 0
	}
	off, ok := pollenLabel(r)
	if !ok {
		return 0
	}
	h, _ := readHoney(hwnd, r, off)
	return h
}

const honeyEvery = 3 * time.Second

func (e *Engine) noteHoney(h int64) int64 {
	if e.honey.note(h, time.Now()) {
		e.OnHoney(e.honey.info())
	}
	return e.honey.info().Total
}

func (e *Engine) Honey() HoneyInfo { return e.honey.info() }

func (e *Engine) RestoreHoney(i HoneyInfo) { e.honey.restore(i) }

func (e *Engine) RefreshHoney() (HoneyInfo, bool) {
	if !e.State().Idle() {
		return e.honey.info(), true
	}
	h := win.FindRoblox()
	if h == 0 {
		return e.honey.info(), false
	}
	e.Hwnd, e.Rect = h, win.ClientRect(h)
	ok := e.honey.noteIdle(e.ReadHoney(), time.Now())
	i := e.honey.info()
	e.OnHoney(i)
	return i, ok || i.Total > 0
}
