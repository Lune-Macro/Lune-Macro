package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Lune-specific commands: /lune (version, status, changelog, updates, requirements, download,
// guide) and /docs (search the documentation). Everything comes from the website's
// releases.json and docs.json, so nothing about Lune is hardcoded in the bot.

type DocSection struct {
	Key   string `json:"key"`
	Group string `json:"group"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

type Docs struct {
	Site     string       `json:"site"`
	Sections []DocSection `json:"sections"`
}

var docsURL = site + "/docs.json" // a var so tests can point it at a local copy

var (
	docsMu   sync.Mutex
	docs     *Docs
	docsTime time.Time
)

func getDocs() (*Docs, error) {
	docsMu.Lock()
	defer docsMu.Unlock()
	if docs != nil && time.Since(docsTime) < 10*time.Minute {
		return docs, nil
	}
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Get(docsURL + "?t=" + fmt.Sprint(time.Now().Unix()))
	if err != nil {
		return docs, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return docs, fmt.Errorf("the website answered %s", resp.Status)
	}
	var d Docs
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&d); err != nil {
		return docs, err
	}
	docs, docsTime = &d, time.Now()
	return docs, nil
}

// searchDocs ranks sections for a query: title words count most, then words in the text.
func searchDocs(d *Docs, q string) []DocSection {
	words := strings.Fields(normalize(q))
	type hit struct {
		s     DocSection
		score int
	}
	var hits []hit
	for _, s := range d.Sections {
		title, text := " "+normalize(s.Title+" "+s.Key)+" ", " "+normalize(s.Text)+" "
		score := 0
		if strings.EqualFold(strings.TrimSpace(q), s.Title) || strings.EqualFold(strings.TrimSpace(q), s.Key) {
			score += 100
		}
		for _, w := range words {
			if len(w) < 3 {
				continue
			}
			if strings.Contains(title, w) {
				score += 10
			}
			score += min(strings.Count(text, w), 5)
		}
		if score > 0 {
			hits = append(hits, hit{s, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]DocSection, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.s)
	}
	return out
}

// excerpt is the part of a section's text around the first query word (whole lines).
func excerpt(text, q string, max int) string {
	lines := strings.Split(text, "\n")
	start := 0
	for _, w := range strings.Fields(normalize(q)) {
		if len(w) < 3 {
			continue
		}
		for i, l := range lines {
			if strings.Contains(normalize(l), w) {
				start = i
				break
			}
		}
		break
	}
	start = max0(start - 1)
	var out []string
	n := 0
	for _, l := range lines[start:] {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if n+len(l) > max {
			out = append(out, "…")
			break
		}
		out = append(out, l)
		n += len(l) + 1
	}
	return strings.Join(out, "\n")
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
}

func (b *Bot) luneCommands() []*Command {
	return []*Command{
		{Name: "lune", Desc: "About Lune: version, status, changelog, requirements, download, guide", Category: "Lune", Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{
				sub("info", "What Lune is, with links"),
				sub("version", "The newest version"),
				sub("status", "What works today, what's being built, and any notice"),
				sub("changelog", "What changed in a version", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "version", Description: "Which version (default: newest)", Autocomplete: true}),
				sub("updates", "Get (or stop getting) pinged for new versions"),
				sub("requirements", "What you need to run Lune"),
				sub("download", "Download link and checksum"),
				sub("guide", "Getting started: install and first setup"),
			},
			Run: b.cmdLune},
		{Name: "docs", Desc: "Search Lune's documentation", Category: "Lune", Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionString, Name: "query", Description: "What you're looking for (e.g. hotkeys, webhook, crash)", Required: true, Autocomplete: true}},
			Run: func(c *Ctx) error {
				d, err := getDocs()
				if d == nil {
					return c.Fail("I couldn't load the docs right now (" + friendlyErr(err).Error() + "). They're at " + site + "/docs/")
				}
				q := c.Str("query")
				hits := searchDocs(d, q)
				if len(hits) == 0 {
					return c.Info(fmt.Sprintf("Nothing in the docs matches **%s**. Browse them at %s/docs/ or ask in the help channel.", q, site))
				}
				top := hits[0]
				e := Embed(colLune, top.Title, trunc(excerpt(top.Text, q, 1500), 2000)+"\n\n[Read the full section]("+top.URL+")")
				e.Author = &discordgo.MessageEmbedAuthor{Name: "Lune docs · " + top.Group}
				if len(hits) > 1 {
					var more []string
					for _, h := range hits[1:min(4, len(hits))] {
						more = append(more, fmt.Sprintf("[%s](%s)", h.Title, h.URL))
					}
					e.Fields = []*discordgo.MessageEmbedField{{Name: "Also about this", Value: strings.Join(more, " · ")}}
				}
				return c.Reply(e, false)
			}},
	}
}

func (b *Bot) cmdLune(c *Ctx) error {
	if c.Sub == "updates" {
		if cmd := b.reg.Get("updates"); cmd != nil {
			return cmd.Run(c)
		}
	}
	f, err := getFeed()
	if f == nil {
		return c.Fail("I couldn't reach the Lune website right now (" + friendlyErr(err).Error() + "). It's at " + site)
	}
	switch c.Sub {
	case "version":
		if len(f.Releases) == 0 {
			return c.Info("No releases yet.")
		}
		r := f.Releases[0]
		e := Embed(colLune, "Lune v"+r.Version, r.Summary)
		e.Fields = []*discordgo.MessageEmbedField{{Name: "Released", Value: r.Date, Inline: true}, {Name: "Type", Value: orStr(r.Kind, "Release"), Inline: true}}
		if f.DownloadVersion != "" && f.DownloadVersion != r.Version {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Download", Value: "v" + f.DownloadVersion, Inline: true})
		}
		return c.Reply(e, false)
	case "changelog":
		v := strings.TrimPrefix(c.Str("version"), "v")
		for _, r := range f.Releases {
			if v == "" || r.Version == v {
				return c.Reply(ReleaseEmbed(f, r, false), false)
			}
		}
		return c.Fail("There's no version " + v + ". Start typing to see them.")
	case "requirements":
		if len(f.Requirements) == 0 {
			return c.Info("See " + site + "/download/ for requirements.")
		}
		var lines []string
		for _, kv := range f.Requirements {
			if len(kv) == 2 {
				lines = append(lines, "**"+kv[0]+":** "+kv[1])
			}
		}
		return c.Reply(Embed(colLune, "System requirements", strings.Join(lines, "\n")), false)
	case "download":
		return c.Reply(DownloadEmbed(f), false)
	case "status":
		e := Embed(colLune, "Lune status", "")
		if f.Notice != "" {
			e.Description = "**Notice:** " + f.Notice + "\n"
		}
		if len(f.Releases) > 0 {
			e.Description += fmt.Sprintf("Newest version: **v%s** (%s).", f.Releases[0].Version, f.Releases[0].Date)
		}
		list := func(kv [][]string) string {
			var out []string
			for _, x := range kv {
				if len(x) == 2 {
					out = append(out, "**"+x[0]+"**: "+trunc(x[1], 90))
				}
			}
			return trunc(strings.Join(out, "\n"), 1024)
		}
		if len(f.Works) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Works today", Value: list(f.Works)})
		}
		if len(f.Soon) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Being built", Value: list(f.Soon)})
		}
		var known []string
		if len(f.Releases) > 0 {
			for _, ch := range f.Releases[0].Changes {
				if len(ch) == 2 && ch[0] == "known" {
					known = append(known, "• "+ch[1])
				}
			}
		}
		if len(known) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Known issues", Value: trunc(strings.Join(known, "\n"), 1024)})
		}
		return c.Reply(e, false)
	case "guide":
		d, _ := getDocs()
		if d == nil {
			return c.Info("The getting-started guide is at " + site + "/docs/#install")
		}
		e := Embed(colLune, "Getting started with Lune", "")
		for _, s := range d.Sections {
			if s.Key == "install" || s.Key == "setup" {
				e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: s.Title, Value: trunc(excerpt(s.Text, "", 900), 1000) + "\n[More](" + s.URL + ")"})
			}
		}
		return c.Reply(e, false)
	default:
		e := Embed(colLune, "Lune", "A free Bee Swarm Simulator macro for Windows. It only looks at the screen and presses keys: no memory reading, no injection.")
		if len(f.Releases) > 0 {
			e.Description += fmt.Sprintf("\n\nNewest version: **v%s**.", f.Releases[0].Version)
		}
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Website", Value: "[" + strings.TrimPrefix(site, "https://") + "](" + site + ")", Inline: true},
			{Name: "Download", Value: "[Get Lune](" + site + "/download/)", Inline: true},
			{Name: "Docs", Value: "[Read them](" + site + "/docs/)", Inline: true},
			{Name: "Source", Value: "[GitHub](" + github + ")", Inline: true},
		}
		if f.Notice != "" {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Notice", Value: f.Notice})
		}
		return c.Reply(e, false)
	}
}
