// Package webhook posts Lune's status to a Discord webhook, in the style of Natro Macro's status
// messages: "[HH:MM:SS] State: objective" in an embed coloured by the kind of state, optionally
// with an image (the in-game Honey/Pollen bars, or a screenshot). One "live" message can be kept
// and edited in place, like Natro's "Current Honey/Pollen".
//
// Everything goes through one queue, so messages arrive in the order they happened and the macro
// never waits on Discord.
package webhook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Target is where and as whom to post. Empty Name/Avatar keep the webhook's own name and
// picture from Discord's channel settings.
type Target struct {
	URL, Name, Avatar string
}

// Colours, from Natro's Status.ahk.
const (
	Red       = 15085139 // errors
	Purple    = 7036559  // bosses / attacking
	Blue      = 48355    // planters
	Yellow    = 14408468 // alerts, warnings
	LightGrn  = 9755247  // gathering
	Brown     = 8871681  // converting
	Green     = 48128    // success
	Orange    = 16366336 // quests
	White     = 15658739 // startup / utility
	Grey      = 3223350  // everything else (traveling, resetting)
	LuneAmber = 0xFEAB06
)

// ColorFor picks the embed colour for a state ("Gathering") and objective ("Pine Tree"), the way
// Natro does.
func ColorFor(state, objective string) int {
	s, o := strings.ToLower(state), strings.ToLower(objective)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(o, w) {
				return true
			}
		}
		return false
	}
	switch {
	case s == "error" || s == "failed" || s == "disconnected" || s == "you died" || s == "missing" || s == "aborting":
		return Red
	case has("tunnel bear", "king beetle", "vicious bee", "snail", "crab", "mondo", "commando"):
		return Purple
	case has("planter") || s == "placing" || s == "collecting" || s == "holding":
		return Blue
	case s == "warning" || s == "interrupted" || s == "reporting":
		return Yellow
	case s == "gathering":
		return LightGrn
	case s == "converting":
		return Brown
	case s == "completed" || s == "collected" || s == "claimed" || s == "obtained" || s == "boosted" || strings.Contains(o, "confirmed") || strings.Contains(o, "found"):
		return Green
	case s == "starting":
		return Orange
	case s == "startup" || s == "begin" || s == "end" || s == "closing" || s == "detected" || s == "test":
		return White
	}
	return Grey
}

// Stamp puts Natro's "[HH:MM:SS] " in front of a line.
func Stamp(t time.Time, text string) string { return t.Format("[15:04:05] ") + text }

// Message is one embed.
type Message struct {
	Text  string      // the whole description, already stamped
	Color int         // embed colour
	Image image.Image // optional
	File  string      // attachment name, e.g. "honey.png"
	Ping  string      // Discord user ID to ping, optional
}

// Payload builds the JSON body (exported for tests).
func Payload(t Target, m Message) map[string]any {
	text := m.Text
	if r := []rune(text); len(r) > 4000 {
		text = string(r[:4000])
	}
	embed := map[string]any{"description": text, "color": m.Color}
	if m.Image != nil {
		embed["image"] = map[string]string{"url": "attachment://" + fileName(m)}
	}
	payload := map[string]any{"embeds": []any{embed}, "attachments": []any{}}
	if name := []rune(strings.TrimSpace(t.Name)); len(name) > 0 { // Discord allows up to 80 characters
		payload["username"] = string(name[:min(len(name), 80)])
	}
	if av := strings.TrimSpace(t.Avatar); strings.HasPrefix(av, "https://") {
		payload["avatar_url"] = av
	}
	if m.Ping != "" {
		payload["content"] = "<@" + m.Ping + ">"
	}
	return payload
}

func fileName(m Message) string {
	if m.File != "" {
		return m.File
	}
	return "screenshot.png"
}

// ---------- the queue ----------

type job struct {
	t       Target
	m       Message
	live    bool // edit the live message (or create it)
	endLive bool // forget the live message (in order with the rest)
}

var (
	qOnce   sync.Once
	queue   chan job
	client  = &http.Client{Timeout: 15 * time.Second}
	liveMu  sync.Mutex
	liveID  string // id of the live message, "" = post a new one next time
	liveURL string // which webhook it belongs to
)

func start() {
	queue = make(chan job, 64)
	go func() {
		for j := range queue {
			func() {
				defer func() { _ = recover() }()
				if j.endLive {
					liveMu.Lock()
					liveID = ""
					liveMu.Unlock()
				} else if j.live {
					_ = updateLive(j.t, j.m)
				} else {
					_, _ = post(j.t, j.m, false)
				}
			}()
		}
	}()
}

func enqueue(j job) {
	if !j.endLive && !strings.HasPrefix(j.t.URL, "https://") {
		return
	}
	qOnce.Do(start)
	select {
	case queue <- j:
	default: // Discord is far behind; drop rather than pile up
	}
}

// Post sends a message (in order, in the background).
func Post(t Target, m Message) { enqueue(job{t: t, m: m}) }

// Live posts the live message the first time, then edits that same message.
func Live(t Target, m Message) { enqueue(job{t: t, m: m, live: true}) }

// EndLive stops editing the current live message; the next Live call posts a new one.
func EndLive() { enqueue(job{endLive: true}) }

// Send keeps the old call shape (title + text) for simple messages such as the test message.
func Send(t Target, title, text, kind string, img image.Image, ping string) {
	c := map[string]int{"error": Red, "warn": Yellow, "done": Green}[kind]
	if c == 0 {
		c = White
	}
	Post(t, Message{Text: Stamp(time.Now(), title+": "+text), Color: c, Image: img, Ping: ping})
}

// ---------- HTTP ----------

// body builds a JSON or multipart (with the image) request body.
func body(t Target, m Message) (io.Reader, string) {
	payload := Payload(t, m)
	if m.Image == nil {
		b, _ := json.Marshal(payload)
		return bytes.NewReader(b), "application/json"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="payload_json"`)
	h.Set("Content-Type", "application/json")
	pw, _ := mw.CreatePart(h)
	_ = json.NewEncoder(pw).Encode(payload)
	fw, _ := mw.CreateFormFile("files[0]", fileName(m))
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(fw, m.Image)
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

// endpoint adds a path and query to the webhook URL, keeping any query it already has
// (?thread_id=... for posting into a thread).
func endpoint(base, path string, q map[string]string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	v := u.Query()
	for k, x := range q {
		v.Set(k, x)
	}
	u.RawQuery = v.Encode()
	return u.String()
}

// post sends a new message; with wait it returns the new message's id.
func post(t Target, m Message, wait bool) (string, error) {
	q := map[string]string{}
	if wait {
		q["wait"] = "true"
	}
	r, ct := body(t, m)
	resp, err := client.Post(endpoint(t.URL, "", q), ct, r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("discord said %s", resp.Status)
	}
	if !wait {
		return "", nil
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.ID, nil
}

func updateLive(t Target, m Message) error {
	liveMu.Lock()
	id := liveID
	if liveURL != t.URL {
		id = ""
	}
	liveMu.Unlock()
	if id != "" {
		r, ct := body(t, m)
		req, _ := http.NewRequest(http.MethodPatch, endpoint(t.URL, "/messages/"+id, nil), r)
		req.Header.Set("Content-Type", ct)
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 300 {
				return nil
			}
		}
		// deleted or not editable any more: post a new one
	}
	nid, err := post(t, m, true)
	if err != nil {
		return err
	}
	liveMu.Lock()
	liveID, liveURL = nid, t.URL
	liveMu.Unlock()
	return nil
}
