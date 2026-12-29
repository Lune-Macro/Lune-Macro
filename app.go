//go:build windows

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"lune/internal/backup"
	"lune/internal/config"
	"lune/internal/docstore"
	"lune/internal/engine"
	"lune/internal/natro"
	"lune/internal/ocr"
	"lune/internal/patterns"
	"lune/internal/quests"
	"lune/internal/tracker"
	"lune/internal/webhook"
	"lune/internal/win"
)

// App is everything the interface can call (window.go.main.App.*).
type App struct {
	ctx     context.Context
	mu      sync.Mutex
	cfg     config.Config
	eng     *engine.Engine
	hk      *win.Hotkeys
	hkMu    sync.Mutex // applyHotkeys runs from start-up and from every settings save
	pending [][3]string
	ready   bool
	hkKeys  [3]string
	closing bool // set by WinClose after the interface has saved
	bot     botState
}

type Info struct {
	Name    string           `json:"name"`
	Version string           `json:"version"`
	OCR     bool             `json:"ocr"`
	Honey   engine.HoneyInfo `json:"honey"` // the last honey record (restored from honey.json)
}

func NewApp() *App {
	cfg, warn := config.Load()
	a := &App{cfg: cfg}
	if warn != "" {
		a.Log("error", warn)
	}
	a.eng = engine.New(a.config, a.Log)
	a.eng.OnState = func(s engine.State, why string) { a.noteBotState(s); a.emit("state", string(s), why) }
	if h, ok := engine.LoadHoney(honeyPath()); ok {
		a.eng.RestoreHoney(h)
	}
	a.eng.OnHoney = func(h engine.HoneyInfo) {
		a.emit("honey", h)
		a.saveHoney(h, h.State == "stopped") // right away on a stop, every 15 s while tracking
	}
	a.eng.OnQuests = func(q []quests.Quest) { a.emit("quests", q) }
	a.eng.OnField = func(f, why string) { a.noteBotField(f, why); a.emit("field", f, why) }
	return a
}

func (a *App) config() config.Config { a.mu.Lock(); defer a.mu.Unlock(); return a.cfg }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := ocr.Start(); err != nil {
		a.Log("warn", "Windows OCR isn't available ("+err.Error()+"), so honey/quest reading is off.")
	}
	a.applyHotkeys(a.config())
	w := a.config().Window
	if w.Saved && w.X > -2000 && w.Y > -200 && w.X < 10000 && w.Y < 6000 {
		runtime.WindowSetPosition(ctx, w.X, w.Y)
	}
	go engine.Safe(a.Log, "the daily backup", a.autoBackup)
	a.applyBot()
}

// saveWindow records size/position/maximized and writes the config.
func (a *App) saveWindow() {
	if a.ctx == nil {
		return
	}
	var x, y int
	mind := runtime.WindowIsMinimised(a.ctx)
	if !mind {
		x, y = runtime.WindowGetPosition(a.ctx)
	}
	a.mu.Lock()
	win := &a.cfg.Window
	win.Max = false
	if !mind {
		win.X, win.Y = x, y
	}
	win.Saved = true
	c := a.cfg
	a.mu.Unlock()
	_ = config.Save(c)
}

// beforeClose (Alt+F4, taskbar close): let the interface save pending edits, then remember the window.
func (a *App) beforeClose(ctx context.Context) bool {
	if !a.closing {
		logFile("info", "Windows asked Lune to close (Alt+F4, the taskbar, or shutting down)")
		a.saveHoney(a.eng.Honey(), true)
		a.emit("flush")
		time.Sleep(350 * time.Millisecond)
	}
	a.saveWindow()
	return false
}

func (a *App) shutdown(context.Context) {
	a.stopBot()
	a.eng.Stop()
	a.saveHoney(a.eng.Honey(), true)
	a.hk.Stop()
}

// applyHotkeys (re)registers Start/Pause/Stop when they change.
func (a *App) applyHotkeys(c config.Config) {
	a.hkMu.Lock()
	defer a.hkMu.Unlock()
	keys := [3]string{c.Hotkeys.Start, c.Hotkeys.Pause, c.Hotkeys.Stop}
	if keys == a.hkKeys && a.hk != nil {
		return
	}
	a.hk.Stop()
	a.hk = win.StartHotkeys(map[string]func(){keys[0]: a.eng.Start, keys[1]: a.eng.Pause, keys[2]: a.eng.Stop})
	a.hkKeys = keys
	if len(a.hk.Failed) > 0 {
		a.Log("warn", "Another program is already using "+strings.Join(a.hk.Failed, ", ")+", so that hotkey won't work. Pick a different key in Settings → General → Hotkeys.")
	}
}

func (a *App) emit(name string, data ...any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, name, data...)
	}
}

// Log adds a line to the in-app log (queued until the interface is ready).
func (a *App) Log(kind, text string) {
	stamp := time.Now().Format("15:04:05")
	logFile(kind, text)
	a.noteBotLog(kind, stamp, text)
	if a.eng != nil {
		a.eng.HookLog(kind, text) // warnings and errors also go to Discord while the macro runs
	}
	a.mu.Lock()
	if !a.ready {
		a.pending = append(a.pending, [3]string{kind, stamp, text})
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	a.emit("log", kind, stamp, text)
}

// ---- bound to the interface ----

func (a *App) UIReady() Info {
	a.mu.Lock()
	a.ready = true
	p := a.pending
	a.pending = nil
	a.mu.Unlock()
	for _, l := range p {
		a.emit("log", l[0], l[1], l[2])
	}
	a.emit("state", string(a.eng.State()), a.eng.LastError())
	return Info{Name: AppName, Version: Version, OCR: ocr.Available(), Honey: a.eng.Honey()}
}

func (a *App) GetConfig() config.Config { return a.config() }
func (a *App) GetFields() []string      { return config.Fields }

// GatherInfo lists the gather patterns and each field's usual setup (from Natro Macro).
type GatherInfo struct {
	Patterns []string                      `json:"patterns"` // built-in
	Custom   []string                      `json:"custom"`   // the user's own, from the patterns folder
	Defaults map[string]natro.FieldDefault `json:"defaults"`
	Digi     []string                      `json:"digi"` // patterns with a Digi stops option
}

func (a *App) GetGatherInfo() GatherInfo {
	gi := GatherInfo{Patterns: []string{}, Custom: []string{}, Defaults: map[string]natro.FieldDefault{}, Digi: []string{}}
	for _, p := range patterns.List() {
		if patterns.HasDigiStops(p.Name) {
			gi.Digi = append(gi.Digi, p.Name)
		}
		if p.Custom {
			gi.Custom = append(gi.Custom, p.Name)
		} else {
			gi.Patterns = append(gi.Patterns, p.Name)
		}
	}
	for _, f := range config.Fields {
		if d, ok := natro.Default(f); ok {
			gi.Defaults[f] = d
		}
	}
	return gi
}

func (a *App) SaveConfig(c config.Config) error {
	c = config.Sanitize(c)
	a.mu.Lock()
	c.Window = a.cfg.Window // the window is tracked here, not by the interface
	old := a.cfg.Settings
	a.cfg = c
	a.mu.Unlock()
	a.applyHotkeys(c)
	a.applyBot()
	if a.ctx != nil && old.WinSize != c.Settings.WinSize {
		w, h := config.WinSize(c)
		runtime.WindowSetSize(a.ctx, w, h)
	}
	if a.ctx != nil && old.OnTop != c.Settings.OnTop {
		runtime.WindowSetAlwaysOnTop(a.ctx, c.Settings.OnTop)
	}
	return config.Save(c)
}

// SetAppIcon switches the window/taskbar icon to a theme logo (frontend/logos/<id>.png).
func (a *App) SetAppIcon(id string) error {
	for _, r := range id {
		if (r < 'a' || r > 'z') && r != '-' {
			return errors.New("bad logo id")
		}
	}
	png, err := assets.ReadFile("frontend/logos/" + id + ".png")
	if err != nil {
		return errors.New("unknown logo")
	}
	hwnd := win.OwnWindow()
	return win.SetWindowIconPNG(hwnd, png)
}

// ---- Kill / Collect planners (manual data) ----

func (a *App) tracker() tracker.Store {
	return tracker.Store{Dir: filepath.Join(config.Dir(), "tracker")}
}
func (a *App) DataLoad(name string) (string, error) { return a.tracker().Load(name) }
func (a *App) DataSave(name, data string) error     { return a.tracker().Save(name, data) }

// GetDefaults is used by "Reset" buttons.
func (a *App) GetDefaults() config.Config { return config.Defaults() }

func (a *App) ReloadApp() { runtime.WindowReloadApp(a.ctx) }

// ---- files (export / import) ----

// SaveTextFile asks where to save and writes text there. Returns the path, or "" if cancelled.
func (a *App) SaveTextFile(name, content, filterName, pattern string) (string, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: filterName, Pattern: pattern}}})
	if err != nil || p == "" {
		return "", err
	}
	return p, os.WriteFile(p, []byte(content), 0o644)
}

// OpenTextFile asks for a file and returns its text ("" if cancelled).
func (a *App) OpenTextFile(filterName, pattern string) (string, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Filters: []runtime.FileFilter{{DisplayName: filterName, Pattern: pattern}}})
	if err != nil || p == "" {
		return "", err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if fi.Size() > 8<<20 {
		return "", errors.New("that file is too big")
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

// PickImage returns an image file as a data URL (for theme backgrounds).
func (a *App) PickImage() (string, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Filters: []runtime.FileFilter{{DisplayName: "Images", Pattern: "*.png;*.jpg;*.jpeg;*.webp"}}})
	if err != nil || p == "" {
		return "", err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if len(b) > 3<<20 {
		return "", errors.New("pick an image under 3 MB")
	}
	mime := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}[strings.ToLower(filepath.Ext(p))]
	if mime == "" {
		return "", errors.New("use a PNG, JPG or WebP image")
	}
	return "data:" + mime + ";base64," + encodeB64(b), nil
}

// ---- macro profiles & custom themes ----

type DocsData struct {
	List []docstore.Meta `json:"list"`
}

func (a *App) profiles() docstore.Store {
	return docstore.Store{Dir: filepath.Join(config.Dir(), "profiles"), Prefix: "p"}
}
func (a *App) themes() docstore.Store {
	return docstore.Store{Dir: filepath.Join(config.Dir(), "themes"), Prefix: "t"}
}
func (a *App) store(kind string) (docstore.Store, error) {
	switch kind {
	case "profile":
		return a.profiles(), nil
	case "theme":
		return a.themes(), nil
	}
	return docstore.Store{}, errors.New("unknown kind")
}

func (a *App) DocList(kind string) ([]docstore.Meta, error) {
	s, err := a.store(kind)
	if err != nil {
		return nil, err
	}
	return s.List()
}
func (a *App) DocSave(kind, id, name, data string) (docstore.Doc, error) {
	s, err := a.store(kind)
	if err != nil {
		return docstore.Doc{}, err
	}
	return s.Save(id, name, json.RawMessage(data))
}
func (a *App) DocLoad(kind, id string) (docstore.Doc, error) {
	s, err := a.store(kind)
	if err != nil {
		return docstore.Doc{}, err
	}
	return s.Load(id)
}
func (a *App) DocUse(kind, id string) (docstore.Doc, error) {
	s, err := a.store(kind)
	if err != nil {
		return docstore.Doc{}, err
	}
	return s.Use(id)
}
func (a *App) DocRename(kind, id, name string) (docstore.Doc, error) {
	s, err := a.store(kind)
	if err != nil {
		return docstore.Doc{}, err
	}
	return s.Rename(id, name)
}
func (a *App) DocDuplicate(kind, id string) (docstore.Doc, error) {
	s, err := a.store(kind)
	if err != nil {
		return docstore.Doc{}, err
	}
	return s.Duplicate(id)
}
func (a *App) DocDelete(kind, id string) error {
	s, err := a.store(kind)
	if err != nil {
		return err
	}
	return s.Delete(id)
}

// ---- data & backups ----

func backupsDir() string { return filepath.Join(config.Dir(), "backups") }

type DataInfo struct {
	Dir     string        `json:"dir"`
	Backups []backup.Info `json:"backups"`
	Version string        `json:"version"`
	Go      string        `json:"go"`
	OS      string        `json:"os"`
}

func (a *App) DataInfo() DataInfo {
	return DataInfo{config.Dir(), backup.List(backupsDir()), Version, goruntime.Version(), goruntime.GOOS + "/" + goruntime.GOARCH}
}

func (a *App) flushConfig() { a.mu.Lock(); c := a.cfg; a.mu.Unlock(); _ = config.Save(c) }

func (a *App) BackupCreate() (backup.Info, error) {
	a.flushConfig()
	p := filepath.Join(backupsDir(), backup.NewName("manual"))
	if err := backup.Create(config.Dir(), p); err != nil {
		return backup.Info{}, err
	}
	backup.Prune(backupsDir())
	fi, _ := os.Stat(p)
	return backup.Info{Name: filepath.Base(p), Path: p, Created: fi.ModTime(), Size: fi.Size()}, nil
}

func (a *App) autoBackup() {
	if !a.config().Settings.AutoBackup || !backup.AutoDue(backupsDir()) {
		return
	}
	if err := backup.Create(config.Dir(), filepath.Join(backupsDir(), backup.NewName("auto"))); err == nil {
		backup.Prune(backupsDir())
	}
}

// BackupExport saves a backup zip wherever the user picks.
func (a *App) BackupExport() (string, error) {
	a.flushConfig()
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: backup.NewName("export"), Filters: []runtime.FileFilter{{DisplayName: "Lune backup", Pattern: "*.zip"}}})
	if err != nil || p == "" {
		return "", err
	}
	return p, backup.Create(config.Dir(), p)
}

// BackupRestore restores a backup from the backups folder (name) or a picked file (name == "").
// A safety backup of the current data is made first. The interface reloads afterwards.
func (a *App) BackupRestore(name string) (string, error) {
	var p string
	if name == "" {
		var err error
		p, err = runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Filters: []runtime.FileFilter{{DisplayName: "Lune backup", Pattern: "*.zip"}}})
		if err != nil || p == "" {
			return "", err
		}
	} else {
		if strings.ContainsAny(name, `/\`) {
			return "", errors.New("bad backup name")
		}
		p = filepath.Join(backupsDir(), name)
	}
	a.eng.Stop()
	a.flushConfig()
	safety := filepath.Join(backupsDir(), backup.NewName("before-restore"))
	_ = backup.Create(config.Dir(), safety)
	if err := backup.Restore(p, config.Dir()); err != nil {
		return "", err
	}
	cfg, warn := config.Load()
	a.mu.Lock()
	cfg.Window = a.cfg.Window
	a.cfg = cfg
	a.mu.Unlock()
	if warn != "" {
		a.Log("error", warn)
	}
	a.applyHotkeys(cfg)
	backup.Prune(backupsDir())
	return filepath.Base(safety), nil
}

func (a *App) OpenDataFolder() { exec.Command("explorer", config.Dir()).Start() }
func (a *App) OpenBackupsFolder() {
	os.MkdirAll(backupsDir(), 0o755)
	exec.Command("explorer", backupsDir()).Start()
}

// ResetAll restores default settings (hives, gear, profiles and themes are kept). A backup is made first.
func (a *App) ResetAll() (config.Config, error) {
	a.flushConfig()
	_ = backup.Create(config.Dir(), filepath.Join(backupsDir(), backup.NewName("before-reset")))
	c := config.Defaults()
	a.mu.Lock()
	c.Window = a.cfg.Window
	a.cfg = c
	a.mu.Unlock()
	a.applyHotkeys(c)
	return c, config.Save(c)
}

func (a *App) Start() { a.eng.Start() }
func (a *App) Pause() { a.eng.Pause() }
func (a *App) Stop()  { a.eng.Stop() }

func (a *App) WinMinimize() { runtime.WindowMinimise(a.ctx) }

// WinClose is called by the interface after it has saved everything.
func (a *App) WinClose() {
	logFile("info", "Closed with the close button")
	a.eng.Stop()
	a.saveHoney(a.eng.Honey(), true)
	a.closing = true
	a.saveWindow()
	runtime.Quit(a.ctx)
}

func (a *App) ToolFindRoblox() {
	h := win.FindRoblox()
	if h == 0 {
		a.Log("error", "Roblox not found. Is Bee Swarm open (not minimized)?")
		return
	}
	r := win.ClientRect(h)
	a.Log("info", "Roblox found: "+itoa(r.W)+"x"+itoa(r.H)+" at ("+itoa(r.X)+", "+itoa(r.Y)+")")
}

func (a *App) ToolReadHoney() {
	if !a.eng.Attach() {
		a.Log("error", "Roblox not found.")
		return
	}
	if h := a.eng.ReadHoney(); h > 0 {
		a.Log("info", "Honey reads as "+engine.Commas(h))
	} else {
		a.Log("warn", "Couldn't read honey (is the top bar visible?)")
	}
}

func (a *App) ToolTestKeys() {
	go engine.Safe(a.Log, "Test movement", func() {
		if !a.eng.Attach() {
			a.Log("error", "Roblox not found.")
			return
		}
		a.Log("info", "Walking forward then back (1s each)...")
		time.Sleep(300 * time.Millisecond)
		win.Hold(context.Background(), time.Second, "w")
		time.Sleep(200 * time.Millisecond)
		win.Hold(context.Background(), time.Second, "s")
		a.Log("info", "Key test done. Did your character move?")
	})
}

func (a *App) ToolScreenshot() {
	if !a.eng.Attach() {
		a.Log("error", "Roblox not found.")
		return
	}
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, "Pictures", "lune_"+time.Now().Format("20060102_150405")+".png")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if err := savePNG(path, win.CaptureGame(a.eng.Rect, 0, 0, 0, 0)); err != nil {
		a.Log("error", "Couldn't save screenshot: "+err.Error())
		return
	}
	a.Log("info", "Saved screenshot to "+path)
}

// ToolCheckView runs every screen check the macro uses and logs what it finds.
func (a *App) ToolCheckView() { a.eng.Diagnose() }

// CopySlotSettings puts a gather slot's settings on the clipboard as a Natro-style settings string.
func (a *App) CopySlotSettings(i int) (string, error) {
	c := a.config()
	if i < 0 || i >= len(c.Gather.Slots) {
		return "", errors.New("no such slot")
	}
	str, err := engine.SlotString(c.Gather.Slots[i], c)
	if err != nil {
		return "", err
	}
	_ = runtime.ClipboardSetText(a.ctx, str)
	return str, nil
}

// ClipboardText returns the clipboard's text (to prefill the paste box).
func (a *App) ClipboardText() string {
	t, _ := runtime.ClipboardGetText(a.ctx)
	if len(t) > 4000 {
		return ""
	}
	return t
}

// SlotPaste is the result of pasting settings into a slot.
type SlotPaste struct {
	Config config.Config `json:"config"`
	Notes  []string      `json:"notes"`
}

// PasteSlotSettings applies a Natro-style settings string to a gather slot and saves.
func (a *App) PasteSlotSettings(i int, str string) (SlotPaste, error) {
	c := a.config()
	if i < 0 || i >= len(c.Gather.Slots) {
		return SlotPaste{}, errors.New("no such slot")
	}
	slot, notes, err := engine.ParseSlotString(str)
	if err != nil {
		return SlotPaste{}, err
	}
	c.Gather.Slots[i] = slot
	if err := a.SaveConfig(c); err != nil {
		return SlotPaste{}, err
	}
	if notes == nil {
		notes = []string{}
	}
	return SlotPaste{Config: a.config(), Notes: notes}, nil
}

// PatternImport is the outcome of importing pattern files.
type PatternImport struct {
	Imported   []string `json:"imported"`
	Duplicates []string `json:"duplicates"` // "file.ahk (same as Snake)"
	Failed     []string `json:"failed"`     // "file.ahk: reason"
	Cancelled  bool     `json:"cancelled"`
}

// ImportPatterns asks for .ahk pattern files and adds the ones Lune doesn't already have.
func (a *App) ImportPatterns() PatternImport {
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Import gather patterns",
		Filters: []runtime.FileFilter{{DisplayName: "Natro / Lune patterns (*.ahk)", Pattern: "*.ahk"}}})
	res := PatternImport{Imported: []string{}, Duplicates: []string{}, Failed: []string{}}
	if err != nil || len(files) == 0 {
		res.Cancelled = true
		return res
	}
	for _, f := range files {
		base := filepath.Base(f)
		name, err := patterns.Import(f)
		switch {
		case errors.Is(err, patterns.ErrDuplicate):
			res.Duplicates = append(res.Duplicates, fmt.Sprintf("%s (same as %s)", base, name))
		case err != nil:
			res.Failed = append(res.Failed, base+": "+err.Error())
			a.Log("warn", "Couldn't import "+base+". "+err.Error())
		default:
			res.Imported = append(res.Imported, name)
			a.Log("done", "Imported pattern "+name)
		}
	}
	return res
}

// DeletePattern removes one of the user's own patterns. Slots using it go back to the field default.
func (a *App) DeletePattern(name string) error {
	if err := patterns.Delete(name); err != nil {
		return err
	}
	return a.SaveConfig(a.config()) // Sanitize resets slots whose pattern no longer exists
}

// OpenPatternsFolder opens the folder for custom patterns.
func (a *App) OpenPatternsFolder() {
	_ = os.MkdirAll(patterns.Dir(), 0o755)
	exec.Command("explorer", patterns.Dir()).Start()
}

// GetQuests returns the quests Lune last read from the quest log.
func (a *App) GetQuests() []quests.Quest {
	q := a.eng.Quests()
	if q == nil {
		q = []quests.Quest{}
	}
	return q
}

// ToolCheckQuests reads the quest log once and logs every goal (Tools → Check quests).
func (a *App) ToolCheckQuests() {
	if !a.eng.State().Idle() {
		a.Log("warn", "Stop the macro first.")
		return
	}
	go engine.Safe(a.Log, "Check quests", a.eng.CheckQuests)
}

// OpenDebugFolder opens the folder with troubleshooting screenshots.
func (a *App) OpenDebugFolder() {
	_ = os.MkdirAll(engine.DebugDir(), 0o755)
	exec.Command("explorer", engine.DebugDir()).Start()
}

func (a *App) ToolTestWebhook() {
	c := a.config()
	if c.Webhook.URL == "" {
		a.Log("warn", "Add a webhook URL first (Settings → Notifications).")
		return
	}
	u, n, av := c.WebhookTarget()
	webhook.Post(webhook.Target{URL: u, Name: n, Avatar: av}, webhook.Message{Text: webhook.Stamp(time.Now(), "Test: If you can see this, your webhook works."), Color: webhook.White})
	a.Log("info", "Test message sent. Check your Discord channel.")
}

func encodeB64(b []byte) string { return base64Std.EncodeToString(b) }

var base64Std = base64.StdEncoding

// ---- honey record ----

func honeyPath() string { return filepath.Join(config.Dir(), "honey.json") }

var (
	honeySaveMu sync.Mutex
	honeySaved  time.Time
)

// saveHoney keeps the last honey record on disk: now, or at most every 15 seconds while it's
// changing (so a crash loses little). A record without a good reading is never saved.
func (a *App) saveHoney(h engine.HoneyInfo, now bool) {
	honeySaveMu.Lock()
	defer honeySaveMu.Unlock()
	if h.Total <= 0 || (!now && time.Since(honeySaved) < 15*time.Second) {
		return
	}
	if err := engine.SaveHoney(honeyPath(), h, time.Now().UnixMilli()); err != nil {
		logFile("warn", "Couldn't save honey: "+err.Error())
		return
	}
	honeySaved = time.Now()
}

// GetHoney is the current honey record.
func (a *App) GetHoney() engine.HoneyInfo { return a.eng.Honey() }

// RefreshHoney reads the honey counter once while the macro is stopped (the refresh button).
func (a *App) RefreshHoney() engine.HoneyInfo {
	h, ok := a.eng.RefreshHoney()
	if !ok {
		a.Log("warn", "Couldn't read honey. Is Bee Swarm open and the honey counter visible (not covered by Lune)?")
	}
	return h
}
