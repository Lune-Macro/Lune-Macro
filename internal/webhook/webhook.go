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

var colors = map[string]int{"info": 0x86E36A, "warn": 0xE3C46A, "error": 0xE36A6A, "done": 0x6FD6FF}

var client = &http.Client{Timeout: 15 * time.Second}

// Send posts an embed without blocking. img may be nil.
func Send(url, title, text, kind string, img image.Image, ping string) {
	if !strings.HasPrefix(url, "https://") {
		return
	}
	go func() { _ = send(url, title, text, kind, img, ping) }()
}

func send(url, title, text, kind string, img image.Image, ping string) error {
	if len(text) > 4000 {
		text = text[:4000]
	}
	color, ok := colors[kind]
	if !ok {
		color = colors["info"]
	}
	embed := map[string]any{"title": title, "description": text, "color": color}
	payload := map[string]any{"username": "Lune", "embeds": []any{embed}}
	if ping != "" {
		payload["content"] = "<@" + ping + ">"
	}
	if img == nil {
		body, _ := json.Marshal(payload)
		_, err := client.Post(url, "application/json", bytes.NewReader(body))
		return err
	}
	embed["image"] = map[string]string{"url": "attachment://lune.png"}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="payload_json"`)
	h.Set("Content-Type", "application/json")
	pw, _ := mw.CreatePart(h)
	_ = json.NewEncoder(pw).Encode(payload)
	fw, _ := mw.CreateFormFile("files[0]", "lune.png")
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(fw, img)
	_ = mw.Close()
	resp, err := client.Post(url, mw.FormDataContentType(), &buf)
	if err == nil {
		resp.Body.Close()
	}
	return err
}
