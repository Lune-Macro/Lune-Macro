package main

import (
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Release data comes from the website's releases.json (written by the site build).

// Feed is the website's releases.json.
type Feed struct {
	DownloadURL     string     `json:"download_url"`
	DownloadVersion string     `json:"download_version"`
	DownloadSHA256  string     `json:"download_sha256"`
	Site            string     `json:"site"`
	Discord         string     `json:"discord"`
	Requirements    [][]string `json:"requirements"`
	Works           [][]string `json:"works"`
	Soon            [][]string `json:"soon"`
	Notice          string     `json:"notice"` // maintenance or other notice from the site ("" = none)
	Releases        []Release  `json:"releases"`
}

// Release is one changelog entry; each change is [kind, text].
type Release struct {
	Version string      `json:"version"`
	Date    string      `json:"date"`
	Kind    string      `json:"kind"`
	Summary string      `json:"summary"`
	Changes [][2]string `json:"changes"`
}

func (f *Feed) Release(v string) *Release {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	for i := range f.Releases {
		if f.Releases[i].Version == v {
			return &f.Releases[i]
		}
	}
	return nil
}

const (
	site     = "https://lune-macro.github.io"
	github   = "https://github.com/Lune-Macro/Lune-Macro"
	maxField = 1024
)

// Lune's colours: dark and minimal, amber for Lune itself, red/green only where they mean something.
const (
	// every embed uses the Lune icon's amber, so the bot looks the same everywhere; the names
	// stay so a different colour per kind can come back by changing one line here
	colLune = 0xFDB61F // the Lune icon's amber
	colDark = colLune
	colGood = colLune
	colWarn = colLune
	colBad  = colLune
	colBlue = colLune
)

// Embed is the one embed style the bot uses everywhere.
func Embed(color int, title, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Title: title, Description: text, Color: color}
}

var kindName = map[string]string{"new": "New", "improved": "Improved", "fixed": "Fixed", "known": "Known issues", "removed": "Removed"}

// ReleaseEmbed lists a release's changes (grouped by kind) with the download link.
func ReleaseEmbed(f *Feed, r Release, announce bool) *discordgo.MessageEmbed {
	title := "Lune v" + r.Version
	if announce {
		title = "Lune v" + r.Version + " is out"
	}
	e := Embed(colLune, title, r.Summary)
	e.URL = site + "/changelog/"
	order := []string{"new", "improved", "fixed", "known", "removed"}
	groups := map[string][]string{}
	for _, c := range r.Changes {
		groups[c[0]] = append(groups[c[0]], "• "+c[1])
	}
	for k := range groups {
		if !contains(order, k) {
			order = append(order, k)
		}
	}
	for _, k := range order {
		if len(groups[k]) == 0 {
			continue
		}
		name := kindName[k]
		if name == "" {
			name = strings.ToUpper(k[:1]) + k[1:]
		}
		for n, chunk := range chunks(groups[k], maxField) {
			if n > 0 {
				name += " (cont.)"
			}
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: name, Value: chunk})
		}
	}
	if f != nil && f.DownloadVersion == r.Version && f.DownloadURL != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Download", Value: "[Lune v" + r.Version + "](" + f.DownloadURL + ") · [download page](" + site + "/download/)"})
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: r.Kind + " · " + r.Date}
	if len(e.Fields) > 25 {
		e.Fields = e.Fields[:25]
	}
	return e
}

// chunks joins lines into pieces of at most n characters (a line longer than n is cut).
func chunks(lines []string, n int) []string {
	var out []string
	cur := ""
	for _, l := range lines {
		if len(l) > n {
			l = l[:n-3] + "..."
		}
		if cur != "" && len(cur)+1+len(l) > n {
			out = append(out, cur)
			cur = ""
		}
		if cur != "" {
			cur += "\n"
		}
		cur += l
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func DownloadEmbed(f *Feed) *discordgo.MessageEmbed {
	if f.DownloadURL == "" || f.DownloadVersion == "" {
		return Embed(colDark, "No download yet", "Check "+site+"/download/")
	}
	e := Embed(colLune, "Lune v"+f.DownloadVersion, "**[Download Lune-v"+f.DownloadVersion+".exe]("+f.DownloadURL+")**\nWindows only. Lune isn't code-signed yet, so Windows may say \"Windows protected your PC\": click **More info**, then **Run anyway**.")
	e.URL = site + "/download/"
	if r := f.Release(f.DownloadVersion); r != nil {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "What's new", Value: r.Summary + "\nFull list: `/changelog`"})
		e.Footer = &discordgo.MessageEmbedFooter{Text: r.Kind + " · " + r.Date}
	}
	if f.DownloadSHA256 != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "SHA-256", Value: "`" + f.DownloadSHA256 + "`"})
	}
	e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Setup", Value: "[Installation](" + site + "/docs/#install) · [First-time setup](" + site + "/docs/#setup)"})
	return e
}

// DefaultFAQ is the FAQ a new server starts with (from the website's docs); admins can change it
// with /faqadmin.
func DefaultFAQ() []FAQEntry {
	return []FAQEntry{
		{"install", "Installing Lune", "Lune is a single app, **Lune.exe**, with no installer. Put it in its own folder and double-click it. If Windows says \"Windows protected your PC\", click **More info → Run anyway** (Lune isn't code-signed yet). If it doesn't open at all, install the Microsoft Edge WebView2 Runtime.\nTo update, replace Lune.exe with the new one: your data in `%APPDATA%\\Lune` stays."},
		{"setup", "First-time setup", "1. Open Bee Swarm and keep the window visible (not minimized).\n2. In Lune, go to **Home → Tools** and run **Find Roblox**, **Read honey** and **Test movement**.\n3. In **Settings → Macro**, set your hive slot and exact move speed (without haste), and pick your sprinkler (hotbar slot 1).\n4. Pick up to 3 fields and press **F1** to start (**F2** pause, **F3** stop)."},
		{"quests", "Quests", "Turn on the quest givers you want in **Macro → Quests**. In Bee Swarm's Quest Menu, tick the quests you want Lune to follow so they stay pinned on the left. Run **Home → Tools → Check quests** once to see what it read.\nLune does pollen and goo goals; kills, items and tokens are listed for you."},
		{"webhook", "Discord webhook", "Paste a webhook URL from your channel's settings (Integrations → Webhooks) into **Settings → Notifications**, then click **Send test message**."},
		{"remote", "Lune Remote (control Lune from Discord)", "Lune can run its own bot so you can use /status, /start, /pause, /stop, /honey and /screenshot from your phone. Setup: " + site + "/docs/#discord-bot"},
		{"honey", "Honey shows \"couldn't read\"", "Lune reads the screen with Windows' built-in text recognition. Make sure an English language pack is installed and that nothing covers the honey counter."},
		{"roblox", "\"Roblox not found\"", "Make sure Bee Swarm is open and not minimized, then run **Find Roblox** in **Home → Tools** again."},
		{"crash", "Lune closed on its own", "Lune keeps a log at `%APPDATA%\\Lune\\logs\\lune.log`, and if it crashes a `crash-….txt` file there says why. Post both in a help post with your Lune version."},
		{"safe", "Is it safe?", "Lune never reads Roblox's memory or injects anything: it only looks at the screen and presses keys. It's open source: " + github},
		{"mac", "Mac or mobile?", "No, Lune is Windows only."},
	}
}

func faqEmbed(f FAQEntry) *discordgo.MessageEmbed {
	e := Embed(colLune, f.Title, f.Text)
	e.Footer = &discordgo.MessageEmbedFooter{Text: "More in the docs: " + site + "/docs/"}
	return e
}

func linksEmbed(g GuildConfig) *discordgo.MessageEmbed {
	t := "**Website** " + site + "\n**Download** " + site + "/download/\n**Docs** " + site + "/docs/\n**Changelog** " + site + "/changelog/\n**Source code** " + github
	if g.InviteURL != "" {
		t += "\n**Invite** " + g.InviteURL
	}
	return Embed(colLune, "Lune links", t)
}
