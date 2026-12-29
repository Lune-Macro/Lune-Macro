package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Leveling: members earn XP for chatting (once a minute), level up, and can get roles at levels.

type LevelReward struct {
	Level int    `json:"level"`
	Role  string `json:"role"`
}

type LevelConfig struct {
	Enabled   bool          `json:"enabled"`
	Channel   string        `json:"channel"` // level-up messages ("" = where they leveled up, "off" = none)
	Message   string        `json:"message"`
	Rewards   []LevelReward `json:"rewards"`
	Stack     bool          `json:"stack"` // keep lower reward roles when getting a higher one
	NoXP      Ignore        `json:"no_xp"`
	CooldownS int           `json:"cooldown_s"`
}

type XPEntry struct {
	XP       int       `json:"xp"`
	Messages int       `json:"messages"`
	Last     time.Time `json:"last"`
}

// xpFor is the XP needed to go from level n to n+1 (grows with the level).
func xpFor(n int) int { return 5*n*n + 50*n + 100 }

// levelOf turns total XP into a level and the XP into that level.
func levelOf(total int) (level, into, need int) {
	for total >= xpFor(level) {
		total -= xpFor(level)
		level++
	}
	return level, total, xpFor(level)
}

func xpPath(guild string) []string { return []string{"xp", guild} }

// giveXP runs on every message: XP once per cooldown, level-ups and rewards.
func (b *Bot) giveXP(m *discordgo.Message, g GuildConfig) {
	lc := g.Levels
	if !lc.Enabled || ignored(lc.NoXP, m.ChannelID, b.parentOf(m.ChannelID), m.Member, m.Author.ID) {
		return
	}
	cd := time.Duration(max(lc.CooldownS, 10)) * time.Second
	if b.hcd.hit("xp"+m.GuildID+m.Author.ID, cd) > 0 {
		return
	}
	gain := 15 + randInt(11)
	var e XPEntry
	before, after := 0, 0
	err := b.st.Update(xpPath(m.GuildID), m.Author.ID, &e, func() error {
		before, _, _ = levelOf(e.XP)
		e.XP += gain
		e.Messages++
		e.Last = time.Now().UTC()
		after, _, _ = levelOf(e.XP)
		return nil
	})
	if err != nil || after <= before {
		return
	}
	b.levelUp(m.GuildID, m.ChannelID, m.Author, after, g)
}

func (b *Bot) levelUp(guild, channel string, u *discordgo.User, level int, g GuildConfig) {
	lc := g.Levels
	var got []string
	for _, r := range lc.Rewards {
		if r.Level <= level {
			if r.Level == level || lc.Stack {
				if b.S.GuildMemberRoleAdd(guild, u.ID, r.Role, discordgo.WithAuditLogReason(fmt.Sprintf("Reached level %d", level))) == nil && r.Level == level {
					got = append(got, "<@&"+r.Role+">")
				}
			}
		}
	}
	if !lc.Stack { // only the highest reward role reached
		best := 0
		for _, r := range lc.Rewards {
			if r.Level <= level && r.Level > best {
				best = r.Level
			}
		}
		for _, r := range lc.Rewards {
			if r.Level < best {
				_ = b.S.GuildMemberRoleRemove(guild, u.ID, r.Role)
			}
		}
	}
	if lc.Channel == "off" {
		return
	}
	v := b.richVars(guild, channel, u, nil)
	v["level"] = strconv.Itoa(level)
	text := renderTemplate(orStr(lc.Message, "{mention} reached **level {level}**!"), v)
	if len(got) > 0 {
		text += " They got " + strings.Join(got, ", ") + "."
	}
	_, _ = b.S.ChannelMessageSendComplex(orStr(lc.Channel, channel), &discordgo.MessageSend{Content: text,
		AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{u.ID}}})
	b.stat(guild, "levelups", 1)
}

// ranking is every member's XP, highest first.
func (b *Bot) ranking(guild string) []struct {
	ID string
	XP int
} {
	var out []struct {
		ID string
		XP int
	}
	_ = b.st.Each(xpPath(guild), func(k string, raw []byte) bool {
		var e XPEntry
		if json.Unmarshal(raw, &e) == nil && e.XP > 0 {
			out = append(out, struct {
				ID string
				XP int
			}{k, e.XP})
		}
		return true
	})
	sort.Slice(out, func(i, j int) bool { return out[i].XP > out[j].XP })
	return out
}

func bar(into, need, width int) string {
	n := 0
	if need > 0 {
		n = into * width / need
	}
	return strings.Repeat("█", n) + strings.Repeat("░", width-n)
}

func (b *Bot) levelCommands() []*Command {
	return []*Command{
		{Name: "rank", Desc: "Your level and XP (or someone else's)", Category: "Community", Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Whose (default: yours)", false)},
			Run: func(c *Ctx) error {
				if !c.Cfg().Levels.Enabled {
					return c.Info("Leveling is off in this server.")
				}
				u := c.UserOpt("user")
				if u == nil {
					u = c.User
				}
				var e XPEntry
				_ = c.B.st.Get(xpPath(c.Guild), u.ID, &e)
				lvl, into, need := levelOf(e.XP)
				pos := 0
				for i, r := range c.B.ranking(c.Guild) {
					if r.ID == u.ID {
						pos = i + 1
					}
				}
				e2 := Embed(colLune, u.Username, fmt.Sprintf("**Level %d** · %s XP total\n`%s` %s / %s", lvl, commas(e.XP), bar(into, need, 18), commas(into), commas(need)))
				e2.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("128")}
				if pos > 0 {
					e2.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Rank #%d · %s messages counted", pos, commas(e.Messages))}
				}
				return c.Reply(e2, false)
			}},
		{Name: "leaderboard", Desc: "The server's top members by level", Category: "Community", Cooldown: 5,
			Options: []*discordgo.ApplicationCommandOption{optInt("page", "Page", false, 1, 100)},
			Run: func(c *Ctx) error {
				if !c.Cfg().Levels.Enabled {
					return c.Info("Leveling is off in this server.")
				}
				all := c.B.ranking(c.Guild)
				if len(all) == 0 {
					return c.Info("Nobody has XP yet.")
				}
				const per = 10
				pages := (len(all) + per - 1) / per
				page := min(max(c.Int("page", 1), 1), pages)
				var lines []string
				for i := (page - 1) * per; i < min(page*per, len(all)); i++ {
					lvl, _, _ := levelOf(all[i].XP)
					lines = append(lines, fmt.Sprintf("`#%d` <@%s> · level %d · %s XP", i+1, all[i].ID, lvl, commas(all[i].XP)))
				}
				e := Embed(colLune, "Leaderboard", strings.Join(lines, "\n"))
				e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Page %d of %d", page, pages)}
				return c.Reply(e, false)
			}},
		{Name: "levels", Desc: "Set up leveling: on/off, messages, reward roles, no-XP channels", Category: "Setup", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				sub("status", "Show the leveling settings"),
				sub("toggle", "Turn leveling on or off", optBool("enabled", "On", true)),
				sub("message", "Where and what to post on level-up", optChan("channel", "Channel (leave out: where they leveled up)", false),
					optStr("text", "Text: {mention} {user} {level} {server}", false), optBool("off", "Don't post level-ups at all", false)),
				sub("reward", "Give a role at a level (again to remove)", optInt("level", "Level", true, 1, 500), optRole("role", "Role", true)),
				sub("stack", "Keep lower reward roles when getting a higher one", optBool("enabled", "Keep them", true)),
				sub("noxp", "No XP in a channel or for a role (again to undo)", optChan("channel", "Channel", false), optRole("role", "Role", false)),
				sub("setxp", "Set someone's total XP", optUser("user", "Who", true), optInt("xp", "Total XP", true, 0, 1e9)),
				sub("reset", "Reset someone's XP, or everyone's", optUser("user", "Who (leave out: everyone)", false)),
			},
			Run: b.cmdLevels},
	}
}

func (b *Bot) cmdLevels(c *Ctx) error {
	g := c.Cfg()
	lc := g.Levels
	switch c.Sub {
	case "status", "":
		var rw []string
		rs := append([]LevelReward(nil), lc.Rewards...)
		sort.Slice(rs, func(i, j int) bool { return rs[i].Level < rs[j].Level })
		for _, r := range rs {
			rw = append(rw, fmt.Sprintf("Level %d → <@&%s>", r.Level, r.Role))
		}
		where := "where they leveled up"
		if lc.Channel == "off" {
			where = "not posted"
		} else if lc.Channel != "" {
			where = "<#" + lc.Channel + ">"
		}
		e := Embed(colLune, "Leveling", fmt.Sprintf("Leveling is **%s**. Level-ups: %s.\nMessage: %s", onOff(lc.Enabled), where, orStr(lc.Message, "{mention} reached **level {level}**!")))
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Reward roles", Value: orStr(strings.Join(rw, "\n"), "none")},
			{Name: "Keep lower rewards", Value: onOff(lc.Stack), Inline: true},
			{Name: "No XP", Value: listIDs(lc.NoXP), Inline: true},
		}
		return c.Reply(e, true)
	case "toggle":
		on := c.Bool("enabled", true)
		if _, err := b.editConfig(c, "Turned leveling "+onOff(on), func(g *GuildConfig) error { g.Levels.Enabled = on; return nil }); err != nil {
			return err
		}
		return c.Ok("Leveling is " + onOff(on) + ".")
	case "message":
		_, err := b.editConfig(c, "Changed level-up messages", func(g *GuildConfig) error {
			if c.Bool("off", false) {
				g.Levels.Channel = "off"
				return nil
			}
			g.Levels.Channel = c.ChannelOpt("channel")
			if t := c.Str("text"); t != "" {
				g.Levels.Message = trunc(t, 1000)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "reward":
		lvl, role := c.Int("level", 1), c.RoleOpt("role")
		r, err := c.S.State.Role(c.Guild, role)
		if err != nil {
			return c.Fail("I couldn't find that role.")
		}
		if why := b.canManageRole(c, r); why != "" {
			return c.Fail(why)
		}
		removed := false
		_, err = b.editConfig(c, "Changed level rewards", func(g *GuildConfig) error {
			out := g.Levels.Rewards[:0]
			for _, x := range g.Levels.Rewards {
				if x.Level == lvl && x.Role == role {
					removed = true
					continue
				}
				out = append(out, x)
			}
			g.Levels.Rewards = out
			if !removed {
				g.Levels.Rewards = append(g.Levels.Rewards, LevelReward{lvl, role})
			}
			return nil
		})
		if err != nil {
			return err
		}
		if removed {
			return c.Ok(fmt.Sprintf("Removed the level %d reward.", lvl))
		}
		return c.Ok(fmt.Sprintf("Members get <@&%s> at level %d.", role, lvl))
	case "stack":
		on := c.Bool("enabled", true)
		if _, err := b.editConfig(c, "Changed reward stacking", func(g *GuildConfig) error { g.Levels.Stack = on; return nil }); err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "noxp":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		if ch == "" && role == "" {
			return c.Fail("Pick a channel or a role.")
		}
		_, err := b.editConfig(c, "Changed no-XP list", func(g *GuildConfig) error {
			if ch != "" {
				g.Levels.NoXP.Channels = toggle(g.Levels.NoXP.Channels, ch)
			}
			if role != "" {
				g.Levels.NoXP.Roles = toggle(g.Levels.NoXP.Roles, role)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("No XP: " + listIDs(c.Cfg().Levels.NoXP))
	case "setxp":
		u := c.UserOpt("user")
		if u == nil {
			return c.Fail("I couldn't find that member.")
		}
		xp := c.Int("xp", 0)
		var e XPEntry
		if err := c.B.st.Update(xpPath(c.Guild), u.ID, &e, func() error { e.XP = xp; return nil }); err != nil {
			return err
		}
		lvl, _, _ := levelOf(xp)
		return c.Ok(fmt.Sprintf("%s now has %s XP (level %d).", u.Mention(), commas(xp), lvl))
	case "reset":
		if u := c.UserOpt("user"); u != nil {
			_ = c.B.st.Delete(xpPath(c.Guild), u.ID)
			return c.Ok("Reset " + u.Mention() + "'s XP.")
		}
		return c.ask("Reset **everyone's** XP and levels? This can't be undone.", "Reset", true, func(c *Ctx) error {
			var keys []string
			_ = c.B.st.Each(xpPath(c.Guild), func(k string, _ []byte) bool { keys = append(keys, k); return true })
			for _, k := range keys {
				_ = c.B.st.Delete(xpPath(c.Guild), k)
			}
			c.B.botLog(c.Guild, colLune, "XP reset", "Everyone's XP was reset by "+userTag(c.User))
			return c.Update(Embed(colLune, "", fmt.Sprintf("Reset XP for %d members.", len(keys))))
		})
	}
	return nil
}
