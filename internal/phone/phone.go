package phone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const AppURL = "https://lune-macro.github.io/app/"

const defaultRelay = "wss://lune-relay.jaxman1306.workers.dev"

var httpClient = &http.Client{Timeout: 20 * time.Second}

type State struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Version string   `json:"version,omitempty"`
	State   string   `json:"state"`
	Field   string   `json:"field,omitempty"`
	Why     string   `json:"why,omitempty"`
	Since   int64    `json:"since,omitempty"`
	Honey   int64    `json:"honey,omitempty"`
	Gained  int64    `json:"gained,omitempty"`
	PerSec  float64  `json:"perSec,omitempty"`
	Error   string   `json:"error,omitempty"`
	Can     []string `json:"can"`
	Session string   `json:"session"`
	Vapid   string   `json:"vapid"`
}

type Reply struct {
	Text  string
	Image image.Image
	Err   error
}

type Macro interface {
	PhoneState() State
	PhoneDo(cmd, arg string) Reply
}

type saved struct {
	Code  string `json:"code"`
	Vapid string `json:"vapid"`
	Relay string `json:"relay,omitempty"`
	Subs  []Sub  `json:"subs,omitempty"`
	Home  string `json:"home,omitempty"`
}

type Host struct {
	path  string
	macro Macro
	log   func(kind, text string)
	relay string

	mu       sync.Mutex
	s        saved
	ch       *channel
	conn     *websocket.Conn
	watchers int
	feed     []frame
	seen     map[string]bool
	session  string
	wmu      sync.Mutex
	pushes   chan pushJob
	online   bool
	name     string
	work     chan func()
}

type pushJob struct {
	title, text string
	important   bool
	only        string
}

type feedItem struct {
	T         int64  `json:"t"`
	Text      string `json:"text"`
	Color     int    `json:"color"`
	Img       string `json:"img,omitempty"`
	Important bool   `json:"important,omitempty"`
}

type note struct {
	T         int64  `json:"t"`
	Name      string `json:"name"`
	Text      string `json:"text"`
	Important bool   `json:"important,omitempty"`
}

type frame struct {
	K    string `json:"k"`
	D    string `json:"d,omitempty"`
	S    string `json:"s,omitempty"`
	N    int    `json:"n,omitempty"`
	Keep bool   `json:"keep,omitempty"`
}

func Open(path string, macro Macro, log func(kind, text string)) (*Host, error) {
	h := &Host{path: path, macro: macro, log: log, relay: os.Getenv("LUNE_RELAY"), seen: map[string]bool{},
		session: NewCode()[:11], pushes: make(chan pushJob, 64), work: make(chan func(), 64)}
	home, _ := filepath.Abs(filepath.Dir(path))
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &h.s)
	}
	ch, err := newChannel(h.s.Code)
	if err != nil || (h.s.Home != "" && !strings.EqualFold(h.s.Home, home)) {
		h.s = saved{Code: NewCode(), Relay: h.s.Relay}
		if ch, err = newChannel(h.s.Code); err != nil {
			return nil, err
		}
	}
	if _, err := vapidKey(h.s.Vapid); err != nil {
		if h.s.Vapid, err = newVAPID(); err != nil {
			return nil, err
		}
		h.s.Subs = nil
	}
	h.ch, h.s.Home = ch, home
	if macro != nil {
		h.name = macro.PhoneState().Name
	}
	return h, h.saveLocked()
}

func (h *Host) saveLocked() error {
	b, _ := json.MarshalIndent(h.s, "", "  ")
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return err
	}
	tmp := h.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, h.path)
}

func (h *Host) Code() string { h.mu.Lock(); defer h.mu.Unlock(); return h.s.Code }
func (h *Host) Link() string { return AppURL + "#pair=" + h.Code() }

func (h *Host) Info() (online bool, phones, notified int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.online, h.watchers, len(h.s.Subs)
}

func (h *Host) Unpair() error {
	code := NewCode()
	ch, err := newChannel(code)
	if err != nil {
		return err
	}
	v, err := newVAPID()
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.s.Code, h.s.Vapid, h.s.Subs, h.ch, h.feed, h.watchers = code, v, nil, ch, nil, 0
	err = h.saveLocked()
	c := h.conn
	h.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
	return err
}

func (h *Host) Feed(text string, color int, img image.Image, important bool) {
	t := time.Now().UnixMilli()
	h.later(func() { h.feedNow(t, text, color, img, important) })
}

func (h *Host) Live(img image.Image) {
	if _, n, _ := h.Info(); n > 0 && img != nil {
		h.later(func() { h.send("live", map[string]any{"img": dataURL(img)}, false) })
	}
}

func (h *Host) later(f func()) {
	select {
	case h.work <- f:
	default:
	}
}

func (h *Host) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-h.work:
			f()
		}
	}
}

func (h *Host) feedNow(t int64, text string, color int, img image.Image, important bool) {
	it := feedItem{T: t, Text: text, Color: color, Img: dataURL(img), Important: important}
	h.mu.Lock()
	if d, err := h.ch.seal("feed", it); err == nil {
		s, _ := h.ch.seal("note", note{T: t, Name: h.name, Text: clip(text, 1500), Important: important})
		h.feed = append(h.feed, frame{K: "feed", D: d, S: s})
		if n := len(h.feed) - 100; n > 0 {
			h.feed = append([]frame(nil), h.feed[n:]...)
		}
	}
	notify := len(h.s.Subs) > 0
	h.mu.Unlock()
	h.flush()
	if notify {
		title, body, _ := strings.Cut(text, "\n")
		select {
		case h.pushes <- pushJob{title: title, text: body, important: important}:
		default:
		}
	}
}

func (h *Host) send(kind string, v any, keep bool) {
	h.mu.Lock()
	d, err := h.ch.seal(kind, v)
	h.mu.Unlock()
	if err == nil {
		_ = h.write(frame{K: kind, D: d, Keep: keep})
	}
}

func (h *Host) write(f frame) error {
	h.mu.Lock()
	c := h.conn
	h.mu.Unlock()
	if c == nil {
		return errors.New("offline")
	}
	h.wmu.Lock()
	defer h.wmu.Unlock()
	_ = c.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return c.WriteJSON(f)
}

func (h *Host) flush() {
	for {
		h.mu.Lock()
		if len(h.feed) == 0 || h.conn == nil {
			h.mu.Unlock()
			return
		}
		f := h.feed[0]
		h.mu.Unlock()
		if h.write(f) != nil {
			return
		}
		h.mu.Lock()
		if len(h.feed) > 0 && h.feed[0] == f {
			h.feed = h.feed[1:]
		}
		h.mu.Unlock()
	}
}

func (h *Host) fullState() State {
	st := h.macro.PhoneState()
	h.mu.Lock()
	defer h.mu.Unlock()
	st.Session = h.session
	if k, err := vapidKey(h.s.Vapid); err == nil {
		st.Vapid = b64u.EncodeToString(k.PublicKey().Bytes())
	}
	return st
}

func (h *Host) findRelay(ctx context.Context) (string, error) {
	if h.relay != "" {
		return h.relay, nil
	}
	h.mu.Lock()
	last := h.s.Relay
	h.mu.Unlock()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, AppURL+"relay.json", nil)
	resp, err := httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var r struct {
			Relay string `json:"relay"`
		}
		if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&r) == nil && strings.HasPrefix(r.Relay, "wss://") {
			if r.Relay != last {
				h.mu.Lock()
				h.s.Relay = r.Relay
				_ = h.saveLocked()
				h.mu.Unlock()
			}
			return r.Relay, nil
		}
	}
	if last != "" {
		return last, nil
	}
	return defaultRelay, nil
}

func (h *Host) Run(ctx context.Context) {
	go h.pusher(ctx)
	go h.worker(ctx)
	go h.states(ctx)
	wait, said := 2*time.Second, ""
	for ctx.Err() == nil {
		began := time.Now()
		err := h.connect(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > time.Minute {
			wait, said = 2*time.Second, ""
		}
		if err != nil && err.Error() != said && wait >= 8*time.Second {
			said = err.Error()
			h.log("warn", "Phone app: not connected ("+said+"). Trying again in the background.")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 2*time.Minute)
	}
}

func (h *Host) connect(ctx context.Context) error {
	relay, err := h.findRelay(ctx)
	if err != nil {
		return err
	}
	h.mu.Lock()
	ch := h.ch
	h.mu.Unlock()
	d := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment}
	target, hdr := strings.TrimRight(relay, "/")+"/r/"+ch.room+"?role=host", http.Header{}
	if h.macro != nil && h.macro.PhoneState().Kind == "natro" && strings.HasPrefix(relay, "wss://") {
		if key := h.ownerKey(); key != "" {
			target += "&kind=natro"
			hdr.Set("Authorization", "Bearer "+key)
		}
	}
	c, resp, err := d.DialContext(ctx, target, hdr)
	if err != nil {
		if resp != nil {
			return fmt.Errorf("the relay said %s", resp.Status)
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	c.SetReadLimit(1 << 20)
	h.mu.Lock()
	if h.ch != ch {
		h.mu.Unlock()
		return c.Close()
	}
	h.conn, h.online = c, true
	h.mu.Unlock()
	done := make(chan struct{})
	defer func() {
		close(done)
		h.mu.Lock()
		if h.conn == c {
			h.conn, h.online, h.watchers = nil, false, 0
		}
		h.mu.Unlock()
		_ = c.Close()
	}()
	go func() {
		t := time.NewTicker(40 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				h.wmu.Lock()
				_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1000, ""), time.Now().Add(time.Second))
				h.wmu.Unlock()
				_ = c.Close()
				return
			case <-t.C:
				h.wmu.Lock()
				_ = c.SetWriteDeadline(time.Now().Add(20 * time.Second))
				_ = c.WriteMessage(websocket.TextMessage, []byte("ping"))
				h.wmu.Unlock()
			}
		}
	}()
	h.send("state", h.fullState(), true)
	h.later(h.flush)
	for {
		_ = c.SetReadDeadline(time.Now().Add(100 * time.Second))
		_, b, err := c.ReadMessage()
		if err != nil {
			return errors.New("the connection dropped")
		}
		if string(b) == "pong" {
			continue
		}
		var f frame
		if json.Unmarshal(b, &f) != nil {
			continue
		}
		switch f.K {
		case "watch":
			h.mu.Lock()
			h.watchers = f.N
			h.mu.Unlock()
			if f.N > 0 {
				h.send("state", h.fullState(), false)
			}
		case "cmd":
			var cmd command
			if ch.open("cmd", f.D, &cmd) == nil {
				go h.command(cmd)
			}
		}
	}
}

func (h *Host) states(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	var sent, kept, keptState string
	var keptAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		online, phones, _ := h.Info()
		if !online {
			sent, kept = "", ""
			continue
		}
		st := h.fullState()
		b, _ := json.Marshal(st)
		now := string(b)
		switch {
		case now != kept && (st.State != keptState || time.Since(keptAt) > time.Minute):
			h.send("state", st, true)
			sent, kept, keptState, keptAt = now, now, st.State, time.Now()
		case phones > 0 && now != sent:
			h.send("state", st, false)
			sent = now
		}
	}
}

type command struct {
	Session string `json:"s"`
	ID      string `json:"id"`
	Do      string `json:"do"`
	Arg     string `json:"arg"`
	Sub     *Sub   `json:"sub"`
}

func (h *Host) command(c command) {
	h.mu.Lock()
	ok := c.Session == h.session && c.ID != "" && !h.seen[c.ID]
	h.seen[c.ID] = true
	h.mu.Unlock()
	if !ok {
		return
	}
	var r Reply
	func() {
		defer func() {
			if x := recover(); x != nil {
				h.log("error", fmt.Sprintf("Phone app: a command crashed: %v", x))
				r = Reply{Err: errors.New("that crashed on the PC. Check Lune's log")}
			}
		}()
		switch c.Do {
		case "sub", "unsub":
			r = h.subscribe(c)
		case "test":
			if c.Sub != nil {
				h.pushes <- pushJob{title: "Test", text: "Notifications work.", important: true, only: c.Sub.Endpoint}
			}
			r = Reply{Text: "Sent"}
		default:
			h.log("info", "Phone app: "+strings.TrimSpace(c.Do+" "+c.Arg))
			r = h.macro.PhoneDo(c.Do, c.Arg)
		}
	}()
	out := map[string]any{"id": c.ID, "do": c.Do, "ok": r.Err == nil, "text": r.Text, "img": dataURL(r.Image)}
	if r.Err != nil {
		out["text"] = r.Err.Error()
	}
	h.send("res", out, false)
	if c.Do == "start" || c.Do == "pause" || c.Do == "stop" {
		time.Sleep(300 * time.Millisecond)
		h.send("state", h.fullState(), false)
	}
}

func (h *Host) subscribe(c command) Reply {
	if c.Sub == nil || !validEndpoint(c.Sub.Endpoint) {
		return Reply{Err: errors.New("this browser's notifications aren't supported")}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	keep := h.s.Subs[:0:0]
	for _, s := range h.s.Subs {
		if s.Endpoint != c.Sub.Endpoint {
			keep = append(keep, s)
		}
	}
	if c.Do == "sub" {
		if _, err := encryptPush(*c.Sub, []byte("x")); err != nil {
			return Reply{Err: errors.New("the phone sent a broken notification key")}
		}
		keep = append(keep, *c.Sub)
		if len(keep) > 10 {
			keep = keep[len(keep)-10:]
		}
	}
	h.s.Subs = keep
	return Reply{Text: "Saved", Err: h.saveLocked()}
}

func (h *Host) pusher(ctx context.Context) {
	for {
		var j pushJob
		select {
		case <-ctx.Done():
			return
		case j = <-h.pushes:
		}
		h.mu.Lock()
		subs, vapid := append([]Sub(nil), h.s.Subs...), h.s.Vapid
		h.mu.Unlock()
		name := h.macro.PhoneState().Name
		for _, s := range subs {
			if (j.only != "" && s.Endpoint != j.only) || (j.only == "" && !j.important && s.Level != "all") {
				continue
			}
			err := sendPush(ctx, s, vapid, map[string]any{"title": name + ": " + clip(j.title, 200), "body": clip(j.text, 600), "important": j.important}, j.important)
			if errors.Is(err, errGone) {
				h.forget(s.Endpoint)
			} else if err != nil && ctx.Err() == nil {
				h.log("warn", "Phone app: couldn't send a notification: "+err.Error())
			}
		}
	}
}

func (h *Host) forget(endpoint string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	keep := h.s.Subs[:0:0]
	for _, s := range h.s.Subs {
		if s.Endpoint != endpoint {
			keep = append(keep, s)
		}
	}
	h.s.Subs = keep
	_ = h.saveLocked()
}

func (h *Host) ownerKey() string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(h.path), "owner.key"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
