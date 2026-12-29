package main

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Regex rules: admin-written patterns that match messages and do something (delete, warn,
// timeout..., and/or reply). Go's regexp engine is RE2: matching time grows linearly with the
// message, so no pattern can hang the bot (no catastrophic backtracking), and patterns are only
// ever matched, never executed. Patterns are also capped in length and compiled size.
type RegexRule struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	Pattern        string   `json:"pattern"`
	Action         string   `json:"action"`   // none | delete | warn | timeout | kick | ban
	Minutes        int      `json:"minutes"`  // timeout length
	Response       string   `json:"response"` // optional reply ({user} {help} {getlune})
	CooldownS      int      `json:"cooldown_s"`
	IgnoreChannels []string `json:"ignore_channels"`
	IgnoreRoles    []string `json:"ignore_roles"`
	Enabled        bool     `json:"enabled"`
	Notify         bool     `json:"notify"` // tell staff
}

const (
	maxPatternLen  = 500
	maxPatternInst = 4000 // compiled program size
	maxMatchLen    = 4000 // characters of a message that are checked
)

// checkPattern rejects patterns that don't compile or are too big.
func checkPattern(p string) error {
	if strings.TrimSpace(p) == "" {
		return fmt.Errorf("the pattern is empty")
	}
	if len(p) > maxPatternLen {
		return fmt.Errorf("patterns can be at most %d characters", maxPatternLen)
	}
	re, err := syntax.Parse("(?i)"+p, syntax.Perl)
	if err != nil {
		return fmt.Errorf("that pattern isn't valid: %v", err)
	}
	prog, err := syntax.Compile(re.Simplify())
	if err != nil {
		return fmt.Errorf("that pattern isn't valid: %v", err)
	}
	if len(prog.Inst) > maxPatternInst {
		return fmt.Errorf("that pattern is too complex (%d steps, the limit is %d)", len(prog.Inst), maxPatternInst)
	}
	if regexp.MustCompile("(?i)" + p).MatchString("") {
		return fmt.Errorf("that pattern matches every message (it matches empty text)")
	}
	return nil
}

var (
	rxMu    sync.Mutex
	rxCache = map[string]*regexp.Regexp{}
)

func compiled(p string) *regexp.Regexp {
	rxMu.Lock()
	defer rxMu.Unlock()
	if r, ok := rxCache[p]; ok {
		return r
	}
	var r *regexp.Regexp
	if checkPattern(p) == nil {
		r = regexp.MustCompile("(?i)" + p)
	}
	if len(rxCache) > 2000 {
		rxCache = map[string]*regexp.Regexp{}
	}
	rxCache[p] = r
	return r
}

// MatchRegex is the first enabled rule that matches text (for this channel/member).
func MatchRegex(rules []RegexRule, text, channel, parent string, roles []string) (*RegexRule, string) {
	if len(text) > maxMatchLen {
		text = text[:maxMatchLen]
	}
	for i := range rules {
		r := &rules[i]
		if !r.Enabled || contains(r.IgnoreChannels, channel) || (parent != "" && contains(r.IgnoreChannels, parent)) {
			continue
		}
		skip := false
		for _, ro := range roles {
			if contains(r.IgnoreRoles, ro) {
				skip = true
			}
		}
		if skip {
			continue
		}
		if re := compiled(r.Pattern); re != nil {
			if m := re.FindString(text); m != "" {
				return r, m
			}
		}
	}
	return nil, ""
}

// regexRules runs on every message. True if the message was removed.
func (b *Bot) regexRules(m *discordgo.Message, g GuildConfig) bool {
	if len(g.Regex) == 0 || b.isStaff(m.GuildID, m.ChannelID, m.Member) {
		return false
	}
	var roles []string
	if m.Member != nil {
		roles = m.Member.Roles
	}
	r, hit := MatchRegex(g.Regex, m.Content, m.ChannelID, b.parentOf(m.ChannelID), roles)
	if r == nil {
		return false
	}
	if r.CooldownS > 0 && b.hcd.hit(fmt.Sprintf("rx%s%d%s", m.GuildID, r.ID, m.Author.ID), time.Duration(r.CooldownS)*time.Second) > 0 {
		return false
	}
	b.stat(m.GuildID, "regex", 1)
	reason := fmt.Sprintf("Regex rule #%d (%s)", r.ID, r.Name)
	removed := false
	if r.Action != "" && r.Action != "none" {
		detail := "matched `" + trunc(hit, 80) + "`"
		removed = b.punish(m, g, "delete", 0, reason, detail) // every action deletes the message first
		if r.Action != "delete" {
			b.punish(m, g, r.Action, r.Minutes, reason, detail)
		}
	}
	if r.Response != "" {
		text := fillTemplate(r.Response, b.helpVars(g, m.Author.ID))
		ms := &discordgo.MessageSend{Content: text, AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{m.Author.ID}}}
		if !removed {
			ms.Reference = m.Reference()
		}
		_, _ = b.S.ChannelMessageSendComplex(m.ChannelID, ms)
	}
	if r.Notify && g.StaffChannel != "" {
		_, _ = b.S.ChannelMessageSendEmbed(g.StaffChannel, Embed(colWarn, "Regex rule matched", fmt.Sprintf("%s in <#%s>\nRule #%d **%s** matched `%s`\n%s", userTag(m.Author), m.ChannelID, r.ID, r.Name, trunc(hit, 100), msgLink(m.GuildID, m.ChannelID, m.ID))))
	}
	return removed
}

func msgLink(guild, channel, id string) string {
	return fmt.Sprintf("https://discord.com/channels/%s/%s/%s", guild, channel, id)
}

// RegexPresets are example rules admins can add with /regex presets.
var RegexPresets = []RegexRule{
	{Name: "Free Nitro / gift scams", Pattern: `\b(free|claim|get)\s+(discord\s+)?nitro\b|\bnitro\s+(for\s+)?free\b|discord\.?gift`, Action: "delete", Notify: true},
	{Name: "Steam gift scams", Pattern: `\b(steam)\s*(gift|giftcard|card|wallet)\b.*\b(free|claim|50\$|\$50)\b|\bi\s+(accidentally\s+)?reported\s+you\b`, Action: "delete", Notify: true},
	{Name: "Phishing lookalike domains", Pattern: `https?://[^\s/]*(dlscord|d1scord|disc0rd|discorcl|discordd|discrod|dsicord|discord-(gift|nitro|app)|discordnitro|steamcommunlty|stearncommunity|steamcomunity|steamcommmunity|roblox-|robux)[^\s/]*\.[a-z]{2,}`, Action: "delete", Notify: true},
	{Name: "IP / URL-shortener links", Pattern: `https?://(\d{1,3}\.){3}\d{1,3}|https?://(bit\.ly|tinyurl\.com|cutt\.ly|is\.gd|rebrand\.ly|shorturl\.at|grabify\.link|iplogger\.\w+)/`, Action: "delete", Notify: true},
	{Name: "Spam phrases", Pattern: `\b(dm me for|check my bio|crypto airdrop|investment opportunity|earn \$\d+ (a|per) (day|week)|onlyfans)\b`, Action: "delete"},
	{Name: "Support question (reply)", Pattern: `\bhow (do|can) i (use|set ?up|configure) (lune|the macro)\b`, Action: "none", Response: "Check the setup guide in {getlune}, or make a help post in {help}.", CooldownS: 300},
	{Name: "Repeated laughing / keysmash", Pattern: `^(?:(?:ha|lo|xd|he)\s*){12,}$`, Action: "delete"},
}

func (b *Bot) regexCommand() *Command {
	actions := []string{"none=No action (reply only)", "delete=Delete the message", "warn=Delete + warn", "timeout=Delete + timeout", "kick=Delete + kick", "ban=Delete + ban"}
	idOpt := func() *discordgo.ApplicationCommandOption {
		return optInt("id", "The rule's number (see /regex list)", true, 1, 100000)
	}
	return &Command{Name: "regex", Desc: "Manage regex rules that match messages", Category: "Automod", Perm: PermAdmin, Protected: false,
		Options: []*discordgo.ApplicationCommandOption{
			sub("list", "Show every rule"),
			sub("add", "Add a rule", optStr("name", "What it's for", true), optStr("pattern", "Regex (case-insensitive)", true), optStr("action", "What to do", false, actions...),
				optStr("response", "Reply to send ({user} {help} {getlune})", false), optInt("minutes", "Timeout length", false, 1, 40320), optInt("cooldown", "Seconds between triggers per user", false, 0, 86400), optBool("notify", "Tell staff", false)),
			sub("edit", "Change a rule", idOpt(), optStr("name", "What it's for", false), optStr("pattern", "Regex", false), optStr("action", "What to do", false, actions...),
				optStr("response", "Reply (\"none\" to remove)", false), optInt("minutes", "Timeout length", false, 1, 40320), optInt("cooldown", "Seconds between triggers per user", false, 0, 86400), optBool("notify", "Tell staff", false)),
			sub("remove", "Delete a rule", idOpt()),
			sub("toggle", "Turn a rule on or off", idOpt()),
			sub("test", "Test a pattern or all rules against a message", optStr("message", "Sample message", true), optStr("pattern", "A pattern to try (default: all rules)", false)),
			sub("exclude", "Make a rule ignore a channel or role (again to undo)", idOpt(), optChan("channel", "Channel", false), optRole("role", "Role", false)),
			sub("presets", "Add example rules (scams, phishing, spam...)"),
		},
		Run: b.cmdRegex}
}

func (b *Bot) cmdRegex(c *Ctx) error {
	g := c.Cfg()
	id := c.Int("id", 0)
	find := func(g *GuildConfig) *RegexRule {
		for i := range g.Regex {
			if g.Regex[i].ID == id {
				return &g.Regex[i]
			}
		}
		return nil
	}
	switch c.Sub {
	case "list":
		if len(g.Regex) == 0 {
			return c.Info("No regex rules yet. Add one with `/regex add`, or start from examples with `/regex presets`.")
		}
		var lines []string
		for _, r := range g.Regex {
			st := "on"
			if !r.Enabled {
				st = "off"
			}
			extra := ""
			if r.Response != "" {
				extra += " · replies"
			}
			if r.CooldownS > 0 {
				extra += fmt.Sprintf(" · %ds cooldown", r.CooldownS)
			}
			if len(r.IgnoreChannels)+len(r.IgnoreRoles) > 0 {
				extra += fmt.Sprintf(" · %d exclusion(s)", len(r.IgnoreChannels)+len(r.IgnoreRoles))
			}
			lines = append(lines, fmt.Sprintf("**#%d %s** (%s) · %s%s\n`%s`", r.ID, r.Name, st, actionName(r.Action, r.Minutes), extra, trunc(r.Pattern, 150)))
		}
		return c.Reply(Embed(colDark, "Regex rules", trunc(strings.Join(lines, "\n"), 4000)), true)
	case "add":
		p := c.Str("pattern")
		if err := checkPattern(p); err != nil {
			return c.Fail(capFirst(err.Error()) + ".")
		}
		n, err := c.B.st.NextID([]string{"seq", c.Guild, "regex"})
		if err != nil {
			return err
		}
		r := RegexRule{ID: n, Name: c.Str("name"), Pattern: p, Action: orStr(c.Str("action"), "delete"), Minutes: c.Int("minutes", 10),
			Response: c.Str("response"), CooldownS: c.Int("cooldown", 0), Notify: c.Bool("notify", false), Enabled: true}
		if _, err := b.editConfig(c, fmt.Sprintf("Added regex rule #%d", n), func(g *GuildConfig) error { g.Regex = append(g.Regex, r); return nil }); err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Added rule **#%d**. Test it with `/regex test`.", n))
	case "edit":
		if c.Has("pattern") {
			if err := checkPattern(c.Str("pattern")); err != nil {
				return c.Fail(capFirst(err.Error()) + ".")
			}
		}
		_, err := b.editConfig(c, fmt.Sprintf("Edited regex rule #%d", id), func(g *GuildConfig) error {
			r := find(g)
			if r == nil {
				return fmt.Errorf("there's no rule #%d", id)
			}
			if c.Has("name") {
				r.Name = c.Str("name")
			}
			if c.Has("pattern") {
				r.Pattern = c.Str("pattern")
			}
			if c.Has("action") {
				r.Action = c.Str("action")
			}
			if c.Has("response") {
				r.Response = c.Str("response")
				if strings.EqualFold(r.Response, "none") {
					r.Response = ""
				}
			}
			if c.Has("minutes") {
				r.Minutes = c.Int("minutes", 10)
			}
			if c.Has("cooldown") {
				r.CooldownS = c.Int("cooldown", 0)
			}
			if c.Has("notify") {
				r.Notify = c.Bool("notify", false)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Saved rule #%d.", id))
	case "remove", "toggle":
		var name string
		_, err := b.editConfig(c, fmt.Sprintf("%s regex rule #%d", capFirst(c.Sub), id), func(g *GuildConfig) error {
			out := g.Regex[:0]
			found := false
			for _, r := range g.Regex {
				if r.ID == id {
					found, name = true, r.Name
					if c.Sub == "remove" {
						continue
					}
					r.Enabled = !r.Enabled
				}
				out = append(out, r)
			}
			if !found {
				return fmt.Errorf("there's no rule #%d", id)
			}
			g.Regex = out
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Done: rule #%d (%s).", id, name))
	case "exclude":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		if ch == "" && role == "" {
			return c.Fail("Pick a channel or a role.")
		}
		_, err := b.editConfig(c, fmt.Sprintf("Changed exclusions of regex rule #%d", id), func(g *GuildConfig) error {
			r := find(g)
			if r == nil {
				return fmt.Errorf("there's no rule #%d", id)
			}
			if ch != "" {
				r.IgnoreChannels = toggle(r.IgnoreChannels, ch)
			}
			if role != "" {
				r.IgnoreRoles = toggle(r.IgnoreRoles, role)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "test":
		msg := c.Str("message")
		if p := c.Str("pattern"); p != "" {
			if err := checkPattern(p); err != nil {
				return c.Fail(capFirst(err.Error()) + ".")
			}
			if m := compiled(p).FindString(msg); m != "" {
				return c.Info("Matches: `" + trunc(m, 200) + "`")
			}
			return c.Info("No match.")
		}
		r, m := MatchRegex(g.Regex, msg, c.Channel, "", nil)
		if r == nil {
			return c.Info("No rule matches.")
		}
		return c.Info(fmt.Sprintf("Rule **#%d %s** matches `%s` and would: %s", r.ID, r.Name, trunc(m, 100), actionName(r.Action, r.Minutes)))
	case "presets":
		var added []string
		_, err := b.editConfig(c, "Added example regex rules", func(g *GuildConfig) error {
			for _, p := range RegexPresets {
				dup := false
				for _, r := range g.Regex {
					if r.Pattern == p.Pattern {
						dup = true
					}
				}
				if dup {
					continue
				}
				n, err := b.st.NextID([]string{"seq", c.Guild, "regex"})
				if err != nil {
					return err
				}
				p.ID, p.Enabled, p.Minutes = n, true, 10
				g.Regex = append(g.Regex, p)
				added = append(added, fmt.Sprintf("#%d %s", n, p.Name))
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(added) == 0 {
			return c.Info("The examples are already added.")
		}
		return c.Ok("Added:\n" + strings.Join(added, "\n") + "\n\nThey're on. Check them with `/regex list` and change any with `/regex edit`.")
	}
	return nil
}

func actionName(a string, minutes int) string {
	switch a {
	case "", "none":
		return "no action"
	case "delete":
		return "delete"
	case "warn":
		return "delete + warn"
	case "timeout":
		return fmt.Sprintf("delete + %s timeout", durText(time.Duration(minutes)*time.Minute))
	case "kick":
		return "delete + kick"
	case "ban":
		return "delete + ban"
	case "tempban":
		return fmt.Sprintf("delete + %s ban", durText(time.Duration(minutes)*time.Minute))
	}
	return a
}

func orStr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
