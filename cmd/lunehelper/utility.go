package main

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// User and server info commands.

func avatarLinks(base, hash string) string {
	if hash == "" {
		return ""
	}
	links := []string{}
	if strings.HasPrefix(hash, "a_") {
		links = append(links, fmt.Sprintf("[GIF](%s.gif?size=1024)", base))
	}
	for _, f := range []string{"png", "jpg", "webp"} {
		links = append(links, fmt.Sprintf("[%s](%s.%s?size=1024)", strings.ToUpper(f), base, f))
	}
	return strings.Join(links, " · ")
}

// member looks a member up (cache first).
func (b *Bot) member(guild, user string) *discordgo.Member {
	if m, err := b.S.State.Member(guild, user); err == nil {
		return m
	}
	if m, err := b.S.GuildMember(guild, user); err == nil {
		return m
	}
	return nil
}

func (b *Bot) utilityCommands() []*Command {
	return []*Command{
		{Name: "avatar", Desc: "Show someone's avatar", Category: "Info", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Whose (default: yours)", false), optBool("server", "Their server avatar, if they have one", false)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					u = c.User
				}
				e := Embed(colDark, u.Username+"'s avatar", "")
				base := fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s", u.ID, u.Avatar)
				hash := u.Avatar
				m := c.B.member(c.Guild, u.ID)
				if (c.Bool("server", false) || !c.Has("server")) && m != nil && m.Avatar != "" {
					base = fmt.Sprintf("https://cdn.discordapp.com/guilds/%s/users/%s/avatars/%s", c.Guild, u.ID, m.Avatar)
					hash = m.Avatar
					e.Title = u.Username + "'s server avatar"
					e.Description = avatarLinks(base, hash) + "\n[Main avatar](" + u.AvatarURL("1024") + ")"
				} else if u.Avatar == "" {
					e.Description = "They use Discord's default avatar."
					e.Image = &discordgo.MessageEmbedImage{URL: u.AvatarURL("")}
					return c.Reply(e, false)
				} else {
					e.Description = avatarLinks(base, hash)
				}
				ext := "png"
				if strings.HasPrefix(hash, "a_") {
					ext = "gif"
				}
				e.Image = &discordgo.MessageEmbedImage{URL: base + "." + ext + "?size=1024"}
				return c.Reply(e, false)
			}},
		{Name: "banner", Desc: "Show someone's profile banner", Category: "Info", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Whose (default: yours)", false)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					u = c.User
				}
				full, err := c.S.User(u.ID) // banners only come with a full user fetch
				if err != nil {
					return err
				}
				if full.Banner == "" {
					if full.AccentColor != 0 {
						e := Embed(full.AccentColor, full.Username+" has no banner image", fmt.Sprintf("Their profile colour is #%06X.", full.AccentColor))
						return c.Reply(e, false)
					}
					return c.Info(full.Username + " has no banner.")
				}
				base := fmt.Sprintf("https://cdn.discordapp.com/banners/%s/%s", full.ID, full.Banner)
				e := Embed(colDark, full.Username+"'s banner", avatarLinks(base, full.Banner))
				e.Image = &discordgo.MessageEmbedImage{URL: full.BannerURL("1024")}
				return c.Reply(e, false)
			}},
		{Name: "userinfo", Desc: "Info about a member", Category: "Info", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who (default: you)", false)},
			Run: func(c *Ctx) error {
				u := c.UserOpt("user")
				if u == nil {
					u = c.User
				}
				created, _ := discordgo.SnowflakeTimestamp(u.ID)
				e := Embed(colDark, u.Username, u.Mention())
				if u.GlobalName != "" && u.GlobalName != u.Username {
					e.Description += " · " + u.GlobalName
				}
				if u.Bot {
					e.Description += " · bot"
				}
				e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "User ID", Value: "`" + u.ID + "`", Inline: true},
					{Name: "Account created", Value: ts(created, "D") + "\n" + ts(created, "R"), Inline: true},
				}
				if m := c.B.member(c.Guild, u.ID); m != nil {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Joined server", Value: ts(m.JoinedAt, "D") + "\n" + ts(m.JoinedAt, "R"), Inline: true})
					if m.Nick != "" {
						e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Nickname", Value: m.Nick, Inline: true})
					}
					if m.PremiumSince != nil {
						e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Boosting since", Value: ts(*m.PremiumSince, "D"), Inline: true})
					}
					if m.CommunicationDisabledUntil != nil && m.CommunicationDisabledUntil.After(time.Now()) {
						e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Timed out until", Value: ts(*m.CommunicationDisabledUntil, "f"), Inline: true})
					}
					roles := c.B.sortedRoles(c.Guild, m.Roles)
					if len(roles) > 0 {
						e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: fmt.Sprintf("Roles (%d)", len(roles)), Value: trunc(strings.Join(roles, " "), 1024)})
					}
					if keys := keyPerms(c.B.memberPerms(c.Guild, "", m)); keys != "" {
						e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Key permissions", Value: keys})
					}
				} else {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Server", Value: "Not a member", Inline: true})
				}
				return c.Reply(e, false)
			}},
		{Name: "serverinfo", Desc: "Info about this server", Category: "Info", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				g, err := c.S.State.Guild(c.Guild)
				if err != nil {
					return err
				}
				created, _ := discordgo.SnowflakeTimestamp(g.ID)
				text, voice, cats, forums := 0, 0, 0, 0
				for _, ch := range g.Channels {
					switch ch.Type {
					case discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews:
						text++
					case discordgo.ChannelTypeGuildVoice, discordgo.ChannelTypeGuildStageVoice:
						voice++
					case discordgo.ChannelTypeGuildCategory:
						cats++
					case discordgo.ChannelTypeGuildForum, discordgo.ChannelTypeGuildMedia:
						forums++
					}
				}
				e := Embed(colLune, g.Name, g.Description)
				e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: g.IconURL("256")}
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Owner", Value: "<@" + g.OwnerID + ">", Inline: true},
					{Name: "Created", Value: ts(created, "D") + "\n" + ts(created, "R"), Inline: true},
					{Name: "Members", Value: commas(g.MemberCount), Inline: true},
					{Name: "Channels", Value: fmt.Sprintf("%d text · %d voice · %d forum · %d categories", text, voice, forums, cats), Inline: false},
					{Name: "Roles", Value: fmt.Sprint(len(g.Roles) - 1), Inline: true},
					{Name: "Emoji", Value: fmt.Sprint(len(g.Emojis)), Inline: true},
					{Name: "Boosts", Value: fmt.Sprintf("Level %d · %d boost(s)", g.PremiumTier, g.PremiumSubscriptionCount), Inline: true},
				}
				e.Footer = &discordgo.MessageEmbedFooter{Text: "Server ID " + g.ID}
				return c.Reply(e, false)
			}},
		{Name: "roles", Desc: "List the server's roles", Category: "Info", Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{optInt("page", "Page", false, 1, 50)},
			Run: func(c *Ctx) error {
				g, err := c.S.State.Guild(c.Guild)
				if err != nil {
					return err
				}
				count := map[string]int{}
				for _, m := range g.Members {
					for _, r := range m.Roles {
						count[r]++
					}
				}
				rs := append([]*discordgo.Role(nil), g.Roles...)
				sort.Slice(rs, func(i, j int) bool { return rs[i].Position > rs[j].Position })
				var lines []string
				for _, r := range rs {
					if r.ID == c.Guild {
						continue
					}
					extra := ""
					if r.Managed {
						extra = " · bot/integration"
					}
					lines = append(lines, fmt.Sprintf("<@&%s> · %d member%s%s", r.ID, count[r.ID], map[bool]string{true: "", false: "s"}[count[r.ID] == 1], extra))
				}
				const per = 30
				pages := max((len(lines)+per-1)/per, 1)
				page := min(max(c.Int("page", 1), 1), pages)
				from, to := (page-1)*per, min(page*per, len(lines))
				e := Embed(colLune, fmt.Sprintf("Roles (%d)", len(lines)), strings.Join(lines[from:to], "\n"))
				if pages > 1 {
					e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Page %d of %d · %sroles <page>", page, pages, c.Cfg().Prefix)}
				}
				return c.Reply(e, false)
			}},
		{Name: "role", Desc: "Give someone a role, or take it away if they have it", Category: "Moderation", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optUser("user", "Who (mention, username, display name or ID)", true), optRole("role", "Which role (mention, name or ID)", true)},
			Run:     b.cmdRole},
		{Name: "roleinfo", Desc: "Info about a role", Category: "Info", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optRole("role", "Which role", true)},
			Run: func(c *Ctx) error {
				r, err := c.S.State.Role(c.Guild, c.RoleOpt("role"))
				if err != nil {
					return c.Fail("I couldn't find that role.")
				}
				g, _ := c.S.State.Guild(c.Guild)
				n := 0
				if g != nil {
					for _, m := range g.Members {
						if contains(m.Roles, r.ID) {
							n++
						}
					}
				}
				created, _ := discordgo.SnowflakeTimestamp(r.ID)
				e := Embed(orInt(r.Color, colDark), r.Name, "<@&"+r.ID+">")
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Members", Value: commas(n), Inline: true},
					{Name: "Colour", Value: fmt.Sprintf("#%06X", r.Color), Inline: true},
					{Name: "Position", Value: fmt.Sprint(r.Position), Inline: true},
					{Name: "Shown separately", Value: yesNo(r.Hoist), Inline: true},
					{Name: "Mentionable", Value: yesNo(r.Mentionable), Inline: true},
					{Name: "Managed", Value: yesNo(r.Managed), Inline: true},
					{Name: "Created", Value: ts(created, "D"), Inline: true},
				}
				if p := allPerms(r.Permissions); p != "" {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Permissions", Value: trunc(p, 1024)})
				}
				e.Footer = &discordgo.MessageEmbedFooter{Text: "Role ID " + r.ID}
				return c.Reply(e, false)
			}},
		{Name: "channelinfo", Desc: "Info about a channel", Category: "Info", Prefix: true, Cooldown: 2,
			Options: []*discordgo.ApplicationCommandOption{optChan("channel", "Which (default: this one)", false)},
			Run: func(c *Ctx) error {
				id := orStr(c.ChannelOpt("channel"), c.Channel)
				ch, err := c.S.State.Channel(id)
				if err != nil {
					if ch, err = c.S.Channel(id); err != nil {
						return c.Fail("I couldn't find that channel.")
					}
				}
				created, _ := discordgo.SnowflakeTimestamp(ch.ID)
				e := Embed(colDark, "#"+ch.Name, "<#"+ch.ID+">")
				if ch.Topic != "" {
					e.Description += "\n" + trunc(ch.Topic, 500)
				}
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Type", Value: chanType(ch.Type), Inline: true},
					{Name: "Created", Value: ts(created, "D"), Inline: true},
					{Name: "Category", Value: chanOr(ch.ParentID), Inline: true},
				}
				if ch.RateLimitPerUser > 0 {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Slowmode", Value: durText(time.Duration(ch.RateLimitPerUser) * time.Second), Inline: true})
				}
				if ch.NSFW {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Age-restricted", Value: "Yes", Inline: true})
				}
				var ow []string
				for _, o := range ch.PermissionOverwrites {
					who := "<@&" + o.ID + ">"
					if o.ID == c.Guild {
						who = "@everyone"
					} else if o.Type == discordgo.PermissionOverwriteTypeMember {
						who = "<@" + o.ID + ">"
					}
					add, _ := permDiff(0, o.Allow)
					den, _ := permDiff(0, o.Deny)
					line := who + ":"
					if len(add) > 0 {
						line += " allow " + strings.Join(add, ", ")
					}
					if len(den) > 0 {
						line += " deny " + strings.Join(den, ", ")
					}
					ow = append(ow, line)
				}
				if len(ow) > 0 {
					e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Permission overwrites", Value: trunc(strings.Join(ow, "\n"), 1024)})
				}
				e.Footer = &discordgo.MessageEmbedFooter{Text: "Channel ID " + ch.ID}
				return c.Reply(e, false)
			}},
		{Name: "botinfo", Desc: "About this bot", Category: "Info", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				e := Embed(colLune, "Lune Helper", "The Lune Discord server's bot.")
				e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: c.S.State.User.AvatarURL("256")}
				e.Fields = []*discordgo.MessageEmbedField{
					{Name: "Uptime", Value: durText(time.Since(c.B.start)), Inline: true},
					{Name: "Latency", Value: fmt.Sprintf("%d ms", c.S.HeartbeatLatency().Milliseconds()), Inline: true},
					{Name: "Version", Value: BotVersion, Inline: true},
					{Name: "Servers", Value: fmt.Sprint(len(c.S.State.Guilds)), Inline: true},
					{Name: "Commands", Value: fmt.Sprint(len(c.B.reg.list)), Inline: true},
					{Name: "Memory", Value: fmt.Sprintf("%.0f MB", float64(ms.Alloc)/1e6), Inline: true},
				}
				e.Footer = &discordgo.MessageEmbedFooter{Text: "Source: " + github + "/tree/main/cmd/lunehelper"}
				return c.Reply(e, false)
			}},
		{Name: "ping", Desc: "Check the bot's response time", Category: "Info", Prefix: true, Cooldown: 3,
			Run: func(c *Ctx) error {
				return c.Reply(Embed(colDark, "", fmt.Sprintf("Pong. Gateway latency **%d ms**.", c.S.HeartbeatLatency().Milliseconds())), false)
			}},
	}
}

func (b *Bot) sortedRoles(guild string, ids []string) []string {
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return roleMentions(ids)
	}
	var rs []*discordgo.Role
	for _, r := range g.Roles {
		if contains(ids, r.ID) {
			rs = append(rs, r)
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Position > rs[j].Position })
	var out []string
	for _, r := range rs {
		out = append(out, "<@&"+r.ID+">")
	}
	return out
}

func (b *Bot) topColor(guild string, ids []string) int {
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return 0
	}
	best, col := -1, 0
	for _, r := range g.Roles {
		if contains(ids, r.ID) && r.Color != 0 && r.Position > best {
			best, col = r.Position, r.Color
		}
	}
	return col
}

func roleMentions(ids []string) []string {
	var out []string
	for _, r := range ids {
		out = append(out, "<@&"+r+">")
	}
	return out
}

func keyPerms(p int64) string {
	if p&discordgo.PermissionAdministrator != 0 {
		return "Administrator"
	}
	var out []string
	for _, k := range []struct {
		b int64
		n string
	}{{discordgo.PermissionManageGuild, "Manage Server"}, {discordgo.PermissionManageRoles, "Manage Roles"}, {discordgo.PermissionManageChannels, "Manage Channels"},
		{discordgo.PermissionBanMembers, "Ban"}, {discordgo.PermissionKickMembers, "Kick"}, {discordgo.PermissionModerateMembers, "Timeout"},
		{discordgo.PermissionManageMessages, "Manage Messages"}, {discordgo.PermissionMentionEveryone, "Mention @everyone"}} {
		if p&k.b != 0 {
			out = append(out, k.n)
		}
	}
	return strings.Join(out, ", ")
}

func allPerms(p int64) string {
	if p&discordgo.PermissionAdministrator != 0 {
		return "Administrator (every permission)"
	}
	add, _ := permDiff(0, p)
	return strings.Join(add, ", ")
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func orInt(n, def int) int {
	if n == 0 {
		return def
	}
	return n
}

// findMember finds one member by username, display name, nickname or ID ("" if none or several).
func (b *Bot) findMember(guild, text string, exactOnly bool) (string, []string) {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(text), "@"))
	if q == "" {
		return "", nil
	}
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return "", nil
	}
	var exact, prefix []string
	for _, m := range g.Members {
		if m.User == nil {
			continue
		}
		names := []string{strings.ToLower(m.User.Username), strings.ToLower(m.User.GlobalName), strings.ToLower(m.Nick)}
		hit, pre := m.User.ID == q, false
		for _, n := range names {
			if n == "" {
				continue
			}
			if n == q {
				hit = true
			} else if !exactOnly && len(q) >= 3 && strings.HasPrefix(n, q) {
				pre = true
			}
		}
		if hit {
			exact = append(exact, m.User.ID)
		} else if pre {
			prefix = append(prefix, m.User.ID)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return "", exact
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	return "", prefix
}

// findRole finds one role by name or ID ("" if none or several).
func (b *Bot) findRole(guild, text string, exactOnly bool) (string, []string) {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(text), "@"))
	if q == "" {
		return "", nil
	}
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return "", nil
	}
	var exact, prefix []string
	for _, r := range g.Roles {
		if r.ID == guild {
			continue
		}
		n := strings.ToLower(r.Name)
		switch {
		case r.ID == q || n == q:
			exact = append(exact, r.ID)
		case !exactOnly && len(q) >= 2 && strings.HasPrefix(n, q):
			prefix = append(prefix, r.ID)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return "", exact
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	return "", prefix
}

// topPosition is the position of a member's highest role.
func topPosition(g *discordgo.Guild, m *discordgo.Member) int {
	best := 0
	for _, r := range g.Roles {
		if contains(m.Roles, r.ID) && r.Position > best {
			best = r.Position
		}
	}
	return best
}

const dangerousPerms = discordgo.PermissionAdministrator | discordgo.PermissionManageGuild | discordgo.PermissionManageRoles |
	discordgo.PermissionBanMembers | discordgo.PermissionKickMembers | discordgo.PermissionModerateMembers | discordgo.PermissionManageChannels |
	discordgo.PermissionManageWebhooks | discordgo.PermissionManageMessages | discordgo.PermissionMentionEveryone

func (b *Bot) cmdRole(c *Ctx) error {
	u := c.UserOpt("user")
	if u == nil {
		return c.Fail("I couldn't find that member.")
	}
	g, err := c.S.State.Guild(c.Guild)
	if err != nil {
		return err
	}
	r, err := c.S.State.Role(c.Guild, c.RoleOpt("role"))
	if err != nil {
		return c.Fail("I couldn't find that role.")
	}
	mod := c.Member
	owner := mod != nil && mod.User != nil && mod.User.ID == g.OwnerID
	admin := c.B.isAdminCtx(c)
	if !owner && !admin && c.B.memberPerms(c.Guild, "", mod)&discordgo.PermissionManageRoles == 0 {
		return c.Fail("You need the Manage Roles permission to give roles.")
	}
	switch {
	case r.ID == c.Guild:
		return c.Fail("Everyone already has @everyone.")
	case r.Managed:
		return c.Fail("That role belongs to a bot or integration, so Discord doesn't let anyone give it out.")
	case !owner && r.Position >= topPosition(g, mod):
		return c.Fail("That role is the same as or above your highest role.")
	case r.Permissions&dangerousPerms != 0 && !admin && !owner:
		return c.Fail("That role has moderator or admin permissions, so only admins can give it.")
	}
	if me, err := c.S.State.Member(c.Guild, c.S.State.User.ID); err == nil && r.Position >= topPosition(g, me) {
		return c.Fail("That role is above mine: move my role up in Server Settings → Roles.")
	}
	target, err := c.S.State.Member(c.Guild, u.ID)
	if err != nil {
		if target, err = c.S.GuildMember(c.Guild, u.ID); err != nil {
			return c.Fail("They're not in the server.")
		}
	}
	reason := discordgo.WithAuditLogReason("By " + userTag(c.User))
	if contains(target.Roles, r.ID) {
		if err := c.S.GuildMemberRoleRemove(c.Guild, u.ID, r.ID, reason); err != nil {
			return friendlyErr(err)
		}
		return c.Ok(fmt.Sprintf("Removed <@&%s> from %s.", r.ID, u.Mention()))
	}
	if err := c.S.GuildMemberRoleAdd(c.Guild, u.ID, r.ID, reason); err != nil {
		return friendlyErr(err)
	}
	return c.Ok(fmt.Sprintf("Gave %s <@&%s>.", u.Mention(), r.ID))
}

// findChannel finds one channel by name (with or without #) or ID.
func (b *Bot) findChannel(guild, text string, exactOnly bool) (string, []string) {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(text), "#"))
	if q == "" {
		return "", nil
	}
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return "", nil
	}
	var exact, prefix []string
	for _, ch := range g.Channels {
		n := strings.ToLower(ch.Name)
		switch {
		case ch.ID == q || n == q || n == strings.ReplaceAll(q, " ", "-"):
			exact = append(exact, ch.ID)
		case !exactOnly && len(q) >= 3 && strings.HasPrefix(n, q):
			prefix = append(prefix, ch.ID)
		}
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return "", exact
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	return "", prefix
}
