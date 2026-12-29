//go:build windows

package engine

// Quests: reading the quest log with Windows OCR, walking to quest givers, and picking the field
// to gather for them. Ported from Natro Macro's quest code (nm_QuestRotate, nm_*QuestProg,
// nm_gotoQuestgiver) and the Spirit Bear quest mode in Jaxman's Natro fork.

import (
	"fmt"
	"image"
	"strings"
	"time"

	"lune/internal/config"
	"lune/internal/natro"
	"lune/internal/ocr"
	"lune/internal/quests"
	"lune/internal/vision"
	"lune/internal/win"
)

// Quest log layout in pixels (Natro's QuestBarGapSize / QuestBarSize / QuestBarInset).
const (
	qGap   = 10
	qBar   = 50
	qInset = 16
	qWidth = 306
)

type rgb struct{ r, g, b int }

var (
	qBorder = rgb{0x96, 0xC3, 0xDE} // border and gaps
	qTitle  = rgb{0xE5, 0xF0, 0xF7} // title bar
	qText   = rgb{0x1B, 0x2A, 0x35} // writing
	qRed    = rgb{0xF4, 0x6C, 0x55} // progress bar of an unfinished goal
	qGreen  = rgb{0x6E, 0xFF, 0x60}
)

func near(r, g, b uint8, c rgb, tol int) bool {
	d := func(x uint8, y int) int {
		if v := int(x) - y; v < 0 {
			return -v
		} else {
			return v
		}
	}
	return d(r, c.r) <= tol && d(g, c.g) <= tol && d(b, c.b) <= tol
}

// enabledGivers lists the givers switched on in Macro → Quests.
func enabledGivers(cfg config.Config) []quests.Giver {
	q := cfg.Quests
	on := map[quests.Giver]bool{quests.Spirit: q.Spirit, quests.Polar: q.Polar, quests.Black: q.Black, quests.Brown: q.Brown,
		quests.Riley: q.Riley, quests.Bucko: q.Bucko, quests.Honey: q.Honey}
	var out []quests.Giver
	for _, g := range quests.All {
		if on[g] {
			out = append(out, g)
		}
	}
	return out
}

// questLogOpen: Natro checks the quest log's tab icon under the top bar.
func (b *bot) questLogOpen() bool {
	return b.see("questlog", 0, b.offY+72, 350, 80, 2) || b.questPanel()
}

// questPanel: the quest log's light-blue frame fills the left of the screen.
func (b *bot) questPanel() bool {
	img := b.grab(0, b.offY+160, qWidth, 300)
	n, hit := 0, 0
	for y := 0; y < img.Bounds().Dy(); y += 3 {
		for x := 0; x < img.Bounds().Dx(); x += 3 {
			i := img.PixOffset(x, y)
			n++
			if near(img.Pix[i], img.Pix[i+1], img.Pix[i+2], qBorder, 14) || near(img.Pix[i], img.Pix[i+1], img.Pix[i+2], qTitle, 10) {
				hit++
			}
		}
	}
	return hit*100 >= n*12
}

func (b *bot) clickMenu(x int) {
	r := b.e.Rect
	win.Click(r.X+x, r.Y+b.offY+120)
	time.Sleep(80 * time.Millisecond)
	b.parkMouse()
}

// openQuestLog clicks the quest log button (the second icon under the top bar) and checks it
// opened. It never clicks more than twice: clicking an open log closes it again, so blind
// retries just toggle it. The view right after the first click is kept for troubleshooting.
func (b *bot) openQuestLog() bool {
	if b.questLogOpen() {
		return true
	}
	b.logShot = nil
	for i := 0; i < 2; i++ {
		b.clickMenu(85)
		if err := b.sleep(700 * time.Millisecond); err != nil {
			return false
		}
		if b.questLogOpen() {
			return true
		}
		if i == 0 {
			b.logShot = b.grab(0, 0, b.e.Rect.W, b.e.Rect.H)
		}
	}
	return false
}

func (b *bot) closeQuestLog() {
	if b.questLogOpen() {
		b.clickMenu(85)
		_ = b.sleep(400 * time.Millisecond)
	}
}

// scrollLog scrolls the quest log (positive = up).
func (b *bot) scrollLog(notches int, pause time.Duration) {
	r := b.e.Rect
	win.MouseMove(r.X+30, r.Y+b.offY+200)
	step := 1
	if notches < 0 {
		step, notches = -1, -notches
	}
	for i := 0; i < notches; i++ {
		win.Scroll(step)
		time.Sleep(pause)
	}
}

// logLines OCRs the left strip of the screen where the quest log is.
func (b *bot) logLines() []ocr.Line {
	return ocr.Read(b.grab(0, 0, qWidth+4, b.e.Rect.H), 1)
}

// findAnchor looks for the giver on screen: its name for the named givers, a quest title for
// Spirit Bear. Returns the line's y, or -1.
func findAnchor(g quests.Giver, lines []ocr.Line) int {
	for _, l := range lines {
		t := strings.ToLower(l.Text)
		if g == quests.Spirit {
			if quests.IsSpiritTitle(l.Text) {
				return int(l.Y)
			}
			continue
		}
		name := strings.ToLower(g.Name())
		if strings.Contains(t, name) {
			return int(l.Y)
		}
		words := strings.Fields(t)
		for i := 0; i+1 < len(words); i++ {
			if quests.Lev(words[i]+" "+words[i+1], name) <= 2 {
				return int(l.Y)
			}
		}
	}
	return -1
}

// findGap finds the first title-bar gap (a long run of border colour) at or below y.
func (b *bot) findGap(from int) int {
	h := b.e.Rect.H
	if from >= h {
		return -1
	}
	img := b.grab(0, from, qWidth, h-from)
	for y := 0; y < img.Bounds().Dy(); y++ {
		run, best := 0, 0
		for x := 0; x < qWidth; x++ {
			i := img.PixOffset(x, y)
			if near(img.Pix[i], img.Pix[i+1], img.Pix[i+2], qBorder, 8) {
				run++
				best = max(best, run)
			} else {
				run = 0
			}
		}
		if best >= 190 {
			return from + y
		}
	}
	return -1
}

// barState reads a goal bar's progress colour (Natro's check, with a little tolerance).
func (b *bot) barState(barY int) quests.State {
	r, g, bl := vision.Pixel(b.grab(qInset+10, barY+5, 1, 1), 0, 0)
	switch {
	case near(r, g, bl, qRed, 12) || near(r, g, bl, qGreen, 12):
		return quests.Incomplete
	case near(r, g, bl, qBorder, 10) || near(r, g, bl, qTitle, 10) || near(r, g, bl, qText, 10):
		return quests.Unknown
	}
	return quests.Complete
}

// isBar: a goal bar starts with the border colour at its left edge (Natro's questbarinset).
func (b *bot) isBar(barY int) bool {
	img := b.grab(0, barY, 8, qBar-qGap)
	for x := 0; x < 8; x++ {
		ok := true
		for y := 0; y < 25; y++ {
			i := img.PixOffset(x, y)
			if !near(img.Pix[i], img.Pix[i+1], img.Pix[i+2], qBorder, 8) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// readQuest finds one giver's quest in the log and reads its goals.
func (b *bot) readQuest(g quests.Giver) quests.Quest {
	q := quests.Quest{Giver: g, Read: time.Now()}
	h := b.e.Rect.H
	b.scrollLog(50, 20*time.Millisecond)
	_ = b.sleep(400 * time.Millisecond)
	anchor := -1
	for step := 0; step < 60 && anchor < 0; step++ {
		if b.ctx.Err() != nil {
			return q
		}
		anchor = findAnchor(g, b.logLines())
		if anchor >= 0 {
			break
		}
		before := b.grab(5, b.offY+150, 290, min(500, h-b.offY-160))
		b.scrollLog(-1, 0)
		_ = b.sleep(450 * time.Millisecond)
		if vision.Diff(before, b.grab(5, b.offY+150, 290, min(500, h-b.offY-160)), 4) < 1 {
			break // bottom of the log
		}
	}
	if anchor < 0 {
		return q
	}
	// keep the quest's goals on screen: if it's low down, scroll a little and find it again
	for i := 0; i < 3 && anchor > h/2; i++ {
		b.scrollLog(-1, 0)
		_ = b.sleep(450 * time.Millisecond)
		if a := findAnchor(g, b.logLines()); a >= 0 {
			anchor = a
		}
	}
	b.parkMouse()
	q.Found = true

	// the title bar sits on top of a gap; for named givers the name is ~150px above it (Natro)
	gap := -1
	if g != quests.Spirit {
		gap = b.findGap(anchor + 150)
	}
	if gap < 0 {
		gap = b.findGap(anchor + 8)
	}
	if gap < 0 {
		return q
	}
	if table := g.Table(); table != nil {
		title := ocr.Text(b.grab(0, max(0, gap-34), qWidth, 34), 2)
		q.Name = quests.MatchName(g, title)
		if q.Name == "" { // the name can also be read from the lines near the anchor
			q.Name = quests.MatchName(g, ocr.Text(b.grab(0, anchor, qWidth, max(10, gap-anchor)), 1))
		}
		if q.Name != "" {
			q.Goals = quests.GoalsFromTable(table[q.Name])
			for i := range q.Goals {
				barY := gap + qGap + i*qBar
				if barY+qBar > h {
					break
				}
				q.Goals[i].State = b.barState(barY)
			}
			return q
		}
	}
	// read each bar's text (Spirit, Brown, Honey, or a quest Lune doesn't know by name)
	for i := 0; i < 16; i++ {
		barY := gap + qGap + i*qBar
		if barY+qBar > h || !b.isBar(barY) {
			break
		}
		text := strings.Join(strings.Fields(ocr.Text(b.grab(0, barY, qWidth-2, qBar-qGap), 2)), " ")
		kind, where := quests.Classify(text)
		if g == quests.Honey {
			kind, where = quests.Manual, ""
		}
		if text == "" {
			text = fmt.Sprintf("Goal %d", i+1)
		}
		q.Goals = append(q.Goals, quests.Goal{Text: text, Kind: kind, Where: where, State: b.barState(barY)})
	}
	if g == quests.Spirit {
		q.Name = fmt.Sprintf("%d goals", len(q.Goals))
	}
	return q
}

// readQuests reads every enabled giver's quest.
func (b *bot) readQuests(givers []quests.Giver) map[quests.Giver]quests.Quest {
	out := map[quests.Giver]quests.Quest{}
	if !ocr.Available() {
		b.e.Log("warn", "Windows OCR isn't available, so Lune can't read quests.")
		return out
	}
	if !b.openQuestLog() {
		shot := b.logShot
		if shot == nil {
			shot = b.grab(0, 0, b.e.Rect.W, b.e.Rect.H)
		}
		path := saveDebug("questlog-not-open", shot)
		b.e.Log("warn", "Couldn't tell if the quest log opened, so quests are skipped and your gather fields are used. Saved the view right after clicking the quest button to "+path)
		return out
	}
	for _, g := range givers {
		if b.ctx.Err() != nil {
			break
		}
		q := b.readQuest(g)
		out[g] = q
		b.e.Log("info", q.Summary())
	}
	b.closeQuestLog()
	return out
}

// visitGiver walks to a quest giver and talks to them (Natro's nm_gotoQuestgiver).
func (b *bot) visitGiver(g quests.Giver) (bool, error) {
	path, err := natro.Path("gtq", string(g))
	if err != nil {
		return false, err
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := b.reset(false); err != nil {
			return false, err
		}
		b.e.Log("info", "Going to "+g.Name())
		b.hiveConfirmed = false
		if err := b.runScript(b.ctx, "path to "+g.Name(), path, nil); err != nil {
			return false, err
		}
		for try := 0; try < 2; try++ {
			if err := b.sleep(500 * time.Millisecond); err != nil {
				return false, err
			}
			if _, ok := b.eButton(); !ok {
				continue
			}
			win.KeyDown(kE)
			time.Sleep(100 * time.Millisecond)
			win.KeyUp(kE)
			if err := b.sleep(2 * time.Second); err != nil {
				return false, err
			}
			b.clickDialog()
			b.e.Log("done", "Talked to "+g.Name())
			return true, nil
		}
		b.e.Log("warn", fmt.Sprintf("Couldn't find %s (try %d)", g.Name(), attempt))
	}
	return false, nil
}

// clickDialog clicks through the giver's speech bubbles (Natro clicks while its dialog arrow shows).
func (b *bot) clickDialog() {
	r := b.e.Rect
	seen := false
	for i := 0; i < 120 && b.ctx.Err() == nil; i++ {
		img := b.grab(r.W/2-50, 2*r.H/3, 100, r.H/3)
		p, ok := vision.Find(img, vision.MustLoad("dialog"), image.Rectangle{}, 10)
		y := r.Y + 2*r.H/3 + r.H/6
		if ok {
			seen = true
			y = r.Y + 2*r.H/3 + p.Y - 15
		} else if seen || i >= 25 {
			break // dialog finished (or Natro's arrow never matched: 25 blind clicks is plenty)
		}
		win.Click(r.X+r.W/2, y)
		time.Sleep(250 * time.Millisecond)
	}
	b.parkMouse()
}

// questField reads quests, visits givers that need it, and returns the slot to gather for quests
// (ok false when quests have no field for now).
func (b *bot) questField(cfg config.Config, slots []config.Slot) (config.Slot, string, bool, error) {
	givers := enabledGivers(cfg)
	if len(givers) == 0 {
		return config.Slot{}, "", false, nil
	}
	e := b.e
	qs := b.readQuests(givers)
	visited := false
	for _, g := range append(quests.Order(cfg.Quests.Order == "polar_first"), quests.Honey) {
		q, ok := qs[g]
		if !ok || !quests.NeedsVisit(q, e.questVisit[g], time.Now()) {
			continue
		}
		reason := "to hand in the quest"
		if !q.Found {
			reason = "for a new quest"
		} else if q.OnlyManualLeft() {
			reason = "(only goals you do yourself are left)"
		}
		e.Log("info", fmt.Sprintf("Visiting %s %s", g.Name(), reason))
		e.questVisit[g] = time.Now()
		if _, err := b.visitGiver(g); err != nil {
			return config.Slot{}, "", false, err
		}
		visited = true
		if err := b.refresh(); err != nil {
			return config.Slot{}, "", false, err
		}
		again := b.readQuests([]quests.Giver{g})
		if nq, ok := again[g]; ok {
			if nq.Found && (!q.Found || q.Done()) && !nq.Done() {
				e.Log("done", fmt.Sprintf("New %s quest: %s", g.Name(), orNone(nq.Name)))
				e.questsDone++
			}
			qs[g] = nq
		}
	}
	e.setQuests(qs)
	for _, g := range givers {
		if q := qs[g]; q.Found {
			var manual []string
			for _, gl := range q.Left() {
				if gl.Kind != quests.Collect {
					manual = append(manual, gl.Text)
				}
			}
			if len(manual) > 0 && q.OnlyManualLeft() {
				e.Log("info", fmt.Sprintf("%s: Lune's part is done. Up to you: %s", g.Name(), strings.Join(manual, "; ")))
			}
		}
	}
	anyField := "Sunflower"
	if len(slots) > 0 {
		anyField = slots[0].Field
	}
	giver, field, goal := quests.Pick(qs, quests.Order(cfg.Quests.Order == "polar_first"), cfg.Gather.HiveBees, anyField)
	if visited {
		b.hiveConfirmed = false
		if err := b.reset(true); err != nil {
			return config.Slot{}, "", false, err
		}
	}
	if field == "" {
		return config.Slot{}, "", false, nil
	}
	// use the matching gather slot's settings if there is one (Natro does too), else field defaults
	slot := config.Slot{Field: field, Mode: "pattern", Pattern: "default", Size: "default", Minutes: 10, Backpack: 95,
		Camera: "default", Sprinkler: "default", InvertFB: "default", InvertLR: "default", Return: "default"}
	for _, s := range slots {
		if s.Field == field {
			slot = s
		}
	}
	why := fmt.Sprintf("%s quest: %s", giver.Name(), goal.Text)
	return slot, why, true, nil
}
