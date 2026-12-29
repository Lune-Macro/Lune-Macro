package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Case is one moderation record. Every action (by staff or automod) gets a numbered case.
type Case struct {
	ID      int       `json:"id"`
	User    string    `json:"user"`
	UserTag string    `json:"user_tag"`
	Mod     string    `json:"mod"` // moderator's ID ("" = automod)
	ModTag  string    `json:"mod_tag"`
	Action  string    `json:"action"` // warn timeout untimeout kick ban tempban unban purge note
	Reason  string    `json:"reason"`
	At      time.Time `json:"at"`
	Until   time.Time `json:"until,omitempty"`   // timeout / tempban end
	Cleared bool      `json:"cleared,omitempty"` // warning cleared
	Done    bool      `json:"done,omitempty"`    // tempban lifted
	Auto    bool      `json:"auto,omitempty"`
}

func casePath(guild string) []string { return []string{"cases", guild} }
func caseIdx(guild string) []string  { return []string{"caseidx", guild} }

func (b *Bot) saveCase(guild string, cs *Case) error {
	if cs.ID == 0 {
		n, err := b.st.NextID([]string{"seq", guild, "cases"})
		if err != nil {
			return err
		}
		cs.ID = n
		if err := b.st.Put(caseIdx(guild), cs.User+":"+Key(n), cs.ID); err != nil {
			return err
		}
	}
	return b.st.Put(casePath(guild), Key(cs.ID), cs)
}

func (b *Bot) getCase(guild string, id int) (*Case, error) {
	var cs Case
	if err := b.st.Get(casePath(guild), Key(id), &cs); err != nil {
		return nil, err
	}
	return &cs, nil
}

// userCases lists a user's cases, oldest first (an index scan, not a full table scan).
func (b *Bot) userCases(guild, user string) []*Case {
	var ids []int
	_ = b.st.EachPrefix(caseIdx(guild), user+":", func(_ string, raw []byte) bool {
		var id int
		if json.Unmarshal(raw, &id) == nil {
			ids = append(ids, id)
		}
		return true
	})
	var out []*Case
	for _, id := range ids {
		if cs, err := b.getCase(guild, id); err == nil {
			out = append(out, cs)
		}
	}
	return out
}

// activeWarnings counts warnings that haven't been cleared or expired.
func activeWarnings(cases []*Case, expireDays int, now time.Time) int {
	n := 0
	for _, cs := range cases {
		if cs.Action == "warn" && !cs.Cleared && (expireDays == 0 || now.Sub(cs.At) < days(expireDays)) {
			n++
		}
	}
	return n
}

// escalationFor is the action for reaching n warnings (nil if none).
func escalationFor(list []Escalation, n int) *Escalation {
	for i := range list {
		if list[i].Warnings == n {
			return &list[i]
		}
	}
	return nil
}

// modAction does a moderation action and records it. mod is nil for automod.
func (b *Bot) modAction(guild string, target *discordgo.User, mod *discordgo.User, action, reason string, dur time.Duration) (*Case, error) {
	g := b.cfg.get(guild)
	if reason == "" {
		reason = "No reason given"
	}
	cs := &Case{User: target.ID, UserTag: target.Username, Action: action, Reason: reason, At: time.Now().UTC()}
	if mod != nil {
		cs.Mod, cs.ModTag = mod.ID, mod.Username
	} else {
		cs.Auto, cs.ModTag = true, "Automod"
	}
	auditReason := trunc(fmt.Sprintf("%s: %s", cs.ModTag, reason), 500)
	srv := guildName(b.S, guild)
	dm := func(text string) {
		if g.Mod.DMOnAction {
			if ch, err := b.S.UserChannelCreate(target.ID); err == nil {
				_, _ = b.S.ChannelMessageSendEmbed(ch.ID, Embed(colDark, "", text+"\n**Reason:** "+reason))
			}
		}
	}
	var err error
	switch action {
	case "warn":
		dm("You were warned in **" + srv + "**.")
	case "timeout":
		if dur <= 0 {
			dur = 10 * time.Minute
		}
		if dur > 28*24*time.Hour {
			dur = 28 * 24 * time.Hour // Discord's limit
		}
		until := time.Now().Add(dur)
		cs.Until = until
		err = b.S.GuildMemberTimeout(guild, target.ID, &until, discordgo.WithAuditLogReason(auditReason))
		if err == nil {
			dm(fmt.Sprintf("You were timed out in **%s** for %s.", srv, durText(dur)))
		}
	case "untimeout":
		err = b.S.GuildMemberTimeout(guild, target.ID, nil, discordgo.WithAuditLogReason(auditReason))
	case "kick":
		dm("You were kicked from **" + srv + "**.")
		err = b.S.GuildMemberDeleteWithReason(guild, target.ID, auditReason)
	case "ban", "tempban":
		if action == "tempban" {
			if dur <= 0 {
				dur = 24 * time.Hour
			}
			cs.Until = time.Now().Add(dur).UTC()
			dm(fmt.Sprintf("You were banned from **%s** for %s.", srv, durText(dur)))
		} else {
			dm("You were banned from **" + srv + "**.")
		}
		err = b.S.GuildBanCreateWithReason(guild, target.ID, auditReason, 1)
	case "unban":
		err = b.S.GuildBanDelete(guild, target.ID, discordgo.WithAuditLogReason(auditReason))
	}
	if err != nil {
		return nil, friendlyErr(err)
	}
	if err := b.saveCase(guild, cs); err != nil {
		return nil, err
	}
	b.stat(guild, "modactions", 1)
	b.modLog(guild, cs)
	if action == "warn" {
		all := b.userCases(guild, target.ID)
		n := activeWarnings(all, g.Mod.WarnExpireDays, time.Now())
		if e := escalationFor(g.Mod.Escalation, n); e != nil {
			_, _ = b.modAction(guild, target, nil, e.Action, fmt.Sprintf("Reached %d warnings", n), time.Duration(e.Minutes)*time.Minute)
		}
	}
	return cs, nil
}

func friendlyErr(err error) error {
	if re, ok := err.(*discordgo.RESTError); ok && re.Message != nil {
		switch re.Message.Code {
		case discordgo.ErrCodeMissingPermissions:
			return fmt.Errorf("I don't have permission to do that (check my role is above theirs and I have the right permission)")
		case discordgo.ErrCodeUnknownMember:
			return fmt.Errorf("they aren't in the server")
		case discordgo.ErrCodeUnknownBan:
			return fmt.Errorf("they aren't banned")
		}
		return fmt.Errorf("Discord said: %s", re.Message.Message)
	}
	return err
}

func guildName(s *discordgo.Session, id string) string {
	if g, err := s.State.Guild(id); err == nil {
		return g.Name
	}
	return "the server"
}

// punish runs one automod/regex action against a message's author. True if the message was deleted.
func (b *Bot) punish(m *discordgo.Message, g GuildConfig, action string, minutes int, reason, detail string) bool {
	full := reason
	if detail != "" {
		full += " (" + detail + ")"
	}
	deleted := false
	del := func() {
		if err := b.S.ChannelMessageDelete(m.ChannelID, m.ID, discordgo.WithAuditLogReason(trunc(reason, 400))); err == nil {
			deleted = true
			b.msgs.markBotDeleted(m.ID, full)
		}
	}
	switch action {
	case "delete":
		del()
		b.automodLog(m, full, "Deleted")
	case "warn", "timeout", "kick", "ban", "tempban":
		if _, err := b.modAction(m.GuildID, m.Author, nil, action, full, time.Duration(minutes)*time.Minute); err != nil {
			b.botLog(m.GuildID, colBad, "Automod couldn't "+action, fmt.Sprintf("%s: %s", userTag(m.Author), err))
		}
	}
	return deleted || b.alreadyDeleted(m.ID)
}

func (b *Bot) alreadyDeleted(id string) bool { return b.msgs.botDeleted(id) != "" }

// hierarchy checks a moderator can act on target ("" if fine).
func (b *Bot) hierarchy(guild string, mod *discordgo.Member, target string) string {
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return ""
	}
	if target == b.S.State.User.ID {
		return "I can't do that to myself."
	}
	if mod != nil && mod.User != nil && target == mod.User.ID {
		return "You can't do that to yourself."
	}
	if target == g.OwnerID {
		return "That's the server owner."
	}
	tm, err := b.S.State.Member(guild, target)
	if err != nil {
		if tm, err = b.S.GuildMember(guild, target); err != nil {
			return "" // not in the server (e.g. banning by ID): no roles to compare
		}
	}
	top := func(m *discordgo.Member) int {
		best := 0
		for _, r := range g.Roles {
			if contains(m.Roles, r.ID) && r.Position > best {
				best = r.Position
			}
		}
		return best
	}
	if mod != nil && mod.User != nil && mod.User.ID != g.OwnerID && top(tm) >= top(mod) {
		return "Their highest role is the same as or above yours."
	}
	if me, err := b.S.State.Member(guild, b.S.State.User.ID); err == nil && top(tm) >= top(me) {
		return "Their highest role is above mine: move my role up in Server Settings → Roles."
	}
	return ""
}

// Durations ----------------------------------------------------------------------------------

var reDur = regexp.MustCompile(`(?i)(\d+)\s*(weeks?|w|days?|d|hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)`)

// parseDur reads "10m", "1h30m", "2 days", "1w"; a plain number is minutes.
func parseDur(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no duration")
	}
	if n, err := strconv.Atoi(s); err == nil {
		return time.Duration(n) * time.Minute, nil
	}
	ms := reDur.FindAllStringSubmatch(s, -1)
	if len(ms) == 0 || strings.TrimSpace(strings.ReplaceAll(reDur.ReplaceAllString(s, ""), "and", "")) != "" {
		return 0, fmt.Errorf("couldn't read %q as a duration (try 10m, 2h, 1d or 1w)", s)
	}
	var d time.Duration
	for _, m := range ms {
		n, _ := strconv.Atoi(m[1])
		switch strings.ToLower(m[2])[0] {
		case 'w':
			d += time.Duration(n) * 7 * 24 * time.Hour
		case 'd':
			d += time.Duration(n) * 24 * time.Hour
		case 'h':
			d += time.Duration(n) * time.Hour
		case 'm':
			d += time.Duration(n) * time.Minute
		case 's':
			d += time.Duration(n) * time.Second
		}
	}
	return d, nil
}

// durText shows a duration simply: "10 minutes", "2 hours", "1 day 3 hours".
func durText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	}
	parts := []string{}
	add := func(n int, unit string) {
		if n > 0 && len(parts) < 2 {
			if n != 1 {
				unit += "s"
			}
			parts = append(parts, fmt.Sprintf("%d %s", n, unit))
		}
	}
	add(int(d/(24*time.Hour)), "day")
	add(int(d/time.Hour)%24, "hour")
	add(int(d/time.Minute)%60, "minute")
	return strings.Join(parts, " ")
}

// Confirmations ----------------------------------------------------------------------------

type pending struct {
	user string
	at   time.Time
	run  func(c *Ctx) error
}

var (
	pendMu sync.Mutex
	pends  = map[string]*pending{}
)

// ask shows Confirm/Cancel buttons; run happens only if the same person confirms within 5 minutes.
func (c *Ctx) ask(question, confirmLabel string, danger bool, run func(c *Ctx) error) error {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	tok := hex.EncodeToString(buf)
	pendMu.Lock()
	for k, p := range pends {
		if time.Since(p.at) > 10*time.Minute {
			delete(pends, k)
		}
	}
	pends[tok] = &pending{user: c.User.ID, at: time.Now(), run: run}
	pendMu.Unlock()
	style := discordgo.PrimaryButton
	if danger {
		style = discordgo.DangerButton
	}
	return c.Reply(Embed(colWarn, "", question), true, discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: confirmLabel, Style: style, CustomID: "cf:" + tok + ":y"},
		discordgo.Button{Label: "Cancel", Style: discordgo.SecondaryButton, CustomID: "cf:" + tok + ":n"},
	}})
}

// confirm asks about a reset action named in confirmActions.
func (c *Ctx) confirm(question, action string) error {
	f := confirmActions[action]
	if f == nil {
		return fmt.Errorf("unknown action")
	}
	return c.ask(question, "Confirm", true, func(c *Ctx) error { return f(c) })
}

// confirmActions are resets shared by several commands.
var confirmActions = map[string]func(c *Ctx) error{
	"faqreset": func(c *Ctx) error {
		_, err := c.B.editConfig(c, "Reset the FAQ", func(g *GuildConfig) error { g.FAQ = DefaultFAQ(); return nil })
		if err != nil {
			return err
		}
		return c.Update(Embed(colGood, "", "The FAQ is back to the defaults."))
	},
	"hdreset": func(c *Ctx) error {
		_, err := c.B.editConfig(c, "Reset help detection", func(g *GuildConfig) error {
			g.Help.Custom, g.Help.Disabled, g.Help.Responses, g.Help.Sensitivity = nil, nil, map[string]string{}, sensNormal
			return nil
		})
		if err != nil {
			return err
		}
		return c.Update(Embed(colGood, "", "Support detection rules are back to the defaults."))
	},
}

func (b *Bot) confirmButtons() {
	b.comps["cf"] = func(c *Ctx, args []string) error {
		if len(args) != 2 {
			return nil
		}
		pendMu.Lock()
		p := pends[args[0]]
		if p != nil && p.user == c.User.ID {
			delete(pends, args[0])
		}
		pendMu.Unlock()
		if p == nil {
			return c.Update(Embed(colDark, "", "This has expired. Run the command again."))
		}
		if p.user != c.User.ID {
			return c.Fail("That isn't yours to confirm.")
		}
		if args[1] != "y" {
			return c.Update(Embed(colDark, "", "Cancelled."))
		}
		if err := p.run(c); err != nil {
			return c.Update(Embed(colBad, "", capFirst(err.Error())+"."))
		}
		return nil
	}
}

// Commands ------------------------------------------------------------------------------------

func (b *Bot) modCommands() []*Command {
	reason := optStr("reason", "Why (shown in the mod log and sent to them)", false)
	return []*Command{
		{Name: "warn", Desc: "Warn a member", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), reason},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				if why := c.B.hierarchy(c.Guild, c.Member, u.ID); why != "" {
					return c.Fail(why)
				}
				cs, err := c.B.modAction(c.Guild, u, c.User, "warn", c.Str("reason"), 0)
				if err != nil {
					return err
				}
				n := activeWarnings(c.B.userCases(c.Guild, u.ID), c.Cfg().Mod.WarnExpireDays, time.Now())
				return c.Reply(Embed(colWarn, "", fmt.Sprintf("Warned %s (case #%d). They have %d active warning(s).", u.Mention(), cs.ID, n)), false)
			}},
		{Name: "warnings", Desc: "A member's warnings", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				g := c.Cfg()
				var lines []string
				for _, cs := range c.B.userCases(c.Guild, u.ID) {
					if cs.Action != "warn" {
						continue
					}
					state := ""
					if cs.Cleared {
						state = " ~~cleared~~"
					} else if g.Mod.WarnExpireDays > 0 && time.Since(cs.At) >= days(g.Mod.WarnExpireDays) {
						state = " (expired)"
					}
					lines = append(lines, fmt.Sprintf("**#%d** %s by %s%s\n> %s", cs.ID, ts(cs.At, "d"), cs.ModTag, state, trunc(cs.Reason, 150)))
				}
				if len(lines) == 0 {
					return c.Info(u.Mention() + " has no warnings.")
				}
				n := activeWarnings(c.B.userCases(c.Guild, u.ID), g.Mod.WarnExpireDays, time.Now())
				return c.Reply(Embed(colDark, fmt.Sprintf("Warnings for %s: %d active", u.Username, n), trunc(strings.Join(lines, "\n"), 4000)), true)
			}},
		{Name: "clearwarnings", Desc: "Clear a member's warnings", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), reason},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				why := c.Str("reason")
				return c.ask(fmt.Sprintf("Clear all of %s's warnings?", u.Mention()), "Clear warnings", true, func(c *Ctx) error {
					n := 0
					for _, cs := range c.B.userCases(c.Guild, u.ID) {
						if cs.Action == "warn" && !cs.Cleared {
							cs.Cleared = true
							_ = c.B.saveCase(c.Guild, cs)
							n++
						}
					}
					c.B.modLog(c.Guild, &Case{User: u.ID, UserTag: u.Username, Mod: c.User.ID, ModTag: c.User.Username, Action: "clearwarnings", Reason: orStr(why, fmt.Sprintf("Cleared %d warning(s)", n)), At: time.Now()})
					return c.Update(Embed(colGood, "", fmt.Sprintf("Cleared %d warning(s) for %s.", n, u.Mention())))
				})
			}},
		{Name: "timeout", Desc: "Time out a member", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), optStr("duration", "e.g. 10m, 2h, 1d (max 28d)", true), reason},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				d, err := parseDur(c.Str("duration"))
				if err != nil {
					return c.Fail(capFirst(err.Error()) + ".")
				}
				if why := c.B.hierarchy(c.Guild, c.Member, u.ID); why != "" {
					return c.Fail(why)
				}
				cs, err := c.B.modAction(c.Guild, u, c.User, "timeout", c.Str("reason"), d)
				if err != nil {
					return err
				}
				return c.Reply(Embed(colWarn, "", fmt.Sprintf("Timed out %s for %s (case #%d).", u.Mention(), durText(d), cs.ID)), false)
			}},
		{Name: "untimeout", Desc: "Remove a member's timeout", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), reason},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				cs, err := c.B.modAction(c.Guild, u, c.User, "untimeout", c.Str("reason"), 0)
				if err != nil {
					return err
				}
				return c.Reply(Embed(colGood, "", fmt.Sprintf("Removed %s's timeout (case #%d).", u.Mention(), cs.ID)), false)
			}},
		{Name: "kick", Desc: "Kick a member", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true), reason},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				if why := c.B.hierarchy(c.Guild, c.Member, u.ID); why != "" {
					return c.Fail(why)
				}
				r := c.Str("reason")
				return c.ask("Kick "+u.Mention()+"?", "Kick", true, func(c *Ctx) error {
					cs, err := c.B.modAction(c.Guild, u, c.User, "kick", r, 0)
					if err != nil {
						return err
					}
					return c.Update(Embed(colBad, "", fmt.Sprintf("Kicked %s (case #%d).", userTag(u), cs.ID)))
				})
			}},
		{Name: "ban", Desc: "Ban a member (optionally for a while)", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who (or their ID)", true), reason, optStr("duration", "For how long (e.g. 7d); leave empty for permanent", false)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				if why := c.B.hierarchy(c.Guild, c.Member, u.ID); why != "" {
					return c.Fail(why)
				}
				action, d := "ban", time.Duration(0)
				if s := c.Str("duration"); s != "" {
					var err error
					if d, err = parseDur(s); err != nil {
						return c.Fail(capFirst(err.Error()) + ".")
					}
					action = "tempban"
				}
				r := c.Str("reason")
				q := "Ban " + u.Mention() + "?"
				if action == "tempban" {
					q = fmt.Sprintf("Ban %s for %s?", u.Mention(), durText(d))
				}
				return c.ask(q, "Ban", true, func(c *Ctx) error {
					cs, err := c.B.modAction(c.Guild, u, c.User, action, r, d)
					if err != nil {
						return err
					}
					return c.Update(Embed(colBad, "", fmt.Sprintf("Banned %s (case #%d).", userTag(u), cs.ID)))
				})
			}},
		{Name: "unban", Desc: "Unban someone", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optStr("user_id", "Their user ID", true), reason},
			Run: func(c *Ctx) error {
				id := strings.Trim(c.Str("user_id"), "<@!>")
				u, err := c.S.User(id)
				if err != nil {
					return c.Fail("I couldn't find a user with that ID.")
				}
				cs, err := c.B.modAction(c.Guild, u, c.User, "unban", c.Str("reason"), 0)
				if err != nil {
					return err
				}
				c.B.finishTempbans(c.Guild, u.ID)
				return c.Reply(Embed(colGood, "", fmt.Sprintf("Unbanned %s (case #%d).", userTag(u), cs.ID)), false)
			}},
		{Name: "purge", Desc: "Delete recent messages in this channel", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optInt("amount", "How many to check (1-100)", true, 1, 100), optUser("user", "Only this person's", false), optStr("contains", "Only messages containing this", false), optBool("bots", "Only bots' messages", false)},
			Run:     b.cmdPurge},
		{Name: "slowmode", Desc: "Set slowmode in a channel", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optStr("delay", "e.g. 5s, 1m, 2h, or off", true), optChan("channel", "Which channel (default: this one)", false)},
			Run: func(c *Ctx) error {
				ch := orStr(c.ChannelOpt("channel"), c.Channel)
				secs := 0
				if s := strings.ToLower(c.Str("delay")); s != "off" && s != "0" {
					if n, err := strconv.Atoi(s); err == nil {
						secs = n
					} else {
						d, err := parseDur(s)
						if err != nil {
							return c.Fail(capFirst(err.Error()) + ".")
						}
						secs = int(d.Seconds())
					}
				}
				if secs > 21600 {
					return c.Fail("Slowmode can be at most 6 hours.")
				}
				if _, err := c.S.ChannelEditComplex(ch, &discordgo.ChannelEdit{RateLimitPerUser: &secs}); err != nil {
					return friendlyErr(err)
				}
				c.B.modLog(c.Guild, &Case{Mod: c.User.ID, ModTag: c.User.Username, Action: "slowmode", Reason: fmt.Sprintf("<#%s>: %s", ch, map[bool]string{true: "off", false: durText(time.Duration(secs) * time.Second)}[secs == 0]), At: time.Now()})
				if secs == 0 {
					return c.Ok("Slowmode is off in <#" + ch + ">.")
				}
				return c.Ok(fmt.Sprintf("Slowmode in <#%s>: %s.", ch, durText(time.Duration(secs)*time.Second)))
			}},
		{Name: "lock", Desc: "Stop everyone from talking in a channel", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optChan("channel", "Which channel (default: this one)", false), reason},
			Run:     func(c *Ctx) error { return c.B.lockChannel(c, true) }},
		{Name: "unlock", Desc: "Let everyone talk in a channel again", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optChan("channel", "Which channel (default: this one)", false)},
			Run:     func(c *Ctx) error { return c.B.lockChannel(c, false) }},
		{Name: "modlogs", Desc: "Every moderation case for a member", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who", true)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					return c.Fail("I couldn't find that user.")
				}
				cases := c.B.userCases(c.Guild, u.ID)
				if len(cases) == 0 {
					return c.Info(u.Mention() + " has no moderation history.")
				}
				var lines []string
				for i := len(cases) - 1; i >= 0 && len(lines) < 20; i-- {
					cs := cases[i]
					if cs.Action == "note" {
						continue
					}
					lines = append(lines, fmt.Sprintf("**#%d %s** %s by %s\n> %s", cs.ID, cs.Action, ts(cs.At, "d"), cs.ModTag, trunc(cs.Reason, 140)))
				}
				counts := map[string]int{}
				for _, cs := range cases {
					counts[cs.Action]++
				}
				sum := fmt.Sprintf("%d warn · %d timeout · %d kick · %d ban", counts["warn"], counts["timeout"], counts["kick"], counts["ban"]+counts["tempban"])
				e := Embed(colDark, "Mod log for "+u.Username, sum+"\n\n"+trunc(strings.Join(lines, "\n"), 3800))
				e.Footer = &discordgo.MessageEmbedFooter{Text: "User ID " + u.ID}
				return c.Reply(e, true)
			}},
		{Name: "modstats", Desc: "Moderation actions by staff member (last 30 days)", Category: "Moderation", Perm: PermStaff,
			Run: func(c *Ctx) error {
				since := time.Now().Add(-30 * 24 * time.Hour)
				per := map[string]map[string]int{}
				_ = c.B.st.Each(casePath(c.Guild), func(_ string, raw []byte) bool {
					var cs Case
					if json.Unmarshal(raw, &cs) == nil && cs.At.After(since) && cs.Action != "note" {
						if per[cs.ModTag] == nil {
							per[cs.ModTag] = map[string]int{}
						}
						per[cs.ModTag][cs.Action]++
						per[cs.ModTag]["total"]++
					}
					return true
				})
				if len(per) == 0 {
					return c.Info("No moderation actions in the last 30 days.")
				}
				names := make([]string, 0, len(per))
				for n := range per {
					names = append(names, n)
				}
				sort.Slice(names, func(i, j int) bool { return per[names[i]]["total"] > per[names[j]]["total"] })
				var lines []string
				for _, n := range names {
					p := per[n]
					lines = append(lines, fmt.Sprintf("**%s**: %d (warn %d, timeout %d, kick %d, ban %d)", n, p["total"], p["warn"], p["timeout"], p["kick"], p["ban"]+p["tempban"]))
				}
				return c.Reply(Embed(colDark, "Moderation, last 30 days", strings.Join(lines, "\n")), true)
			}},
		{Name: "case", Desc: "Look up or update a moderation case", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{
				sub("view", "Show a case", optInt("id", "Case number", true, 1, 1e9)),
				sub("reason", "Change a case's reason", optInt("id", "Case number", true, 1, 1e9), optStr("reason", "New reason", true)),
			},
			Run: func(c *Ctx) error {
				cs, err := c.B.getCase(c.Guild, c.Int("id", 0))
				if err != nil {
					return c.Fail("There's no such case.")
				}
				if c.Sub == "reason" {
					cs.Reason = c.Str("reason")
					if err := c.B.saveCase(c.Guild, cs); err != nil {
						return err
					}
				}
				return c.Reply(caseEmbed(cs), true)
			}},
		{Name: "note", Desc: "Private staff notes about a member", Category: "Moderation", Perm: PermStaff, Prefix: true,
			Options: []*discordgo.ApplicationCommandOption{
				sub("add", "Add a note", optUser("user", "Who", true), optStr("text", "The note", true)),
				sub("list", "Show a member's notes", optUser("user", "Who", true)),
				sub("remove", "Delete a note", optInt("id", "Note (case) number", true, 1, 1e9)),
			},
			Run: func(c *Ctx) error {
				switch c.Sub {
				case "add":
					u := c.UserOpt("user")
					if u == nil {
						return c.Fail("I couldn't find that user.")
					}
					cs := &Case{User: u.ID, UserTag: u.Username, Mod: c.User.ID, ModTag: c.User.Username, Action: "note", Reason: c.Str("text"), At: time.Now().UTC()}
					if err := c.B.saveCase(c.Guild, cs); err != nil {
						return err
					}
					return c.Ok(fmt.Sprintf("Saved note #%d for %s.", cs.ID, u.Mention()))
				case "list":
					u := c.UserOpt("user")
					if u == nil {
						return c.Fail("I couldn't find that user.")
					}
					var lines []string
					for _, cs := range c.B.userCases(c.Guild, u.ID) {
						if cs.Action == "note" {
							lines = append(lines, fmt.Sprintf("**#%d** %s by %s\n> %s", cs.ID, ts(cs.At, "d"), cs.ModTag, cs.Reason))
						}
					}
					if len(lines) == 0 {
						return c.Info("No notes for " + u.Mention() + ".")
					}
					return c.Reply(Embed(colDark, "Notes for "+u.Username, trunc(strings.Join(lines, "\n"), 4000)), true)
				case "remove":
					cs, err := c.B.getCase(c.Guild, c.Int("id", 0))
					if err != nil || cs.Action != "note" {
						return c.Fail("There's no note with that number.")
					}
					_ = c.B.st.Delete(caseIdx(c.Guild), cs.User+":"+Key(cs.ID))
					_ = c.B.st.Delete(casePath(c.Guild), Key(cs.ID))
					return c.Ok(fmt.Sprintf("Deleted note #%d.", cs.ID))
				}
				return nil
			}},
	}
}

func caseEmbed(cs *Case) *discordgo.MessageEmbed {
	e := Embed(actionColor(cs.Action), fmt.Sprintf("Case #%d · %s", cs.ID, cs.Action), "")
	if cs.User != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Member", Value: fmt.Sprintf("<@%s> %s\n`%s`", cs.User, cs.UserTag, cs.User), Inline: true})
	}
	mod := "Automod"
	if cs.Mod != "" {
		mod = fmt.Sprintf("<@%s> %s", cs.Mod, cs.ModTag)
	}
	e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Moderator", Value: mod, Inline: true})
	if !cs.Until.IsZero() {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Until", Value: ts(cs.Until, "f"), Inline: true})
	}
	e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Reason", Value: trunc(orStr(cs.Reason, "No reason given"), 1024)})
	e.Timestamp = cs.At.Format(time.RFC3339)
	return e
}

func actionColor(a string) int {
	switch a {
	case "ban", "tempban", "kick":
		return colBad
	case "warn", "timeout", "purge", "lock", "slowmode":
		return colWarn
	case "unban", "untimeout", "unlock", "clearwarnings":
		return colGood
	}
	return colDark
}

func (b *Bot) cmdPurge(c *Ctx) error {
	n := c.Int("amount", 10)
	var only string
	if u := c.UserOpt("user"); u != nil {
		only = u.ID
	}
	contains_ := strings.ToLower(c.Str("contains"))
	bots := c.Bool("bots", false)
	msgs, err := c.S.ChannelMessages(c.Channel, n, "", "", "")
	if err != nil {
		return friendlyErr(err)
	}
	var ids []string
	cutoff := time.Now().Add(-14*24*time.Hour + time.Minute) // Discord can't bulk-delete older messages
	old := 0
	for _, m := range msgs {
		if only != "" && m.Author.ID != only || bots && !m.Author.Bot || contains_ != "" && !strings.Contains(strings.ToLower(m.Content), contains_) {
			continue
		}
		if m.Timestamp.Before(cutoff) {
			old++
			continue
		}
		ids = append(ids, m.ID)
	}
	if len(ids) == 0 {
		return c.Info("No matching messages to delete" + map[bool]string{true: " (Discord can't bulk-delete messages older than 14 days)", false: ""}[old > 0] + ".")
	}
	return c.ask(fmt.Sprintf("Delete %d message(s) in this channel?", len(ids)), "Delete", true, func(c *Ctx) error {
		var err error
		if len(ids) == 1 {
			err = c.S.ChannelMessageDelete(c.Channel, ids[0])
		} else {
			err = c.S.ChannelMessagesBulkDelete(c.Channel, ids)
		}
		if err != nil {
			return friendlyErr(err)
		}
		c.B.modLog(c.Guild, &Case{Mod: c.User.ID, ModTag: c.User.Username, Action: "purge", Reason: fmt.Sprintf("Deleted %d message(s) in <#%s>", len(ids), c.Channel), At: time.Now()})
		c.B.stat(c.Guild, "modactions", 1)
		msg := fmt.Sprintf("Deleted %d message(s).", len(ids))
		if old > 0 {
			msg += fmt.Sprintf(" Skipped %d older than 14 days.", old)
		}
		return c.Update(Embed(colGood, "", msg))
	})
}

func (b *Bot) lockChannel(c *Ctx, lock bool) error {
	ch := orStr(c.ChannelOpt("channel"), c.Channel)
	channel, err := c.S.State.Channel(ch)
	if err != nil {
		if channel, err = c.S.Channel(ch); err != nil {
			return err
		}
	}
	var allow, deny int64
	for _, o := range channel.PermissionOverwrites {
		if o.ID == c.Guild {
			allow, deny = o.Allow, o.Deny
		}
	}
	send := int64(discordgo.PermissionSendMessages | discordgo.PermissionSendMessagesInThreads | discordgo.PermissionCreatePublicThreads | discordgo.PermissionAddReactions)
	if lock {
		deny |= send
		allow &^= send
	} else {
		deny &^= send
	}
	if err := c.S.ChannelPermissionSet(ch, c.Guild, discordgo.PermissionOverwriteTypeRole, allow, deny, discordgo.WithAuditLogReason(c.User.Username+": "+orStr(c.Str("reason"), "lock"))); err != nil {
		return friendlyErr(err)
	}
	act := map[bool]string{true: "lock", false: "unlock"}[lock]
	c.B.modLog(c.Guild, &Case{Mod: c.User.ID, ModTag: c.User.Username, Action: act, Reason: "<#" + ch + "> " + c.Str("reason"), At: time.Now()})
	if lock {
		if ch != c.Channel {
			_, _ = c.S.ChannelMessageSendEmbed(ch, Embed(colWarn, "", "This channel is locked."))
		}
		return c.Reply(Embed(colWarn, "", "Locked <#"+ch+">."), false)
	}
	return c.Reply(Embed(colGood, "", "Unlocked <#"+ch+">."), false)
}

// Temporary bans ----------------------------------------------------------------------------

// liftTempbans unbans everyone whose temporary ban has ended (runs every minute).
func (b *Bot) liftTempbans() {
	for _, g := range b.S.State.Guilds {
		var due []*Case
		_ = b.st.Each(casePath(g.ID), func(_ string, raw []byte) bool {
			var cs Case
			if json.Unmarshal(raw, &cs) == nil && cs.Action == "tempban" && !cs.Done && !cs.Until.IsZero() && time.Now().After(cs.Until) {
				due = append(due, &cs)
			}
			return true
		})
		for _, cs := range due {
			u, err := b.S.User(cs.User)
			if err != nil {
				continue
			}
			if _, err := b.modAction(g.ID, u, nil, "unban", fmt.Sprintf("Temporary ban (case #%d) ended", cs.ID), 0); err != nil && !strings.Contains(err.Error(), "aren't banned") {
				b.botLog(g.ID, colBad, "Couldn't lift a temporary ban", fmt.Sprintf("Case #%d: %s", cs.ID, err))
				continue
			}
			cs.Done = true
			_ = b.saveCase(g.ID, cs)
		}
	}
}

func (b *Bot) finishTempbans(guild, user string) {
	for _, cs := range b.userCases(guild, user) {
		if cs.Action == "tempban" && !cs.Done {
			cs.Done = true
			_ = b.saveCase(guild, cs)
		}
	}
}
