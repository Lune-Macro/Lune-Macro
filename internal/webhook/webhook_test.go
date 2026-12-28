package webhook

import "testing"

func TestPayloadName(t *testing.T) {
	p := Payload(Target{URL: "https://x"}, "T", "hi", "info", "")
	if _, ok := p["username"]; ok {
		t.Fatal("no custom name: the webhook's own name must be kept (no username field)")
	}
	if _, ok := p["avatar_url"]; ok {
		t.Fatal("no custom avatar: avatar_url must be left out")
	}
	p = Payload(Target{URL: "https://x", Name: "  stupid guy ", Avatar: "https://i.imgur.com/a.png"}, "T", "hi", "info", "123")
	if p["username"] != "stupid guy" || p["avatar_url"] != "https://i.imgur.com/a.png" || p["content"] != "<@123>" {
		t.Fatalf("got %v", p)
	}
	p = Payload(Target{Avatar: "http://insecure"}, "T", "hi", "info", "")
	if _, ok := p["avatar_url"]; ok {
		t.Fatal("non-https avatar must be ignored")
	}
}
