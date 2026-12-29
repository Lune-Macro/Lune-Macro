package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSiteFeed(t *testing.T) {
	b, err := os.ReadFile("/home/claude/arc-macro.github.io/releases.json")
	if err != nil {
		t.Skip("no local site build")
	}
	var f Feed
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.DownloadVersion == "" || f.Release(f.DownloadVersion) == nil || !strings.HasPrefix(f.DownloadURL, "https://") {
		t.Fatalf("feed: %+v", f.DownloadVersion)
	}
	for _, r := range f.Releases {
		e := ReleaseEmbed(&f, r, true)
		if len(e.Fields) == 0 || len(e.Fields) > 25 {
			t.Errorf("v%s: %d fields", r.Version, len(e.Fields))
		}
		total := len(e.Title) + len(e.Description) + len(e.Footer.Text)
		for _, fl := range e.Fields {
			if len(fl.Value) > 1024 || len(fl.Name) > 256 {
				t.Errorf("v%s: field too long (%d)", r.Version, len(fl.Value))
			}
			total += len(fl.Name) + len(fl.Value)
		}
		if total > 6000 {
			t.Errorf("v%s: embed is %d characters, Discord allows 6000", r.Version, total)
		}
	}
	d := DownloadEmbed(&f)
	if !strings.Contains(d.Description, f.DownloadURL) {
		t.Error("download link missing")
	}
}

func TestCommandsAndFAQ(t *testing.T) {
	for _, c := range Commands() {
		if len(c.Description) > 100 || len(c.Name) > 32 {
			t.Errorf("/%s: too long", c.Name)
		}
		for _, o := range c.Options {
			if len(o.Choices) > 25 {
				t.Errorf("/%s: too many choices", c.Name)
			}
			for _, ch := range o.Choices {
				if len(ch.Name) > 100 {
					t.Errorf("choice %q too long", ch.Name)
				}
			}
		}
	}
	for _, k := range faqOrder {
		if e := FAQEmbed(k); len(e.Description) > 4096 || e.Title == "Lune bot" {
			t.Errorf("faq %s", k)
		}
	}
}

func TestChunks(t *testing.T) {
	c := chunks([]string{strings.Repeat("a", 600), strings.Repeat("b", 600), "c"}, 1024)
	if len(c) != 2 || len(c[0]) != 600 || !strings.HasSuffix(c[1], "\nc") {
		t.Fatalf("%d %v", len(c), len(c[0]))
	}
}
