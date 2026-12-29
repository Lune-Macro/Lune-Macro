package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Welcome system: greeting and leave messages, roles on join, an optional Verify button, a
// minimum account age, and raid protection (from automod's raid settings).

func welcomeVars(guild string, s *discordgo.Session, u *discordgo.User) map[string]string {
	count := ""
	name := "the server"
	if g, err := s.State.Guild(guild); err == nil {
		count, name = commas(g.MemberCount), g.Name
	}
	return map[string]string{"user": u.Username, "mention": u.Mention(), "server": name, "count": count, "id": u.ID}
}

func (b *Bot) wireWelcome() {
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberAdd) {
		b.safe("a member joining", e.GuildID, func() { b.onJoin(e.Member) })
	})
	b.comps["verify"] = func(c *Ctx, args []string) error {
		g := c.Cfg()
		if g.Welcome.VerifyRole == "" {
			return c.Fail("Verification isn't set up.")
		}
		if contains(c.Member.Roles, g.Welcome.VerifyRole) {
			return c.Info("You're already verified.")
		}
		if err := c.S.GuildMemberRoleAdd(c.Guild, c.User.ID, g.Welcome.VerifyRole, discordgo.WithAuditLogReason("Verified with the button")); err != nil {
			b.botLog(c.Guild, colBad, "Couldn't verify someone", fmt.Sprintf("%s: %s", userTag(c.User), friendlyErr(err)))
			return c.Fail("I couldn't give you the role. Staff have been told.")
		}
		b.logTo(c.Guild, "members", Embed(colGood, "Verified", fmt.Sprintf("%s %s", c.User.Mention(), c.User.Username)))
		return c.Ok("You're verified. Welcome!")
	}
}

func (b *Bot) onJoin(m *discordgo.Member) {
	if m == nil || m.User == nil {
		return
	}
	defer b.safe("a milestone", m.GuildID, func() { b.milestone(m.GuildID) })
	if m.User.Bot {
		return
	}
	g := b.cfg.get(m.GuildID)
	created, _ := discordgo.SnowflakeTimestamp(m.User.ID)
	age := time.Since(created)

	// raid protection
	started, raid := b.am.joined(m.GuildID, g.Automod.Raid)
	if started && g.StaffChannel != "" {
		ra := g.Automod.Raid
		_, _ = b.S.ChannelMessageSendEmbed(g.StaffChannel, Embed(colBad, "Possible raid",
			fmt.Sprintf("%d people joined within %ds. Raid mode is on for %d minutes: new accounts (under 7 days) will be %s.", ra.Joins, ra.Window, ra.Minutes,
				map[string]string{"none": "flagged here", "timeout": "timed out", "kick": "kicked"}[orStr(ra.Action, "none")])))
	}
	if raid && age < 7*24*time.Hour {
		switch g.Automod.Raid.Action {
		case "kick":
			_, _ = b.modAction(m.GuildID, m.User, nil, "kick", "Raid protection: new account joined during a raid", 0)
			return
		case "timeout":
			_, _ = b.modAction(m.GuildID, m.User, nil, "timeout", "Raid protection: new account joined during a raid", time.Hour)
		default:
			if g.StaffChannel != "" {
				_, _ = b.S.ChannelMessageSendEmbed(g.StaffChannel, Embed(colWarn, "Joined during raid mode", fmt.Sprintf("%s · account made %s ago", userTag(m.User), durText(age))))
			}
		}
	}

	// minimum account age
	if g.Welcome.MinAgeDays > 0 && age < days(g.Welcome.MinAgeDays) {
		why := fmt.Sprintf("Account is %s old (minimum %d days)", durText(age), g.Welcome.MinAgeDays)
		if g.Welcome.YoungAction == "kick" {
			if ch, err := b.S.UserChannelCreate(m.User.ID); err == nil {
				_, _ = b.S.ChannelMessageSendEmbed(ch.ID, Embed(colDark, "", fmt.Sprintf("Your account is too new to join **%s**. Try again when it's %d days old.", guildName(b.S, m.GuildID), g.Welcome.MinAgeDays)))
			}
			_, _ = b.modAction(m.GuildID, m.User, nil, "kick", why, 0)
			return
		}
		if g.StaffChannel != "" {
			_, _ = b.S.ChannelMessageSendEmbed(g.StaffChannel, Embed(colWarn, "New account joined", userTag(m.User)+": "+why))
		}
	}

	for _, r := range g.Welcome.AutoRoles {
		if err := b.S.GuildMemberRoleAdd(m.GuildID, m.User.ID, r, discordgo.WithAuditLogReason("Join role")); err != nil {
			b.botLog(m.GuildID, colBad, "Couldn't give a join role", fmt.Sprintf("<@&%s> to %s: %s", r, userTag(m.User), friendlyErr(err)))
		}
	}

	w := g.Welcome
	if w.Channel == "" || w.Message == "" {
		return
	}
	text := fillTemplate(w.Message, welcomeVars(m.GuildID, b.S, m.User))
	ms := &discordgo.MessageSend{AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{m.User.ID}}}
	if w.Embed {
		e := Embed(colLune, "", text)
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: m.User.AvatarURL("256")}
		ms.Embeds = []*discordgo.MessageEmbed{e}
		ms.Content = m.User.Mention() // embeds don't ping
	} else {
		ms.Content = text
	}
	if _, err := b.S.ChannelMessageSendComplex(w.Channel, ms); err != nil {
		b.botLog(m.GuildID, colBad, "Couldn't post a welcome message", friendlyErr(err).Error())
	}
}

func (b *Bot) leaveMessage(guild string, u *discordgo.User) {
	w := b.cfg.get(guild).Welcome
	if w.LeaveChannel == "" || w.LeaveMessage == "" || u.Bot {
		return
	}
	text := fillTemplate(w.LeaveMessage, welcomeVars(guild, b.S, u))
	_, _ = b.S.ChannelMessageSendComplex(w.LeaveChannel, &discordgo.MessageSend{Content: text, AllowedMentions: &discordgo.MessageAllowedMentions{}})
}

func (b *Bot) welcomeCommand() *Command {
	return &Command{Name: "welcome", Desc: "Welcome, leave messages, join roles and verification", Category: "Setup", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("show", "Show the welcome settings"),
			sub("message", "Set the welcome message", optChan("channel", "Where to post it", false, discordgo.ChannelTypeGuildText),
				optStr("text", "Template: {mention} {user} {server} {count}  (\"off\" to turn off)", false), optBool("embed", "Post as an embed", false)),
			sub("leave", "Set the leave message", optChan("channel", "Where to post it", false, discordgo.ChannelTypeGuildText), optStr("text", "Template: {user} {server} {count}  (\"off\" to turn off)", false)),
			sub("role", "Give (or stop giving) a role to everyone who joins", optRole("role", "The role", true)),
			sub("verify", "Set up the Verify button", optRole("role", "Role the button gives", true), optChan("channel", "Where to post the button", true, discordgo.ChannelTypeGuildText)),
			sub("age", "Minimum account age", optInt("days", "Days (0 = off)", true, 0, 365), optStr("action", "What to do with newer accounts", false, "flag=Tell staff", "kick=Kick them")),
			sub("test", "Show the welcome message as if you just joined"),
		},
		Run: func(c *Ctx) error {
			g := c.Cfg()
			w := g.Welcome
			switch c.Sub {
			case "show":
				e := Embed(colDark, "Welcome settings", "")
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Welcome", Value: chanOr(w.Channel) + "\n" + orStr(w.Message, "*(off)*")},
					{Name: "Leave", Value: chanOr(w.LeaveChannel) + "\n" + orStr(w.LeaveMessage, "*(off)*")},
					{Name: "Join roles", Value: orStr(roleList(w.AutoRoles), "none"), Inline: true},
					{Name: "Verification", Value: map[bool]string{true: "<@&" + w.VerifyRole + "> in " + chanOr(w.VerifyChannel), false: "off"}[w.VerifyRole != ""], Inline: true},
					{Name: "Minimum account age", Value: map[bool]string{true: fmt.Sprintf("%d days (%s)", w.MinAgeDays, w.YoungAction), false: "off"}[w.MinAgeDays > 0], Inline: true},
				}
				return c.Reply(e, true)
			case "message", "leave":
				_, err := c.B.editConfig(c, "Changed the "+c.Sub+" message", func(g *GuildConfig) error {
					ch, txt := c.ChannelOpt("channel"), c.Str("text")
					if c.Sub == "message" {
						if ch != "" {
							g.Welcome.Channel = ch
						}
						if strings.EqualFold(txt, "off") {
							g.Welcome.Channel = ""
						} else if txt != "" {
							g.Welcome.Message = txt
						}
						if c.Has("embed") {
							g.Welcome.Embed = c.Bool("embed", false)
						}
					} else {
						if ch != "" {
							g.Welcome.LeaveChannel = ch
						}
						if strings.EqualFold(txt, "off") {
							g.Welcome.LeaveChannel = ""
						} else if txt != "" {
							g.Welcome.LeaveMessage = txt
						}
					}
					return nil
				})
				if err != nil {
					return err
				}
				return c.Ok("Saved. Try `/welcome test`.")
			case "role":
				r := c.RoleOpt("role")
				g, err := c.B.editConfig(c, "Changed join roles", func(g *GuildConfig) error { g.Welcome.AutoRoles = toggle(g.Welcome.AutoRoles, r); return nil })
				if err != nil {
					return err
				}
				return c.Ok("Join roles: " + orStr(roleList(g.Welcome.AutoRoles), "none"))
			case "verify":
				r, ch := c.RoleOpt("role"), c.ChannelOpt("channel")
				e := Embed(colLune, "Verify", "Click the button below to get access to the rest of the server.")
				if _, err := c.S.ChannelMessageSendComplex(ch, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}, Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.Button{Label: "Verify", Style: discordgo.SuccessButton, CustomID: "verify"}}}}}); err != nil {
					return friendlyErr(err)
				}
				if _, err := c.B.editConfig(c, "Set up verification", func(g *GuildConfig) error { g.Welcome.VerifyRole, g.Welcome.VerifyChannel = r, ch; return nil }); err != nil {
					return err
				}
				return c.Ok(fmt.Sprintf("Posted the Verify button in <#%s>. It gives <@&%s>. Make sure the bot's role is above it.", ch, r))
			case "age":
				_, err := c.B.editConfig(c, "Changed the minimum account age", func(g *GuildConfig) error {
					g.Welcome.MinAgeDays = c.Int("days", 0)
					if c.Has("action") {
						g.Welcome.YoungAction = c.Str("action")
					}
					return nil
				})
				if err != nil {
					return err
				}
				return c.Ok("Saved.")
			case "test":
				if w.Message == "" {
					return c.Info("There's no welcome message set.")
				}
				text := fillTemplate(w.Message, welcomeVars(c.Guild, c.S, c.User))
				if w.Embed {
					return c.Reply(Embed(colLune, "", text), true)
				}
				return c.Text(text, true)
			}
			return nil
		}}
}
