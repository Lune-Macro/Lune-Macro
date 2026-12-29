//go:build windows

package engine

// The gather loop, ported from Natro Macro (GPL-3.0, https://github.com/NatroTeam/NatroMacro):
// reset to the hive, travel to a field with Natro's path, place the sprinkler, run a gather
// pattern until the backpack is full or time is up, go back, and convert honey.
// It only looks at the screen and presses keys.

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"lune/internal/ahk"
	"lune/internal/config"
	"lune/internal/natro"
	"lune/internal/patterns"
	"lune/internal/quests"
	"lune/internal/vision"
	"lune/internal/win"
)

// Natro's key layout (scancodes).
const (
	kFwd, kLeft, kBack, kRight = "sc011", "sc01e", "sc01f", "sc020"
	kRotLeft, kRotRight        = "sc033", "sc034"
	kRotUp, kRotDown           = "sc149", "sc151"
	kZoomIn, kZoomOut          = "sc017", "sc018"
	kE, kR, kEsc, kEnter       = "sc012", "sc013", "sc001", "sc01c"
	kSpace, kLShift, k1        = "sc039", "sc02a", "sc002"
)

var errLost = errors.New("lost")

// bot holds one run's state.
type bot struct {
	e    *Engine
	ctx  context.Context
	cfg  config.Config
	offY int // height of Roblox's top bar offset (Natro's GetYOffset)

	pack          vision.Filter
	packPct       int
	hiveConfirmed bool
	buffApplied   speedBuffs // buffs walks are timed from (see steadyBuffs)
	buffCand      speedBuffs
	buffCandN     int
	buffSeen      int       // haste stacks last read
	buffSince     time.Time // since when
	buffLogged    int       // haste stacks last logged
	driftWarned   bool
	questDumped   map[quests.Giver]bool // quests already saved to debug for unreadable goals
	shiftOn       bool                  // Lune turned Shift Lock on and hasn't turned it off yet
	shiftSeen     bool                  // the Shift Lock icon has been seen, so its absence means it's off
	why           string                // what this gather trip is for (a quest), for the Discord message
	logShot       *image.RGBA           // the view right after clicking the quest log button
}

// ---------- screen helpers ----------

func (b *bot) refresh() error {
	if !win.IsWindow(b.e.Hwnd) {
		return errors.New("Roblox closed. Stopping.")
	}
	b.e.Rect = win.ClientRect(b.e.Hwnd)
	if !b.e.Rect.Ok() {
		return errors.New("Roblox is minimized. Stopping.")
	}
	return nil
}

func (b *bot) grab(x, y, w, h int) *image.RGBA { return win.CaptureGame(b.e.Rect, x, y, w, h) }

// see reports whether a Natro image is visible in a part of the game window.
func (b *bot) see(name string, x, y, w, h, variation int) bool {
	return vision.Has(b.grab(x, y, w, h), vision.MustLoad(name), image.Rectangle{}, variation)
}

// findYOffset is Natro's GetYOffset: find the honey/pollen bar to learn where Roblox's UI starts.
// It tries Natro's picture first, then the "Pollen" label's shape (Roblox's newer text rendering
// and taller top bar don't match Natro's picture).
func (b *bot) findYOffset() { b.offY = topOffset(b.e.Rect) }

func (b *bot) readPack() int {
	r, g, bl := vision.Pixel(b.grab(b.e.Rect.W/2+62, b.offY+6, 1, 1), 0, 0)
	b.packPct = b.pack.Add(vision.BackpackPercent(r, g, bl))
	return b.packPct
}

// collectPollen spots the "To Make Honey, Collect Pollen / From Flower Fields" banner by the shape of
// any of its phrases, so a half-covered or clipped banner still counts.
func (b *bot) collectPollen() bool {
	img := b.grab(b.e.Rect.W/2-230, b.offY+30, 460, 110)
	for _, name := range []string{"collectpollen", "tomakehoney", "flowerfields"} {
		if _, _, ok := vision.FindShape(img, vision.LoadShape(name, vision.LightText), 0.85); ok {
			return true
		}
	}
	return false
}

// banner reports whether an E-prompt banner is showing under the honey/pollen bar.
func (b *bot) banner() bool {
	return vision.HasBanner(b.grab(b.e.Rect.W/2-140, b.offY+42, 280, 54), image.Rect(0, 0, 280, 54))
}

// atHive: the hive banner ("Collect pollen" or "Make honey") is under the top bar. Right after a
// respawn the only banner that can show is the hive's own.
func (b *bot) atHive() bool {
	return b.see("colhey", b.e.Rect.W/2-150, b.offY+40, 350, 60, 5) || b.collectPollen() || b.banner()
}

func (b *bot) confirmAtHive() bool { // the E prompt at a hive
	x, y := b.e.Rect.W/2-200, b.offY
	img := b.grab(x, y, 400, 125)
	return vision.Has(img, vision.MustLoad("makehoney"), image.Rectangle{}, 2) || vision.Has(img, vision.MustLoad("collectpollen"), image.Rectangle{}, 2) ||
		b.collectPollen() || b.banner()
}

// eButton reports an E prompt. makeHoney is true when it's the hive's "Make Honey" prompt rather
// than "Collect Pollen" (either Natro's picture matched, or a banner shows that isn't Collect Pollen).
func (b *bot) eButton() (makeHoney, ok bool) {
	img := b.grab(b.e.Rect.W/2-200, b.offY+36, 400, 120)
	if vision.Has(img, vision.MustLoad("makehoney"), image.Rectangle{}, 2) {
		return true, true
	}
	if vision.Has(img, vision.MustLoad("e_button"), image.Rectangle{}, 2) {
		return false, true
	}
	if b.banner() {
		return !b.collectPollen(), true
	}
	return false, false
}

func (b *bot) parkMouse() { win.MouseMove(b.e.Rect.X+350, b.e.Rect.Y+b.offY+100) }

// ---------- keys and timing ----------

func (b *bot) moveSpeed() float64 { return b.cfg.Settings.MoveSpeed }

// speedNow is the move speed right now: the one you entered, adjusted for the movement buffs on
// screen when haste compensation is on.
func (b *bot) speedNow() float64 {
	ms := b.moveSpeed()
	if !b.cfg.Settings.HasteComp {
		return ms
	}
	r := b.e.Rect
	area := win.CaptureFast(r.X, r.Y+b.offY+buffAreaTop, r.W, buffAreaH)
	if area == nil {
		return ms
	}
	s := b.steadyBuffs(readBuffs(area))
	b.noteBuffs(s)
	return buffedSpeed(ms, s)
}

// steadyBuffs only believes a change in the buff bar once it's been read the same 3 times in a
// row. A single odd frame (a bear morph matched for one read, then gone) would otherwise make
// some steps of a pattern shorter than others, and that pushes you off the field.
func (b *bot) steadyBuffs(s speedBuffs) speedBuffs {
	if s == b.buffApplied {
		b.buffCandN = 0
		return s
	}
	if s == b.buffCand {
		b.buffCandN++
	} else {
		b.buffCand, b.buffCandN = s, 1
	}
	if b.buffCandN >= 3 {
		b.buffApplied, b.buffCandN = s, 0
	}
	return b.buffApplied
}

// noteBuffs logs the haste stacks when they settle on a new number (held for 2 seconds), not
// every flicker of the buff bar.
func (b *bot) noteBuffs(s speedBuffs) {
	if s.haste != b.buffSeen {
		b.buffSeen, b.buffSince = s.haste, time.Now()
		return
	}
	if s.haste != b.buffLogged && time.Since(b.buffSince) >= 2*time.Second {
		b.buffLogged = s.haste
		if s.haste > 0 {
			b.e.Log("info", fmt.Sprintf("Haste x%d: walking at %.1f", s.haste, buffedSpeed(b.moveSpeed(), s)))
		} else {
			b.e.Log("info", "Haste ran out")
		}
	}
}

// walk holds whatever is held for a number of tiles (4 studs each). With haste compensation on,
// the buffs are read over and over and the distance is added up from the speed each time, like
// Natro's Walk; otherwise it's a plain wait at your move speed.
func (b *bot) walk(ctx context.Context, tiles float64, held map[string]bool) error {
	if !b.cfg.Settings.HasteComp || tiles <= 0 {
		return b.wait(ctx, tilesToTime(tiles, b.moveSpeed()), held)
	}
	need, dist := tiles*4, 0.0
	v, last := b.speedNow(), time.Now()
	for {
		if ctx.Err() != nil {
			return ErrStopped
		}
		if b.e.paused() {
			if err := b.wait(ctx, time.Millisecond, held); err != nil {
				return err
			}
			last = time.Now()
		}
		if left := time.Duration((need - dist) / v * float64(time.Second)); left <= 25*time.Millisecond {
			return b.wait(ctx, left-time.Since(last), held) // the last bit at the current speed
		}
		time.Sleep(min(30*time.Millisecond, max(time.Millisecond, time.Duration((need-dist)/v*float64(time.Second))-25*time.Millisecond)))
		nv := b.speedNow()
		now := time.Now()
		dist += (v + nv) / 2 * now.Sub(last).Seconds()
		v, last = nv, now
		if dist >= need {
			return nil
		}
	}
}

// wait sleeps d, pausing the clock while the macro is paused and re-pressing held keys afterwards.
func (b *bot) wait(ctx context.Context, d time.Duration, held map[string]bool) error {
	end := time.Now().Add(d)
	for {
		if ctx.Err() != nil {
			return ErrStopped
		}
		if b.e.paused() {
			left := time.Until(end)
			if err := b.e.Check(b.ctx); err != nil {
				return err
			}
			win.Activate(b.e.Hwnd)
			time.Sleep(300 * time.Millisecond)
			for k := range held {
				win.KeyDown(k)
			}
			end = time.Now().Add(left)
		}
		left := time.Until(end)
		if left <= 0 {
			return nil
		}
		time.Sleep(min(left, 10*time.Millisecond))
	}
}

func (b *bot) sleep(d time.Duration) error { return b.wait(b.ctx, d, nil) }

func (b *bot) tap(key string, times int) error {
	// Roblox reads keys once a frame, so a press has to last at least a frame or two to count
	gap := time.Duration(max(b.cfg.Settings.KeyDelayMs, 20)+60) * time.Millisecond
	for i := 0; i < times; i++ {
		win.KeyDown(key)
		time.Sleep(45 * time.Millisecond)
		win.KeyUp(key)
		if err := b.sleep(gap); err != nil {
			return err
		}
	}
	return nil
}

// shiftLockShown looks for Roblox's blue Shift Lock icon in the bottom-left corner (Natro's check).
func (b *bot) shiftLockShown() bool {
	on := b.see("shiftlock", 5, b.e.Rect.H-54, 50, 50, 2)
	if on {
		b.shiftSeen = true
	}
	return on
}

// setShiftLock turns Roblox's Shift Lock on or off with Left Shift (Natro's nm_setShiftLock).
// When the icon can be seen Lune goes by it; otherwise it goes by what it pressed itself.
// Shift Lock has to be allowed in Roblox's settings ("Shift Lock Switch") for this to work.
func (b *bot) setShiftLock(on bool) {
	cur := b.shiftOn
	if b.shiftLockShown() || b.shiftSeen {
		cur = b.shiftLockShown()
	}
	if cur != on {
		win.KeyDown(kLShift)
		time.Sleep(45 * time.Millisecond)
		win.KeyUp(kLShift)
		time.Sleep(150 * time.Millisecond)
	}
	b.shiftOn = on
	if on && !b.shiftLockShown() && b.shiftSeen {
		b.e.Log("warn", "Shift Lock didn't turn on. Check that Shift Lock Switch is on in Roblox's settings.")
	}
}

// hold presses keys for a number of tiles at the configured move speed (Natro's legacy Walk).
func (b *bot) hold(tiles float64, keys ...string) error {
	held := map[string]bool{}
	for _, k := range keys {
		win.KeyDown(k)
		held[k] = true
	}
	err := b.walk(b.ctx, tiles, held)
	win.KeyUp(keys...)
	return err
}

// ---------- running Natro scripts ----------

// mover runs a Natro path or pattern script and owns the keys it holds.
type mover struct {
	b        *bot
	ctx      context.Context
	held     map[string]bool
	keyDelay time.Duration
}

func (b *bot) newMover(ctx context.Context) *mover {
	return &mover{b: b, ctx: ctx, held: map[string]bool{}}
}

func (m *mover) release() {
	for k := range m.held {
		win.KeyUp(k)
	}
	m.held = map[string]bool{}
}

func (m *mover) Send(s string) error {
	evs, err := ahk.ParseSend(s)
	if err != nil {
		return err
	}
	for _, ev := range evs {
		if m.ctx.Err() != nil {
			return ErrStopped
		}
		if _, ok := win.ScanCode(ev.Key); !ok {
			m.b.e.Log("warn", "Path pressed an unknown key: "+ev.Key)
			continue
		}
		switch ev.Action {
		case "down":
			win.KeyDown(ev.Key)
			m.held[ev.Key] = true
		case "up":
			win.KeyUp(ev.Key)
			delete(m.held, ev.Key)
		default:
			for i := 0; i < ev.Count; i++ {
				win.KeyDown(ev.Key)
				time.Sleep(15 * time.Millisecond)
				win.KeyUp(ev.Key)
				gap := max(m.keyDelay, 20*time.Millisecond)
				if err := m.b.wait(m.ctx, gap, m.held); err != nil {
					return err
				}
			}
		}
		if m.keyDelay > 0 && ev.Action != "tap" {
			if err := m.b.wait(m.ctx, m.keyDelay, m.held); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *mover) Walk(tiles float64) error {
	return m.b.walk(m.ctx, tiles, m.held)
}

func (m *mover) Sleep(ms float64) error {
	return m.b.wait(m.ctx, time.Duration(ms*float64(time.Millisecond)), m.held)
}

func (m *mover) SetKeyDelay(ms float64) {
	m.keyDelay = time.Duration(min(max(ms, 0), 1000) * float64(time.Millisecond))
}

func (m *mover) Call(name string, args []ahk.Value) (ahk.Value, bool, error) {
	switch name {
	case "nm_gotoramp":
		return "", true, m.b.gotoRamp()
	case "nm_gotocannon":
		return "", true, m.b.gotoCannon()
	}
	return nil, false, nil
}

func (b *bot) scriptVars(extra map[string]ahk.Value) map[string]ahk.Value {
	travel := "Walk"
	if b.cfg.Gather.Travel == "cannon" {
		travel = "Cannon"
	}
	v := map[string]ahk.Value{
		"FwdKey": kFwd, "LeftKey": kLeft, "BackKey": kBack, "RightKey": kRight,
		"RotLeft": kRotLeft, "RotRight": kRotRight, "RotUp": kRotUp, "RotDown": kRotDown,
		"ZoomIn": kZoomIn, "ZoomOut": kZoomOut, "SC_E": kE, "SC_R": kR, "SC_Esc": kEsc, "SC_Enter": kEnter,
		"SC_Space": kSpace, "SC_LShift": kLShift, "SC_1": k1,
		"TCFBKey": kFwd, "AFCFBKey": kBack, "TCLRKey": kLeft, "AFCLRKey": kRight,
		"MoveMethod": travel, "HiveSlot": float64(b.cfg.Settings.HiveSlot), "HiveBees": float64(b.cfg.Gather.HiveBees),
		"size": 1.0, "reps": 1.0, "facingcorner": 0.0, "digistops": 0.0,
	}
	for k, x := range extra {
		v[k] = x
	}
	return v
}

// runScript runs Natro source synchronously and releases its keys afterwards.
func (b *bot) runScript(ctx context.Context, name, src string, vars map[string]ahk.Value) error {
	s, err := ahk.Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	m := b.newMover(ctx)
	defer m.release()
	if err := ahk.NewRunner(m, b.scriptVars(vars)).Run(s); err != nil {
		if errors.Is(err, ErrStopped) || ctx.Err() != nil {
			return ErrStopped
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ---------- hive ----------

// gotoRamp walks from the hive to the ramp (Natro's nm_gotoRamp).
func (b *bot) gotoRamp() error {
	b.hiveConfirmed = false
	if err := b.hold(5, kFwd); err != nil {
		return err
	}
	return b.hold(9.2*float64(b.cfg.Settings.HiveSlot)-4, kRight)
}

// gotoCannon walks along the wall to the red cannon and checks it's there (Natro's nm_gotoCannon).
func (b *bot) gotoCannon() error {
	w := b.e.Rect.W
	cannon := func() bool { return b.see("redcannon", w/2-200, b.offY, 400, 125, 2) || b.banner() }
	b.parkMouse()
	for attempt := 1; attempt <= 10; attempt++ {
		ctx, cancel := context.WithCancel(b.ctx)
		m := b.newMover(ctx)
		done := make(chan error, 1)
		go func() { // jump onto the wall edge, then keep sliding right
			defer func() {
				if r := recover(); r != nil {
					done <- fmt.Errorf("cannon walk: %v", r)
				}
			}()
			err := m.Send("{" + kSpace + " down}{" + kRight + " down}")
			if err == nil {
				err = m.Sleep(100)
			}
			if err == nil {
				err = m.Send("{" + kSpace + " up}")
			}
			if err == nil {
				err = m.Walk(2)
			}
			if err == nil {
				err = m.Send("{" + kFwd + " down}")
			}
			if err == nil {
				err = m.Walk(1.5)
			}
			if err == nil {
				err = m.Send("{" + kFwd + " up}")
			}
			if err == nil {
				<-ctx.Done() // right stays held until the cannon is found
			}
			done <- err
		}()
		found := false
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) && !found {
			if b.ctx.Err() != nil {
				cancel()
				m.release()
				return ErrStopped
			}
			found = cannon()
		}
		cancel()
		<-done
		m.release()
		if found { // make sure we didn't overrun it
			found = false
			for i := 0; i < 9; i++ {
				if err := b.sleep(500 * time.Millisecond); err != nil {
					return err
				}
				if cannon() {
					found = true
					break
				}
				if err := b.hold(1.5, kLeft); err != nil {
					return err
				}
			}
		}
		if found {
			return nil
		}
		b.e.Log("warn", fmt.Sprintf("Couldn't find the red cannon (try %d). Resetting.", attempt))
		if err := b.reset(false); err != nil {
			return err
		}
		if err := b.gotoRamp(); err != nil {
			return err
		}
	}
	return errors.New("couldn't reach the red cannon after 10 tries. Is Roblox frozen?")
}

// healthDead reads the health bar pixel (Natro's nm_HealthBar).
func (b *bot) healthDead() bool {
	r, g, bl := vision.Pixel(b.grab(b.e.Rect.W-100, 24, 50, 20), 25, 12)
	in := func(c uint8) bool { return c >= 0x4D && c <= 0x83 }
	return in(r) && in(g) && in(bl)
}

// setHiveCamera turns the camera to face your hive, which is the direction every Natro path starts
// from ("forward" walks to the hive's ledge, "right" heads for the ramp). This follows Natro's
// nm_SetHiveCameraDirection: after a reset the camera sits close behind you, so in the view looking
// away from the hive it is pressed into the hive and the bottom of the screen is solid hive orange.
// Natro finds that view and turns 180°. Lune takes all 8 views (45° each) first and picks the one
// with the most hive orange, so a stray orange object can't win, and falls back to the honeycomb
// itself if the camera is too far out to touch the hive.
func (b *bot) setHiveCamera() (bool, error) {
	w, h := b.e.Rect.W, b.e.Rect.H
	settle := time.Duration(300+b.cfg.Settings.KeyDelayMs) * time.Millisecond
	shots := make([]*image.RGBA, 0, 9)
	moved := 0.0
	for i := 0; i <= 8; i++ {
		if err := b.sleep(settle); err != nil {
			return false, err
		}
		img := b.grab(0, 0, w, h)
		if i > 0 {
			moved = max(moved, vision.Diff(shots[i-1], img, 8))
		}
		shots = append(shots, img)
		if i < 8 {
			if err := b.tap(kRotRight, 1); err != nil {
				return false, err
			}
		}
	}
	fail := func(why string) (bool, error) {
		path := saveDebug("hive-camera", montage(shots, 6))
		b.e.Log("warn", why+" Saved the 8 camera views to "+path)
		return false, nil
	}
	if moved < 3 {
		return fail("The camera didn't turn when Lune pressed the rotate key (.). Click into Roblox once, check Shift Lock is off, and that Roblox's camera keys aren't rebound.")
	}
	if full := vision.Diff(shots[0], shots[8], 8); full > 25 {
		b.e.Log("warn", fmt.Sprintf("After 8 turns the view didn't come back to the start (difference %.0f). Each press may not be 45°.", full))
	}
	face, info, ok := hiveFacing(shots[:8], b.offY)
	b.e.Log("info", info)
	if !ok {
		return fail("Couldn't tell which way the hive is.")
	}
	// 8 presses brought the camera back to view 0, so view N is N more presses
	if err := b.tap(kRotRight, face); err != nil {
		return false, err
	}
	return true, b.tap(kZoomOut, 5)
}

// detectSpawn looks for the spawn pad colours (Natro's nm_DetectSpawn).
func (b *bot) detectSpawn() (bool, error) {
	w, h := b.e.Rect.W, b.e.Rect.H
	if err := b.tap(kRotDown, 11); err != nil {
		return false, err
	}
	if err := b.tap(kRotUp, 5); err != nil {
		return false, err
	}
	for i := 0; i < 5; i++ {
		if err := b.tap(kZoomIn, 1); err != nil {
			return false, err
		}
		if err := b.sleep(50 * time.Millisecond); err != nil {
			return false, err
		}
	}
	need := w * w / 3200
	found := false
	for i := 0; i < 4 && !found; i++ {
		if err := b.sleep(250 * time.Millisecond); err != nil {
			return false, err
		}
		img := b.grab(0, 0, w, h/4)
		for _, name := range natro.Images("spawn.") {
			if vision.Count(img, vision.MustLoad(name), image.Rectangle{}, 5, need) >= need {
				found = true
				break
			}
		}
		if !found {
			if err := b.tap(kRotRight, 4); err != nil {
				return false, err
			}
		}
	}
	if err := b.tap(kRotUp, 2); err != nil {
		return false, err
	}
	for i := 0; i < 5; i++ {
		if err := b.tap(kZoomOut, 1); err != nil {
			return false, err
		}
		if err := b.sleep(50 * time.Millisecond); err != nil {
			return false, err
		}
	}
	return found, nil
}

// slotMoves are Natro's walks from the spawn pad to each hive slot.
var slotMoves = [][]struct {
	keys []string
	dist float64
}{
	{{[]string{kRight}, 4}, {[]string{kRight, kFwd}, 20}},
	{{[]string{kFwd, kRight}, 13}, {[]string{kFwd}, 6}},
	{{[]string{kFwd}, 20}, {[]string{kBack}, 4}},
	{{[]string{kLeft, kFwd}, 13}, {[]string{kFwd}, 6}},
	{{[]string{kLeft}, 4}, {[]string{kLeft, kFwd}, 20}},
	{{[]string{kLeft, kFwd}, 12}, {[]string{kLeft}, 13}, {[]string{kLeft, kFwd}, 10}},
}

// reset respawns at the hive and lines the camera up (Natro's nm_Reset). convert empties the backpack.
func (b *bot) reset(convert bool) error {
	for attempt := 1; !b.hiveConfirmed; attempt++ {
		if attempt > 10 {
			return errors.New("couldn't get back to the hive after 10 resets. Check that your hive slot is right in Settings")
		}
		if err := b.refresh(); err != nil {
			return err
		}
		win.ReleaseAll()
		win.Activate(b.e.Hwnd)
		b.findYOffset()
		b.parkMouse()
		b.setShiftLock(false) // the camera checks need it off
		b.e.Log("info", fmt.Sprintf("Resetting character (try %d)", attempt))
		b.e.status("Resetting", fmt.Sprintf("Character %d", attempt), "", nil, false)

		delay := time.Duration(250+b.cfg.Settings.KeyDelayMs) * time.Millisecond
		for _, k := range []string{kEsc, kR, kEnter} {
			win.KeyDown(k)
			time.Sleep(30 * time.Millisecond)
			win.KeyUp(k)
			if err := b.sleep(delay); err != nil {
				return err
			}
		}
		// wait for the health bar to empty, then fill again
		n := 0
		for i := 0; n < 2 && i < 80; i++ {
			if err := b.sleep(100 * time.Millisecond); err != nil {
				return err
			}
			dead := b.see("emptyhealth", 0, 0, b.e.Rect.W, 50, 10) || b.healthDead()
			if dead == (n == 0) {
				n++
			}
		}
		if err := b.sleep(time.Duration(2000+1000*attempt) * time.Millisecond); err != nil {
			return err
		}

		if b.atHive() {
			b.e.Log("info", "At the hive")
		} else {
			b.e.Log("info", "Not at the hive yet. Looking for the spawn pad")
		}
		if !b.atHive() {
			spawn, err := b.detectSpawn()
			if err != nil {
				return err
			}
			if spawn {
				b.e.Log("info", fmt.Sprintf("Walking from the spawn pad to hive slot %d", b.cfg.Settings.HiveSlot))
				if err := b.tap(kZoomOut, 8); err != nil {
					return err
				}
				for _, mv := range slotMoves[b.cfg.Settings.HiveSlot-1] {
					if err := b.hold(mv.dist, mv.keys...); err != nil {
						return err
					}
				}
				if err := b.sleep(500 * time.Millisecond); err != nil {
					return err
				}
				b.hiveConfirmed = b.atHive()
				continue
			}
		}
		ok, err := b.setHiveCamera()
		if err != nil {
			return err
		}
		b.hiveConfirmed = ok
		if !ok {
			b.e.Log("warn", "Couldn't line up with the hive. Trying again.")
		}
	}
	if convert {
		return b.convert()
	}
	return nil
}

// findHiveSlot slides left along the hives until the E prompt shows (Natro's nm_findHiveSlot).
func (b *bot) findHiveSlot() (bool, error) {
	b.parkMouse()
	ok := b.confirmAtHive()
	if !ok {
		win.KeyDown(kLeft)
		end := time.Now().Add(15 * time.Second)
		for time.Now().Before(end) && !ok {
			if err := b.e.Check(b.ctx); err != nil {
				win.KeyUp(kLeft)
				return false, err
			}
			ok = b.confirmAtHive()
		}
		win.KeyUp(kLeft)
	}
	if !ok {
		return false, nil
	}
	for i := 0; i < 9; i++ { // check we didn't slide past it
		if err := b.sleep(500 * time.Millisecond); err != nil {
			return false, err
		}
		if b.confirmAtHive() {
			return true, nil
		}
		if err := b.hold(1.5, kRight); err != nil {
			return false, err
		}
	}
	return false, nil
}

// convert makes honey at the hive until the backpack is empty (Natro's nm_convert, without balloons).
func (b *bot) convert() error {
	makeHoney, ok := b.eButton()
	if !b.hiveConfirmed || !ok {
		return nil
	}
	press := func() {
		win.KeyDown(kE)
		time.Sleep(100 * time.Millisecond)
		win.KeyUp(kE)
	}
	b.pack.Reset()
	if b.readPack() == 0 {
		if err := b.sleep(time.Second); err != nil {
			return err
		}
		if b.readPack() == 0 {
			return nil
		}
	}
	if makeHoney {
		press()
	}
	b.e.Log("info", "Converting honey")
	b.e.status("Converting", "Backpack", "", b.e.honeyImage(true, true), false)
	start := time.Now()
	last, lastDrop := b.readPack(), time.Now()
	for time.Since(start) < 5*time.Minute {
		if err := b.sleep(time.Second); err != nil {
			return err
		}
		if err := b.refresh(); err != nil {
			return err
		}
		pct := b.readPack()
		if pct == 0 {
			break
		}
		if pct < last {
			last, lastDrop = pct, time.Now()
		}
		// pressing E toggles making honey, so only press again when the backpack has stopped emptying
		if time.Since(lastDrop) > 12*time.Second {
			makeHoney, ok := b.eButton()
			if !ok {
				break
			}
			if makeHoney {
				press()
			}
			lastDrop = time.Now()
		}
	}
	b.e.Log("done", fmt.Sprintf("Converted in %s", time.Since(start).Round(time.Second)))
	b.e.status("Converting", "Backpack Emptied", "Time: "+clock(time.Since(start)), nil, false)
	return nil
}

// ---------- field ----------

// move holds keys for ms milliseconds scaled to move speed 18 (Natro's nm_Move with MoveSpeedFactor).
func (b *bot) move(ms float64, keys ...string) error {
	factor := math.Round(18/b.moveSpeed()*100) / 100
	held := map[string]bool{}
	for _, k := range keys {
		win.KeyDown(k)
		held[k] = true
	}
	err := b.wait(b.ctx, time.Duration(ms*factor*float64(time.Millisecond)), held)
	win.KeyUp(keys...)
	return err
}

func (b *bot) jumpSprinkler(jumpDelay *time.Duration) error {
	w, h := b.e.Rect.W, b.e.Rect.H
	for i := 0; i < 3; i++ {
		win.KeyDown(kSpace)
		if err := b.sleep(*jumpDelay); err != nil {
			win.KeyUp(kSpace)
			return err
		}
		win.KeyDown(k1)
		time.Sleep(20 * time.Millisecond)
		win.KeyUp(k1, kSpace)
		if err := b.sleep(500 * time.Millisecond); err != nil {
			return err
		}
		img := b.grab(w-356, h-326, 340, 300)
		switch {
		case vision.Has(img, vision.MustLoad("standing"), image.Rectangle{}, 20): // jumped too high
			*jumpDelay = max(*jumpDelay-50*time.Millisecond, 100*time.Millisecond)
		case vision.Has(img, vision.MustLoad("thisclose"), image.Rectangle{}, 20): // not high enough
			*jumpDelay = min(*jumpDelay+50*time.Millisecond, 500*time.Millisecond)
		default:
			return b.sleep(600*time.Millisecond - *jumpDelay)
		}
		if err := b.sleep(600*time.Millisecond - *jumpDelay); err != nil {
			return err
		}
	}
	return nil
}

// setSprinkler walks to the sprinkler spot and places sprinkler(s) (Natro's nm_setSprinkler).
func (b *bot) setSprinkler(field, loc string, dist float64) error {
	typ := b.cfg.Gather.SprinklerType
	if typ == "none" {
		return nil
	}
	size, ok := fieldSize[strings.ToLower(field)]
	if !ok {
		return nil
	}
	flen, fwid := size[0]*dist/10, size[1]*dist/10
	l := strings.ToLower(loc)
	if strings.Contains(l, "upper") {
		if err := b.move(flen, kFwd); err != nil {
			return err
		}
	} else if strings.Contains(l, "lower") {
		if err := b.move(flen, kBack); err != nil {
			return err
		}
	}
	if strings.Contains(l, "left") {
		if err := b.move(fwid, kLeft); err != nil {
			return err
		}
	} else if strings.Contains(l, "right") {
		if err := b.move(fwid, kRight); err != nil {
			return err
		}
	}
	if l == "center" {
		if err := b.sleep(time.Second); err != nil {
			return err
		}
	}
	if typ == "basic" || typ == "supreme" {
		return b.tap(k1, 1)
	}
	jd := 200 * time.Millisecond
	if err := b.jumpSprinkler(&jd); err != nil {
		return err
	}
	upper, left := strings.Contains(l, "upper"), strings.Contains(l, "left")
	pick := func(cond bool, a, c string) string {
		if cond {
			return a
		}
		return c
	}
	// second sprinkler (silver, golden, diamond)
	if err := b.move(1000, pick(upper, kBack, kFwd)); err != nil {
		return err
	}
	if err := b.sleep(500 * time.Millisecond); err != nil {
		return err
	}
	if err := b.jumpSprinkler(&jd); err != nil {
		return err
	}
	if typ == "silver" {
		return b.move(1000, pick(upper, kFwd, kBack))
	}
	// third (golden, diamond)
	if err := b.move(1000, pick(left, kRight, kLeft)); err != nil {
		return err
	}
	if err := b.sleep(500 * time.Millisecond); err != nil {
		return err
	}
	if err := b.jumpSprinkler(&jd); err != nil {
		return err
	}
	if typ == "golden" {
		return b.move(1400, pick(upper, kFwd, kBack), pick(left, kLeft, kRight))
	}
	// fourth (diamond)
	if err := b.move(1000, pick(upper, kFwd, kBack)); err != nil {
		return err
	}
	if err := b.sleep(500 * time.Millisecond); err != nil {
		return err
	}
	if err := b.jumpSprinkler(&jd); err != nil {
		return err
	}
	return b.move(1000, pick(left, kLeft, kRight))
}

// gather runs one gather trip for a slot. Returns why it ended.
func (b *bot) gather(p gatherPlan) (string, error) {
	gtf, err := natro.Path("gtf", p.field)
	if err != nil {
		return "", err
	}
	pattern, err := patterns.Get(p.pattern)
	if err != nil {
		return "", err
	}
	b.e.Log("info", fmt.Sprintf("Traveling to %s", p.field))
	b.e.status("Traveling", p.field, "", nil, false)
	b.hiveConfirmed = false
	if err := b.runScript(b.ctx, "path to "+p.field, gtf, nil); err != nil {
		return "", err
	}
	if err := b.refresh(); err != nil {
		return "", err
	}
	if err := b.setSprinkler(p.field, p.sprinkler, p.dist); err != nil {
		return "", err
	}
	rot := map[string]string{"left": kRotLeft, "right": kRotRight}[strings.ToLower(p.camera)]
	if rot != "" && p.turns > 0 {
		if err := b.tap(rot, p.turns); err != nil {
			return "", err
		}
	}
	b2f := map[bool]float64{true: 1, false: 0}
	vars := map[string]ahk.Value{"size": p.size, "reps": p.reps, "facingcorner": b2f[facingCorner(p)], "digistops": b2f[p.digiStops]}
	if p.invertFB {
		vars["TCFBKey"], vars["AFCFBKey"] = kBack, kFwd
	}
	if p.invertLR {
		vars["TCLRKey"], vars["AFCLRKey"] = kRight, kLeft
	}
	b.e.Log("info", fmt.Sprintf("Gathering in %s: %s pattern, up to %d min or %d%% backpack", p.field, p.pattern, p.minutes, p.until))
	detail := fmt.Sprintf("Limit %s - %s - %s - %s %g", clock(time.Duration(p.minutes)*time.Minute), p.pattern, sizeName(p.size), title(p.sprinkler), p.dist)
	if b.why != "" {
		detail += "\n\n" + title(b.why)
	}
	b.e.status("Gathering", p.field, detail, b.e.honeyImage(true, false), false)

	limit := time.Duration(p.minutes) * time.Minute
	start := time.Now()
	paused := time.Duration(0)
	reason := ""
	b.pack.Reset()
	b.parkMouse()
	if p.shiftLock { // Natro's "Gather w/Shift-Lock" (Kettle and other patterns are made for it)
		b.e.Log("info", "Turning Shift Lock on for this pattern")
		b.setShiftLock(true)
		defer b.setShiftLock(false)
	}
	if p.fieldDrift && b.cfg.Gather.SprinklerType != "supreme" && !b.driftWarned {
		b.driftWarned = true
		b.e.Log("warn", "Field drift fix looks for the Supreme Saturator's blue, and your sprinkler is set to "+title(b.cfg.Gather.SprinklerType)+", so it may not find anything.")
	}
	resumes := b.e.resumeCount()
	for reason == "" {
		if time.Since(start)-paused >= limit {
			reason = "time limit"
			break
		}
		win.MouseDown()
		ctx, cancel := context.WithCancel(b.ctx)
		done := make(chan error, 1)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					done <- fmt.Errorf("%s pattern: %v", p.pattern, r)
				}
			}()
			done <- b.runScript(ctx, p.pattern+" pattern", pattern, vars)
		}()
		tick := time.NewTicker(time.Second)
	watch:
		for {
			select {
			case err := <-done:
				tick.Stop()
				cancel()
				if err != nil {
					win.MouseUp()
					return "", err
				}
				break watch
			case <-tick.C:
				if b.e.paused() {
					t := time.Now()
					if err := b.e.Check(b.ctx); err != nil {
						break // the pattern goroutine sees the stop too
					}
					paused += time.Since(t)
				}
				if rc := b.e.resumeCount(); rc != resumes { // pausing let go of the mouse: hold it again
					resumes = rc
					win.Activate(b.e.Hwnd)
					win.MouseDown()
				}
				if err := b.refresh(); err != nil {
					cancel()
					<-done
					tick.Stop()
					win.MouseUp()
					return "", err
				}
				if pct := b.readPack(); pct >= p.until-2 {
					reason = fmt.Sprintf("backpack %d%%", pct)
				} else if time.Since(start)-paused >= limit {
					reason = "time limit"
				}
				if reason != "" {
					cancel()
					<-done
					tick.Stop()
					break watch
				}
			}
		}
		win.MouseUp()
		if b.ctx.Err() != nil {
			return "", ErrStopped
		}
		if reason == "" && p.fieldDrift {
			if err := b.fixDrift(); err != nil {
				return "", err
			}
		}
	}
	if rot != "" && p.turns > 0 { // turn the camera back
		back := map[string]string{kRotLeft: kRotRight, kRotRight: kRotLeft}[rot]
		if err := b.tap(back, p.turns); err != nil {
			return "", err
		}
	}
	return reason, nil
}

// fixDrift walks back towards the Supreme Saturator until it's in the middle of the screen
// (Natro's nm_fieldDriftCompensation): holding the mouse so you keep collecting, at most 6 seconds,
// and stopping if the saturator stays out of sight for half a second.
func (b *bot) fixDrift() error {
	r := b.e.Rect
	box := driftBox(r.W, r.H)
	find := func() (int, int, bool) {
		img := b.grab(0, b.offY+driftTop, r.W, r.H-b.offY-driftTop)
		if img == nil {
			return 0, 0, false
		}
		p, ok := locateSaturator(img)
		return p.X, driftTop + p.Y, ok // Natro's coordinates: x in the client, y from the top offset
	}
	x, y, ok := find()
	if !ok {
		return nil
	}
	dx, dy := driftDir(x, y, box)
	if dx == 0 && dy == 0 {
		return nil
	}
	keyH := map[int]string{-1: kLeft, 1: kRight}
	keyV := map[int]string{-1: kFwd, 1: kBack}
	held := map[string]bool{}
	press := func() {
		for _, k := range []string{keyH[dx], keyV[dy]} {
			if k != "" && !held[k] {
				win.KeyDown(k)
				held[k] = true
			}
		}
	}
	releaseAll := func() {
		for k := range held {
			win.KeyUp(k)
		}
		held = map[string]bool{}
	}
	win.MouseDown()
	defer win.MouseUp()
	defer releaseAll()
	press()
	start := time.Now()
	for i := 0; i < 300; i++ {
		// let go of an axis once the saturator has crossed into the box on it
		if (dx == -1 && x >= box.Min.X) || (dx == 1 && x <= box.Max.X) {
			win.KeyUp(keyH[dx])
			delete(held, keyH[dx])
			dx = 0
		}
		if (dy == -1 && y >= box.Min.Y) || (dy == 1 && y <= box.Max.Y) {
			win.KeyUp(keyV[dy])
			delete(held, keyV[dy])
			dy = 0
		}
		if dx == 0 && dy == 0 {
			break
		}
		if err := b.wait(b.ctx, 20*time.Millisecond, held); err != nil {
			return err
		}
		if x, y, ok = find(); !ok { // lost it (a token or bee in the way): wait a moment
			releaseAll()
			for j := 0; j < 25 && !ok; j++ {
				if err := b.wait(b.ctx, 20*time.Millisecond, nil); err != nil {
					return err
				}
				x, y, ok = find()
			}
			if !ok {
				break
			}
			press()
		}
	}
	b.e.Log("info", fmt.Sprintf("Field drift: walked back to the saturator (%.1fs)", time.Since(start).Seconds()))
	return nil
}

// goHome returns to the hive after gathering, then converts.
func (b *bot) goHome(field, ret string) error {
	if ret == "walk" {
		wf, err := natro.Path("wf", field)
		if err != nil {
			return err
		}
		b.e.Log("info", "Walking back to the hive")
		b.e.status("Traveling", "Hive", "", nil, false)
		if err := b.runScript(b.ctx, "path from "+field, wf, nil); err != nil {
			return err
		}
		ok, err := b.findHiveSlot()
		if err != nil {
			return err
		}
		if ok {
			b.hiveConfirmed = true
			return b.convert()
		}
		b.e.Log("warn", "Didn't end up at the hive. Resetting instead.")
	}
	b.hiveConfirmed = false
	return b.reset(true)
}

// gatherLoop is the main macro loop: cycles through the enabled gather slots forever.
func (e *Engine) gatherLoop(ctx context.Context, cfg config.Config) error {
	var slots []config.Slot
	for _, s := range cfg.Gather.Slots {
		if s.Field != "None" {
			slots = append(slots, s)
		}
	}
	if len(slots) == 0 && len(enabledGivers(cfg)) == 0 {
		return errors.New("no gather field picked. Choose one on Macro → Gather, or turn on a quest in Macro → Quests")
	}
	b := &bot{e: e, ctx: ctx, cfg: cfg}
	if err := b.refresh(); err != nil {
		return err
	}
	b.findYOffset()
	e.Log("info", fmt.Sprintf("Hive slot %d, move speed %g, %s travel, %s sprinkler", cfg.Settings.HiveSlot, cfg.Settings.MoveSpeed, cfg.Gather.Travel, cfg.Gather.SprinklerType))
	for {
		if err := e.Check(ctx); err != nil {
			return err
		}
		if err := b.reset(true); err != nil {
			return err
		}
		var slot config.Slot
		why := ""
		if qs, reason, ok, err := b.questField(cfg, slots); err != nil {
			return err
		} else if ok {
			slot, why = qs, reason
		} else if len(slots) > 0 {
			slot = slots[e.slotIdx%len(slots)]
			e.slotIdx++ // kept on the engine so a watchdog restart moves on to the next field
		} else {
			e.Log("info", "No quest needs gathering right now and no gather field is set. Checking again in 5 minutes.")
			e.idle.Store(true)
			err := b.sleep(5 * time.Minute)
			e.idle.Store(false)
			if err != nil {
				return err
			}
			continue
		}
		p := planFor(slot, cfg)
		e.OnField(p.field, why)
		if why != "" {
			e.Log("info", fmt.Sprintf("Gathering in %s for the %s", p.field, why))
		}
		start := time.Now()
		b.why = why
		reason, err := b.gather(p)
		if err != nil {
			return err
		}
		e.Log("done", fmt.Sprintf("Gathered in %s for %s (%s)", p.field, time.Since(start).Round(time.Second), reason))
		e.status("Gathering", "Ended", fmt.Sprintf("Time %s - %s - Return: %s", clock(time.Since(start)), endReason(reason), title(p.ret)), nil, false)
		e.OnField("", "")
		if err := b.goHome(p.field, p.ret); err != nil {
			return err
		}
	}
}
