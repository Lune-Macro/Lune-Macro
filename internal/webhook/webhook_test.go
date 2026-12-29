package webhook

import (
	"encoding/json"
	"image"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type hit struct {
	method, path, query, desc, file string
	color                           float64
}

// a fake Discord: records requests, answers ?wait=true with a message id
func fakeDiscord(t *testing.T) (*httptest.Server, func() []hit) {
	var mu sync.Mutex
	var hits []hit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := hit{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery}
		var payload map[string]any
		ct, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if ct == "multipart/form-data" {
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					break
				}
				b, _ := io.ReadAll(p)
				if p.FormName() == "payload_json" {
					_ = json.Unmarshal(b, &payload)
				} else {
					h.file = p.FileName()
				}
			}
		} else {
			_ = json.NewDecoder(r.Body).Decode(&payload)
		}
		if e, ok := payload["embeds"].([]any); ok && len(e) > 0 {
			em := e[0].(map[string]any)
			h.desc, _ = em["description"].(string)
			h.color, _ = em["color"].(float64)
		}
		mu.Lock()
		hits = append(hits, h)
		mu.Unlock()
		if r.URL.Query().Get("wait") == "true" {
			_, _ = w.Write([]byte(`{"id":"777"}`))
		}
	}))
	return srv, func() []hit {
		time.Sleep(300 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return append([]hit(nil), hits...)
	}
}

func TestOrderLiveAndThreads(t *testing.T) {
	srv, hits := fakeDiscord(t)
	defer srv.Close()
	// httptest is http://, the queue only allows https://, so swap the client and URL check
	tg := Target{URL: strings.Replace(srv.URL, "http://", "https://", 1) + "/api/webhooks/1/abc?thread_id=55"}
	client = srv.Client()
	client.Transport = rewrite{srv.URL}
	img := image.NewRGBA(image.Rect(0, 0, 294, 71))
	at := time.Date(2026, 12, 28, 0, 37, 46, 0, time.Local)
	for i, s := range []string{"Traveling: Pine Tree", "Gathering: Pine Tree", "Gathering: Ended"} {
		st, obj, _ := strings.Cut(s, ": ")
		Post(tg, Message{Text: Stamp(at.Add(time.Duration(i)*time.Second), s), Color: ColorFor(st, obj)})
	}
	Live(tg, Message{Text: Stamp(at, "Current Honey/Pollen"), Color: LightGrn, Image: img, File: "honey.png"})
	Live(tg, Message{Text: Stamp(at.Add(time.Second), "Current Honey/Pollen"), Color: LightGrn, Image: img, File: "honey.png"})
	EndLive()
	Live(tg, Message{Text: Stamp(at, "Current Honey/Pollen"), Color: Brown, Image: img, File: "honey.png"})
	h := hits()
	if len(h) != 6 {
		t.Fatalf("got %d requests: %+v", len(h), h)
	}
	want := []string{"[00:37:46] Traveling: Pine Tree", "[00:37:47] Gathering: Pine Tree", "[00:37:48] Gathering: Ended"}
	for i, w := range want {
		if h[i].desc != w || h[i].method != "POST" {
			t.Errorf("message %d: %q %s, want %q (in order)", i, h[i].desc, h[i].method, w)
		}
	}
	if h[0].color != Grey || h[1].color != LightGrn {
		t.Errorf("colours %v %v", h[0].color, h[1].color)
	}
	if h[3].method != "POST" || !strings.Contains(h[3].query, "wait=true") || h[3].file != "honey.png" {
		t.Errorf("live create: %+v", h[3])
	}
	if h[4].method != "PATCH" || h[4].path != "/api/webhooks/1/abc/messages/777" || !strings.Contains(h[4].query, "thread_id=55") {
		t.Errorf("live edit: %+v", h[4])
	}
	if h[5].method != "POST" || !strings.Contains(h[5].query, "wait=true") {
		t.Errorf("after EndLive a new live message: %+v", h[5])
	}
	for _, x := range h {
		if !strings.Contains(x.query, "thread_id=55") {
			t.Errorf("thread lost: %+v", x)
		}
	}
}

type rewrite struct{ base string }

func (r rewrite) RoundTrip(q *http.Request) (*http.Response, error) {
	q = q.Clone(q.Context())
	q.URL.Scheme = "http"
	q.URL.Host = strings.TrimPrefix(r.base, "http://")
	return http.DefaultTransport.RoundTrip(q)
}

func TestColors(t *testing.T) {
	cases := map[[2]string]int{
		{"Gathering", "Pine Tree"}: LightGrn, {"Converting", "Backpack"}: Brown, {"Error", "Roblox closed"}: Red,
		{"Traveling", "Hive"}: Grey, {"Starting", "Spirit Bear quest"}: Orange, {"Completed", "Spirit Bear quest"}: Green,
		{"Warning", "Stuck"}: Yellow, {"Startup", "Lune"}: White, {"Resetting", "Character 1"}: Grey,
	}
	for k, want := range cases {
		if got := ColorFor(k[0], k[1]); got != want {
			t.Errorf("%v: %d, want %d", k, got, want)
		}
	}
}

func TestPayloadNameAvatarPing(t *testing.T) {
	p := Payload(Target{Name: "Lune", Avatar: "https://x/y.png"}, Message{Text: "[00:00:00] Error: x", Color: Red, Ping: "123"})
	if p["username"] != "Lune" || p["avatar_url"] != "https://x/y.png" || p["content"] != "<@123>" {
		t.Fatalf("%v", p)
	}
}
