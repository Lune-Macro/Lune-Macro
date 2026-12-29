package main

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Feed is the website's releases.json.
type Feed struct {
	DownloadURL     string    `json:"download_url"`
	DownloadVersion string    `json:"download_version"`
	DownloadSHA256  string    `json:"download_sha256"`
	Site            string    `json:"site"`
	Discord         string    `json:"discord"`
	Releases        []Release `json:"releases"`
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
	colMoon  = 0xF7A52F
	colRed   = 15085139
	colGrey  = 3223350
	maxField = 1024
)

func Embed(color int, title, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Title: title, Description: text, Color: color, Footer: &discordgo.MessageEmbedFooter{Text: "Lune"}}
}

var kindMark = map[string]string{"new": "✨ New", "improved": "🔧 Improved", "fixed": "🐛 Fixed", "known": "⚠️ Known issue", "removed": "🗑️ Removed"}

// ReleaseEmbed lists a release's changes (grouped by kind) with the download link.
func ReleaseEmbed(f *Feed, r Release, announce bool) *discordgo.MessageEmbed {
	title := "Lune v" + r.Version
	if announce {
		title = "Lune v" + r.Version + " is out"
	}
	e := Embed(colMoon, title, r.Summary)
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
		name := kindMark[k]
		if name == "" {
			name = strings.Title(k)
		}
		for n, chunk := range chunks(groups[k], maxField) {
			if n > 0 {
				name += " (more)"
			}
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: name, Value: chunk})
		}
	}
	if f != nil && f.DownloadVersion == r.Version && f.DownloadURL != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Download", Value: "[Lune v" + r.Version + "](" + f.DownloadURL + ") · [download page](" + site + "/download/)"})
	}
	e.Footer.Text = r.Kind + " · " + r.Date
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
			l = l[:n-1] + "…"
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

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func DownloadEmbed(f *Feed) *discordgo.MessageEmbed {
	if f.DownloadURL == "" || f.DownloadVersion == "" {
		return Embed(colGrey, "No download yet", "Check "+site+"/download/")
	}
	e := Embed(colMoon, "Download Lune v"+f.DownloadVersion, "**["+"Lune-v"+f.DownloadVersion+".exe"+"]("+f.DownloadURL+")**\nWindows only. Lune isn't code-signed yet, so Windows may say \"Windows protected your PC\": click **More info**, then **Run anyway**.")
	e.URL = site + "/download/"
	if r := f.Release(f.DownloadVersion); r != nil {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "What's new", Value: r.Summary + "\nFull list: `/changelog`"})
		e.Footer.Text = r.Kind + " · " + r.Date
	}
	if f.DownloadSHA256 != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "SHA-256", Value: "`" + f.DownloadSHA256 + "`"})
	}
	e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Setup", Value: "[Installation](" + site + "/docs/#install) · [Initial setup](" + site + "/docs/#setup)"})
	return e
}

// FAQ answers, from the website's docs.
type faqEntry struct{ title, text, anchor string }

var faqs = map[string]faqEntry{
	"install": {"Installing Lune", "Lune is a single app, **Lune.exe**, with no installer. Put it in its own folder and double-click it. If Windows says \"Windows protected your PC\", click **More info → Run anyway** (Lune isn't code-signed yet). If it doesn't open at all, install the Microsoft Edge WebView2 Runtime.\nTo update, replace Lune.exe with the new one: your data in `%APPDATA%\\Lune` stays.", "install"},
	"setup": {"First-time setup", "1. Open Bee Swarm and keep the window visible (not minimized).\n2. In Lune, go to **Home → Tools** and run **Find Roblox**, **Read honey** and **Test movement**.\n3. In **Settings → Macro**, set your hive slot and your exact move speed (without haste), and pick your sprinkler (hotbar slot 1).\n4. Pick up to 3 fields and press **F1** to start (**F2** pause, **F3** stop).", "setup"},
	"quests": {"Quests", "Turn on the quest givers you want in **Macro → Quests**. In Bee Swarm's Quest Menu, tick the quests you want Lune to follow so they stay pinned on the left: Lune reads pinned quests without clicking. Run **Home → Tools → Check quests** once to see what it read.\nLune does pollen and goo goals; kills, items and tokens are listed for you.", "macro"},
	"webhook": {"Discord webhook", "Paste a webhook URL from your Discord channel's settings (Integrations → Webhooks) into **Settings → Notifications**, then click **Send test message**. Lune posts each step of a run, honey reports, warnings and errors.", "macro"},
	"bot": {"Control Lune from Discord", "Lune can run its own Discord bot so you can use /status, /start, /pause, /stop, /honey, /screenshot, /quests and /log from your phone.\n1. At discord.com/developers, make a **New Application**, open **Bot** and click **Reset Token**. Copy it (keep it secret).\n2. In Lune, **Settings → Notifications → Discord bot**: paste the token, add your user ID, turn it on.\n3. In the Developer Portal, **Installation**: tick **User Install** and open the install link, so the commands work anywhere.", "discord-bot"},
	"honey": {"Honey shows \"couldn't read\"", "Lune reads the screen with the text recognition built into Windows. Make sure an English language pack is installed in Windows settings and that nothing covers the honey counter at the top of the game.", "troubleshooting"},
	"roblox": {"\"Roblox not found\"", "Make sure Bee Swarm is open and not minimized, then run **Find Roblox** in **Home → Tools** again.", "troubleshooting"},
	"crash": {"Lune closed on its own", "Lune keeps a log at `%APPDATA%\\Lune\\logs\\lune.log`, and if it crashes a `crash-….txt` file there says why. Post both here with your Lune version (shown under the sidebar).", "install"},
	"safe": {"Is it safe?", "Lune never reads Roblox's memory or injects anything: it only looks at the screen and presses keys, like you would. It's open source on GitHub.", "faq"},
	"mac": {"Mac or mobile?", "No, Lune is Windows only.", "faq"},
}

var faqOrder = []string{"install", "setup", "quests", "webhook", "bot", "honey", "roblox", "crash", "safe", "mac"}

func FAQEmbed(topic string) *discordgo.MessageEmbed {
	f, ok := faqs[topic]
	if !ok {
		return HelpEmbed()
	}
	e := Embed(colMoon, f.title, f.text)
	e.URL = site + "/docs/#" + f.anchor
	e.Footer.Text = "More in the docs: " + site + "/docs/"
	return e
}

func LinksEmbed() *discordgo.MessageEmbed {
	return Embed(colMoon, "Lune links", fmt.Sprintf("🌙 Website: %s\n⬇️ Download: %s/download/\n📖 Docs: %s/docs/\n📝 Changelog: %s/changelog/\n💻 Source code: %s", site, site, site, site, github))
}

func HelpEmbed() *discordgo.MessageEmbed {
	topics := make([]string, 0, len(faqOrder))
	for _, k := range faqOrder {
		topics = append(topics, "`"+k+"`")
	}
	return Embed(colMoon, "Lune bot", "`/download`: the newest Lune\n`/changelog [version]`: what changed\n`/faq <topic>`: quick answers ("+strings.Join(topics, ", ")+")\n`/links`: website, docs and source code")
}

// Commands are the slash commands the bot registers.
func Commands() []*discordgo.ApplicationCommand {
	var ch []*discordgo.ApplicationCommandOptionChoice
	for _, k := range faqOrder {
		ch = append(ch, &discordgo.ApplicationCommandOptionChoice{Name: faqs[k].title, Value: k})
	}
	return []*discordgo.ApplicationCommand{
		{Name: "download", Description: "Get the newest version of Lune"},
		{Name: "changelog", Description: "What changed in a version of Lune", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionString, Name: "version", Description: "e.g. 0.17.4 (default: the newest)"}}},
		{Name: "faq", Description: "Quick answers about Lune", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionString, Name: "topic", Description: "What it's about", Required: true, Choices: ch}}},
		{Name: "links", Description: "Lune's website, docs and source code"},
		{Name: "help", Description: "What this bot can do"},
	}
}
