package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Giveaways, counters and member milestones, scheduled messages and reaction roles.

// Giveaways ---------------------------------------------------------------------------------

type Giveaway struct {
	ID       int       `json:"id"`
	Channel  string    `json:"channel"`
	Message  string    `json:"message"`
	Prize    string    `json:"prize"`
	Winners  int       `json:"winners"`
	Ends     time.Time `json:"ends"`
	Host     string    `json:"host"`
	Role     string    `json:"role"` // needed to enter ("" = anyone)
	Entrants []string  `json:"entrants"`
	Ended    bool      `json:"ended"`
	Won      []string  `json:"won"`
}

func gwPath(guild string) []string { return []string{"giveaways", guild} }

func giveawayEmbed(g *Giveaway) *discordgo.MessageEmbed {
	e := Embed(colLune, g.Prize, "")
	if g.Ended {
		if len(g.Won) == 0 {
			e.Description = "Ended. Nobody entered."
		} else {
			e.Description = "Ended. Winner" + map[bool]string{true: "s", false: ""}[len(g.Won) > 1] + ": " + mentions(g.Won)
		}
	} else {
		e.Description = fmt.Sprintf("Click **Enter** to join. Ends %s (%s).", ts(g.Ends, "R"), ts(g.Ends, "f"))
		if g.Role != "" {
			e.Description += "\nYou need <@&" + g.Role + "> to enter."
		}
	}
	e.Fields = []*discordgo.MessageEmbedField{
		{Name: "Winners", Value: fmt.Sprint(g.Winners), Inline: true},
		{Name: "Entries", Value: fmt.Sprint(len(g.Entrants)), Inline: true},
		{Name: "Hosted by", Value: "<@" + g.Host + ">", Inline: true},
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Giveaway #%d", g.ID)}
	return e
}

func giveawayButtons(g *Giveaway) []discordgo.MessageComponent {
	if g.Ended {
		return []discordgo.MessageComponent{}
	}
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: "Enter", Style: discordgo.PrimaryButton, CustomID: fmt.Sprintf("gw:%d", g.ID)}}}}
}

func mentions(ids []string) string {
	var out []string
	for _, id := range ids {
		out = append(out, "<@"+id+">")
	}
	return strings.Join(out, ", ")
}

// pickWinners chooses n different entrants at random (crypto random).
func pickWinners(entrants []string, n int) []string {
	pool := append([]string(nil), entrants...)
	var out []string
	for len(out) < n && len(pool) > 0 {
		i := randInt(len(pool))
		out = append(out, pool[i])
		pool = append(pool[:i], pool[i+1:]...)
	}
	return out
}

func (b *Bot) endGiveaway(guild string, id int, reroll bool) (*Giveaway, error) {
	var g Giveaway
	err := b.st.Update(gwPath(guild), Key(id), &g, func() error {
		if g.ID == 0 {
			return fmt.Errorf("there's no giveaway #%d", id)
		}
		if g.Ended && !reroll {
			return fmt.Errorf("giveaway #%d already ended", id)
		}
		pool := g.Entrants
		if reroll { // new winners from the people who didn't win
			pool = nil
			for _, e := range g.Entrants {
				if !contains(g.Won, e) {
					pool = append(pool, e)
				}
			}
		}
		g.Won, g.Ended = pickWinners(pool, g.Winners), true
		return nil
	})
	if err != nil {
		return nil, err
	}
	comps := giveawayButtons(&g)
	_, _ = b.S.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: g.Channel, ID: g.Message, Embeds: &[]*discordgo.MessageEmbed{giveawayEmbed(&g)}, Components: &comps})
	text := fmt.Sprintf("Nobody entered the giveaway for **%s**.", g.Prize)
	if len(g.Won) > 0 {
		text = fmt.Sprintf("%s won **%s**!", mentions(g.Won), g.Prize)
		if reroll {
			text = "New winner" + map[bool]string{true: "s", false: ""}[len(g.Won) > 1] + ": " + text
		}
	}
	_, _ = b.S.ChannelMessageSendComplex(g.Channel, &discordgo.MessageSend{Content: text, Reference: &discordgo.MessageReference{MessageID: g.Message, ChannelID: g.Channel, FailIfNotExists: new(bool)},
		AllowedMentions: &discordgo.MessageAllowedMentions{Users: g.Won}})
	return &g, nil
}

// endGiveaways ends the ones whose time is up (every minute).
func (b *Bot) endGiveaways() {
	for _, gd := range b.S.State.Guilds {
		var due []int
		_ = b.st.Each(gwPath(gd.ID), func(_ string, raw []byte) bool {
			var g Giveaway
			if json.Unmarshal(raw, &g) == nil && !g.Ended && time.Now().After(g.Ends) {
				due = append(due, g.ID)
			}
			return true
		})
		for _, id := range due {
			_, _ = b.endGiveaway(gd.ID, id, false)
		}
	}
}

func (b *Bot) giveawayEnter(c *Ctx, args []string) error {
	id := 0
	if len(args) == 1 {
		fmt.Sscan(args[0], &id)
	}
	var g Giveaway
	joined := false
	var why string
	err := c.B.st.Update(gwPath(c.Guild), Key(id), &g, func() error {
		if g.ID == 0 || g.Ended {
			why = "This giveaway is over."
			return nil
		}
		if g.Role != "" && (c.Member == nil || !contains(c.Member.Roles, g.Role)) {
			why = "You need <@&" + g.Role + "> to enter."
			return nil
		}
		if contains(g.Entrants, c.User.ID) {
			g.Entrants = remove(g.Entrants, c.User.ID)
		} else {
			g.Entrants = append(g.Entrants, c.User.ID)
			joined = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if why != "" {
		return c.Fail(why)
	}
	comps := giveawayButtons(&g)
	_, _ = c.S.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: g.Channel, ID: g.Message, Embeds: &[]*discordgo.MessageEmbed{giveawayEmbed(&g)}, Components: &comps})
	if joined {
		return c.Ok("You're in! Click again to leave.")
	}
	return c.Ok("You left the giveaway.")
}

func (b *Bot) giveawayCommand() *Command {
	b.comps["gw"] = b.giveawayEnter
	return &Command{Name: "giveaway", Desc: "Run giveaways: start, end early, reroll, list", Category: "Community", Perm: PermStaff,
		Options: []*discordgo.ApplicationCommandOption{
			sub("start", "Start a giveaway", optStr("prize", "What's being given away", true), optStr("duration", "How long, e.g. 1h, 2d", true),
				optInt("winners", "How many winners (default 1)", false, 1, 20), optChan("channel", "Where (default: here)", false, discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews),
				optRole("role", "Role needed to enter", false)),
			sub("end", "End one now", optInt("id", "Giveaway number", true, 1, 1e9)),
			sub("reroll", "Pick new winners for an ended one", optInt("id", "Giveaway number", true, 1, 1e9)),
			sub("list", "Running giveaways"),
			sub("cancel", "Cancel one without picking winners", optInt("id", "Giveaway number", true, 1, 1e9)),
		},
		Run: func(c *Ctx) error {
			switch c.Sub {
			case "start":
				d, err := parseDur(c.Str("duration"))
				if err != nil || d < time.Minute || d > 60*24*time.Hour {
					return c.Fail("The duration should be between 1 minute and 60 days, like 30m, 2h or 3d.")
				}
				id, err := c.B.st.NextID([]string{"seq", c.Guild, "giveaways"})
				if err != nil {
					return err
				}
				g := &Giveaway{ID: id, Channel: orStr(c.ChannelOpt("channel"), c.Channel), Prize: trunc(c.Str("prize"), 200), Winners: c.Int("winners", 1),
					Ends: time.Now().Add(d).UTC(), Host: c.User.ID, Role: c.RoleOpt("role")}
				m, err := c.S.ChannelMessageSendComplex(g.Channel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{giveawayEmbed(g)}, Components: giveawayButtons(g)})
				if err != nil {
					return friendlyErr(err)
				}
				g.Message = m.ID
				if err := c.B.st.Put(gwPath(c.Guild), Key(id), g); err != nil {
					return err
				}
				return c.Ok(fmt.Sprintf("Started giveaway #%d in <#%s>. It ends %s.", id, g.Channel, ts(g.Ends, "R")))
			case "end", "reroll":
				g, err := c.B.endGiveaway(c.Guild, c.Int("id", 0), c.Sub == "reroll")
				if err != nil {
					return c.Fail(capFirst(err.Error()) + ".")
				}
				return c.Ok(fmt.Sprintf("Done: %s.", orStr(mentions(g.Won), "no entries")))
			case "cancel":
				id := c.Int("id", 0)
				var g Giveaway
				if err := c.B.st.Get(gwPath(c.Guild), Key(id), &g); err != nil {
					return c.Fail("There's no giveaway with that number.")
				}
				_ = c.S.ChannelMessageDelete(g.Channel, g.Message)
				_ = c.B.st.Delete(gwPath(c.Guild), Key(id))
				return c.Ok(fmt.Sprintf("Cancelled giveaway #%d.", id))
			default:
				var lines []string
				_ = c.B.st.Each(gwPath(c.Guild), func(_ string, raw []byte) bool {
					var g Giveaway
					if json.Unmarshal(raw, &g) == nil && !g.Ended {
						lines = append(lines, fmt.Sprintf("**#%d** %s · %d entries · ends %s · [jump](%s)", g.ID, g.Prize, len(g.Entrants), ts(g.Ends, "R"), msgLink(c.Guild, g.Channel, g.Message)))
					}
					return true
				})
				if len(lines) == 0 {
					return c.Info("No giveaways running.")
				}
				return c.Reply(Embed(colLune, "Giveaways", strings.Join(lines, "\n")), true)
			}
		}}
}

// Counters and milestones ---------------------------------------------------------------------

type Counter struct {
	Channel  string `json:"channel"`
	Template string `json:"template"` // "Members: {members}"
}

type MilestoneConfig struct {
	Every   int    `json:"every"` // announce every N members (0 = off)
	Channel string `json:"channel"`
	Message string `json:"message"`
	Last    int    `json:"last"` // last milestone announced
}

func (b *Bot) counterValues(guild string) map[string]string {
	v := map[string]string{}
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return v
	}
	humans, bots := 0, 0
	for _, m := range g.Members {
		if m.User != nil && m.User.Bot {
			bots++
		} else {
			humans++
		}
	}
	v["members"] = commas(g.MemberCount)
	v["humans"] = commas(humans)
	v["bots"] = commas(bots)
	v["boosts"] = commas(g.PremiumSubscriptionCount)
	v["roles"] = commas(len(g.Roles) - 1)
	v["channels"] = commas(len(g.Channels))
	return v
}

// updateCounters renames counter channels (only when the text changed: renames are rate limited).
func (b *Bot) updateCounters() {
	for _, gd := range b.S.State.Guilds {
		g := b.cfg.get(gd.ID)
		if len(g.Counters) == 0 {
			continue
		}
		vals := b.counterValues(gd.ID)
		for _, ct := range g.Counters {
			name := trunc(fillTemplate(ct.Template, vals), 100)
			if ch, err := b.S.State.Channel(ct.Channel); err == nil && ch.Name != name {
				_, _ = b.S.ChannelEdit(ct.Channel, &discordgo.ChannelEdit{Name: name})
			}
		}
	}
}

// milestone checks the member count after a join.
func (b *Bot) milestone(guild string) {
	g := b.cfg.get(guild)
	ms := g.Milestones
	if ms.Every <= 0 || ms.Channel == "" {
		return
	}
	gd, err := b.S.State.Guild(guild)
	if err != nil {
		return
	}
	hit := gd.MemberCount / ms.Every * ms.Every
	if hit == 0 || hit <= ms.Last {
		return
	}
	_, _ = b.cfg.edit(guild, func(g *GuildConfig) error { g.Milestones.Last = hit; return nil })
	text := fillTemplate(orStr(ms.Message, "**{server}** just reached **{count} members**! Thanks for being here."),
		map[string]string{"server": gd.Name, "count": commas(hit)})
	_, _ = b.S.ChannelMessageSendComplex(ms.Channel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{Embed(colLune, "Milestone", text)}})
}

func (b *Bot) counterCommand() *Command {
	return &Command{Name: "counter", Desc: "Channels that show live counts, and member milestones", Category: "Setup", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("add", "Make a channel show a count", optChan("channel", "The channel (a voice channel works best)", true),
				optStr("template", "e.g. Members: {members}. Also {humans} {bots} {boosts} {roles} {channels}", true)),
			sub("remove", "Stop updating a channel", optChan("channel", "The channel", true)),
			sub("list", "Show the counters"),
			sub("milestone", "Announce every N members", optInt("every", "Every how many members (0 = off)", true, 0, 1000000),
				optChan("channel", "Where", false, discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews), optStr("message", "Text: {server} {count}", false)),
		},
		Run: func(c *Ctx) error {
			g := c.Cfg()
			switch c.Sub {
			case "add":
				ct := Counter{Channel: c.ChannelOpt("channel"), Template: trunc(c.Str("template"), 90)}
				if !strings.Contains(ct.Template, "{") {
					return c.Fail("Include a count like {members}.")
				}
				if len(g.Counters) >= 10 {
					return c.Fail("Up to 10 counters.")
				}
				if _, err := b.editConfig(c, "Added a counter", func(g *GuildConfig) error {
					out := g.Counters[:0]
					for _, x := range g.Counters {
						if x.Channel != ct.Channel {
							out = append(out, x)
						}
					}
					g.Counters = append(out, ct)
					return nil
				}); err != nil {
					return err
				}
				go c.B.updateCounters()
				return c.Ok(fmt.Sprintf("<#%s> will show **%s**. It updates every 10 minutes (Discord limits renames).", ct.Channel, fillTemplate(ct.Template, c.B.counterValues(c.Guild))))
			case "remove":
				ch := c.ChannelOpt("channel")
				if _, err := b.editConfig(c, "Removed a counter", func(g *GuildConfig) error {
					out := g.Counters[:0]
					for _, x := range g.Counters {
						if x.Channel != ch {
							out = append(out, x)
						}
					}
					g.Counters = out
					return nil
				}); err != nil {
					return err
				}
				return c.Ok("Removed.")
			case "milestone":
				every := c.Int("every", 0)
				_, err := b.editConfig(c, "Changed member milestones", func(g *GuildConfig) error {
					g.Milestones.Every = every
					if ch := c.ChannelOpt("channel"); ch != "" {
						g.Milestones.Channel = ch
					}
					if m := c.Str("message"); m != "" {
						g.Milestones.Message = trunc(m, 1000)
					}
					if gd, err := c.S.State.Guild(c.Guild); err == nil && every > 0 {
						g.Milestones.Last = gd.MemberCount / every * every // don't announce one we're already past
					}
					return nil
				})
				if err != nil {
					return err
				}
				if every == 0 {
					return c.Ok("Milestones are off.")
				}
				if c.Cfg().Milestones.Channel == "" {
					return c.Ok(fmt.Sprintf("Set to every %d members. Pick a channel too.", every))
				}
				return c.Ok(fmt.Sprintf("I'll announce every %d members in <#%s>.", every, c.Cfg().Milestones.Channel))
			default:
				vals := c.B.counterValues(c.Guild)
				var lines []string
				for _, ct := range g.Counters {
					lines = append(lines, fmt.Sprintf("<#%s> → %s", ct.Channel, fillTemplate(ct.Template, vals)))
				}
				ms := "off"
				if g.Milestones.Every > 0 {
					ms = fmt.Sprintf("every %d members in %s", g.Milestones.Every, chanOr(g.Milestones.Channel))
				}
				return c.Reply(Embed(colLune, "Counters", orStr(strings.Join(lines, "\n"), "None yet.")+"\n\nMilestones: "+ms), true)
			}
		}}
}

// Scheduled messages ---------------------------------------------------------------------------

type Schedule struct {
	ID      int       `json:"id"`
	Channel string    `json:"channel"`
	Text    string    `json:"text"`
	Embed   bool      `json:"embed"`
	Next    time.Time `json:"next"`
	Every   string    `json:"every"` // "" once | hourly | daily | weekly
	By      string    `json:"by"`
}

func schedPath(guild string) []string { return []string{"schedules", guild} }

var repeatStep = map[string]time.Duration{"hourly": time.Hour, "daily": 24 * time.Hour, "weekly": 7 * 24 * time.Hour}

func (b *Bot) sendSchedules() {
	now := time.Now()
	for _, gd := range b.S.State.Guilds {
		var due []Schedule
		_ = b.st.Each(schedPath(gd.ID), func(_ string, raw []byte) bool {
			var s Schedule
			if json.Unmarshal(raw, &s) == nil && now.After(s.Next) {
				due = append(due, s)
			}
			return true
		})
		for _, s := range due {
			ms := &discordgo.MessageSend{AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeRoles, discordgo.AllowedMentionTypeUsers}}}
			if s.Embed {
				ms.Embeds = []*discordgo.MessageEmbed{Embed(colLune, "", s.Text)}
			} else {
				ms.Content = s.Text
			}
			if _, err := b.S.ChannelMessageSendComplex(s.Channel, ms); err != nil {
				b.botLog(gd.ID, colLune, "Couldn't send a scheduled message", fmt.Sprintf("#%d in <#%s>: %s", s.ID, s.Channel, friendlyErr(err)))
			}
			if step, ok := repeatStep[s.Every]; ok {
				for !s.Next.After(now) {
					s.Next = s.Next.Add(step)
				}
				_ = b.st.Put(schedPath(gd.ID), Key(s.ID), s)
			} else {
				_ = b.st.Delete(schedPath(gd.ID), Key(s.ID))
			}
		}
	}
}

func (b *Bot) scheduleCommand() *Command {
	return &Command{Name: "schedule", Desc: "Post messages later, or on repeat (hourly, daily, weekly)", Category: "Setup", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("add", "Schedule a message", optChan("channel", "Where", true, discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews),
				optStr("when", "In 2h, or a date like 2027-01-05 18:00 UTC", true), optStr("message", "What to post", true),
				optStr("repeat", "Repeat", false, "once=Once", "hourly=Every hour", "daily=Every day", "weekly=Every week"), optBool("embed", "Post as an embed", false)),
			sub("list", "Scheduled messages"),
			sub("remove", "Delete one", optInt("id", "Its number", true, 1, 1e9)),
		},
		Run: func(c *Ctx) error {
			switch c.Sub {
			case "add":
				when, err := parseWhen(c.Str("when"))
				if err != nil {
					if d, err2 := parseDur(c.Str("when")); err2 == nil {
						when, err = time.Now().Add(d), nil
					}
				}
				if err != nil {
					return c.Fail("I couldn't read the time. Try `2h`, `1d` or `2027-01-05 18:00 UTC`.")
				}
				id, err := c.B.st.NextID([]string{"seq", c.Guild, "schedules"})
				if err != nil {
					return err
				}
				s := Schedule{ID: id, Channel: c.ChannelOpt("channel"), Text: trunc(c.Str("message"), 2000), Embed: c.Bool("embed", false), Next: when.UTC(), By: c.User.ID}
				if r := c.Str("repeat"); r != "once" {
					s.Every = r
				}
				if err := c.B.st.Put(schedPath(c.Guild), Key(id), s); err != nil {
					return err
				}
				rep := ""
				if s.Every != "" {
					rep = ", then " + s.Every
				}
				return c.Ok(fmt.Sprintf("Scheduled #%d in <#%s> for %s%s.", id, s.Channel, ts(s.Next, "f"), rep))
			case "remove":
				id := c.Int("id", 0)
				var s Schedule
				if c.B.st.Get(schedPath(c.Guild), Key(id), &s) != nil {
					return c.Fail("There's no scheduled message with that number.")
				}
				_ = c.B.st.Delete(schedPath(c.Guild), Key(id))
				return c.Ok(fmt.Sprintf("Removed #%d.", id))
			default:
				var lines []string
				_ = c.B.st.Each(schedPath(c.Guild), func(_ string, raw []byte) bool {
					var s Schedule
					if json.Unmarshal(raw, &s) == nil {
						lines = append(lines, fmt.Sprintf("**#%d** <#%s> %s%s: %s", s.ID, s.Channel, ts(s.Next, "R"), map[bool]string{true: " (" + s.Every + ")", false: ""}[s.Every != ""], trunc(s.Text, 60)))
					}
					return true
				})
				if len(lines) == 0 {
					return c.Info("Nothing scheduled.")
				}
				return c.Reply(Embed(colLune, "Scheduled messages", strings.Join(lines, "\n")), true)
			}
		}}
}

// Reaction roles ----------------------------------------------------------------------------

type ReactionRole struct {
	Channel string `json:"channel"`
	Message string `json:"message"`
	Emoji   string `json:"emoji"` // unicode, or name:id for custom emoji
	Role    string `json:"role"`
}

var reMsgLink = regexp.MustCompile(`channels/\d+/(\d+)/(\d+)`)
var reCustomEmoji = regexp.MustCompile(`<a?:(\w+):(\d+)>`)

// emojiKey is how an emoji is stored and compared: the unicode itself, or name:id.
func emojiKey(e discordgo.Emoji) string {
	if e.ID != "" {
		return e.Name + ":" + e.ID
	}
	return e.Name
}

func (b *Bot) reactionRole(guild, channel, message, user string, e discordgo.Emoji, add bool) {
	if user == b.S.State.User.ID {
		return
	}
	g := b.cfg.get(guild)
	for _, rr := range g.ReactionRoles {
		if rr.Message != message || rr.Emoji != emojiKey(e) {
			continue
		}
		if m, err := b.S.State.Member(guild, user); err == nil && m.User != nil && m.User.Bot {
			return
		}
		reason := discordgo.WithAuditLogReason("Reaction role")
		if add {
			_ = b.S.GuildMemberRoleAdd(guild, user, rr.Role, reason)
		} else {
			_ = b.S.GuildMemberRoleRemove(guild, user, rr.Role, reason)
		}
	}
}

func (b *Bot) wireReactionRoles() {
	b.on(func(s *discordgo.Session, r *discordgo.MessageReactionAdd) {
		b.safe("a reaction role", r.GuildID, func() { b.reactionRole(r.GuildID, r.ChannelID, r.MessageID, r.UserID, r.Emoji, true) })
	})
	b.on(func(s *discordgo.Session, r *discordgo.MessageReactionRemove) {
		b.safe("a reaction role", r.GuildID, func() { b.reactionRole(r.GuildID, r.ChannelID, r.MessageID, r.UserID, r.Emoji, false) })
	})
}

func (b *Bot) reactionRoleCommand() *Command {
	return &Command{Name: "reactionrole", Desc: "Roles people get by reacting to a message", Category: "Setup", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("add", "React to get a role", optStr("message", "Link to the message (Copy Message Link)", true), optStr("emoji", "The emoji", true), optRole("role", "The role", true)),
			sub("remove", "Stop an emoji giving a role", optStr("message", "Link to the message", true), optStr("emoji", "The emoji", true)),
			sub("list", "Show the reaction roles"),
		},
		Run: func(c *Ctx) error {
			g := c.Cfg()
			if c.Sub == "list" {
				var lines []string
				for _, rr := range g.ReactionRoles {
					lines = append(lines, fmt.Sprintf("%s → <@&%s> on [this message](%s)", showEmoji(rr.Emoji), rr.Role, msgLink(c.Guild, rr.Channel, rr.Message)))
				}
				return c.Reply(Embed(colLune, "Reaction roles", orStr(strings.Join(lines, "\n"), "None yet.")), true)
			}
			lm := reMsgLink.FindStringSubmatch(c.Str("message"))
			if lm == nil {
				return c.Fail("Paste the message's link (right-click it → Copy Message Link).")
			}
			ch, msg := lm[1], lm[2]
			raw := strings.TrimSpace(c.Str("emoji"))
			key, apiName := raw, raw
			if m := reCustomEmoji.FindStringSubmatch(raw); m != nil {
				key, apiName = m[1]+":"+m[2], m[1]+":"+m[2]
			}
			if c.Sub == "remove" {
				_, err := b.editConfig(c, "Removed a reaction role", func(g *GuildConfig) error {
					out := g.ReactionRoles[:0]
					for _, rr := range g.ReactionRoles {
						if !(rr.Message == msg && rr.Emoji == key) {
							out = append(out, rr)
						}
					}
					g.ReactionRoles = out
					return nil
				})
				if err != nil {
					return err
				}
				_ = c.S.MessageReactionRemove(ch, msg, apiName, "@me")
				return c.Ok("Removed.")
			}
			r, err := c.S.State.Role(c.Guild, c.RoleOpt("role"))
			if err != nil {
				return c.Fail("I couldn't find that role.")
			}
			if why := b.canManageRole(c, r); why != "" {
				return c.Fail(why)
			}
			if err := c.S.MessageReactionAdd(ch, msg, apiName); err != nil {
				return c.Fail("I couldn't react to that message with that emoji (is it from this server, and can I see the channel?).")
			}
			rr := ReactionRole{Channel: ch, Message: msg, Emoji: key, Role: r.ID}
			if _, err := b.editConfig(c, "Added a reaction role", func(g *GuildConfig) error { g.ReactionRoles = append(g.ReactionRoles, rr); return nil }); err != nil {
				return err
			}
			return c.Ok(fmt.Sprintf("Reacting with %s on that message now gives <@&%s>.", showEmoji(key), r.ID))
		}}
}

func showEmoji(key string) string {
	if i := strings.Index(key, ":"); i > 0 {
		return "<:" + key + ">"
	}
	return key
}
