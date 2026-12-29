//go:build windows

package main

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"sync"
	"time"

	"lune/internal/engine"
	"lune/internal/quests"
	"lune/internal/remote"
	"lune/internal/win"
)

// The Discord bot (Settings → Discord bot): lets the people you allow start, pause and stop Lune and
// see its status, honey, log and a screenshot from Discord.

type botState struct {
	mu    sync.Mutex
	bot   *remote.Bot
	key   string // token + users it was started with
	field string
	why   string
	since time.Time
	logs  []string // the last 200 log lines, for /log
}

func (a *App) noteBotLog(kind, stamp, text string) {
	a.bot.mu.Lock()
	defer a.bot.mu.Unlock()
	a.bot.logs = append(a.bot.logs, "["+stamp+"] "+text)
	if n := len(a.bot.logs) - 200; n > 0 {
		a.bot.logs = append([]string(nil), a.bot.logs[n:]...)
	}
}

func (a *App) noteBotState(s engine.State) {
	a.bot.mu.Lock()
	defer a.bot.mu.Unlock()
	if s == engine.Starting || (s == engine.Running && a.bot.since.IsZero()) {
		a.bot.since = time.Now()
	}
	if s == engine.Stopped || s == engine.Error {
		a.bot.since, a.bot.field, a.bot.why = time.Time{}, "", ""
	}
}

func (a *App) noteBotField(f, why string) {
	a.bot.mu.Lock()
	a.bot.field, a.bot.why = f, why
	a.bot.mu.Unlock()
}

// applyBot connects, reconnects or disconnects the bot to match the settings.
func (a *App) applyBot() {
	c := a.config().Bot
	key := ""
	if c.Enabled && strings.TrimSpace(c.Token) != "" {
		key = c.Token + "\x00" + c.Users
	}
	a.bot.mu.Lock()
	if key == a.bot.key {
		a.bot.mu.Unlock()
		return
	}
	old := a.bot.bot
	a.bot.bot, a.bot.key = nil, key
	a.bot.mu.Unlock()
	if old != nil {
		old.Close()
		a.Log("info", "Discord bot disconnected")
	}
	if key == "" {
		if c.Enabled {
			a.Log("warn", "Discord bot is on but has no token. Paste it in Settings → Discord bot.")
		}
		return
	}
	go engine.Safe(a.Log, "the Discord bot", func() {
		b, err := remote.Start(c.Token, c.Users, botCtl{a}, a.Log)
		if err != nil {
			a.Log("error", "Discord bot: "+err.Error())
			a.bot.mu.Lock()
			if a.bot.key == key {
				a.bot.key = "" // let a later save retry
			}
			a.bot.mu.Unlock()
			return
		}
		a.bot.mu.Lock()
		if a.bot.key != key { // settings changed while connecting
			a.bot.mu.Unlock()
			b.Close()
			return
		}
		a.bot.bot = b
		a.bot.mu.Unlock()
		n := len(remote.ParseUsers(c.Users))
		if n == 0 {
			a.Log("warn", "Discord bot connected as "+b.Name()+", but nobody is allowed to use it yet. Add your Discord user ID in Settings → Discord bot.")
		} else {
			a.Log("info", "Discord bot connected as "+b.Name()+" (commands: /status /start /pause /stop /honey /screenshot /quests /log)")
		}
	})
}

func (a *App) stopBot() {
	a.bot.mu.Lock()
	b := a.bot.bot
	a.bot.bot, a.bot.key = nil, ""
	a.bot.mu.Unlock()
	b.Close()
}

// botCtl is what the bot drives.
type botCtl struct{ a *App }

func (c botCtl) Start() { c.a.eng.Start() }
func (c botCtl) Pause() { c.a.eng.Pause() }
func (c botCtl) Stop()  { c.a.eng.Stop() }

func (c botCtl) Status() remote.Status {
	a := c.a
	st := a.eng.State()
	label := map[engine.State]string{engine.Stopped: "Ready", engine.Starting: "Starting", engine.Running: "Running",
		engine.Paused: "Paused", engine.Stopping: "Stopping", engine.Error: "Error"}[st]
	h := a.eng.Honey()
	a.bot.mu.Lock()
	defer a.bot.mu.Unlock()
	return remote.Status{State: label, Field: a.bot.field, Why: a.bot.why, Since: a.bot.since,
		Honey: h.Total, Session: h.Session, PerSec: h.PerSec, LastError: a.eng.LastError(), Version: Version}
}

func (c botCtl) Screenshot() ([]byte, error) {
	if !c.a.eng.Attach() {
		return nil, errors.New("Roblox isn't open (or is minimized)")
	}
	img := win.CaptureGame(c.a.eng.Rect, 0, 0, 0, 0)
	if img == nil {
		return nil, errors.New("the capture came back empty")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (c botCtl) LogTail(n int) []string {
	c.a.bot.mu.Lock()
	defer c.a.bot.mu.Unlock()
	l := c.a.bot.logs
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return append([]string(nil), l...)
}

func (c botCtl) Quests() []string {
	var out []string
	for _, q := range c.a.eng.Quests() {
		out = append(out, "**"+q.Summary()+"**")
		for _, g := range q.Goals {
			mark := "⬜"
			switch g.State {
			case quests.Complete:
				mark = "✅"
			case quests.Unknown:
				mark = "❔"
			}
			out = append(out, mark+" "+g.Text)
		}
	}
	return out
}
