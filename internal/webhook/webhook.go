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
	"sync/atomic"
	"time"
)

type Target struct {
	URL, Name, Avatar string
}

const (
	Red       = 15085139
	Purple    = 7036559
	Blue      = 48355
	Yellow    = 14408468
	LightGrn  = 9755247
	Brown     = 8871681
	Green     = 48128
	Orange    = 16366336
	White     = 15658739
	Grey      = 3223350
	LuneAmber = 0xFEAB06
)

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

func Stamp(t time.Time, text string) string { return t.Format("[15:04:05] ") + text }

type Message struct {
	Text  string
	Color int
	Image image.Image
	File  string
	Ping  string

	Important bool
}

var Mirror atomic.Pointer[func(m Message, live bool)]

func mirror(m Message, live bool) {
	if f := Mirror.Load(); f != nil {
		(*f)(m, live)
	}
}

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
	if name := []rune(strings.TrimSpace(t.Name)); len(name) > 0 {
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

type job struct {
	t       Target
	m       Message
	live    bool
	endLive bool
}

var (
	qOnce   sync.Once
	queue   chan job
	client  = &http.Client{Timeout: 15 * time.Second}
	liveMu  sync.Mutex
	liveID  string
	liveURL string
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
	default:
	}
}

func Post(t Target, m Message) { mirror(m, false); enqueue(job{t: t, m: m}) }

func Live(t Target, m Message) { mirror(m, true); enqueue(job{t: t, m: m, live: true}) }

func EndLive() { enqueue(job{endLive: true}) }

func Send(t Target, title, text, kind string, img image.Image, ping string) {
	c := map[string]int{"error": Red, "warn": Yellow, "done": Green}[kind]
	if c == 0 {
		c = White
	}
	Post(t, Message{Text: Stamp(time.Now(), title+": "+text), Color: c, Image: img, Ping: ping})
}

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
