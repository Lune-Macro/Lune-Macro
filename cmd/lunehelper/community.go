package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Community commands: help menu, links, changelog, updates role, polls, reminders, countdowns,
// definitions, choose/roll, AFK and feedback.

var categories = []string{"Help", "Lune", "Community", "Info", "Moderation", "Automod", "Setup"}

func (b *Bot) helpMenu(level, cat string, g GuildConfig) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	var opts []discordgo.SelectMenuOption
	counts := map[string][]string{}
	for _, c := range b.reg.Sorted() {
		lv := levelFor(g, c)
		if lv == PermOff || permRank[level] < permRank[lv] {
			continue
		}
		line := fmt.Sprintf("`/%s` %s", c.Name, c.Desc)
		if c.Prefix {
			line += " · also `" + g.Prefix + c.Name + "`"
		}
		counts[c.Category] = append(counts[c.Category], line)
	}
	for _, k := range categories {
		if len(counts[k]) > 0 {
			opts = append(opts, discordgo.SelectMenuOption{Label: k, Value: k, Default: k == cat, Description: fmt.Sprintf("%d commands", len(counts[k]))})
		}
	}
	if len(counts[cat]) == 0 {
		cat = "Help"
	}
	e := Embed(colLune, "Lune bot · "+cat, strings.Join(counts[cat], "\n"))
	var aliases []string
	for _, a := range g.Aliases {
		if a.Enabled {
			aliases = append(aliases, "/"+a.Name+" → /"+a.Target)
		}
	}
	foot := "Message commands work with " + g.Prefix + " or by mentioning the bot, e.g. @Lune av"
	if len(aliases) > 0 {
		foot += " · Aliases: " + strings.Join(aliases, ", ")
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: trunc(foot, 2048)}
	menu := discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.SelectMenu{CustomID: "helpmenu", Placeholder: "Category", Options: opts}}}
	return e, []discordgo.MessageComponent{menu}
}

func (b *Bot) communityCommands() []*Command {
	b.comps["helpmenu"] = func(c *Ctx, args []string) error {
		cat := "Help"
		if v := c.Selected(); len(v) > 0 {
			cat = v[0]
		}
		e, comps := b.helpMenu(b.level(c.Guild, c.Channel, c.Member), cat, c.Cfg())
		return c.Update(e, comps...)
	}
	b.comps["poll"] = b.pollVote
	b.modals["feedback"] = func(c *Ctx, args []string, f map[string]string) error {
		g := c.Cfg()
		if g.FeedbackChannel == "" {
			return c.Fail("Feedback isn't set up yet.")
		}
		e := Embed(colBlue, "Feedback", f["text"])
		e.Author = &discordgo.MessageEmbedAuthor{Name: c.User.Username, IconURL: c.User.AvatarURL("64")}
		e.Footer = &discordgo.MessageEmbedFooter{Text: "User ID " + c.User.ID}
		e.Timestamp = time.Now().Format(time.RFC3339)
		if _, _, err := c.B.post(g.FeedbackChannel, trunc("Feedback from "+c.User.Username, 90), &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}}); err != nil {
			return friendlyErr(err)
		}
		return c.Ok("Thanks, staff will read it.")
	}
	return []*Command{
		{Name: "help", Desc: "What this bot can do", Category: "Help", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				e, comps := c.B.helpMenu(c.B.level(c.Guild, c.Channel, c.Member), "Help", c.Cfg())
				return c.Reply(e, true, comps...)
			}},
		{Name: "links", Desc: "Lune's website, download, docs and source code", Category: "Lune", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error { return c.Reply(linksEmbed(c.Cfg()), false) }},
		{Name: "download", Desc: "Get the newest version of Lune", Category: "Lune", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				f, err := getFeed()
				if f == nil {
					return fmt.Errorf("couldn't reach the website: %v", err)
				}
				return c.Reply(DownloadEmbed(f), false)
			}},
		{Name: "changelog", Desc: "What changed in a version of Lune", Category: "Lune", Prefix: true, Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionString, Name: "version", Description: "e.g. 0.18.0 (default: the newest)", Autocomplete: true}},
			Run: func(c *Ctx) error {
				f, err := getFeed()
				if f == nil {
					return fmt.Errorf("couldn't reach the website: %v", err)
				}
				v := c.Str("version")
				if v == "" && len(f.Releases) > 0 {
					v = f.Releases[0].Version
				}
				r := f.Release(v)
				if r == nil {
					return c.Fail("There's no version " + v + ". See " + site + "/changelog/")
				}
				return c.Reply(ReleaseEmbed(f, *r, false), false)
			}},
		{Name: "updates", Desc: "Get (or stop getting) pinged for new Lune versions", Category: "Lune", Prefix: true, Cooldown: 5,
			Run: func(c *Ctx) error {
				r := c.Cfg().UpdatesRole
				if r == "" {
					return c.Info("Update pings aren't set up in this server.")
				}
				if contains(c.Member.Roles, r) {
					if err := c.S.GuildMemberRoleRemove(c.Guild, c.User.ID, r); err != nil {
						return friendlyErr(err)
					}
					return c.Ok("You won't be pinged for new versions anymore.")
				}
				if err := c.S.GuildMemberRoleAdd(c.Guild, c.User.ID, r); err != nil {
					return friendlyErr(err)
				}
				return c.Ok("You'll be pinged when a new version of Lune is out. Run `/updates` again to stop.")
			}},
		{Name: "invite", Desc: "The invite link for this server", Category: "Community", Prefix: true, Cooldown: 5,
			Run: func(c *Ctx) error {
				if u := c.Cfg().InviteURL; u != "" {
					return c.Text(u, false)
				}
				return c.Info("No invite link is set. Staff can set one with `/config general invite:`.")
			}},
		{Name: "poll", Desc: "Start a poll with buttons", Category: "Community", Cooldown: 30,
			Options: []*discordgo.ApplicationCommandOption{optStr("question", "The question", true), optStr("options", "2-5 choices separated by | (e.g. Yes | No | Maybe)", true),
				optStr("duration", "How long it runs, e.g. 1h or 2d (default 1d)", false)},
			Run: b.cmdPoll},
		{Name: "remindme", Desc: "Get a reminder later", Category: "Community", Prefix: true, Cooldown: 5,
			Options: []*discordgo.ApplicationCommandOption{optStr("in", "When, e.g. 30m, 2h, 1d", true), optStr("about", "What to remind you about", true)},
			Run:     b.cmdRemind},
		{Name: "reminders", Desc: "Your reminders", Category: "Community", Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{sub("list", "Show your reminders"), sub("cancel", "Cancel one", optInt("id", "Its number", true, 1, 1e9))},
			Run:     b.cmdReminders},
		{Name: "countdown", Desc: "A live countdown to a time", Category: "Community", Cooldown: 10,
			Options: []*discordgo.ApplicationCommandOption{optStr("to", "A time from now (2h, 3d) or a date (2027-01-01 18:00 UTC)", true), optStr("title", "What it's counting down to", false)},
			Run: func(c *Ctx) error {
				t, err := parseWhen(c.Str("to"))
				if err != nil {
					return c.Fail(capFirst(err.Error()) + ".")
				}
				title := orStr(c.Str("title"), "Countdown")
				e := Embed(colLune, title, fmt.Sprintf("%s\n%s", ts(t, "R"), ts(t, "F")))
				return c.Reply(e, false)
			}},
		{Name: "define", Desc: "Look up an English word", Category: "Community", Prefix: true, Cooldown: 5,
			Options: []*discordgo.ApplicationCommandOption{optStr("word", "The word", true)},
			Run: func(c *Ctx) error {
				c.Defer(false)
				e, err := define(c.Str("word"))
				if err != nil {
					return err
				}
				return c.Reply(e, false)
			}},
		{Name: "choose", Desc: "Pick one of several options", Category: "Community", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optStr("options", "Choices separated by , or |", true)},
			Run: func(c *Ctx) error {
				opts := splitChoices(c.Str("options"))
				if len(opts) < 2 {
					return c.Fail("Give at least two choices, separated by commas.")
				}
				return c.Reply(Embed(colDark, "", "I pick **"+opts[randInt(len(opts))]+"**."), false)
			}},
		{Name: "roll", Desc: "Roll dice, e.g. 2d6 (default 1d6)", Category: "Community", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optStr("dice", "e.g. d20, 2d6, 3d8+2", false)},
			Run: func(c *Ctx) error {
				res, err := rollDice(orStr(c.Str("dice"), "1d6"))
				if err != nil {
					return c.Fail(capFirst(err.Error()) + ".")
				}
				return c.Reply(Embed(colDark, "", res), false)
			}},
		{Name: "afk", Desc: "Let people know you're away when they mention you", Category: "Community", Prefix: true, Cooldown: 10,
			Options: []*discordgo.ApplicationCommandOption{optStr("reason", "Why (optional)", false)},
			Run: func(c *Ctx) error {
				a := afkEntry{Reason: trunc(orStr(c.Str("reason"), "AFK"), 200), Since: time.Now()}
				if err := c.B.st.Put([]string{"afk", c.Guild}, c.User.ID, a); err != nil {
					return err
				}
				return c.Reply(Embed(colDark, "", c.User.Mention()+" is AFK: "+a.Reason), false)
			}},
		{Name: "feedback", Desc: "Send feedback to the Lune team", Category: "Community", Cooldown: 120,
			Run: func(c *Ctx) error {
				if c.Cfg().FeedbackChannel == "" {
					return c.Info("Feedback isn't set up yet.")
				}
				return c.Modal("feedback", "Feedback for Lune", ti("text", "Your feedback", "", true, true, 2000))
			}},
	}
}

// AFK ------------------------------------------------------------------------------------------

type afkEntry struct {
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

func (b *Bot) afkCheck(m *discordgo.Message) {
	var me afkEntry
	if b.st.Get([]string{"afk", m.GuildID}, m.Author.ID, &me) == nil {
		if time.Since(me.Since) > 30*time.Second { // not the /afk message itself
			_ = b.st.Delete([]string{"afk", m.GuildID}, m.Author.ID)
			msg, err := b.S.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{Content: "Welcome back " + m.Author.Mention() + ", I removed your AFK.", AllowedMentions: &discordgo.MessageAllowedMentions{}})
			if err == nil {
				go func() { time.Sleep(8 * time.Second); _ = b.S.ChannelMessageDelete(m.ChannelID, msg.ID) }()
			}
		}
	}
	var lines []string
	for _, u := range m.Mentions {
		var a afkEntry
		if u.ID != m.Author.ID && b.st.Get([]string{"afk", m.GuildID}, u.ID, &a) == nil && len(lines) < 3 {
			lines = append(lines, fmt.Sprintf("**%s** is AFK: %s (%s)", u.Username, a.Reason, ts(a.Since, "R")))
		}
	}
	if len(lines) > 0 && b.hcd.hit("afk"+m.ChannelID+m.Author.ID, 30*time.Second) == 0 {
		_, _ = b.S.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{Content: strings.Join(lines, "\n"), Reference: m.Reference(), AllowedMentions: &discordgo.MessageAllowedMentions{}})
	}
}

// Polls ----------------------------------------------------------------------------------------

type Poll struct {
	ID       int            `json:"id"`
	Question string         `json:"question"`
	Options  []string       `json:"options"`
	Votes    map[string]int `json:"votes"` // user -> option
	Channel  string         `json:"channel"`
	Message  string         `json:"message"`
	Author   string         `json:"author"`
	Ends     time.Time      `json:"ends"`
	Closed   bool           `json:"closed"`
}

func pollEmbed(p *Poll) *discordgo.MessageEmbed {
	counts := make([]int, len(p.Options))
	for _, v := range p.Votes {
		if v >= 0 && v < len(counts) {
			counts[v]++
		}
	}
	total := len(p.Votes)
	var lines []string
	for i, o := range p.Options {
		pct := 0
		if total > 0 {
			pct = counts[i] * 100 / total
		}
		bar := strings.Repeat("█", pct/10) + strings.Repeat("░", 10-pct/10)
		lines = append(lines, fmt.Sprintf("**%s**\n`%s` %d%% (%d)", o, bar, pct, counts[i]))
	}
	e := Embed(colLune, p.Question, strings.Join(lines, "\n"))
	if p.Closed {
		e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Poll #%d · ended · %d vote(s)", p.ID, total)}
		e.Color = colDark
	} else {
		e.Description += "\n\nEnds " + ts(p.Ends, "R")
		e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Poll #%d · %d vote(s) · vote again to change", p.ID, total)}
	}
	return e
}

func pollButtons(p *Poll) []discordgo.MessageComponent {
	if p.Closed {
		return []discordgo.MessageComponent{}
	}
	var btns []discordgo.MessageComponent
	for i, o := range p.Options {
		btns = append(btns, discordgo.Button{Label: trunc(o, 80), Style: discordgo.SecondaryButton, CustomID: fmt.Sprintf("poll:%d:%d", p.ID, i)})
	}
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: btns}}
}

func splitChoices(s string) []string {
	sep := ","
	if strings.Contains(s, "|") {
		sep = "|"
	}
	var out []string
	for _, p := range strings.Split(s, sep) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, trunc(p, 100))
		}
	}
	return out
}

func (b *Bot) cmdPoll(c *Ctx) error {
	opts := splitChoices(c.Str("options"))
	if len(opts) < 2 || len(opts) > 5 {
		return c.Fail("A poll needs 2 to 5 choices, separated by |.")
	}
	d := 24 * time.Hour
	if s := c.Str("duration"); s != "" {
		var err error
		if d, err = parseDur(s); err != nil || d < time.Minute || d > 30*24*time.Hour {
			return c.Fail("The duration should be between 1 minute and 30 days (e.g. 1h, 2d).")
		}
	}
	id, err := c.B.st.NextID([]string{"seq", c.Guild, "polls"})
	if err != nil {
		return err
	}
	p := &Poll{ID: id, Question: trunc(c.Str("question"), 250), Options: opts, Votes: map[string]int{}, Channel: c.Channel, Author: c.User.ID, Ends: time.Now().Add(d)}
	m, err := c.S.ChannelMessageSendComplex(c.Channel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{pollEmbed(p)}, Components: pollButtons(p)})
	if err != nil {
		return friendlyErr(err)
	}
	p.Message = m.ID
	if err := c.B.st.Put([]string{"polls", c.Guild}, Key(id), p); err != nil {
		return err
	}
	return c.Ok(fmt.Sprintf("Poll #%d started.", id))
}

func (b *Bot) pollVote(c *Ctx, args []string) error {
	if len(args) != 2 {
		return nil
	}
	id, _ := strconv.Atoi(args[0])
	opt, _ := strconv.Atoi(args[1])
	var p Poll
	var closed bool
	err := c.B.st.Update([]string{"polls", c.Guild}, Key(id), &p, func() error {
		if p.Closed || time.Now().After(p.Ends) {
			closed = true
			return nil
		}
		if p.Votes == nil {
			p.Votes = map[string]int{}
		}
		if v, ok := p.Votes[c.User.ID]; ok && v == opt {
			delete(p.Votes, c.User.ID) // clicking your vote again removes it
		} else {
			p.Votes[c.User.ID] = opt
		}
		return nil
	})
	if err != nil {
		return err
	}
	if closed {
		return c.Info("This poll has ended.")
	}
	return c.Update(pollEmbed(&p), pollButtons(&p)...)
}

// closePolls ends polls whose time is up (runs every minute).
func (b *Bot) closePolls() {
	for _, g := range b.S.State.Guilds {
		var due []Poll
		_ = b.st.Each([]string{"polls", g.ID}, func(_ string, raw []byte) bool {
			var p Poll
			if json.Unmarshal(raw, &p) == nil && !p.Closed && time.Now().After(p.Ends) {
				due = append(due, p)
			}
			return true
		})
		for _, p := range due {
			p.Closed = true
			_ = b.st.Put([]string{"polls", g.ID}, Key(p.ID), p)
			comps := pollButtons(&p)
			_, _ = b.S.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: p.Channel, ID: p.Message, Embeds: &[]*discordgo.MessageEmbed{pollEmbed(&p)}, Components: &comps})
		}
	}
}

// Reminders -----------------------------------------------------------------------------------

type Reminder struct {
	ID      int       `json:"id"`
	Guild   string    `json:"guild"`
	Channel string    `json:"channel"`
	User    string    `json:"user"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
	Made    time.Time `json:"made"`
}

func (b *Bot) cmdRemind(c *Ctx) error {
	d, err := parseDur(c.Str("in"))
	if err != nil {
		return c.Fail(capFirst(err.Error()) + ".")
	}
	if d < time.Minute || d > 365*24*time.Hour {
		return c.Fail("Reminders can be from 1 minute to 1 year away.")
	}
	n := 0
	_ = c.B.st.Each([]string{"reminders"}, func(_ string, raw []byte) bool {
		var r Reminder
		if json.Unmarshal(raw, &r) == nil && r.User == c.User.ID {
			n++
		}
		return true
	})
	if n >= 25 {
		return c.Fail("You have 25 reminders already. Cancel some with `/reminders`.")
	}
	id, err := c.B.st.NextID([]string{"seq", "reminders"})
	if err != nil {
		return err
	}
	r := Reminder{ID: id, Guild: c.Guild, Channel: c.Channel, User: c.User.ID, Text: trunc(c.Str("about"), 1000), At: time.Now().Add(d), Made: time.Now()}
	if err := c.B.st.Put([]string{"reminders"}, Key(id), r); err != nil {
		return err
	}
	return c.Reply(Embed(colDark, "", fmt.Sprintf("I'll remind you %s (reminder #%d).", ts(r.At, "R"), id)), true)
}

func (b *Bot) cmdReminders(c *Ctx) error {
	var mine []Reminder
	_ = c.B.st.Each([]string{"reminders"}, func(_ string, raw []byte) bool {
		var r Reminder
		if json.Unmarshal(raw, &r) == nil && r.User == c.User.ID {
			mine = append(mine, r)
		}
		return true
	})
	if c.Sub == "cancel" {
		id := c.Int("id", 0)
		for _, r := range mine {
			if r.ID == id {
				_ = c.B.st.Delete([]string{"reminders"}, Key(id))
				return c.Ok(fmt.Sprintf("Cancelled reminder #%d.", id))
			}
		}
		return c.Fail("You don't have a reminder with that number.")
	}
	if len(mine) == 0 {
		return c.Info("You have no reminders. Set one with `/remindme`.")
	}
	var lines []string
	for _, r := range mine {
		lines = append(lines, fmt.Sprintf("**#%d** %s: %s", r.ID, ts(r.At, "R"), trunc(r.Text, 100)))
	}
	return c.Reply(Embed(colDark, "Your reminders", strings.Join(lines, "\n")), true)
}

// sendReminders delivers reminders that are due (runs every 20 seconds).
func (b *Bot) sendReminders() {
	var due []Reminder
	_ = b.st.Each([]string{"reminders"}, func(_ string, raw []byte) bool {
		var r Reminder
		if json.Unmarshal(raw, &r) == nil && time.Now().After(r.At) {
			due = append(due, r)
		}
		return true
	})
	for _, r := range due {
		e := Embed(colLune, "Reminder", r.Text)
		e.Footer = &discordgo.MessageEmbedFooter{Text: "Set " + r.Made.UTC().Format("Jan 2, 15:04 UTC")}
		_, err := b.S.ChannelMessageSendComplex(r.Channel, &discordgo.MessageSend{Content: "<@" + r.User + ">", Embeds: []*discordgo.MessageEmbed{e},
			AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{r.User}}})
		if err != nil { // channel gone or no access: try a DM
			if ch, err2 := b.S.UserChannelCreate(r.User); err2 == nil {
				_, err = b.S.ChannelMessageSendEmbed(ch.ID, e)
			}
		}
		if err == nil || time.Since(r.At) > time.Hour { // give up on undeliverable ones after an hour
			_ = b.st.Delete([]string{"reminders"}, Key(r.ID))
		}
	}
}

// parseWhen reads a time from now ("2h") or a date ("2027-01-01 18:00", UTC).
func parseWhen(s string) (time.Time, error) {
	if d, err := parseDur(s); err == nil {
		return time.Now().Add(d), nil
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "UTC"))
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02", "Jan 2 2006 15:04", "Jan 2 2006"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			if t.Before(time.Now()) {
				return t, fmt.Errorf("that time has already passed")
			}
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("couldn't read %q (try 2h, 3d, or 2027-01-01 18:00)", s)
}

// Dice and random --------------------------------------------------------------------------------

func randInt(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

var reDice = regexp.MustCompile(`^(\d{0,2})d(\d{1,4})([+-]\d{1,4})?$`)

func rollDice(s string) (string, error) {
	m := reDice.FindStringSubmatch(strings.ToLower(strings.ReplaceAll(s, " ", "")))
	if m == nil {
		return "", fmt.Errorf("write dice like d20, 2d6 or 3d8+2")
	}
	n, _ := strconv.Atoi(orStr(m[1], "1"))
	sides, _ := strconv.Atoi(m[2])
	mod, _ := strconv.Atoi(orStr(m[3], "0"))
	if n < 1 || n > 50 || sides < 2 {
		return "", fmt.Errorf("roll 1-50 dice with at least 2 sides")
	}
	total := mod
	var rolls []string
	for i := 0; i < n; i++ {
		r := randInt(sides) + 1
		total += r
		rolls = append(rolls, strconv.Itoa(r))
	}
	out := fmt.Sprintf("🎲 **%d**", total)
	if n > 1 || mod != 0 {
		out += fmt.Sprintf("  (%s%s)", strings.Join(rolls, " + "), m[3])
	}
	return out, nil
}

// Dictionary -------------------------------------------------------------------------------------

func define(word string) (*discordgo.MessageEmbed, error) {
	word = strings.TrimSpace(strings.ToLower(word))
	if word == "" || len(word) > 50 {
		return nil, fmt.Errorf("give one word")
	}
	cl := &http.Client{Timeout: 10 * time.Second}
	resp, err := cl.Get("https://api.dictionaryapi.dev/api/v2/entries/en/" + url.PathEscape(word))
	if err != nil {
		return nil, fmt.Errorf("the dictionary didn't answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return Embed(colDark, "", "No definition found for **"+word+"**."), nil
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("the dictionary answered %s", resp.Status)
	}
	var entries []struct {
		Word     string `json:"word"`
		Phonetic string `json:"phonetic"`
		Meanings []struct {
			Part string `json:"partOfSpeech"`
			Defs []struct {
				Def     string `json:"definition"`
				Example string `json:"example"`
			} `json:"definitions"`
		} `json:"meanings"`
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err := json.Unmarshal(body, &entries); err != nil || len(entries) == 0 {
		return nil, fmt.Errorf("couldn't read the dictionary's answer")
	}
	e := Embed(colDark, entries[0].Word, entries[0].Phonetic)
	for _, en := range entries {
		for _, m := range en.Meanings {
			if len(e.Fields) >= 4 || len(m.Defs) == 0 {
				continue
			}
			var lines []string
			for i, d := range m.Defs {
				if i == 3 {
					break
				}
				l := fmt.Sprintf("%d. %s", i+1, d.Def)
				if d.Example != "" {
					l += "\n   *" + d.Example + "*"
				}
				lines = append(lines, l)
			}
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: m.Part, Value: trunc(strings.Join(lines, "\n"), 1024)})
		}
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: "Free Dictionary API"}
	return e, nil
}
