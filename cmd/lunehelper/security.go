package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Server security (anti-nuke): watches for destructive actions by anyone who isn't trusted
// (mass channel/role deletion, mass bans/kicks, dangerous permissions handed out, webhooks made,
// bots added) and stops them. The owner, the bot itself and trusted admins are never touched.
// Off until an admin turns it on with /security.

type SecLimit struct {
	Count   int `json:"count"`
	WindowS int `json:"window_s"`
}

type SecurityConfig struct {
	Enabled      bool                `json:"enabled"`
	Trusted      []string            `json:"trusted"`       // users who are never stopped
	TrustedRoles []string            `json:"trusted_roles"` // roles whose members are never stopped
	Punish       string              `json:"punish"`        // strip | kick | ban | none (log only)
	Limits       map[string]SecLimit `json:"limits"`        // action -> how many in how long before it counts as an attack
	BlockBots    bool                `json:"block_bots"`    // kick bots added by someone untrusted
	RevertPerms  bool                `json:"revert_perms"`  // undo dangerous permissions given to roles by someone untrusted
	RevertRoles  bool                `json:"revert_roles"`  // take back dangerous roles given to members by someone untrusted
	Webhooks     bool                `json:"webhooks"`      // delete webhooks made by someone untrusted
}

// security actions and their defaults
var secActions = []struct {
	Key, Name string
	Def       SecLimit
}{
	{"channel_delete", "Channels deleted", SecLimit{3, 60}},
	{"channel_create", "Channels created", SecLimit{6, 60}},
	{"role_delete", "Roles deleted", SecLimit{3, 60}},
	{"ban", "Members banned", SecLimit{5, 60}},
	{"kick", "Members kicked", SecLimit{5, 60}},
	{"webhook", "Webhooks created", SecLimit{3, 60}},
}

func DefaultSecurity() SecurityConfig {
	s := SecurityConfig{Punish: "strip", BlockBots: true, RevertPerms: true, RevertRoles: true, Webhooks: false, Limits: map[string]SecLimit{}}
	for _, a := range secActions {
		s.Limits[a.Key] = a.Def
	}
	return s
}

func (s *SecurityConfig) fill() {
	if s.Punish == "" {
		*s = func(old SecurityConfig) SecurityConfig {
			d := DefaultSecurity()
			d.Enabled, d.Trusted, d.TrustedRoles = old.Enabled, old.Trusted, old.TrustedRoles
			return d
		}(*s)
	}
	if s.Limits == nil {
		s.Limits = map[string]SecLimit{}
	}
	for _, a := range secActions {
		if l, ok := s.Limits[a.Key]; !ok || l.Count < 1 {
			s.Limits[a.Key] = a.Def
		}
	}
}

// secTracker counts each person's recent actions.
type secTracker struct {
	mu     sync.Mutex
	events map[string][]time.Time // guild/user/action -> times
	acted  map[string]time.Time   // guild/user -> when we last punished them (once is enough)
	perms  map[string]int64       // guild/role -> permissions we last saw
}

var sec = &secTracker{events: map[string][]time.Time{}, acted: map[string]time.Time{}, perms: map[string]int64{}}

func (t *secTracker) hit(guild, user, action string, l SecLimit, now time.Time) (int, bool) {
	k := guild + "/" + user + "/" + action
	t.mu.Lock()
	defer t.mu.Unlock()
	keep := t.events[k][:0]
	for _, at := range t.events[k] {
		if now.Sub(at) < time.Duration(l.WindowS)*time.Second {
			keep = append(keep, at)
		}
	}
	keep = append(keep, now)
	t.events[k] = keep
	return len(keep), len(keep) > l.Count
}

func (t *secTracker) setPerms(guild, role string, p int64) {
	t.mu.Lock()
	t.perms[guild+"/"+role] = p
	t.mu.Unlock()
}

func (t *secTracker) oldPerms(guild, role string) (int64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.perms[guild+"/"+role]
	return p, ok
}

// trusted: the owner, this bot, and anyone the server trusts.
func (b *Bot) trusted(guild, user string) bool {
	if user == "" || user == b.S.State.User.ID {
		return true
	}
	g, err := b.S.State.Guild(guild)
	if err == nil && g.OwnerID == user {
		return true
	}
	cfg := b.cfg.get(guild).Security
	if contains(cfg.Trusted, user) {
		return true
	}
	if m, err := b.S.State.Member(guild, user); err == nil {
		for _, r := range m.Roles {
			if contains(cfg.TrustedRoles, r) {
				return true
			}
		}
	}
	return false
}

// secEvent records one action by user; past the limit, the user is stopped.
func (b *Bot) secEvent(guild, user, action, detail string) {
	cfg := b.cfg.get(guild).Security
	if !cfg.Enabled || b.trusted(guild, user) {
		return
	}
	l := cfg.Limits[action]
	n, over := sec.hit(guild, user, action, l, time.Now())
	if !over {
		return
	}
	sec.mu.Lock()
	recent := time.Since(sec.acted[guild+"/"+user]) < 2*time.Minute
	if !recent {
		sec.acted[guild+"/"+user] = time.Now()
	}
	sec.mu.Unlock()
	if recent {
		return
	}
	did := b.secPunish(guild, user, cfg.Punish)
	name := action
	for _, a := range secActions {
		if a.Key == action {
			name = a.Name
		}
	}
	text := fmt.Sprintf("<@%s> (`%s`): **%s**, %d in %ds (limit %d). %s\n%s", user, user, name, n, l.WindowS, l.Count, did, detail)
	b.securityAlert(guild, "Possible nuke stopped", text)
}

// secPunish stops someone: strips their roles (the ones the bot can), kicks or bans them.
func (b *Bot) secPunish(guild, user, how string) string {
	reason := discordgo.WithAuditLogReason("Lune Helper security: too many destructive actions")
	switch how {
	case "ban":
		if err := b.S.GuildBanCreateWithReason(guild, user, "Lune Helper security: too many destructive actions", 0); err != nil {
			return "Couldn't ban them: " + friendlyErr(err).Error()
		}
		return "Banned them."
	case "kick":
		if err := b.S.GuildMemberDeleteWithReason(guild, user, "Lune Helper security: too many destructive actions"); err != nil {
			return "Couldn't kick them: " + friendlyErr(err).Error()
		}
		return "Kicked them."
	case "none":
		return "Logged only (punishment is off)."
	}
	m, err := b.S.State.Member(guild, user)
	if err != nil {
		if m, err = b.S.GuildMember(guild, user); err != nil {
			return "Couldn't find them to remove their roles."
		}
	}
	removed, failed := 0, 0
	for _, r := range m.Roles {
		if err := b.S.GuildMemberRoleRemove(guild, user, r, reason); err != nil {
			failed++
		} else {
			removed++
		}
	}
	// a bot that's nuking: take away what lets it act
	if m.User != nil && m.User.Bot && failed > 0 {
		if err := b.S.GuildMemberDeleteWithReason(guild, user, "Lune Helper security: bot nuking the server"); err == nil {
			return fmt.Sprintf("Removed %d role(s) and kicked the bot.", removed)
		}
	}
	if failed > 0 {
		return fmt.Sprintf("Removed %d role(s); %d are above my role (move my role up so I can stop this next time).", removed, failed)
	}
	return fmt.Sprintf("Removed all %d of their roles.", removed)
}

func (b *Bot) securityAlert(guild, title, text string) {
	g := b.cfg.get(guild)
	e := Embed(colLune, "Security: "+title, trunc(text, 4000))
	e.Timestamp = time.Now().Format(time.RFC3339)
	b.logTo(guild, "security", e)
	if g.StaffChannel != "" && g.StaffChannel != g.Logs.Security {
		_, _ = b.S.ChannelMessageSendComplex(g.StaffChannel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}, AllowedMentions: &discordgo.MessageAllowedMentions{}})
	}
	b.stat(guild, "security", 1)
}

// wireSecurity hooks the events that can be part of a nuke.
func (b *Bot) wireSecurity() {
	b.on(func(s *discordgo.Session, e *discordgo.GuildCreate) {
		for _, r := range e.Roles {
			sec.setPerms(e.ID, r.ID, r.Permissions)
		}
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleCreate) {
		sec.setPerms(e.GuildID, e.Role.ID, e.Role.Permissions)
	})
	b.on(func(s *discordgo.Session, e *discordgo.ChannelDelete) {
		go b.safe("security", e.GuildID, func() {
			if a := b.recentAudit(e.GuildID, discordgo.AuditLogActionChannelDelete, e.ID); a != nil {
				b.secEvent(e.GuildID, a.UserID, "channel_delete", "Last: #"+e.Name)
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.ChannelCreate) {
		go b.safe("security", e.GuildID, func() {
			if a := b.recentAudit(e.GuildID, discordgo.AuditLogActionChannelCreate, e.ID); a != nil {
				b.secEvent(e.GuildID, a.UserID, "channel_create", "Last: #"+e.Name)
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleDelete) {
		go b.safe("security", e.GuildID, func() {
			if a := b.recentAudit(e.GuildID, discordgo.AuditLogActionRoleDelete, e.RoleID); a != nil {
				b.secEvent(e.GuildID, a.UserID, "role_delete", "")
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildBanAdd) {
		go b.safe("security", e.GuildID, func() {
			if a := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberBanAdd, e.User.ID); a != nil {
				b.secEvent(e.GuildID, a.UserID, "ban", "Last: "+userTag(e.User))
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberRemove) {
		go b.safe("security", e.GuildID, func() {
			if a := b.recentAudit(e.GuildID, discordgo.AuditLogActionMemberKick, e.User.ID); a != nil {
				b.secEvent(e.GuildID, a.UserID, "kick", "Last: "+userTag(e.User))
			}
		})
	})
	b.on(func(s *discordgo.Session, e *discordgo.WebhooksUpdate) {
		go b.safe("security", e.GuildID, func() { b.secWebhooks(e.GuildID, e.ChannelID) })
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildRoleUpdate) {
		old, known := sec.oldPerms(e.GuildID, e.Role.ID)
		sec.setPerms(e.GuildID, e.Role.ID, e.Role.Permissions)
		added := e.Role.Permissions &^ old & dangerousPerms
		if !known || added == 0 {
			return
		}
		go b.safe("security", e.GuildID, func() { b.secRolePerms(e.GuildID, e.Role, old, added) })
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberUpdate) {
		if e.BeforeUpdate == nil {
			return
		}
		var gained []string
		for _, r := range e.Roles {
			if !contains(e.BeforeUpdate.Roles, r) {
				gained = append(gained, r)
			}
		}
		if len(gained) == 0 {
			return
		}
		go b.safe("security", e.GuildID, func() { b.secRoleGrant(e.GuildID, e.User, gained) })
	})
	b.on(func(s *discordgo.Session, e *discordgo.GuildMemberAdd) {
		if e.User == nil || !e.User.Bot {
			return
		}
		go b.safe("security", e.GuildID, func() { b.secBotAdded(e.GuildID, e.User) })
	})
}

func (b *Bot) secWebhooks(guild, channel string) {
	cfg := b.cfg.get(guild).Security
	if !cfg.Enabled {
		return
	}
	a := b.recentAudit(guild, discordgo.AuditLogActionWebhookCreate, "")
	if a == nil || b.trusted(guild, a.UserID) {
		return
	}
	detail := "In <#" + channel + ">"
	if cfg.Webhooks {
		if hooks, err := b.S.ChannelWebhooks(channel); err == nil {
			for _, h := range hooks {
				if h.ID == a.TargetID {
					if b.S.WebhookDelete(h.ID) == nil {
						detail += ", deleted it"
					}
				}
			}
		}
		b.securityAlert(guild, "Webhook made by an untrusted member", fmt.Sprintf("<@%s> made a webhook. %s.", a.UserID, detail))
	}
	b.secEvent(guild, a.UserID, "webhook", detail)
}

func (b *Bot) secRolePerms(guild string, r *discordgo.Role, old, added int64) {
	cfg := b.cfg.get(guild).Security
	if !cfg.Enabled {
		return
	}
	a := b.recentAudit(guild, discordgo.AuditLogActionRoleUpdate, r.ID)
	if a == nil || b.trusted(guild, a.UserID) {
		return
	}
	names, _ := permDiff(0, added)
	text := fmt.Sprintf("<@%s> gave <@&%s> **%s**.", a.UserID, r.ID, strings.Join(names, ", "))
	if cfg.RevertPerms {
		p := old
		if _, err := b.S.GuildRoleEdit(guild, r.ID, &discordgo.RoleParams{Permissions: &p}, discordgo.WithAuditLogReason("Lune Helper security: dangerous permissions from an untrusted member")); err == nil {
			sec.setPerms(guild, r.ID, old)
			text += " Put the permissions back."
		} else {
			text += " Couldn't undo it: " + friendlyErr(err).Error()
		}
	}
	b.securityAlert(guild, "Dangerous permissions given", text)
}

func (b *Bot) secRoleGrant(guild string, u *discordgo.User, gained []string) {
	cfg := b.cfg.get(guild).Security
	if !cfg.Enabled {
		return
	}
	var dangerous []string
	for _, id := range gained {
		if r, err := b.S.State.Role(guild, id); err == nil && r.Permissions&dangerousPerms != 0 && !r.Managed {
			dangerous = append(dangerous, id)
		}
	}
	if len(dangerous) == 0 {
		return
	}
	a := b.recentAudit(guild, discordgo.AuditLogActionMemberRoleUpdate, u.ID)
	if a == nil || b.trusted(guild, a.UserID) {
		return
	}
	text := fmt.Sprintf("<@%s> gave %s %s (moderator/admin permissions).", a.UserID, u.Mention(), roleList(dangerous))
	if cfg.RevertRoles {
		for _, id := range dangerous {
			_ = b.S.GuildMemberRoleRemove(guild, u.ID, id, discordgo.WithAuditLogReason("Lune Helper security: dangerous role from an untrusted member"))
		}
		text += " Took the role(s) back."
	}
	b.securityAlert(guild, "Dangerous role given", text)
}

func (b *Bot) secBotAdded(guild string, bot *discordgo.User) {
	cfg := b.cfg.get(guild).Security
	if !cfg.Enabled {
		return
	}
	time.Sleep(time.Second) // the audit entry can land just after the join
	a := b.recentAudit(guild, discordgo.AuditLogActionBotAdd, bot.ID)
	by := "someone"
	if a != nil {
		if b.trusted(guild, a.UserID) {
			b.securityAlert(guild, "Bot added", fmt.Sprintf("%s was added by <@%s> (trusted).", userTag(bot), a.UserID))
			return
		}
		by = "<@" + a.UserID + ">"
	}
	text := fmt.Sprintf("%s was added by %s, who isn't trusted.", userTag(bot), by)
	if cfg.BlockBots {
		if err := b.S.GuildMemberDeleteWithReason(guild, bot.ID, "Lune Helper security: bot added by an untrusted member"); err == nil {
			text += " Kicked it."
		} else {
			text += " Couldn't kick it: " + friendlyErr(err).Error()
		}
	}
	b.securityAlert(guild, "Bot added", text)
}

// /security -----------------------------------------------------------------------------------

func (b *Bot) securityCommand() *Command {
	var actChoices []string
	for _, a := range secActions {
		actChoices = append(actChoices, a.Key+"="+a.Name)
	}
	return &Command{Name: "security", Desc: "Anti-nuke protection: limits, trusted admins and automatic actions", Category: "Setup", Perm: PermAdmin, Protected: true,
		Options: []*discordgo.ApplicationCommandOption{
			sub("status", "Show the security settings"),
			sub("toggle", "Turn protection on or off", optBool("enabled", "On", true)),
			sub("trust", "Trust (or stop trusting) a member or role: never stopped", optUser("user", "Member", false), optRole("role", "Role", false)),
			sub("punish", "What happens to someone who goes over a limit", optStr("action", "Then", true, "strip=Remove their roles", "kick=Kick", "ban=Ban", "none=Only log it")),
			sub("limit", "How many of an action in how long counts as an attack", optStr("action", "Which action", true, actChoices...),
				optInt("count", "How many are allowed", true, 1, 100), optInt("seconds", "In how many seconds", false, 5, 3600)),
			sub("options", "Automatic undo", optBool("block_bots", "Kick bots added by untrusted members", false),
				optBool("revert_perms", "Undo dangerous permissions given to roles", false), optBool("revert_roles", "Take back dangerous roles given to members", false),
				optBool("webhooks", "Delete webhooks made by untrusted members", false)),
		},
		Run: func(c *Ctx) error {
			g := c.Cfg()
			s := g.Security
			switch c.Sub {
			case "status", "":
				state := "**off**"
				if s.Enabled {
					state = "**on**"
				}
				var lim []string
				for _, a := range secActions {
					l := s.Limits[a.Key]
					lim = append(lim, fmt.Sprintf("%s: more than %d in %ds", a.Name, l.Count, l.WindowS))
				}
				var trusted []string
				for _, u := range s.Trusted {
					trusted = append(trusted, "<@"+u+">")
				}
				trusted = append(trusted, roleList(s.TrustedRoles))
				e := Embed(colLune, "Security", fmt.Sprintf("Protection is %s. Over a limit: **%s**.\nThe owner and this bot are always trusted.", state,
					map[string]string{"strip": "remove their roles", "kick": "kick", "ban": "ban", "none": "only log"}[s.Punish]))
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Limits", Value: strings.Join(lim, "\n")},
					{Name: "Automatic undo", Value: fmt.Sprintf("Kick bots added by untrusted: %s\nUndo dangerous role permissions: %s\nTake back dangerous roles: %s\nDelete untrusted webhooks: %s",
						onOff(s.BlockBots), onOff(s.RevertPerms), onOff(s.RevertRoles), onOff(s.Webhooks))},
					{Name: "Trusted", Value: orStr(strings.TrimSpace(strings.Join(trusted, " ")), "nobody besides the owner")},
					{Name: "Alerts go to", Value: chanOr(g.Logs.Security) + " (security log) and " + chanOr(g.StaffChannel) + " (staff)"},
				}
				return c.Reply(e, true)
			case "toggle":
				on := c.Bool("enabled", true)
				if _, err := b.editConfig(c, "Turned security "+onOff(on), func(g *GuildConfig) error { g.Security.Enabled = on; return nil }); err != nil {
					return err
				}
				msg := "Security is " + onOff(on) + "."
				if on && g.Logs.Security == "" && g.StaffChannel == "" {
					msg += " Set a security log channel in `/setup` so you see what it does."
				}
				return c.Ok(msg)
			case "trust":
				u, role := c.UserOpt("user"), c.RoleOpt("role")
				if u == nil && role == "" {
					return c.Fail("Pick a member or a role.")
				}
				_, err := b.editConfig(c, "Changed trusted security members", func(g *GuildConfig) error {
					if u != nil {
						g.Security.Trusted = toggle(g.Security.Trusted, u.ID)
					}
					if role != "" {
						g.Security.TrustedRoles = toggle(g.Security.TrustedRoles, role)
					}
					return nil
				})
				if err != nil {
					return err
				}
				return c.Ok("Updated the trusted list. See `/security status`.")
			case "punish":
				act := c.Str("action")
				if _, err := b.editConfig(c, "Security punishment set to "+act, func(g *GuildConfig) error { g.Security.Punish = act; return nil }); err != nil {
					return err
				}
				return c.Ok("Saved.")
			case "limit":
				key := c.Str("action")
				if _, ok := s.Limits[key]; !ok {
					return c.Fail("Pick an action.")
				}
				l := SecLimit{Count: c.Int("count", 3), WindowS: c.Int("seconds", s.Limits[key].WindowS)}
				if _, err := b.editConfig(c, "Changed a security limit", func(g *GuildConfig) error { g.Security.Limits[key] = l; return nil }); err != nil {
					return err
				}
				return c.Ok(fmt.Sprintf("More than %d in %ds now counts as an attack.", l.Count, l.WindowS))
			case "options":
				_, err := b.editConfig(c, "Changed security options", func(g *GuildConfig) error {
					if c.Has("block_bots") {
						g.Security.BlockBots = c.Bool("block_bots", true)
					}
					if c.Has("revert_perms") {
						g.Security.RevertPerms = c.Bool("revert_perms", true)
					}
					if c.Has("revert_roles") {
						g.Security.RevertRoles = c.Bool("revert_roles", true)
					}
					if c.Has("webhooks") {
						g.Security.Webhooks = c.Bool("webhooks", false)
					}
					return nil
				})
				if err != nil {
					return err
				}
				return c.Ok("Saved.")
			}
			return nil
		}}
}
