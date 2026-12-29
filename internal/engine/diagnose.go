//go:build windows

package engine

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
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

// DebugDir is where Lune keeps screenshots of what it saw when something failed.
func DebugDir() string { return filepath.Join(config.Dir(), "debug") }

// saveDebug writes an image for troubleshooting and keeps only the newest 30.
func saveDebug(name string, img image.Image) string {
	dir := DebugDir()
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, time.Now().Format("150405")+"-"+name+".png")
	f, err := os.Create(path)
	if err != nil {
		return ""
	}
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(f, img)
	f.Close()
	ents, _ := os.ReadDir(dir)
	sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
	if n := len(ents) - 30; n > 0 {
		for _, e := range ents[:n] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return path
}

// colourScore returns the best match count among Natro's colour patches (e.g. "hive.") and which one.
func colourScore(img *image.RGBA, prefix string, variation, need int) (best int, which string) {
	for _, name := range natro.Images(prefix) {
		c := vision.Count(img, vision.MustLoad(name), image.Rectangle{}, variation, need)
		if c > best {
			best, which = c, strings.TrimPrefix(name, prefix)
		}
	}
	return
}

// Diagnose checks every screen detection the gather loop uses, logs the results and saves a screenshot.
func (e *Engine) Diagnose() {
	if !e.Attach() {
		e.Log("error", "Roblox not found. Open Bee Swarm (not minimized) and try again.")
		return
	}
	time.Sleep(300 * time.Millisecond)
	b := &bot{e: e, cfg: e.GetConfig()}
	w, h := e.Rect.W, e.Rect.H
	b.findYOffset()
	yes := map[bool]string{true: "yes", false: "no"}
	need := w * w / 3200

	full := win.CaptureGame(e.Rect, 0, 0, 0, 0)
	path := saveDebug("view", full)
	r, g, bl := vision.Pixel(full, w/2+62, b.offY+6)
	makeHoney, eb := b.eButton()
	blue, white := vision.Banner(full, image.Rect(w/2-140, b.offY+42, w/2+140, b.offY+96))
	amber := vision.AmberShare(full, image.Rect(w/3, b.offY+130, 2*w/3, 3*h/4), 4)
	pressed := vision.HiveOrangeShare(full, image.Rect(0, 3*h/4, w, h), 4)
	hive, hiveWhich := colourScore(b.grab(0, 3*h/4, w, h/4), "hive.", 4, need)
	spawn, spawnWhich := colourScore(b.grab(0, 0, w, h/4), "spawn.", 5, need)

	e.Log("info", fmt.Sprintf("Game area %d×%d at (%d,%d), top bar offset %d", w, h, e.Rect.X, e.Rect.Y, b.offY))
	e.Log("info", fmt.Sprintf("At hive: %s · E prompt: %s · Make honey prompt: %s · Collect pollen text: %s · Red cannon (Natro picture): %s",
		yes[b.atHive()], yes[eb], yes[eb && makeHoney], yes[b.collectPollen()], yes[b.see("redcannon", w/2-200, b.offY, 400, 125, 2)]))
	e.Log("info", fmt.Sprintf("Prompt banner: %.0f%% blue, %.0f%% white · Honeycomb in the middle of the screen: %.0f%% · Hive orange in the bottom quarter (camera pressed into the hive): %.0f%%", blue*100, white*100, amber*100, pressed*100))
	e.Log("info", fmt.Sprintf("Backpack pixel #%02X%02X%02X → %d%%", r, g, bl, vision.BackpackPercent(r, g, bl)))
	e.Log("info", fmt.Sprintf("Natro hive colours in the bottom quarter: %d of %d (best: %s)", hive, need, orNone(hiveWhich)))
	e.Log("info", fmt.Sprintf("Spawn pad colours in the top quarter: %d of %d needed (best: %s)", spawn, need, orNone(spawnWhich)))
	if path != "" {
		e.Log("info", "Saved what Lune sees to "+path)
	}
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// montage tiles screenshots into one small image (each shrunk by scale), 4 per row.
func montage(shots []*image.RGBA, scale int) *image.RGBA {
	if len(shots) == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	sw, sh := shots[0].Bounds().Dx()/scale, shots[0].Bounds().Dy()/scale
	cols := min(4, len(shots))
	rows := (len(shots) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, sw*cols+4*(cols-1), sh*rows+4*(rows-1)))
	for k, s := range shots {
		ox, oy := (k%cols)*(sw+4), (k/cols)*(sh+4)
		sb := s.Bounds()
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				i := s.PixOffset(sb.Min.X+x*scale, sb.Min.Y+y*scale)
				j := out.PixOffset(ox+x, oy+y)
				copy(out.Pix[j:j+4], s.Pix[i:i+4])
			}
		}
	}
	return out
}

// CheckQuests opens the quest log, reads every enabled giver's quest and logs what it found, with
// a screenshot of the log. Nothing is walked to or clicked apart from the quest log button.
func (e *Engine) CheckQuests() {
	if !e.Attach() {
		e.Log("error", "Roblox not found. Open Bee Swarm (not minimized) and try again.")
		return
	}
	cfg := e.GetConfig()
	givers := enabledGivers(cfg)
	if len(givers) == 0 {
		e.Log("warn", "Turn on at least one quest giver in Macro → Quests first.")
		return
	}
	time.Sleep(300 * time.Millisecond)
	b := &bot{e: e, ctx: context.Background(), cfg: cfg}
	b.findYOffset()
	if !b.openQuestLog() {
		path := saveDebug("questlog-not-open", b.grab(0, 0, e.Rect.W, e.Rect.H))
		e.Log("warn", "Couldn't open the quest log. Saved what Lune saw to "+path)
		return
	}
	e.Log("info", fmt.Sprintf("Quest log open (OCR: %s)", map[bool]string{true: "on", false: "off"}[ocr.Available()]))
	path := saveDebug("questlog", b.grab(0, 0, e.Rect.W, e.Rect.H))
	qs := map[quests.Giver]quests.Quest{}
	for _, g := range givers {
		q := b.readQuest(g)
		qs[g] = q
		e.Log("info", q.Summary())
		for i, gl := range q.Goals {
			e.Log("info", fmt.Sprintf("  %d. %s → %s %s (%s)", i+1, gl.Text, gl.Kind, gl.Where, gl.State))
		}
		if q.Found && len(q.Goals) == 0 {
			saveDebug("quest-"+string(g), b.grab(0, 0, e.Rect.W, e.Rect.H))
			e.Log("warn", "  Found "+g.Name()+" but couldn't read the goals. Saved a screenshot.")
		}
	}
	b.closeQuestLog()
	e.setQuests(qs)
	slots := []config.Slot{}
	for _, s := range cfg.Gather.Slots {
		if s.Field != "None" {
			slots = append(slots, s)
		}
	}
	anyField := "Sunflower"
	if len(slots) > 0 {
		anyField = slots[0].Field
	}
	if g, f, goal := quests.Pick(qs, quests.Order(cfg.Quests.Order == "polar_first"), cfg.Gather.HiveBees, anyField); f != "" {
		e.Log("done", fmt.Sprintf("Next quest field: %s, for %s (%s)", f, g.Name(), goal.Text))
	} else {
		e.Log("info", "No quest needs gathering right now.")
	}
	e.Log("info", "Saved the quest log to "+path)
}
