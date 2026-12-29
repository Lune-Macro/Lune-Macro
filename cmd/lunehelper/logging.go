package main

import (
	"bytes"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Logging: every event goes to its category's channel (set with /config logs). Log embeds always
// carry IDs, timestamps and before/after values where Discord gives them. Tokens and other secrets
// never reach a log: only Discord events and the bot's own messages are logged.

// msgCache remembers recent messages so deletes and edits can show what was there. Discord doesn't
// send the old content of a deleted or edited message.
type msgCache struct {
	mu      sync.Mutex
	max     int
	order   []string
	m       map[string]*cachedMsg
	deleted map[string]string // messages the bot itself deleted (automod/regex) -> why
}

type cachedMsg struct {
	Guild, Channel, Author, AuthorTag, Content string
	Attachments                                []string
	Embeds                                     int
	At                                         time.Time
	Bot                                        bool
}

func newMsgCache(n int) *msgCache {
	return &msgCache{max: n, m: map[string]*cachedMsg{}, deleted: map[string]string{}}
}

func (c *msgCache) put(m *discordgo.Message) {
	if m.Author == nil {
		return
	}
	cm := &cachedMsg{Guild: m.GuildID, Channel: m.ChannelID, Author: m.Author.ID, AuthorTag: m.Author.Username, Content: m.Content, Embeds: len(m.Embeds), At: m.Timestamp, Bot: m.Author.Bot}
	for _, a := range m.Attachments {
		cm.Attachments = append(cm.Attachments, fmt.Sprintf("[%s](%s)", a.Filename, a.URL))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[m.ID]; !ok {
		c.order = append(c.order, m.ID)
	}
	c.m[m.ID] = cm
	for len(c.order) > c.max {
		delete(c.m, c.order[0])
		delete(c.deleted, c.order[0])
		c.order = c.order[1:]
	}
}

func (c *msgCache) get(id string) *cachedMsg {
	c.mu.Lock()
	defer c.mu.Unlock()
	if m := c.m[id]; m != nil {
		cp := *m
		return &cp
	}
	return nil
}

func (c *msgCache) markBotDeleted(id, why string) { c.mu.Lock(); c.deleted[id] = why; c.mu.Unlock() }
func (c *msgCache) botDeleted(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.deleted[id]
}

// snapshots keep what roles and members looked like, because Discord's remove/update events for
// roles and leaving members don't include the old values.
type snapCache struct {
	mu      sync.Mutex
	roles   map[string]discordgo.Role // guild+role -> role
	members map[string]memberSnap     // guild+user
}

type memberSnap struct {
	Roles  []string
	Joined time.Time
}

var snaps = &snapCache{roles: map[string]discordgo.Role{}, members: map[string]memberSnap{}}

func (c *snapCache) putRole(guild string, r *discordgo.Role) {
	if r == nil {
		return
	}
	c.mu.Lock()
	c.roles[guild+r.ID] = *r
	c.mu.Unlock()
}

func (c *snapCache) role(guild, id string) (discordgo.Role, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.roles[guild+id]
	return r, ok
}

func (c *snapCache) putMember(guild string, m *discordgo.Member) {
	if m == nil || m.User == nil {
		return
	}
	c.mu.Lock()
	c.members[guild+m.User.ID] = memberSnap{Roles: append([]string(nil), m.Roles...), Joined: m.JoinedAt}
	c.mu.Unlock()
}

func (c *snapCache) member(guild, user string) (memberSnap, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.members[guild+user]
	return m, ok
}

// logTo sends an embed to a log category's channel, unless the event involves something excluded.
func (b *Bot) logTo(guild, category string, e *discordgo.MessageEmbed, files ...*discordgo.File) {
	g := b.cfg.get(guild)
	var ch string
	switch category {
	case "messages":
		ch = g.Logs.Messages
	case "members":
		ch = g.Logs.Members
	case "moderation":
		ch = g.Logs.Moderation
	case "server":
		ch = g.Logs.Server
	case "voice":
		ch = g.Logs.Voice
	case "bot":
		ch = g.Logs.Bot
	case "security":
		ch = orStr(g.Logs.Security, g.Logs.Moderation)
	}
	if ch == "" {
		return
	}
	if e.Timestamp == "" {
		e.Timestamp = time.Now().Format(time.RFC3339)
	}
	if _, err := b.S.ChannelMessageSendComplex(ch, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}, Files: files,
		AllowedMentions: &discordgo.MessageAllowedMentions{}}); err != nil {
		log.Printf("couldn't post a %s log in %s: %v", category, guild, err)
	}
}

func (b *Bot) excluded(guild, channel, user string) bool {
	g := b.cfg.get(guild)
	ex := g.Logs.Exclude
	if contains(ex.Users, user) || contains(ex.Channels, channel) {
		return true
	}
	if p := b.parentOf(channel); p != "" && contains(ex.Channels, p) {
		return true
	}
	if len(ex.Roles) > 0 && user != "" {
		if m, err := b.S.State.Member(guild, user); err == nil {
			for _, r := range m.Roles {
				if contains(ex.Roles, r) {
					return true
				}
			}
		}
	}
	return false
}

// botLog records something about the bot itself (errors, config changes, failures).
func (b *Bot) botLog(guild string, color int, title, text string) {
	if guild == "" {
		log.Printf("%s: %s", title, text)
		return
	}
	b.logTo(guild, "bot", Embed(color, title, trunc(text, 4000)))
}

// botLogQuiet is for frequent, low-importance bot events (command use).
func (b *Bot) botLogQuiet(guild, title, text string) {
	b.logTo(guild, "bot", Embed(colDark, title, trunc(text, 1000)))
}

// modLog posts a moderation case.
func (b *Bot) modLog(guild string, cs *Case) {
	e := caseEmbed(cs)
	if cs.ID == 0 {
		e.Title = capFirst(cs.Action)
	}
	b.logTo(guild, "moderation", e)
}

func (b *Bot) automodLog(m *discordgo.Message, why, what string) {
	e := Embed(colWarn, "Automod: "+what, fmt.Sprintf("%s in <#%s>\n**Why:** %s", userTag(m.Author), m.ChannelID, why))
	if m.Content != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Message", Value: trunc(m.Content, 1000)})
	}
	b.logTo(m.GuildID, "moderation", e)
}

// editConfig changes the server's settings and logs who changed what.
func (b *Bot) editConfig(c *Ctx, what string, fn func(*GuildConfig) error) (GuildConfig, error) {
	g, err := b.cfg.edit(c.Guild, fn)
	if err != nil {
		return g, err
	}
	b.botLog(c.Guild, colBlue, "Settings changed", fmt.Sprintf("%s by %s", what, userTag(c.User)))
	return g, nil
}

func (b *Bot) isAdminCtx(c *Ctx) bool { return b.level(c.Guild, c.Channel, c.Member) == PermAdmin }

// Event handlers ---------------------------------------------------------------------------------

func authorField(id, tag string) *discordgo.MessageEmbedField {
	return &discordgo.MessageEmbedField{Name: "Author", Value: fmt.Sprintf("<@%s> %s\n`%s`", id, tag, id), Inline: true}
}

func (b *Bot) wireLogs() {
	b.on(func(s *discordgo.Session, e *discordgo.MessageDelete) {
		b.safe("a delete log", e.GuildID, func() {
			cm := b.msgs.get(e.ID)
			if e.GuildID == "" || (cm != nil && cm.Bot) {
				return
			}
			if cm != nil && b.excluded(e.GuildID, e.ChannelID, cm.Author) {
				return
			}
			em := Embed(colBad, "Message deleted", fmt.Sprintf("In <#%s>", e.ChannelID))
			if cm == nil {
				em.Description += "\nThe message was sent before the bot last started, so its content isn't known."
			} else {
				em.Fields = append(em.Fields, authorField(cm.Author, cm.AuthorTag),
					&discordgo.MessageEmbedField{Name: "Sent", Value: ts(cm.At, "f"), Inline: true})
				if why := b.msgs.botDeleted(e.ID); why != "" {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Deleted by", Value: "Lune: " + trunc(why, 200), Inline: true})
				}
				if cm.Content != "" {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Content", Value: trunc(cm.Content, 1024)})
				}
				if len(cm.Attachments) > 0 {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Attachments", Value: trunc(strings.Join(cm.Attachments, "\n"), 1024)})
				}
				if cm.Embeds > 0 {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Embeds", Value: fmt.Sprint(cm.Embeds), Inline: true})
				}
			}
			em.Footer = &discordgo.MessageEmbedFooter{Text: "Message ID " + e.ID}
			b.logTo(e.GuildID, "messages", em)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.MessageUpdate) {
		b.safe("an edit log", e.GuildID, func() {
			if e.GuildID == "" || e.Author == nil || e.Author.Bot {
				return
			}
			before := b.msgs.get(e.ID)
			b.msgs.put(e.Message)
			if before == nil || before.Content == e.Content || b.excluded(e.GuildID, e.ChannelID, e.Author.ID) {
				return // unknown before, or only an embed preview loading
			}
			em := Embed(colWarn, "Message edited", fmt.Sprintf("In <#%s> · [Jump to message](%s)", e.ChannelID, msgLink(e.GuildID, e.ChannelID, e.ID)))
			em.Fields = []*discordgo.MessageEmbedField{authorField(e.Author.ID, e.Author.Username),
				{Name: "Before", Value: trunc(orStr(before.Content, "*(empty)*"), 1024)},
				{Name: "After", Value: trunc(orStr(e.Content, "*(empty)*"), 1024)}}
			em.Footer = &discordgo.MessageEmbedFooter{Text: "Message ID " + e.ID}
			b.logTo(e.GuildID, "messages", em)
			// an edit can sneak in something automod would have caught
			m := e.Message
			if mem, err := s.State.Member(e.GuildID, e.Author.ID); err == nil {
				m.Member = mem
			}
			g := b.cfg.get(e.GuildID)
			if !ignored(g.Ignored, m.ChannelID, b.parentOf(m.ChannelID), m.Member, m.Author.ID) && !b.automod(m, g) {
				b.regexRules(m, g)
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.MessageDeleteBulk) {
		b.safe("a bulk delete log", e.GuildID, func() {
			if e.GuildID == "" {
				return
			}
			var buf bytes.Buffer
			known := 0
			for _, id := range e.Messages {
				if cm := b.msgs.get(id); cm != nil {
					known++
					fmt.Fprintf(&buf, "[%s] %s (%s): %s\n", cm.At.UTC().Format("2006-01-02 15:04"), cm.AuthorTag, cm.Author, cm.Content)
					for _, a := range cm.Attachments {
						fmt.Fprintf(&buf, "    attachment %s\n", a)
					}
				}
			}
			em := Embed(colBad, "Messages bulk deleted", fmt.Sprintf("%d messages in <#%s>. %d of them are in the attached file (the rest were sent before the bot last started).", len(e.Messages), e.ChannelID, known))
			var files []*discordgo.File
			if known > 0 {
				files = append(files, &discordgo.File{Name: "deleted-messages.txt", ContentType: "text/plain", Reader: &buf})
			}
			b.logTo(e.GuildID, "messages", em, files...)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberAdd) {
		snaps.putMember(e.GuildID, e.Member)
		b.safe("a join log", e.GuildID, func() {
			b.stat(e.GuildID, "joins", 1)
			created, _ := discordgo.SnowflakeTimestamp(e.User.ID)
			age := time.Since(created)
			em := Embed(colGood, "Member joined", fmt.Sprintf("%s %s", e.User.Mention(), e.User.Username))
			em.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: e.User.AvatarURL("128")}
			em.Fields = []*discordgo.MessageEmbedField{
				{Name: "Account created", Value: ts(created, "f") + " (" + ts(created, "R") + ")", Inline: true},
				{Name: "User ID", Value: "`" + e.User.ID + "`", Inline: true},
			}
			if age < 7*24*time.Hour {
				em.Color = colWarn
				em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "New account", Value: "Made " + durText(age) + " ago"})
			}
			if g, err := s.State.Guild(e.GuildID); err == nil {
				em.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Member #%d", g.MemberCount)}
			}
			b.logTo(e.GuildID, "members", em)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberRemove) {
		b.safe("a leave log", e.GuildID, func() {
			b.stat(e.GuildID, "leaves", 1)
			em := Embed(colBad, "Member left", fmt.Sprintf("%s %s", e.User.Mention(), e.User.Username))
			em.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: e.User.AvatarURL("128")}
			em.Fields = []*discordgo.MessageEmbedField{{Name: "User ID", Value: "`" + e.User.ID + "`", Inline: true}}
			if old, ok := snaps.member(e.GuildID, e.User.ID); ok {
				if !old.Joined.IsZero() {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Joined", Value: ts(old.Joined, "R"), Inline: true})
				}
				if len(old.Roles) > 0 {
					em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Roles", Value: trunc(roleList(old.Roles), 1024)})
				}
			}
			// kicked from outside the bot? (the bot's own kicks are already in the mod log)
			if entry := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberKick, e.User.ID); entry != nil && entry.UserID != s.State.User.ID {
				em.Title = "Member kicked"
				em.Fields = append(em.Fields, &discordgo.MessageEmbedField{Name: "Kicked by", Value: "<@" + entry.UserID + ">", Inline: true},
					&discordgo.MessageEmbedField{Name: "Reason", Value: orStr(entry.Reason, "No reason given")})
				b.logTo(e.GuildID, "moderation", Embed(colBad, "Kick (outside the bot)", fmt.Sprintf("%s kicked by <@%s>\n**Reason:** %s", userTag(e.User), entry.UserID, orStr(entry.Reason, "No reason given"))))
			}
			b.logTo(e.GuildID, "members", em)
			b.leaveMessage(e.GuildID, e.User)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberUpdate) {
		b.safe("a member update log", e.GuildID, func() { b.memberUpdate(e) })
		snaps.putMember(e.GuildID, e.Member)
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildBanAdd) {
		b.safe("a ban log", e.GuildID, func() {
			entry := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberBanAdd, e.User.ID)
			if entry != nil && entry.UserID == s.State.User.ID {
				return // the bot's own ban: already logged as a case
			}
			by, why := "unknown", "No reason given"
			if entry != nil {
				by, why = "<@"+entry.UserID+">", orStr(entry.Reason, why)
			}
			b.logTo(e.GuildID, "moderation", Embed(colBad, "Ban (outside the bot)", fmt.Sprintf("%s banned by %s\n**Reason:** %s", userTag(e.User), by, why)))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildBanRemove) {
		b.safe("an unban log", e.GuildID, func() {
			entry := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberBanRemove, e.User.ID)
			if entry != nil && entry.UserID == s.State.User.ID {
				return
			}
			by := "unknown"
			if entry != nil {
				by = "<@" + entry.UserID + ">"
			}
			b.logTo(e.GuildID, "moderation", Embed(colGood, "Unban (outside the bot)", fmt.Sprintf("%s unbanned by %s", userTag(e.User), by)))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.ChannelCreate) {
		b.safe("a channel log", e.GuildID, func() {
			if e.GuildID == "" {
				return
			}
			if e.IsThread() {
				go b.helpThreadCreated(e.Channel)
				return
			}
			b.logTo(e.GuildID, "server", Embed(colGood, "Channel created", fmt.Sprintf("<#%s> `%s` (%s)%s", e.ID, e.Name, chanType(e.Type), b.byWhom(e.GuildID, discordgo.AuditLogActionChannelCreate, e.ID))))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.ThreadCreate) {
		b.safe("a new thread", e.GuildID, func() {
			if e.NewlyCreated {
				go b.helpThreadCreated(e.Channel)
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.ChannelDelete) {
		b.safe("a channel log", e.GuildID, func() {
			if e.GuildID == "" || e.IsThread() {
				return
			}
			b.logTo(e.GuildID, "server", Embed(colBad, "Channel deleted", fmt.Sprintf("`#%s` (%s) · ID `%s`%s", e.Name, chanType(e.Type), e.ID, b.byWhom(e.GuildID, discordgo.AuditLogActionChannelDelete, e.ID))))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.ChannelUpdate) {
		b.safe("a channel log", e.GuildID, func() {
			if e.GuildID == "" || e.IsThread() || e.BeforeUpdate == nil {
				return
			}
			changes := channelDiff(e.BeforeUpdate, e.Channel)
			if len(changes) == 0 {
				return
			}
			em := Embed(colWarn, "Channel updated", fmt.Sprintf("<#%s>%s", e.ID, b.byWhom(e.GuildID, discordgo.AuditLogActionChannelUpdate, e.ID)))
			em.Fields = changes
			b.logTo(e.GuildID, "server", em)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildCreate) {
		for _, r := range e.Roles {
			snaps.putRole(e.ID, r)
		}
		for _, m := range e.Members {
			snaps.putMember(e.ID, m)
		}
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMembersChunk) {
		for _, m := range e.Members {
			snaps.putMember(e.GuildID, m)
		}
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleCreate) {
		snaps.putRole(e.GuildID, e.Role)
		b.safe("a role log", e.GuildID, func() {
			b.logTo(e.GuildID, "server", Embed(colGood, "Role created", fmt.Sprintf("<@&%s> `%s`%s", e.Role.ID, e.Role.Name, b.byWhom(e.GuildID, discordgo.AuditLogActionRoleCreate, e.Role.ID))))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleDelete) {
		b.safe("a role log", e.GuildID, func() {
			name := e.RoleID
			if old, ok := snaps.role(e.GuildID, e.RoleID); ok {
				name = old.Name
			}
			b.logTo(e.GuildID, "server", Embed(colBad, "Role deleted", fmt.Sprintf("`%s` · ID `%s`%s", name, e.RoleID, b.byWhom(e.GuildID, discordgo.AuditLogActionRoleDelete, e.RoleID))))
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleUpdate) {
		b.safe("a role log", e.GuildID, func() {
			old, ok := snaps.role(e.GuildID, e.Role.ID)
			snaps.putRole(e.GuildID, e.Role)
			if !ok {
				return
			}
			changes := roleDiff(&old, e.Role)
			if len(changes) == 0 {
				return
			}
			em := Embed(colWarn, "Role updated", fmt.Sprintf("<@&%s>%s", e.Role.ID, b.byWhom(e.GuildID, discordgo.AuditLogActionRoleUpdate, e.Role.ID)))
			em.Fields = changes
			b.logTo(e.GuildID, "server", em)
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.WebhooksUpdate) {
		b.safe("a webhook log", e.GuildID, func() {
			for _, a := range []discordgo.AuditLogAction{discordgo.AuditLogActionWebhookCreate, discordgo.AuditLogActionWebhookDelete, discordgo.AuditLogActionWebhookUpdate} {
				if entry := b.recentAudit(e.GuildID, a, ""); entry != nil {
					what := map[discordgo.AuditLogAction]string{discordgo.AuditLogActionWebhookCreate: "created", discordgo.AuditLogActionWebhookDelete: "deleted", discordgo.AuditLogActionWebhookUpdate: "updated"}[a]
					b.logTo(e.GuildID, "server", Embed(colWarn, "Webhook "+what, fmt.Sprintf("In <#%s> by <@%s>", e.ChannelID, entry.UserID)))
					return
				}
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.VoiceStateUpdate) {
		b.safe("a voice log", e.GuildID, func() { b.voiceLog(e) })
	})
}

func (b *Bot) memberUpdate(e *discordgo.GuildMemberUpdate) {
	before, after := e.BeforeUpdate, e.Member
	if before == nil || after == nil || after.User == nil {
		return
	}
	u := after.User
	em := Embed(colBlue, "", fmt.Sprintf("%s %s", u.Mention(), u.Username))
	em.Footer = &discordgo.MessageEmbedFooter{Text: "User ID " + u.ID}
	post := func(title string, fields ...*discordgo.MessageEmbedField) {
		cp := *em
		cp.Title, cp.Fields = title, fields
		b.logTo(e.GuildID, "members", &cp)
	}
	if before.Nick != after.Nick {
		post("Nickname changed", &discordgo.MessageEmbedField{Name: "Before", Value: orStr(before.Nick, "*(none)*"), Inline: true},
			&discordgo.MessageEmbedField{Name: "After", Value: orStr(after.Nick, "*(none)*"), Inline: true})
	}
	if before.User != nil && before.User.Username != u.Username {
		post("Username changed", &discordgo.MessageEmbedField{Name: "Before", Value: before.User.Username, Inline: true},
			&discordgo.MessageEmbedField{Name: "After", Value: u.Username, Inline: true})
	}
	if before.User != nil && before.User.Avatar != u.Avatar {
		cp := *em
		cp.Title = "Avatar changed"
		cp.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
		b.logTo(e.GuildID, "members", &cp)
	}
	if before.Avatar != after.Avatar {
		cp := *em
		cp.Title = "Server avatar changed"
		if after.Avatar != "" {
			cp.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: after.AvatarURL("256")}
		}
		b.logTo(e.GuildID, "members", &cp)
	}
	if before.User != nil && before.User.Banner != u.Banner {
		post("Banner changed")
	}
	var added, removed []string
	for _, r := range after.Roles {
		if !contains(before.Roles, r) {
			added = append(added, "<@&"+r+">")
		}
	}
	for _, r := range before.Roles {
		if !contains(after.Roles, r) {
			removed = append(removed, "<@&"+r+">")
		}
	}
	if len(added)+len(removed) > 0 {
		var fs []*discordgo.MessageEmbedField
		if len(added) > 0 {
			fs = append(fs, &discordgo.MessageEmbedField{Name: "Added", Value: strings.Join(added, " ")})
		}
		if len(removed) > 0 {
			fs = append(fs, &discordgo.MessageEmbedField{Name: "Removed", Value: strings.Join(removed, " ")})
		}
		if entry := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberRoleUpdate, u.ID); entry != nil {
			fs = append(fs, &discordgo.MessageEmbedField{Name: "By", Value: "<@" + entry.UserID + ">", Inline: true})
		}
		post("Roles changed", fs...)
	}
	// timeouts given outside the bot
	wasOut := before.CommunicationDisabledUntil != nil && before.CommunicationDisabledUntil.After(time.Now())
	isOut := after.CommunicationDisabledUntil != nil && after.CommunicationDisabledUntil.After(time.Now())
	if wasOut != isOut {
		entry := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberUpdate, u.ID)
		if entry == nil || entry.UserID != b.S.State.User.ID {
			by := "unknown"
			if entry != nil {
				by = "<@" + entry.UserID + ">"
			}
			if isOut {
				b.logTo(e.GuildID, "moderation", Embed(colWarn, "Timeout (outside the bot)", fmt.Sprintf("%s timed out until %s by %s", userTag(u), ts(*after.CommunicationDisabledUntil, "f"), by)))
			} else {
				b.logTo(e.GuildID, "moderation", Embed(colGood, "Timeout removed (outside the bot)", fmt.Sprintf("%s by %s", userTag(u), by)))
			}
		}
	}
}

func (b *Bot) voiceLog(e *discordgo.VoiceStateUpdate) {
	before := e.BeforeUpdate
	if e.GuildID == "" || e.Member == nil || e.Member.User == nil || e.Member.User.Bot {
		return
	}
	u := e.Member.User
	if b.excluded(e.GuildID, e.ChannelID, u.ID) {
		return
	}
	who := fmt.Sprintf("%s %s", u.Mention(), u.Username)
	var em *discordgo.MessageEmbed
	switch {
	case (before == nil || before.ChannelID == "") && e.ChannelID != "":
		em = Embed(colGood, "Joined voice", who+" joined <#"+e.ChannelID+">")
	case before != nil && before.ChannelID != "" && e.ChannelID == "":
		em = Embed(colBad, "Left voice", who+" left <#"+before.ChannelID+">")
	case before != nil && before.ChannelID != e.ChannelID:
		em = Embed(colBlue, "Moved voice channels", who+": <#"+before.ChannelID+"> → <#"+e.ChannelID+">")
	case before != nil:
		var ch []string
		if before.Mute != e.Mute {
			ch = append(ch, map[bool]string{true: "server muted", false: "server unmuted"}[e.Mute])
		}
		if before.Deaf != e.Deaf {
			ch = append(ch, map[bool]string{true: "server deafened", false: "server undeafened"}[e.Deaf])
		}
		if before.SelfMute != e.SelfMute {
			ch = append(ch, map[bool]string{true: "muted", false: "unmuted"}[e.SelfMute])
		}
		if before.SelfDeaf != e.SelfDeaf {
			ch = append(ch, map[bool]string{true: "deafened", false: "undeafened"}[e.SelfDeaf])
		}
		if len(ch) == 0 {
			return
		}
		em = Embed(colDark, "Voice state", who+" "+strings.Join(ch, ", ")+" in <#"+e.ChannelID+">")
	default:
		return
	}
	em.Footer = &discordgo.MessageEmbedFooter{Text: "User ID " + u.ID}
	b.logTo(e.GuildID, "voice", em)
}

// recentAudit finds an audit log entry of this kind for target from the last 15 seconds.
func (b *Bot) recentAudit(guild string, action discordgo.AuditLogAction, target string) *discordgo.AuditLogEntry {
	al, err := b.S.GuildAuditLog(guild, "", "", int(action), 5)
	if err != nil || al == nil {
		return nil
	}
	for _, e := range al.AuditLogEntries {
		if target != "" && e.TargetID != target {
			continue
		}
		if t, err := discordgo.SnowflakeTimestamp(e.ID); err == nil && time.Since(t) < 15*time.Second {
			return e
		}
	}
	return nil
}

func (b *Bot) byWhom(guild string, action discordgo.AuditLogAction, target string) string {
	if e := b.recentAudit(guild, action, target); e != nil {
		return "\nBy <@" + e.UserID + ">"
	}
	return ""
}

func roleList(ids []string) string {
	var out []string
	for _, r := range ids {
		out = append(out, "<@&"+r+">")
	}
	return strings.Join(out, " ")
}

func chanType(t discordgo.ChannelType) string {
	switch t {
	case discordgo.ChannelTypeGuildText:
		return "text"
	case discordgo.ChannelTypeGuildVoice:
		return "voice"
	case discordgo.ChannelTypeGuildCategory:
		return "category"
	case discordgo.ChannelTypeGuildNews:
		return "announcement"
	case discordgo.ChannelTypeGuildStageVoice:
		return "stage"
	case discordgo.ChannelTypeGuildForum:
		return "forum"
	case discordgo.ChannelTypeGuildMedia:
		return "media"
	}
	return "channel"
}

// permNames lists Discord's permissions for readable diffs.
var permNames = []struct {
	bit  int64
	name string
}{
	{discordgo.PermissionAdministrator, "Administrator"}, {discordgo.PermissionManageGuild, "Manage Server"}, {discordgo.PermissionManageRoles, "Manage Roles"},
	{discordgo.PermissionManageChannels, "Manage Channels"}, {discordgo.PermissionKickMembers, "Kick Members"}, {discordgo.PermissionBanMembers, "Ban Members"},
	{discordgo.PermissionModerateMembers, "Timeout Members"}, {discordgo.PermissionManageMessages, "Manage Messages"}, {discordgo.PermissionManageWebhooks, "Manage Webhooks"},
	{discordgo.PermissionManageEmojis, "Manage Expressions"}, {discordgo.PermissionManageThreads, "Manage Threads"}, {discordgo.PermissionViewAuditLogs, "View Audit Log"},
	{discordgo.PermissionMentionEveryone, "Mention @everyone"}, {discordgo.PermissionViewChannel, "View Channels"}, {discordgo.PermissionSendMessages, "Send Messages"},
	{discordgo.PermissionSendMessagesInThreads, "Send in Threads"}, {discordgo.PermissionCreatePublicThreads, "Create Public Threads"}, {discordgo.PermissionEmbedLinks, "Embed Links"},
	{discordgo.PermissionAttachFiles, "Attach Files"}, {discordgo.PermissionAddReactions, "Add Reactions"}, {discordgo.PermissionUseExternalEmojis, "External Emoji"},
	{discordgo.PermissionReadMessageHistory, "Read History"}, {discordgo.PermissionVoiceConnect, "Connect"}, {discordgo.PermissionVoiceSpeak, "Speak"},
	{discordgo.PermissionVoiceMuteMembers, "Mute Members"}, {discordgo.PermissionVoiceDeafenMembers, "Deafen Members"}, {discordgo.PermissionVoiceMoveMembers, "Move Members"},
	{discordgo.PermissionManageNicknames, "Manage Nicknames"}, {discordgo.PermissionChangeNickname, "Change Nickname"}, {discordgo.PermissionCreateInstantInvite, "Create Invite"},
	{discordgo.PermissionUseSlashCommands, "Use App Commands"},
}

func permDiff(before, after int64) (added, removed []string) {
	for _, p := range permNames {
		switch {
		case before&p.bit == 0 && after&p.bit != 0:
			added = append(added, p.name)
		case before&p.bit != 0 && after&p.bit == 0:
			removed = append(removed, p.name)
		}
	}
	return
}

func roleDiff(a, b *discordgo.Role) []*discordgo.MessageEmbedField {
	var fs []*discordgo.MessageEmbedField
	if a.Name != b.Name {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Name", Value: a.Name + " → " + b.Name})
	}
	if a.Color != b.Color {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Colour", Value: fmt.Sprintf("#%06X → #%06X", a.Color, b.Color), Inline: true})
	}
	if a.Hoist != b.Hoist {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Shown separately", Value: fmt.Sprintf("%v → %v", a.Hoist, b.Hoist), Inline: true})
	}
	if a.Mentionable != b.Mentionable {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Mentionable", Value: fmt.Sprintf("%v → %v", a.Mentionable, b.Mentionable), Inline: true})
	}
	if add, rem := permDiff(a.Permissions, b.Permissions); len(add)+len(rem) > 0 {
		if len(add) > 0 {
			fs = append(fs, &discordgo.MessageEmbedField{Name: "Permissions added", Value: strings.Join(add, ", ")})
		}
		if len(rem) > 0 {
			fs = append(fs, &discordgo.MessageEmbedField{Name: "Permissions removed", Value: strings.Join(rem, ", ")})
		}
	}
	return fs
}

func channelDiff(a, b *discordgo.Channel) []*discordgo.MessageEmbedField {
	var fs []*discordgo.MessageEmbedField
	if a.Name != b.Name {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Name", Value: "`" + a.Name + "` → `" + b.Name + "`"})
	}
	if a.Topic != b.Topic {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Topic", Value: trunc(orStr(a.Topic, "*(none)*")+" → "+orStr(b.Topic, "*(none)*"), 1024)})
	}
	if a.NSFW != b.NSFW {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Age-restricted", Value: fmt.Sprintf("%v → %v", a.NSFW, b.NSFW), Inline: true})
	}
	if a.RateLimitPerUser != b.RateLimitPerUser {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Slowmode", Value: fmt.Sprintf("%ds → %ds", a.RateLimitPerUser, b.RateLimitPerUser), Inline: true})
	}
	if a.ParentID != b.ParentID {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Category", Value: chanOr(a.ParentID) + " → " + chanOr(b.ParentID), Inline: true})
	}
	// permission overwrites
	old := map[string]*discordgo.PermissionOverwrite{}
	for _, o := range a.PermissionOverwrites {
		old[o.ID] = o
	}
	seen := map[string]bool{}
	var lines []string
	target := func(o *discordgo.PermissionOverwrite) string {
		if o.Type == discordgo.PermissionOverwriteTypeMember {
			return "<@" + o.ID + ">"
		}
		if o.ID == b.GuildID {
			return "@everyone"
		}
		return "<@&" + o.ID + ">"
	}
	for _, o := range b.PermissionOverwrites {
		seen[o.ID] = true
		was := old[o.ID]
		if was == nil {
			lines = append(lines, "Added overwrite for "+target(o))
			continue
		}
		aAdd, aRem := permDiff(was.Allow, o.Allow)
		dAdd, dRem := permDiff(was.Deny, o.Deny)
		var parts []string
		if len(aAdd) > 0 {
			parts = append(parts, "allowed "+strings.Join(aAdd, ", "))
		}
		if len(dAdd) > 0 {
			parts = append(parts, "denied "+strings.Join(dAdd, ", "))
		}
		if len(aRem)+len(dRem) > 0 {
			reset := append(aRem, dRem...)
			sort.Strings(reset)
			parts = append(parts, "reset "+strings.Join(reset, ", "))
		}
		if len(parts) > 0 {
			lines = append(lines, target(o)+": "+strings.Join(parts, "; "))
		}
	}
	for id, o := range old {
		if !seen[id] {
			lines = append(lines, "Removed overwrite for "+target(o))
		}
	}
	if len(lines) > 0 {
		fs = append(fs, &discordgo.MessageEmbedField{Name: "Permissions", Value: trunc(strings.Join(lines, "\n"), 1024)})
	}
	return fs
}

// Server setting changes ------------------------------------------------------------------------

type guildSnap struct {
	Name, Icon, Banner, Description, AFK, System, Rules string
	Verification                                        discordgo.VerificationLevel
	Content                                             discordgo.ExplicitContentFilterLevel
	Notifications                                       discordgo.MessageNotifications
}

var (
	guildSnapMu sync.Mutex
	guildSnaps  = map[string]guildSnap{}
)

func snapGuild(g *discordgo.Guild) guildSnap {
	return guildSnap{Name: g.Name, Icon: g.Icon, Banner: g.Banner, Description: g.Description, AFK: g.AfkChannelID, System: g.SystemChannelID,
		Rules: g.RulesChannelID, Verification: g.VerificationLevel, Content: g.ExplicitContentFilter, Notifications: g.DefaultMessageNotifications}
}

func (b *Bot) wireGuildLog() {
	b.on(func(s *discordgo.Session, e *discordgo.GuildCreate) {
		guildSnapMu.Lock()
		guildSnaps[e.ID] = snapGuild(e.Guild)
		guildSnapMu.Unlock()
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildUpdate) {
		guildSnapMu.Lock()
		old, ok := guildSnaps[e.ID]
		now := snapGuild(e.Guild)
		guildSnaps[e.ID] = now
		guildSnapMu.Unlock()
		if !ok || old == now {
			return
		}
		go b.safe("a server settings log", e.ID, func() {
			var fs []*discordgo.MessageEmbedField
			add := func(name, a, c string) {
				if a != c {
					fs = append(fs, &discordgo.MessageEmbedField{Name: name, Value: trunc(orStr(a, "none")+" → "+orStr(c, "none"), 1024)})
				}
			}
			ch := func(id string) string {
				if id == "" {
					return ""
				}
				return "<#" + id + ">"
			}
			add("Name", old.Name, now.Name)
			add("Description", old.Description, now.Description)
			if old.Icon != now.Icon {
				fs = append(fs, &discordgo.MessageEmbedField{Name: "Icon", Value: "changed"})
			}
			if old.Banner != now.Banner {
				fs = append(fs, &discordgo.MessageEmbedField{Name: "Banner", Value: "changed"})
			}
			add("Verification level", fmt.Sprint(old.Verification), fmt.Sprint(now.Verification))
			add("Explicit content filter", fmt.Sprint(old.Content), fmt.Sprint(now.Content))
			add("Default notifications", fmt.Sprint(old.Notifications), fmt.Sprint(now.Notifications))
			add("AFK channel", ch(old.AFK), ch(now.AFK))
			add("System channel", ch(old.System), ch(now.System))
			add("Rules channel", ch(old.Rules), ch(now.Rules))
			if len(fs) == 0 {
				return
			}
			em := Embed(colLune, "Server settings changed", strings.TrimPrefix(b.byWhom(e.ID, discordgo.AuditLogActionGuildUpdate, ""), "\n"))
			em.Fields = fs
			b.logTo(e.ID, "server", em)
		})
	})
}
