//go:build windows

// Package engine runs the macro: start / pause / stop, with the routine on its own goroutine.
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

// ErrStopped is returned from Check/Sleep when the user stops the macro.
var ErrStopped = errors.New("stopped")

type State string

// The macro's states. Starting: Start was pressed and Lune is finding Roblox. Stopping: Stop was
// pressed and the run is letting go (keys, the last honey reading). Error: the last run ended on
// an error (LastError says which) and nothing is running.
const (
	Stopped  State = "stopped"
	Starting State = "starting"
	Running  State = "running"
	Paused   State = "paused"
	Stopping State = "stopping"
	Error    State = "error"
)

// Idle: nothing is running (stopped, or stopped on an error).
func (s State) Idle() bool { return s == Stopped || s == Error }

type Engine struct {
	GetConfig func() config.Config
	Log       func(kind, text string)
	OnState   func(State, string) // the state, and the error message when it's Error
	OnHoney   func(HoneyInfo)
	OnQuests  func([]quests.Quest)
	OnField   func(field, why string) // the field the run is working in ("" between trips or when stopped)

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
	slotIdx    int // which gather slot is next

	questVisit map[quests.Giver]time.Time // last time Lune talked to each quest giver
	questsDone int
	questMu    sync.Mutex
	questNow   []quests.Quest // last quest read, for the Quests page
	idle       atomic.Bool    // waiting on purpose (nothing to do), so the stuck check doesn't count it
	runDone    chan struct{}  // closed when the last run has fully finished
	lastErr    string         // why the last run ended on an error

	honey honeyTrack // the dashboard's honey (kept after a stop)

	offMu     sync.Mutex // cached topOffset for the honey/pollen readers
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

// setState is called with e.mu held; OnState only emits an event, so calling it here keeps events in order.
func (e *Engine) setState(s State) {
	e.state = s
	if s != Error {
		e.lastErr = ""
	}
	e.OnState(s, e.lastErr)
	hs := "stopped" // honey tracking only knows running / paused / stopped
	if s == Running || s == Paused {
		hs = string(s)
	}
	e.honey.setState(hs) // paused / stopped: the rate shows 0 and starts fresh on resume
	e.OnHoney(e.honey.info())
}

// Start begins a run (or resumes when paused).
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
	e.honey.begin() // a new session: session honey and the rate start over
	e.setState(Starting)
	ctx := e.ctx
	// only one run at a time: a new run waits for the previous one (stopped, but maybe still
	// letting go of keys or finishing a screenshot) to end, so two never share the engine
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
		if ctx.Err() != nil { // stopped while waiting for the last run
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
	switch e.state {
	case Stopped, Stopping:
		return
	case Error: // acknowledging the error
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
	e.setState(Stopping) // the run sets Stopped once it has let go
	e.Log("info", "Stopping")
}

// LastError is why the last run ended on an error ("" if it didn't).
func (e *Engine) LastError() string { e.mu.Lock(); defer e.mu.Unlock(); return e.lastErr }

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

// setQuests stores what was read from the quest log and tells the interface.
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

// Quests returns the last quests Lune read.
func (e *Engine) Quests() []quests.Quest {
	e.questMu.Lock()
	defer e.questMu.Unlock()
	return append([]quests.Quest(nil), e.questNow...)
}

// stuckAfter is how long honey and pollen can stay the same before Lune resets.
const stuckAfter = 5 * time.Minute

// watchdog reads honey and pollen every 20 seconds. While gathering, pollen goes up; while making
// honey, honey goes up; travelling takes a minute or two. If neither changes for stuckAfter (time
// spent paused doesn't count), it flags stuck and cancels the gather loop.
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

// ReadPollen reads how much pollen is in the backpack from the top bar, or -1 if it can't.
func (e *Engine) ReadPollen() int64 {
	if !e.Rect.Ok() {
		return -1
	}
	off := e.uiOffset()
	img := win.CaptureGame(e.Rect, e.Rect.W/2+58, max(0, off+2), 262, 34) // just the numbers, past the "Pollen" label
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

// ReadHoney reads the honey counter in the top bar.
func (e *Engine) ReadHoney() int64 {
	if !e.Rect.Ok() {
		return 0
	}
	x := max(0, e.Rect.W/2-320)
	off := e.uiOffset()
	// the counter must be on screen: anything covering it (Lune's own window most often) would be
	// read instead, e.g. only the last digits showing past Lune's edge
	r := e.Rect
	y := r.Y + max(0, off) + 25
	if !win.Shows(e.Hwnd, [2]int{r.X + x + 10, y}, [2]int{r.X + x + 160, y}, [2]int{r.X + x + 310, y}) {
		e.noteCovered()
		return 0
	}
	img := win.CaptureGame(e.Rect, x, max(0, off), 320, 50)
	// the honey digits are yellow with a dark outline: keep only the yellow, then read it
	if h := ocr.Number(vision.Ink(img, vision.HoneyText), 3); h > 0 {
		return h
	}
	return ocr.Number(win.CaptureGame(e.Rect, x, 0, 320, 70), 3)
}

// noteCovered logs (at most every 5 minutes) that the honey counter couldn't be seen.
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

// uiOffset is topOffset, remembered for 30 seconds (it only changes if the window does), so the
// honey reader every few seconds doesn't search for it each time.
func (e *Engine) uiOffset() int {
	e.offMu.Lock()
	defer e.offMu.Unlock()
	if e.offRect == e.Rect && time.Since(e.offAt) < 30*time.Second {
		return e.offVal
	}
	e.offVal, e.offRect, e.offAt = topOffset(e.Rect), e.Rect, time.Now()
	return e.offVal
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
	failed := ""
	defer func() {
		if r := recover(); r != nil {
			e.Log("error", fmt.Sprintf("Crashed: %v\n%s", r, debug.Stack()))
			failed = fmt.Sprintf("Lune hit a bug: %v", r)
		}
		win.ReleaseAll()
		e.OnField("", "")
		if win.IsWindow(e.Hwnd) { // the dashboard keeps the honey you had when the macro stopped
			e.noteHoney(e.ReadHoney())
		}
		e.mu.Lock()
		if e.ctx == ctx && !e.state.Idle() { // a newer run owns the state otherwise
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
	e.Log("info", "Starting Lune...")
	if !e.Attach() {
		failed = "Roblox isn't open. Open Bee Swarm Simulator and press Start again."
		e.Log("error", failed)
		return
	}
	e.Log("info", fmt.Sprintf("Found Roblox (%dx%d)", e.Rect.W, e.Rect.H))
	e.startedAt = time.Now()
	e.mu.Lock()
	if e.ctx == ctx && e.state == Starting {
		e.setState(Running)
	}
	e.mu.Unlock()
	time.Sleep(300 * time.Millisecond) // let Roblox come to the front before the first reading
	e.honeyStart = e.noteHoney(e.ReadHoney())
	msg := ""
	if e.honeyStart > 0 {
		msg = "Honey: " + Commas(e.honeyStart)
		e.Log("info", msg)
	}
	webhook.Send(hookTarget(cfg), "Macro started", msg, "info", nil, "")
	if err := e.routine(ctx, cfg); err != nil && !errors.Is(err, ErrStopped) {
		e.Log("error", err.Error())
		failed = err.Error()
	}
}

// routine runs the gather loop, with honey reports to Discord on a timer alongside it.
func (e *Engine) routine(ctx context.Context, cfg config.Config) error {
	rctx, stopReports := context.WithCancel(ctx)
	defer stopReports()
	go Safe(e.Log, "honey reports", func() { e.honeyReports(rctx, cfg) })
	go Safe(e.Log, "honey counter", func() { e.honeyLive(rctx) })
	e.slotIdx = 0
	if e.questVisit == nil {
		e.questVisit = map[quests.Giver]time.Time{}
	}
	for {
		// a watchdog restarts the loop (which starts with a reset) if honey and pollen stop changing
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
		webhook.Send(hookTarget(cfg), "Stuck, resetting", fmt.Sprintf("No honey or pollen change for %d minutes.", int(stuckAfter.Minutes())), "warn", win.CaptureGame(e.Rect, 0, 0, 0, 0), "")
	}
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
		honey := e.noteHoney(e.ReadHoney())
		msg := "Honey: couldn't read"
		if honey > 0 {
			msg = "Honey: " + Commas(honey)
			if gained := e.honey.info().Session; gained > 0 {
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

// Safe runs f and turns a panic into a logged error, so one bad screenshot or reading can't
// take the whole app down.
func Safe(log func(kind, text string), what string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			log("error", fmt.Sprintf("Something went wrong in %s: %v\n%s", what, r, debug.Stack()))
		}
	}()
	f()
}

// honeyLive keeps the dashboard's honey and honey per second current while the macro runs: a
// reading every 3 seconds, none while paused. It belongs to the run, so there's only ever one,
// and it ends the moment the macro stops.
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

const honeyEvery = 3 * time.Second

// noteHoney records a honey reading and updates the dashboard when it changes. It returns the
// honey on record (0 if none yet).
func (e *Engine) noteHoney(h int64) int64 {
	if e.honey.note(h, time.Now()) {
		e.OnHoney(e.honey.info())
	}
	return e.honey.info().Total
}

// Honey is the current honey record.
func (e *Engine) Honey() HoneyInfo { return e.honey.info() }

// RestoreHoney puts back the honey saved when Lune last closed.
func (e *Engine) RestoreHoney(i HoneyInfo) { e.honey.restore(i) }

// RefreshHoney reads the honey counter once while the macro is stopped (the dashboard's refresh
// button). It doesn't bring Roblox to the front.
func (e *Engine) RefreshHoney() (HoneyInfo, bool) {
	if !e.State().Idle() {
		return e.honey.info(), true // the live reader is already on it
	}
	h := win.FindRoblox()
	if h == 0 {
		return e.honey.info(), false
	}
	e.Hwnd, e.Rect = h, win.ClientRect(h)
	ok := e.honey.note(e.ReadHoney(), time.Now())
	i := e.honey.info()
	e.OnHoney(i)
	return i, ok || i.Total > 0
}
