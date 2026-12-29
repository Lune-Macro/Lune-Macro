//go:build windows

package engine

// Quests: reading the quest log with Windows OCR, walking to quest givers, and picking the field
// to gather for them. Ported from Natro Macro's quest code (nm_QuestRotate, nm_*QuestProg,
// nm_gotoQuestgiver) and the Spirit Bear quest mode in Jaxman's Natro fork.

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"time"

	"lune/internal/config"
	"lune/internal/natro"
	"lune/internal/ocr"
	"lune/internal/quests"
	"lune/internal/vision"
	"lune/internal/win"
)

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

// The Quest Menu (BSS, late 2026): the second icon under the top bar opens it on the left of the
// screen. Each quest is a header ("Polar Bear's Beesmas Feast") with goal bars whose text ends in
// their progress. Ticked quests stay pinned on the left while the menu is closed. Lune reads both
// with Windows OCR and quests.ParseMenu: the pinned list first (no clicks), and the full menu only
// when an enabled giver isn't pinned.

// listLines OCRs the left strip where the menu and the pinned list are, top to bottom.
func (b *bot) listLines() []string {
	h := b.e.Rect.H
	top := b.offY + 100
	img := b.grab(0, top, 340, max(100, h-top-130)) // stop above the hotbar
	ls := ocr.Read(img, 2)
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].Y < ls[j].Y })
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Text)
	}
	return out
}

// menuOpen: the menu's title "Quest Menu" is on screen.
func menuOpen(lines []string) bool {
	for _, l := range lines {
		t := strings.ToLower(strings.TrimSpace(l))
		if strings.Contains(t, "quest menu") || (len(t) <= 14 && quests.Lev(t, "quest menu") <= 2) {
			return true
		}
	}
	return false
}

func (b *bot) clickMenu(x int) {
	r := b.e.Rect
	win.Click(r.X+x, r.Y+b.offY+120)
	time.Sleep(80 * time.Millisecond)
	b.parkMouse()
}

// scrollMenu scrolls the open menu (positive = up).
func (b *bot) scrollMenu(notches int, pause time.Duration) {
	r := b.e.Rect
	win.MouseMove(r.X+150, r.Y+b.offY+300)
	step := 1
	if notches < 0 {
		step, notches = -1, -notches
	}
	for i := 0; i < notches; i++ {
		win.Scroll(step)
		time.Sleep(pause)
	}
}

// readMenu reads the whole open menu, scrolling from the top to the bottom.
func (b *bot) readMenu() map[quests.Giver]quests.Quest {
	b.scrollMenu(40, 15*time.Millisecond)
	_ = b.sleep(400 * time.Millisecond)
	var all []quests.MenuQuest
	prev := ""
	for step := 0; step < 25 && b.ctx.Err() == nil; step++ {
		lines := b.listLines()
		all = append(all, quests.ParseMenu(lines)...)
		joined := strings.Join(lines, "\n")
		if joined == prev {
			break // didn't move: the bottom
		}
		prev = joined
		b.scrollMenu(-4, 30*time.Millisecond)
		_ = b.sleep(450 * time.Millisecond)
	}
	b.parkMouse()
	return quests.MenuToQuests(all)
}

// readQuests reads every enabled giver's quest. A giver missing from the result means Lune isn't
// sure (the menu couldn't be read); Found=false means the menu was read and has no quest from them.
func (b *bot) readQuests(givers []quests.Giver) map[quests.Giver]quests.Quest {
	out := map[quests.Giver]quests.Quest{}
	if !ocr.Available() {
		b.e.Log("warn", "Windows OCR isn't available, so Lune can't read quests.")
		return out
	}
	lines := b.listLines()
	open := menuOpen(lines)
	got := quests.MenuToQuests(quests.ParseMenu(lines))
	missing := 0
	for _, g := range givers {
		if q, ok := got[g]; !ok || len(q.Goals) == 0 || q.Cut() { // not pinned, goals unreadable, or cut off
			missing++
		}
	}
	sure := false
	if missing > 0 { // something isn't pinned: read the full menu
		opened := false
		if !open {
			// another menu (Bees, Settings...) may already be open, and a click on a button right
			// after the camera stops can be missed, so try a few times
			for try := 0; try < 3 && !open; try++ {
				b.clickMenu(85)
				_ = b.sleep(700 * time.Millisecond)
				b.logShot = b.grab(0, 0, b.e.Rect.W, b.e.Rect.H)
				ls := b.listLines()
				// the title can be missed by OCR: more quests showing than were pinned means it's open too
				open, opened = menuOpen(ls) || len(quests.ParseMenu(ls)) > len(quests.ParseMenu(lines)), true
			}
		}
		if open {
			for g, q := range b.readMenu() {
				if old, ok := got[g]; !ok || len(q.Goals) > len(old.Goals) || (old.Cut() && !q.Cut() && len(q.Goals) >= len(old.Goals)) {
					got[g] = q
				}
			}
			sure = true
			if opened {
				b.clickMenu(85)
				_ = b.sleep(500 * time.Millisecond)
				if menuOpen(b.listLines()) { // still open: the first click missed
					b.clickMenu(85)
					_ = b.sleep(500 * time.Millisecond)
				}
			}
		} else {
			path := saveDebug("questmenu-not-open", b.logShot)
			b.e.Log("warn", "Couldn't open the Quest Menu (no \"Quest Menu\" title after clicking its button), so only pinned quests are used. Saved the view to "+path)
		}
	}
	for _, g := range givers {
		if q, ok := got[g]; ok && q.Found && len(q.Goals) == 0 && !b.questDumped[g] {
			if b.questDumped == nil {
				b.questDumped = map[quests.Giver]bool{}
			}
			b.questDumped[g] = true
			shot := b.grab(0, 0, b.e.Rect.W, b.e.Rect.H)
			path := saveDebug("quest-no-goals", shot)
			_ = os.WriteFile(strings.TrimSuffix(path, ".png")+".txt", []byte(strings.Join(b.listLines(), "\n")), 0o644)
			b.e.Log("warn", fmt.Sprintf("Found %s's quest %q but couldn't read its goals. Saved the view and the text read to %s (.txt)", g.Name(), q.Name, path))
		}
		if q, ok := got[g]; ok {
			q.Read = time.Now()
			out[g] = q
		} else if sure {
			out[g] = quests.Quest{Giver: g, Read: time.Now()}
		} else {
			continue
		}
		b.e.Log("info", out[g].Summary())
	}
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
		e.status("Traveling", g.Name(), title(reason), nil, false)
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
			if q.Found && q.Done() && (!nq.Found || nq.Name != q.Name) {
				e.status("Completed", fmt.Sprintf("%s Quest: %s", g.Name(), orNone(q.Name)), "", nil, cfg.Webhook.QuestPings)
			}
			if nq.Found && (!q.Found || q.Done()) && !nq.Done() {
				e.Log("done", fmt.Sprintf("New %s quest: %s", g.Name(), orNone(nq.Name)))
				e.status("Starting", fmt.Sprintf("%s Quest: %s", g.Name(), orNone(nq.Name)), goalLines(nq), nil, false)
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
