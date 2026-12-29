// Package webhook sends Discord embeds (text + optional screenshot) in the background.
package webhook

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

// colours follow the Lune logo (#FEAB06); errors stay red so they stand out
var colors = map[string]int{"info": 0xFEAB06, "done": 0xFEAB06, "warn": 0xFFC94A, "error": 0xE5533D}

// Target is where and as whom to post. Empty Name/Avatar keep the webhook's own name and
// picture from Discord's channel settings.
type Target struct {
	URL, Name, Avatar string
}

var client = &http.Client{Timeout: 15 * time.Second}

// Send posts an embed without blocking. img may be nil.
func Send(t Target, title, text, kind string, img image.Image, ping string) {
	if !strings.HasPrefix(t.URL, "https://") {
		return
	}
	go func() {
		defer func() { _ = recover() }()
		_ = send(t, title, text, kind, img, ping)
	}()
}

// Payload builds the JSON body (exported for tests).
func Payload(t Target, title, text, kind, ping string) map[string]any {
	if len(text) > 4000 {
		text = text[:4000]
	}
	color, ok := colors[kind]
	if !ok {
		color = colors["info"]
	}
	embed := map[string]any{"title": title, "description": text, "color": color}
	payload := map[string]any{"embeds": []any{embed}}
	if name := []rune(strings.TrimSpace(t.Name)); len(name) > 0 { // Discord allows up to 80 characters
		payload["username"] = string(name[:min(len(name), 80)])
	}
	if av := strings.TrimSpace(t.Avatar); strings.HasPrefix(av, "https://") {
		payload["avatar_url"] = av
	}
	if ping != "" {
		payload["content"] = "<@" + ping + ">"
	}
	return payload
}

func send(t Target, title, text, kind string, img image.Image, ping string) error {
	url := t.URL
	payload := Payload(t, title, text, kind, ping)
	embed := payload["embeds"].([]any)[0].(map[string]any)
	if img == nil {
		body, _ := json.Marshal(payload)
		resp, err := client.Post(url, "application/json", bytes.NewReader(body))
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	embed["image"] = map[string]string{"url": "attachment://screenshot.png"}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="payload_json"`)
	h.Set("Content-Type", "application/json")
	pw, _ := mw.CreatePart(h)
	_ = json.NewEncoder(pw).Encode(payload)
	fw, _ := mw.CreateFormFile("files[0]", "screenshot.png")
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(fw, img)
	_ = mw.Close()
	resp, err := client.Post(url, mw.FormDataContentType(), &buf)
	if err == nil {
		resp.Body.Close()
	}
	return err
}
