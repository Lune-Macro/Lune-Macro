//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lune/internal/config"
	"lune/internal/engine"
	"lune/internal/phone"
	"lune/internal/webhook"
)

type phoneState struct {
	mu     sync.Mutex
	host   *phone.Host
	cancel context.CancelFunc
}

func (a *App) applyPhone() {
	on := a.config().Phone.Enabled
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if on == (a.phone.host != nil) {
		return
	}
	if !on {
		a.phone.cancel()
		a.phone.host, a.phone.cancel = nil, nil
		webhook.Mirror.Store(nil)
		a.Log("info", "Phone app turned off")
		return
	}
	h, err := phone.Open(filepath.Join(config.Dir(), "phone.json"), phoneCtl{botCtl{a}}, a.Log)
	if err != nil {
		a.Log("error", "Phone app: "+err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.phone.host, a.phone.cancel = h, cancel
	f := func(m webhook.Message, live bool) {
		if live {
			h.Live(m.Image)
		} else {
			h.Feed(m.Text, m.Color, m.Image, m.Important || m.Color == webhook.Red)
		}
	}
	webhook.Mirror.Store(&f)
	go engine.Safe(a.Log, "the phone app", func() { h.Run(ctx) })
}

func (a *App) stopPhone() {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	if a.phone.cancel != nil {
		a.phone.cancel()
		a.phone.host, a.phone.cancel = nil, nil
		webhook.Mirror.Store(nil)
		time.Sleep(150 * time.Millisecond)
	}
}

type PhoneInfo struct {
	On       bool   `json:"on"`
	Online   bool   `json:"online"`
	Phones   int    `json:"phones"`
	Notified int    `json:"notified"`
	Code     string `json:"code"`
	Link     string `json:"link"`
}

func (a *App) GetPhone() PhoneInfo {
	a.phone.mu.Lock()
	h := a.phone.host
	a.phone.mu.Unlock()
	if h == nil {
		return PhoneInfo{}
	}
	i := PhoneInfo{On: true, Code: h.Code(), Link: h.Link()}
	i.Online, i.Phones, i.Notified = h.Info()
	return i
}

func (a *App) PhoneNewCode() (PhoneInfo, error) {
	a.phone.mu.Lock()
	h := a.phone.host
	a.phone.mu.Unlock()
	if h == nil {
		return PhoneInfo{}, errors.New("turn the phone app on first")
	}
	if err := h.Unpair(); err != nil {
		return PhoneInfo{}, err
	}
	a.Log("info", "Phone app: new pairing code. Phones paired before were disconnected.")
	return a.GetPhone(), nil
}

type phoneCtl struct{ b botCtl }

func (p phoneCtl) PhoneState() phone.State {
	s := p.b.Status()
	st := phone.State{Name: "Lune", Kind: "lune", Version: s.Version, State: s.State, Field: s.Field, Why: s.Why,
		Honey: s.Honey, Gained: s.Session, PerSec: s.PerSec, Can: []string{"start", "pause", "stop", "shot", "quests", "log"}}
	if !s.Since.IsZero() {
		st.Since = s.Since.UnixMilli()
	}
	if s.State == "Error" {
		st.Error = s.LastError
	}
	return st
}

func (p phoneCtl) PhoneDo(cmd, arg string) phone.Reply {
	st := p.b.Status().State
	stopped := st == "Ready" || st == "Error"
	switch cmd {
	case "start":
		if !stopped {
			return phone.Reply{Err: errors.New("Lune is already " + strings.ToLower(st))}
		}
		p.b.Start()
		return phone.Reply{Text: "Starting"}
	case "pause":
		if st != "Running" && st != "Paused" {
			return phone.Reply{Err: errors.New("Lune isn't running")}
		}
		p.b.Pause()
		if st == "Paused" {
			return phone.Reply{Text: "Resumed"}
		}
		return phone.Reply{Text: "Paused"}
	case "stop":
		if stopped {
			return phone.Reply{Err: errors.New("Lune is already stopped")}
		}
		p.b.Stop()
		return phone.Reply{Text: "Stopping"}
	case "shot":
		b, err := p.b.Screenshot()
		if err != nil {
			return phone.Reply{Err: err}
		}
		img, err := png.Decode(bytes.NewReader(b))
		return phone.Reply{Text: "Screenshot", Image: img, Err: err}
	case "quests":
		return phone.Reply{Text: strings.ReplaceAll(strings.Join(p.b.Quests(), "\n"), "**", "")}
	case "log":
		return phone.Reply{Text: strings.Join(p.b.LogTail(100), "\n")}
	}
	return phone.Reply{Err: errors.New("Lune doesn't know that command. It may need an update")}
}
