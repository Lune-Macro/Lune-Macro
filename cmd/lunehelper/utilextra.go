package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// /emoji, /translate (and the "Translate to English" message menu) and the /settings dashboard.

// Emoji ---------------------------------------------------------------------------------------

var reAnyEmoji = regexp.MustCompile(`<(a?):(\w+):(\d+)>`)

func emojiURL(id string, animated bool) string {
	ext := "png"
	if animated {
		ext = "gif"
	}
	return "https://cdn.discordapp.com/emojis/" + id + "." + ext
}

func (b *Bot) emojiCommand() *Command {
	return &Command{Name: "emoji", Desc: "Enlarge an emoji, or add one to this server", Category: "Info", Cooldown: 3,
		Options: []*discordgo.ApplicationCommandOption{
			sub("show", "Show an emoji big, with its link", optStr("emoji", "A custom emoji", true)),
			sub("add", "Add an emoji to this server (needs Manage Expressions)", optStr("emoji", "A custom emoji from anywhere, or an image link", true), optStr("name", "Its name here", false)),
		},
		Run: func(c *Ctx) error {
			raw := strings.TrimSpace(c.Str("emoji"))
			m := reAnyEmoji.FindStringSubmatch(raw)
			if c.Sub == "show" || c.Sub == "" {
				if m == nil {
					return c.Fail("That's not a custom emoji. (Built-in emoji like 😀 don't have their own image here.)")
				}
				u := emojiURL(m[3], m[1] == "a")
				e := Embed(colLune, ":"+m[2]+":", fmt.Sprintf("ID `%s` · [Open image](%s)", m[3], u))
				e.Image = &discordgo.MessageEmbedImage{URL: u + "?size=256"}
				return c.Reply(e, false)
			}
			if !b.isAdminCtx(c) && b.memberPerms(c.Guild, "", c.Member)&discordgo.PermissionManageGuildExpressions == 0 {
				return c.Fail("You need the Manage Expressions permission.")
			}
			name, src := c.Str("name"), raw
			if m != nil {
				src = emojiURL(m[3], m[1] == "a")
				name = orStr(name, m[2])
			}
			if !strings.HasPrefix(src, "https://") {
				return c.Fail("Give a custom emoji or an https:// image link.")
			}
			name = regexp.MustCompile(`[^A-Za-z0-9_]`).ReplaceAllString(orStr(name, "emoji"), "_")
			if len(name) < 2 {
				name = "emoji_" + name
			}
			c.Defer(true)
			img, ctype, err := fetchImage(src, 256<<10)
			if err != nil {
				return c.Fail("I couldn't download that image: " + err.Error())
			}
			em, err := c.S.GuildEmojiCreate(c.Guild, &discordgo.EmojiParams{Name: trunc(name, 32), Image: "data:" + ctype + ";base64," + base64.StdEncoding.EncodeToString(img)})
			if err != nil {
				return friendlyErr(err)
			}
			return c.Ok(fmt.Sprintf("Added %s as `:%s:`.", em.MessageFormat(), em.Name))
		}}
}

// fetchImage downloads a small image (Discord's emoji limit is 256 KB).
func fetchImage(src string, limit int64) ([]byte, string, error) {
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Get(src)
	if err != nil {
		return nil, "", fmt.Errorf("couldn't reach it")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("the link answered %s", resp.Status)
	}
	ctype := strings.Split(resp.Header.Get("Content-Type"), ";")[0]
	if ctype != "image/png" && ctype != "image/gif" && ctype != "image/jpeg" && ctype != "image/webp" {
		return nil, "", fmt.Errorf("that isn't a PNG, GIF, JPG or WebP image")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > limit {
		return nil, "", fmt.Errorf("it's bigger than 256 KB")
	}
	return data, ctype, nil
}

// Translate -----------------------------------------------------------------------------------

// MyMemory's free translation API: no key needed, about 5,000 characters a day per IP address.
var translateURL = "https://api.mymemory.translated.net/get"

var langNames = map[string]string{"en": "English", "es": "Spanish", "fr": "French", "de": "German", "pt": "Portuguese", "it": "Italian", "nl": "Dutch",
	"pl": "Polish", "ru": "Russian", "uk": "Ukrainian", "tr": "Turkish", "ar": "Arabic", "hi": "Hindi", "id": "Indonesian", "vi": "Vietnamese",
	"th": "Thai", "ja": "Japanese", "ko": "Korean", "zh": "Chinese", "tl": "Filipino", "sv": "Swedish"}

var errNeedSource = fmt.Errorf("couldn't tell which language that is")

func translate(text, from, to string) (string, error) {
	if from == "" {
		from = "Autodetect"
	}
	q := url.Values{"q": {text}, "langpair": {from + "|" + to}}
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Get(translateURL + "?" + q.Encode())
	if err != nil {
		return "", fmt.Errorf("the translation service didn't answer")
	}
	defer resp.Body.Close()
	var r struct {
		ResponseData struct {
			TranslatedText string `json:"translatedText"`
		} `json:"responseData"`
		ResponseStatus  any    `json:"responseStatus"`
		ResponseDetails string `json:"responseDetails"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return "", fmt.Errorf("the translation service sent something odd")
	}
	status := fmt.Sprint(r.ResponseStatus)
	details := strings.ToUpper(r.ResponseDetails + " " + r.ResponseData.TranslatedText)
	switch {
	case strings.Contains(details, "INVALID SOURCE LANGUAGE") || strings.Contains(details, "AUTODETECT"):
		return "", errNeedSource
	case strings.Contains(details, "QUOTA") || strings.Contains(details, "LIMIT") || status == "429":
		return "", fmt.Errorf("the free translation limit for today is used up; try again tomorrow")
	case status != "200" && status != "":
		return "", fmt.Errorf("the translation service said: %s", orStr(r.ResponseDetails, status))
	}
	return strings.TrimSpace(r.ResponseData.TranslatedText), nil
}

func langChoices() []string {
	var out []string
	for _, k := range []string{"en", "es", "fr", "de", "pt", "it", "nl", "pl", "ru", "uk", "tr", "ar", "hi", "id", "vi", "th", "ja", "ko", "zh", "tl", "sv"} {
		out = append(out, k+"="+langNames[k])
	}
	return out
}

func (b *Bot) translateCommand() *Command {
	return &Command{Name: "translate", Desc: "Translate text into another language", Category: "Info", Cooldown: 5,
		Options: []*discordgo.ApplicationCommandOption{optStr("text", "What to translate (up to 450 characters)", true),
			optStr("to", "Into (default: English)", false, langChoices()...), optStr("from", "From (default: detect)", false, langChoices()...)},
		Run: func(c *Ctx) error {
			text := c.Str("text")
			if len(text) > 450 {
				return c.Fail("That's too long: up to 450 characters at a time.")
			}
			to := orStr(c.Str("to"), "en")
			out, err := translate(text, c.Str("from"), to)
			if err == errNeedSource {
				return c.Fail("I couldn't tell which language that is. Run it again and pick **from**.")
			}
			if err != nil {
				return c.Fail(capFirst(err.Error()) + ".")
			}
			e := Embed(colLune, "", trunc(out, 4000))
			e.Footer = &discordgo.MessageEmbedFooter{Text: "→ " + langNames[to] + " · MyMemory"}
			return c.Reply(e, false)
		}}
}

// translateMessage is the "Translate to English" right-click menu on a message.
func (b *Bot) translateMessage(c *Ctx, m *discordgo.Message) error {
	text := strings.TrimSpace(m.Content)
	if text == "" {
		return c.Fail("That message has no text.")
	}
	out, err := translate(trunc(text, 450), "", "en")
	if err == errNeedSource {
		return c.Fail("I couldn't tell which language that is. Try `/translate` and pick the language.")
	}
	if err != nil {
		return c.Fail(capFirst(err.Error()) + ".")
	}
	e := Embed(colLune, "", trunc(out, 4000))
	e.Footer = &discordgo.MessageEmbedFooter{Text: "→ English · MyMemory"}
	return c.Reply(e, true)
}

// Settings dashboard --------------------------------------------------------------------------

var settingsModules = []struct{ Key, Name string }{
	{"logging", "Logging"}, {"moderation", "Moderation"}, {"automod", "Automod"}, {"security", "Security"}, {"welcome", "Welcome and auto roles"},
	{"roles", "Reaction and button roles"}, {"levels", "Leveling"}, {"giveaways", "Giveaways"}, {"suggestions", "Suggestions and bug reports"},
	{"voice", "Temporary voice"}, {"help", "Help detection"}, {"lune", "Lune integrations"}, {"custom", "Custom commands"},
}

func (b *Bot) settingsView(guild, module string) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	g := b.cfg.get(guild)
	set := func(s string) string {
		if s == "" {
			return "not set"
		}
		return "<#" + s + ">"
	}
	var opts []discordgo.SelectMenuOption
	for _, m := range settingsModules {
		opts = append(opts, discordgo.SelectMenuOption{Label: m.Name, Value: m.Key, Default: m.Key == module})
	}
	rows := []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.SelectMenu{CustomID: "settings", Placeholder: "Pick a section", Options: opts}}}}
	toggle := func(key string, on bool) {
		label, style := "Turn on", discordgo.SuccessButton
		if on {
			label, style = "Turn off", discordgo.DangerButton
		}
		rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.Button{Label: label, Style: style, CustomID: "setsw:" + key}}})
	}
	e := Embed(colLune, "Settings", "")
	switch module {
	case "logging":
		l := g.Logs
		e.Title = "Settings · Logging"
		e.Description = fmt.Sprintf("Messages: %s\nMembers: %s\nModeration: %s\nServer: %s\nVoice: %s\nSecurity: %s\nBot: %s\n\nChange them in `/setup` (logs pages). Exclusions: `/config logexclude`.",
			set(l.Messages), set(l.Members), set(l.Moderation), set(l.Server), set(l.Voice), set(l.Security), set(l.Bot))
	case "moderation":
		var esc []string
		for _, s := range g.Mod.Escalation {
			esc = append(esc, fmt.Sprintf("%d warnings → %s", s.Warnings, s.Action))
		}
		e.Title = "Settings · Moderation"
		e.Description = fmt.Sprintf("Escalation: %s\nWarnings expire after: %s\nDM people about actions: %s\n\nChange with `/config escalation` and `/config warnexpiry`.",
			orStr(strings.Join(esc, ", "), "none"), map[bool]string{true: "never", false: fmt.Sprintf("%d days", g.Mod.WarnExpireDays)}[g.Mod.WarnExpireDays == 0], onOff(g.Mod.DMOnAction))
	case "automod":
		n := 0
		for _, r := range g.Automod.Rules {
			if r.Enabled {
				n++
			}
		}
		e.Title = "Settings · Automod"
		e.Description = fmt.Sprintf("Automod is **%s**. %d of %d rules on, %d regex rules, raid protection %s.\n\nDetails: `/automod status`, `/regex list`.", onOff(g.Automod.Enabled), n, len(g.Automod.Rules), len(g.Regex), onOff(g.Automod.Raid.Enabled))
		toggle("automod", g.Automod.Enabled)
	case "security":
		e.Title = "Settings · Security"
		e.Description = fmt.Sprintf("Anti-nuke protection is **%s**. Over a limit: %s.\n\nDetails and limits: `/security status`.", onOff(g.Security.Enabled), g.Security.Punish)
		toggle("security", g.Security.Enabled)
	case "welcome":
		w := g.Welcome
		e.Title = "Settings · Welcome and auto roles"
		e.Description = fmt.Sprintf("Welcome channel: %s\nLeave channel: %s\nAuto roles: %s\nVerify button role: %s\nMinimum account age: %d days\n\nChange with `/welcome`.",
			set(w.Channel), set(w.LeaveChannel), orStr(roleList(w.AutoRoles), "none"), orStr(roleList([]string{w.VerifyRole}), "none"), w.MinAgeDays)
		if w.VerifyRole == "" {
			e.Description = strings.Replace(e.Description, "<@&>", "none", 1)
		}
	case "roles":
		e.Title = "Settings · Roles"
		e.Description = fmt.Sprintf("%d reaction roles. Button role panels are posted with `/rolepanel`.\n\nManage with `/reactionrole`.", len(g.ReactionRoles))
	case "levels":
		e.Title = "Settings · Leveling"
		e.Description = fmt.Sprintf("Leveling is **%s**. %d reward roles.\n\nDetails: `/levels status`.", onOff(g.Levels.Enabled), len(g.Levels.Rewards))
		toggle("levels", g.Levels.Enabled)
	case "giveaways":
		n := 0
		_ = b.st.Each(gwPath(guild), func(_ string, raw []byte) bool {
			var gw Giveaway
			if json.Unmarshal(raw, &gw) == nil && !gw.Ended {
				n++
			}
			return true
		})
		e.Title = "Settings · Giveaways"
		e.Description = fmt.Sprintf("%d running. Start one with `/giveaway start`.", n)
	case "suggestions":
		e.Title = "Settings · Suggestions and bug reports"
		e.Description = fmt.Sprintf("Suggestions: %s\nBug reports: %s\nFeedback: %s\n\nChange them in `/setup`.", set(g.SuggestChannel), set(g.BugChannel), set(g.FeedbackChannel))
	case "voice":
		e.Title = "Settings · Temporary voice"
		e.Description = fmt.Sprintf("Join to Create: %s\nChannel names: %s\n\nSet up with `/voice setup`.", set(g.Voice.Hub), orStr(g.Voice.Name, "{user}'s channel"))
	case "help":
		e.Title = "Settings · Help detection"
		e.Description = fmt.Sprintf("Help detection is **%s**. Help channel: %s. Sensitivity: %s.\n\nDetails: `/helpdetect status`.", onOff(g.Help.Enabled), set(g.HelpChannel), g.Help.Sensitivity)
		toggle("help", g.Help.Enabled)
	case "lune":
		e.Title = "Settings · Lune integrations"
		e.Description = fmt.Sprintf("New versions are posted in: %s\nRole pinged for them: %s\nDownload channel: %s\n\nMembers use `/lune`, `/docs`, `/report` and `/updates`.",
			set(g.AnnounceChannel), orStr(roleList([]string{g.UpdatesRole}), "none"), set(g.GetLuneChannel))
		if g.UpdatesRole == "" {
			e.Description = strings.Replace(e.Description, "<@&>", "none", 1)
		}
	case "custom":
		e.Title = "Settings · Custom commands"
		e.Description = fmt.Sprintf("%d custom commands, %d autoresponders. Prefix: `%s`.\n\nManage with `/customcommand` and `/autoresponder`.", len(g.CustomCmds), len(g.Responses), g.Prefix)
	default:
		var lines []string
		state := map[string]bool{"automod": g.Automod.Enabled, "security": g.Security.Enabled, "levels": g.Levels.Enabled, "help": g.Help.Enabled && g.HelpChannel != "", "voice": g.Voice.Hub != ""}
		for _, m := range settingsModules {
			s := ""
			if on, ok := state[m.Key]; ok {
				s = " · " + onOff(on)
			}
			lines = append(lines, m.Name+s)
		}
		e.Description = "Pick a section below to see and change its settings. Everything saves right away.\n\n" + strings.Join(lines, "\n")
	}
	return e, rows
}

func (b *Bot) settingsCommand() *Command {
	b.comps["settings"] = func(c *Ctx, args []string) error {
		if !b.isAdminCtx(c) {
			return c.Fail("Only admins can change settings.")
		}
		mod := ""
		if v := c.Selected(); len(v) > 0 {
			mod = v[0]
		}
		e, comps := b.settingsView(c.Guild, mod)
		return c.Update(e, comps...)
	}
	b.comps["setsw"] = func(c *Ctx, args []string) error {
		if !b.isAdminCtx(c) || len(args) != 1 {
			return c.Fail("Only admins can change settings.")
		}
		key := args[0]
		_, err := b.editConfig(c, "Toggled "+key+" from /settings", func(g *GuildConfig) error {
			switch key {
			case "automod":
				g.Automod.Enabled = !g.Automod.Enabled
			case "security":
				g.Security.Enabled = !g.Security.Enabled
			case "levels":
				g.Levels.Enabled = !g.Levels.Enabled
			case "help":
				g.Help.Enabled = !g.Help.Enabled
			}
			return nil
		})
		if err != nil {
			return err
		}
		e, comps := b.settingsView(c.Guild, key)
		return c.Update(e, comps...)
	}
	return &Command{Name: "settings", Desc: "Dashboard of every setting, with quick switches", Category: "Setup", Perm: PermAdmin, Protected: true,
		Run: func(c *Ctx) error {
			e, comps := b.settingsView(c.Guild, "")
			return c.Reply(e, true, comps...)
		}}
}
