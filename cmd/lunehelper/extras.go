package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Extras: keyword autoresponders, self-assign role panels (buttons) and a starboard.

type syncMapStr struct{ m sync.Map }

func (s *syncMapStr) Store(k, v string) { s.m.Store(k, v) }
func (s *syncMapStr) Delete(k string)   { s.m.Delete(k) }
func (s *syncMapStr) Load(k string) (string, bool) {
	v, ok := s.m.Load(k)
	if !ok {
		return "", false
	}
	return v.(string), true
}

// Autoresponders ---------------------------------------------------------------------------------

func matchResponder(rs []AutoResponder, text string) *AutoResponder {
	t := strings.ToLower(strings.TrimSpace(text))
	for i := range rs {
		r := &rs[i]
		trig := strings.ToLower(r.Trigger)
		if !r.Enabled || trig == "" {
			continue
		}
		switch r.Match {
		case "regex":
			if re := compiled(r.Trigger); re != nil && len(text) <= 4000 && re.MatchString(text) {
				return r
			}
		case "exact":
			if t == trig {
				return r
			}
		case "starts":
			if strings.HasPrefix(t, trig) {
				return r
			}
		default:
			if containsWord(t, trig) {
				return r
			}
		}
	}
	return nil
}

// containsWord finds phrase in text on word boundaries ("lune" doesn't match "lunes").
func containsWord(text, phrase string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], phrase)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(phrase)
		okL := start == 0 || !isWordByte(text[start-1])
		okR := end == len(text) || !isWordByte(text[end])
		if okL && okR {
			return true
		}
		i = start + 1
		if i >= len(text) {
			return false
		}
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (b *Bot) autorespond(m *discordgo.Message, g GuildConfig) {
	var here []AutoResponder
	for _, r := range g.Responses {
		if len(r.Channels) == 0 || contains(r.Channels, m.ChannelID) || contains(r.Channels, b.parentOf(m.ChannelID)) {
			here = append(here, r)
		}
	}
	r := matchResponder(here, m.Content)
	if r == nil {
		return
	}
	cd := time.Duration(r.Cooldown) * time.Second
	if r.Cooldown == 0 {
		cd = 30 * time.Second
	}
	if b.hcd.hit(fmt.Sprintf("ar%s%d", m.ChannelID, r.ID), cd) > 0 {
		return
	}
	text := renderTemplate(r.Response, b.richVars(m.GuildID, m.ChannelID, m.Author, strings.Fields(m.Content)))
	ms := &discordgo.MessageSend{AllowedMentions: &discordgo.MessageAllowedMentions{}}
	if r.Embed {
		ms.Embeds = []*discordgo.MessageEmbed{Embed(colLune, "", trunc(text, 4000))}
	} else {
		ms.Content = trunc(text, 2000)
	}
	if !r.Delete {
		ms.Reference = m.Reference()
	}
	_, _ = b.S.ChannelMessageSendComplex(m.ChannelID, ms)
	if r.Delete {
		b.msgs.markBotDeleted(m.ID, "autoresponder")
		_ = b.S.ChannelMessageDelete(m.ChannelID, m.ID)
	}
}

func (b *Bot) extraCommands() []*Command {
	b.comps["rp"] = b.rolePanelClick
	return []*Command{
		{Name: "autoresponder", Desc: "Automatic replies to keywords", Category: "Setup", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				sub("add", "Add one", optStr("trigger", "Word, phrase or regex", true), optStr("response", "Reply ({user} {mention} {server} {channel} {random:a|b})", true),
					optStr("match", "How it matches", false, "contains=Contains the phrase", "exact=Whole message is the phrase", "starts=Message starts with it", "regex=Regex"),
					optBool("embed", "Reply with an embed", false), optInt("cooldown", "Seconds before it answers again in a channel (default 30)", false, 1, 86400),
					optChan("channel", "Only in this channel", false), optBool("delete", "Delete the message that triggered it", false)),
				sub("list", "Show them"), sub("remove", "Delete one", optInt("id", "Its number", true, 1, 1e9)), sub("toggle", "Turn one on or off", optInt("id", "Its number", true, 1, 1e9)),
				sub("restrict", "Limit one to a channel (again to undo)", optInt("id", "Its number", true, 1, 1e9), optChan("channel", "The channel", true)),
			},
			Run: func(c *Ctx) error {
				g := c.Cfg()
				switch c.Sub {
				case "add":
					id, err := c.B.st.NextID([]string{"seq", c.Guild, "responders"})
					if err != nil {
						return err
					}
					r := AutoResponder{ID: id, Trigger: c.Str("trigger"), Response: c.Str("response"), Match: orStr(c.Str("match"), "contains"), Enabled: true,
						Embed: c.Bool("embed", false), Cooldown: c.Int("cooldown", 0), Delete: c.Bool("delete", false)}
					if ch := c.ChannelOpt("channel"); ch != "" {
						r.Channels = []string{ch}
					}
					if r.Match == "regex" {
						if err := checkPattern(r.Trigger); err != nil {
							return c.Fail(capFirst(err.Error()) + ".")
						}
					}
					if _, err := c.B.editConfig(c, "Added autoresponder "+r.Trigger, func(g *GuildConfig) error { g.Responses = append(g.Responses, r); return nil }); err != nil {
						return err
					}
					return c.Ok(fmt.Sprintf("Added autoresponder #%d.", id))
				case "list":
					if len(g.Responses) == 0 {
						return c.Info("No autoresponders yet.")
					}
					var lines []string
					for _, r := range g.Responses {
						lines = append(lines, fmt.Sprintf("**#%d** `%s` (%s, %s) → %s", r.ID, r.Trigger, r.Match, onOff(r.Enabled), trunc(r.Response, 80)))
					}
					return c.Reply(Embed(colDark, "Autoresponders", trunc(strings.Join(lines, "\n"), 4000)), true)
				default:
					id := c.Int("id", 0)
					found := false
					_, err := c.B.editConfig(c, fmt.Sprintf("%s autoresponder #%d", c.Sub, id), func(g *GuildConfig) error {
						out := g.Responses[:0]
						for _, r := range g.Responses {
							if r.ID == id {
								found = true
								if c.Sub == "remove" {
									continue
								}
								if c.Sub == "restrict" {
									r.Channels = toggle(append([]string(nil), r.Channels...), c.ChannelOpt("channel"))
								} else {
									r.Enabled = !r.Enabled
								}
							}
							out = append(out, r)
						}
						g.Responses = out
						return nil
					})
					if err != nil {
						return err
					}
					if !found {
						return c.Fail("There's no autoresponder with that number.")
					}
					return c.Ok("Done.")
				}
			}},
		{Name: "rolepanel", Desc: "Post buttons people can click to get or remove roles", Category: "Setup", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{optStr("title", "Panel title", true), optRole("role1", "A role", true), optRole("role2", "A role", false),
				optRole("role3", "A role", false), optRole("role4", "A role", false), optRole("role5", "A role", false), optStr("description", "Text above the buttons", false),
				optChan("channel", "Where (default: here)", false, discordgo.ChannelTypeGuildText)},
			Run: func(c *Ctx) error {
				var btns []discordgo.MessageComponent
				var lines []string
				for _, k := range []string{"role1", "role2", "role3", "role4", "role5"} {
					id := c.RoleOpt(k)
					if id == "" {
						continue
					}
					r, err := c.S.State.Role(c.Guild, id)
					if err != nil {
						continue
					}
					if r.Managed || id == c.Guild || r.Permissions&(discordgo.PermissionAdministrator|discordgo.PermissionManageGuild|discordgo.PermissionBanMembers|discordgo.PermissionKickMembers|discordgo.PermissionManageRoles|discordgo.PermissionModerateMembers) != 0 {
						return c.Fail("**" + r.Name + "** can't be self-assigned (it's managed or has staff permissions).")
					}
					btns = append(btns, discordgo.Button{Label: trunc(r.Name, 80), Style: discordgo.SecondaryButton, CustomID: "rp:" + id})
					lines = append(lines, "<@&"+id+">")
				}
				if len(btns) == 0 {
					return c.Fail("Pick at least one role.")
				}
				ch := orStr(c.ChannelOpt("channel"), c.Channel)
				e := Embed(colLune, c.Str("title"), orStr(c.Str("description"), "Click a button to get the role, and again to remove it.")+"\n\n"+strings.Join(lines, "\n"))
				if _, err := c.S.ChannelMessageSendComplex(ch, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}, Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: btns}}}); err != nil {
					return friendlyErr(err)
				}
				return c.Ok("Posted the role panel in <#" + ch + ">. Make sure the bot's role is above these roles.")
			}},
	}
}

func (b *Bot) rolePanelClick(c *Ctx, args []string) error {
	if len(args) != 1 {
		return nil
	}
	role := args[0]
	r, err := c.S.State.Role(c.Guild, role)
	if err != nil {
		return c.Fail("That role doesn't exist anymore.")
	}
	if contains(c.Member.Roles, role) {
		if err := c.S.GuildMemberRoleRemove(c.Guild, c.User.ID, role, discordgo.WithAuditLogReason("Role panel")); err != nil {
			return c.Fail(capFirst(friendlyErr(err).Error()) + ".")
		}
		return c.Ok("Removed **" + r.Name + "**.")
	}
	if err := c.S.GuildMemberRoleAdd(c.Guild, c.User.ID, role, discordgo.WithAuditLogReason("Role panel")); err != nil {
		return c.Fail(capFirst(friendlyErr(err).Error()) + ".")
	}
	return c.Ok("Gave you **" + r.Name + "**.")
}

// Starboard --------------------------------------------------------------------------------------

func (b *Bot) wireStarboard() {
	handle := func(guild, channel, msgID string, emoji discordgo.Emoji) {
		g := b.cfg.get(guild)
		if g.StarboardChan == "" || channel == g.StarboardChan || emoji.Name != g.Starboard.Emoji {
			return
		}
		m, err := b.S.ChannelMessage(channel, msgID)
		if err != nil || m.Author == nil {
			return
		}
		count := 0
		for _, r := range m.Reactions {
			if r.Emoji != nil && r.Emoji.Name == g.Starboard.Emoji {
				count = r.Count
			}
		}
		var posted string
		_ = b.st.Get([]string{"starboard", guild}, msgID, &posted)
		e := Embed(colLune, "", m.Content)
		e.Author = &discordgo.MessageEmbedAuthor{Name: m.Author.Username, IconURL: m.Author.AvatarURL("64")}
		e.Fields = []*discordgo.MessageEmbedField{{Name: "Source", Value: "[Jump to message](" + msgLink(guild, channel, msgID) + ")"}}
		for _, a := range m.Attachments {
			if strings.HasPrefix(a.ContentType, "image/") {
				e.Image = &discordgo.MessageEmbedImage{URL: a.URL}
				break
			}
		}
		e.Timestamp = m.Timestamp.Format(time.RFC3339)
		content := fmt.Sprintf("%s **%d** · <#%s>", g.Starboard.Emoji, count, channel)
		switch {
		case posted == "" && count >= g.Starboard.Threshold && !m.Author.Bot:
			sm, err := b.S.ChannelMessageSendComplex(g.StarboardChan, &discordgo.MessageSend{Content: content, Embeds: []*discordgo.MessageEmbed{e}, AllowedMentions: &discordgo.MessageAllowedMentions{}})
			if err == nil {
				_ = b.st.Put([]string{"starboard", guild}, msgID, sm.ID)
			}
		case posted != "" && count >= g.Starboard.Threshold:
			_, _ = b.S.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: g.StarboardChan, ID: posted, Content: &content})
		case posted != "" && count < g.Starboard.Threshold:
			_ = b.S.ChannelMessageDelete(g.StarboardChan, posted)
			_ = b.st.Delete([]string{"starboard", guild}, msgID)
		}
	}
	b.on(func(s *discordgo.Session, r *discordgo.MessageReactionAdd) {
		b.safe("the starboard", r.GuildID, func() { handle(r.GuildID, r.ChannelID, r.MessageID, r.Emoji) })
	})
	b.on(func(s *discordgo.Session, r *discordgo.MessageReactionRemove) {
		b.safe("the starboard", r.GuildID, func() { handle(r.GuildID, r.ChannelID, r.MessageID, r.Emoji) })
	})
}
