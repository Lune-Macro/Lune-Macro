package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// /setup walks an admin through the important settings with pickers; /config shows and changes
// everything else; /alias manages command aliases; /permissions and /cooldown tune commands.

// setupPages: each field is a setting the page's pickers change.
type setupField struct {
	key, label string
	kind       string // channel | forumtext | roles | role
	get        func(g *GuildConfig) []string
	set        func(g *GuildConfig, v []string)
}

func one(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}
func ids(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

var setupPages = []struct {
	title, text string
	fields      []setupField
}{
	{"Channels", "Where things go. Pick a channel in each menu (you can change these any time).", []setupField{
		{"help", "Help channel (text or forum)", "forumtext", func(g *GuildConfig) []string { return ids(g.HelpChannel) }, func(g *GuildConfig, v []string) { g.HelpChannel = one(v) }},
		{"getlune", "Download / install channel", "channel", func(g *GuildConfig) []string { return ids(g.GetLuneChannel) }, func(g *GuildConfig, v []string) { g.GetLuneChannel = one(v) }},
		{"announce", "Announcements (and new Lune versions)", "channel", func(g *GuildConfig) []string { return ids(g.AnnounceChannel) }, func(g *GuildConfig, v []string) { g.AnnounceChannel = one(v) }},
		{"suggest", "Suggestions (text or forum)", "forumtext", func(g *GuildConfig) []string { return ids(g.SuggestChannel) }, func(g *GuildConfig, v []string) { g.SuggestChannel = one(v) }},
	}},
	{"Staff channels", "Private channels for staff.", []setupField{
		{"staff", "Staff alerts (automod, raids)", "channel", func(g *GuildConfig) []string { return ids(g.StaffChannel) }, func(g *GuildConfig, v []string) { g.StaffChannel = one(v) }},
		{"bugs", "Bug reports (text or forum)", "forumtext", func(g *GuildConfig) []string { return ids(g.BugChannel) }, func(g *GuildConfig, v []string) { g.BugChannel = one(v) }},
		{"feedback", "Feedback (text or forum)", "forumtext", func(g *GuildConfig) []string { return ids(g.FeedbackChannel) }, func(g *GuildConfig, v []string) { g.FeedbackChannel = one(v) }},
		{"welcome", "Welcome messages", "channel", func(g *GuildConfig) []string { return ids(g.Welcome.Channel) }, func(g *GuildConfig, v []string) { g.Welcome.Channel = one(v) }},
	}},
	{"Logs", "One channel per kind of log (they can share a channel).", []setupField{
		{"lmsg", "Message logs (deletes, edits)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Messages) }, func(g *GuildConfig, v []string) { g.Logs.Messages = one(v) }},
		{"lmem", "Member logs (joins, leaves, roles)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Members) }, func(g *GuildConfig, v []string) { g.Logs.Members = one(v) }},
		{"lmod", "Moderation logs (cases, automod)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Moderation) }, func(g *GuildConfig, v []string) { g.Logs.Moderation = one(v) }},
	}},
	{"More logs", "The rest of the log channels.", []setupField{
		{"lsrv", "Server logs (channels, roles, webhooks)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Server) }, func(g *GuildConfig, v []string) { g.Logs.Server = one(v) }},
		{"lvc", "Voice logs", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Voice) }, func(g *GuildConfig, v []string) { g.Logs.Voice = one(v) }},
		{"lsec", "Security log (anti-nuke alerts)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Security) }, func(g *GuildConfig, v []string) { g.Logs.Security = one(v) }},
		{"blog", "Bot log channel (errors, settings changes)", "channel", func(g *GuildConfig) []string { return ids(g.Logs.Bot) }, func(g *GuildConfig, v []string) { g.Logs.Bot = one(v) }},
	}},
	{"Roles", "Who's who. Staff can moderate; admins can change the bot's settings. People with Discord's own moderation or Manage Server permission already count.", []setupField{
		{"staffroles", "Staff roles", "roles", func(g *GuildConfig) []string { return g.StaffRoles }, func(g *GuildConfig, v []string) { g.StaffRoles = v }},
		{"adminroles", "Admin roles", "roles", func(g *GuildConfig) []string { return g.AdminRoles }, func(g *GuildConfig, v []string) { g.AdminRoles = v }},
		{"updates", "Role pinged for new Lune versions (/updates)", "role", func(g *GuildConfig) []string { return ids(g.UpdatesRole) }, func(g *GuildConfig, v []string) { g.UpdatesRole = one(v) }},
	}},
}

func (b *Bot) setupView(g GuildConfig, page int) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	p := setupPages[page]
	e := Embed(colLune, fmt.Sprintf("Setup · %d/%d · %s", page+1, len(setupPages)+1, p.title), p.text)
	var rows []discordgo.MessageComponent
	zero := 0
	for _, f := range p.fields {
		cur := f.get(&g)
		menu := discordgo.SelectMenu{CustomID: "setup:" + f.key, Placeholder: f.label, MinValues: &zero, MaxValues: 1}
		var dv []discordgo.SelectMenuDefaultValue
		switch f.kind {
		case "channel", "forumtext":
			menu.MenuType = discordgo.ChannelSelectMenu
			menu.ChannelTypes = []discordgo.ChannelType{discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews}
			if f.kind == "forumtext" {
				menu.ChannelTypes = append(menu.ChannelTypes, discordgo.ChannelTypeGuildForum)
			}
			for _, id := range cur {
				dv = append(dv, discordgo.SelectMenuDefaultValue{ID: id, Type: discordgo.SelectMenuDefaultValueChannel})
			}
		case "roles", "role":
			menu.MenuType = discordgo.RoleSelectMenu
			if f.kind == "roles" {
				menu.MaxValues = 10
			}
			for _, id := range cur {
				dv = append(dv, discordgo.SelectMenuDefaultValue{ID: id, Type: discordgo.SelectMenuDefaultValueRole})
			}
		}
		menu.DefaultValues = dv
		rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{menu}})
		val := "not set"
		if len(cur) > 0 {
			var parts []string
			for _, id := range cur {
				if f.kind == "roles" || f.kind == "role" {
					parts = append(parts, "<@&"+id+">")
				} else {
					parts = append(parts, "<#"+id+">")
				}
			}
			val = strings.Join(parts, " ")
		}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: f.label, Value: val, Inline: true})
	}
	nav := []discordgo.MessageComponent{}
	if page > 0 {
		nav = append(nav, discordgo.Button{Label: "Back", Style: discordgo.SecondaryButton, CustomID: fmt.Sprintf("setupnav:%d", page-1)})
	}
	nav = append(nav, discordgo.Button{Label: "Next", Style: discordgo.PrimaryButton, CustomID: fmt.Sprintf("setupnav:%d", page+1)})
	rows = append(rows, discordgo.ActionsRow{Components: nav})
	return e, rows
}

// setupFinish is the last page: features to switch on, and what's still missing.
func (b *Bot) setupFinish(g GuildConfig) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	e := Embed(colLune, fmt.Sprintf("Setup · %d/%d · Features", len(setupPages)+1, len(setupPages)+1), "Turn features on or off. Everything here can be tuned later with `/helpdetect`, `/automod`, `/regex`, `/welcome` and `/config`.")
	feat := func(name string, on bool, need string) {
		v := onOff(on)
		if on && need != "" {
			v += " · " + need
		}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: name, Value: v, Inline: true})
	}
	feat("Support detection", g.Help.Enabled, map[bool]string{true: "needs a help channel", false: ""}[g.HelpChannel == ""])
	feat("Automod", g.Automod.Enabled, map[bool]string{true: "alerts need a staff channel", false: ""}[g.StaffChannel == ""])
	feat("Raid protection", g.Automod.Raid.Enabled, "")
	feat("DM people on mod actions", g.Mod.DMOnAction, "")
	btn := func(label, id string, on bool) discordgo.Button {
		st := discordgo.SecondaryButton
		if on {
			st = discordgo.SuccessButton
		}
		return discordgo.Button{Label: label, Style: st, CustomID: "setupfeat:" + id}
	}
	rows := []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{btn("Support detection", "help", g.Help.Enabled), btn("Automod", "automod", g.Automod.Enabled), btn("Raid protection", "raid", g.Automod.Raid.Enabled), btn("DM on actions", "dm", g.Mod.DMOnAction)}},
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Back", Style: discordgo.SecondaryButton, CustomID: fmt.Sprintf("setupnav:%d", len(setupPages)-1)},
			discordgo.Button{Label: "Post help guide", Style: discordgo.SecondaryButton, CustomID: "setupfeat:guide", Disabled: g.HelpChannel == ""},
			discordgo.Button{Label: "Done", Style: discordgo.PrimaryButton, CustomID: "setupfeat:done"},
		}},
	}
	return e, rows
}

func (b *Bot) setupHandlers() {
	b.comps["setup"] = func(c *Ctx, args []string) error {
		if !b.isAdminCtx(c) {
			return c.Fail("Only admins can change the setup.")
		}
		if len(args) != 1 {
			return nil
		}
		page := 0
		var field *setupField
		for pi, p := range setupPages {
			for fi := range p.fields {
				if p.fields[fi].key == args[0] {
					page, field = pi, &setupPages[pi].fields[fi]
				}
			}
		}
		if field == nil {
			return nil
		}
		vals := c.Selected()
		g, err := b.editConfig(c, "Setup: "+field.label, func(g *GuildConfig) error { field.set(g, vals); return nil })
		if err != nil {
			return err
		}
		if field.key == "staffroles" || field.key == "adminroles" {
			go b.registerGuild(c.Guild)
		}
		e, comps := b.setupView(g, page)
		return c.Update(e, comps...)
	}
	b.comps["setupnav"] = func(c *Ctx, args []string) error {
		if !b.isAdminCtx(c) || len(args) != 1 {
			return nil
		}
		var page int
		fmt.Sscan(args[0], &page)
		g := c.Cfg()
		if page >= len(setupPages) {
			e, comps := b.setupFinish(g)
			return c.Update(e, comps...)
		}
		e, comps := b.setupView(g, max(0, page))
		return c.Update(e, comps...)
	}
	b.comps["setupfeat"] = func(c *Ctx, args []string) error {
		if !b.isAdminCtx(c) || len(args) != 1 {
			return nil
		}
		switch args[0] {
		case "done":
			g := c.Cfg()
			var missing []string
			if g.HelpChannel == "" {
				missing = append(missing, "help channel")
			}
			if g.StaffChannel == "" {
				missing = append(missing, "staff alerts channel")
			}
			if g.Logs.Moderation == "" {
				missing = append(missing, "moderation log")
			}
			text := "You're set up. See everything with `/config show`, and `/help` lists the commands."
			if len(missing) > 0 {
				text += "\nStill not set: " + strings.Join(missing, ", ") + "."
			}
			return c.Update(Embed(colGood, "Setup done", text))
		case "guide":
			cmd := b.reg.Get("helpguide")
			if err := cmd.Run(c); err != nil {
				return err
			}
			return nil
		}
		g, err := b.editConfig(c, "Setup: toggled "+args[0], func(g *GuildConfig) error {
			switch args[0] {
			case "help":
				g.Help.Enabled = !g.Help.Enabled
			case "automod":
				g.Automod.Enabled = !g.Automod.Enabled
			case "raid":
				g.Automod.Raid.Enabled = !g.Automod.Raid.Enabled
			case "dm":
				g.Mod.DMOnAction = !g.Mod.DMOnAction
			}
			return nil
		})
		if err != nil {
			return err
		}
		e, comps := b.setupFinish(g)
		return c.Update(e, comps...)
	}
}

func (b *Bot) setupCommands() []*Command {
	b.setupHandlers()
	cats := []string{"channels=Channels", "logs=Logs", "help=Support detection and FAQ", "automod=Automod", "regex=Regex rules", "aliases=Aliases",
		"welcome=Welcome", "moderation=Moderation (escalation)", "commands=Command permissions and cooldowns", "autoresponders=Autoresponders", "everything=Everything"}
	return []*Command{
		{Name: "setup", Desc: "Set the bot up step by step", Category: "Setup", Perm: PermAdmin, Protected: true,
			Run: func(c *Ctx) error {
				e, comps := c.B.setupView(c.Cfg(), 0)
				return c.Reply(e, true, comps...)
			}},
		{Name: "config", Desc: "View and change the bot's settings", Category: "Setup", Perm: PermAdmin, Protected: true,
			Options: []*discordgo.ApplicationCommandOption{
				sub("show", "Show the current settings"),
				sub("general", "General settings", optStr("prefix", "Message command prefix (e.g. , or !)", false), optStr("invite", "Invite link for /invite", false),
					optChan("starboard", "Starboard channel", false, discordgo.ChannelTypeGuildText), optInt("star_threshold", "Stars needed for the starboard", false, 1, 100),
					optChan("member_count", "Voice channel to rename \"Members: N\"", false, discordgo.ChannelTypeGuildVoice)),
				sub("ignore", "Make the bot ignore (or stop ignoring) a channel, role or user entirely", optChan("channel", "Channel", false), optRole("role", "Role", false), optUser("user", "User", false)),
				sub("logexclude", "Leave a channel, role or user out of the logs (again to undo)", optChan("channel", "Channel", false), optRole("role", "Role", false), optUser("user", "User", false)),
				sub("escalation", "What happens at a number of warnings", optInt("warnings", "Number of active warnings", true, 1, 50),
					optStr("action", "Then", true, "timeout=Timeout", "kick=Kick", "ban=Ban", "none=Nothing (remove this step)"), optInt("minutes", "Timeout length", false, 1, 40320)),
				sub("warnexpiry", "How long warnings count", optInt("days", "Days (0 = forever)", true, 0, 3650)),
				sub("reset", "Reset part of the settings", optStr("part", "Which part", true, cats...)),
				sub("export", "Download the settings as a file"),
				sub("import", "Load settings from an exported file", optFile("file", "An exported settings file", true)),
			},
			Run: b.cmdConfig},
		{Name: "prefix", Desc: "Show or change the prefix for message commands", Category: "Setup", Protected: true,
			Options: []*discordgo.ApplicationCommandOption{optStr("new", "The new prefix, 1-5 characters (admins only)", false)},
			Run: func(c *Ctx) error {
				p := c.Str("new")
				if p == "" {
					g := c.Cfg()
					return c.Info(fmt.Sprintf("The prefix is `%s`, so `%sav` works like `/avatar`. Mentioning the bot works too.", g.Prefix, g.Prefix))
				}
				if !c.B.isAdminCtx(c) {
					return c.Fail("Only admins can change the prefix.")
				}
				if err := checkPrefix(p); err != nil {
					return c.Fail(capFirst(err.Error()) + ".")
				}
				if _, err := c.B.editConfig(c, "Changed the prefix to "+p, func(g *GuildConfig) error { g.Prefix, g.PrefixSet = p, true; return nil }); err != nil {
					return err
				}
				return c.Ok(fmt.Sprintf("The prefix is now `%s`. Try `%shelp`.", p, p))
			}},
		{Name: "alias", Desc: "Extra names for commands (e.g. /whois for /userinfo)", Category: "Setup", Perm: PermAdmin, Protected: true,
			Options: []*discordgo.ApplicationCommandOption{
				sub("add", "Add an alias", optStr("name", "The new name (e.g. whois)", true), &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "command", Description: "The command it runs", Required: true, Autocomplete: true}),
				sub("edit", "Point an alias at another command or rename it", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "alias", Description: "Which alias", Required: true, Autocomplete: true},
					optStr("name", "New name", false), &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "command", Description: "New command", Autocomplete: true}),
				sub("remove", "Remove an alias", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "alias", Description: "Which alias", Required: true, Autocomplete: true}),
				sub("toggle", "Turn an alias on or off", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "alias", Description: "Which alias", Required: true, Autocomplete: true}),
				sub("list", "Show every alias"),
				sub("defaults", "Add the usual aliases (av, whois, server, warns...)"),
			},
			Run: b.cmdAlias},
		{Name: "permissions", Desc: "Who can use a command", Category: "Setup", Perm: PermAdmin, Protected: true,
			Options: []*discordgo.ApplicationCommandOption{
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "command", Description: "Which command", Required: true, Autocomplete: true},
				optStr("level", "Who can use it", true, "everyone=Everyone", "staff=Staff", "admin=Admins", "off=Nobody (turned off)", "default=Back to its default"),
			},
			Run: func(c *Ctx) error {
				name := strings.TrimPrefix(strings.ToLower(c.Str("command")), "/")
				cmd := c.B.reg.Get(name)
				if cmd == nil {
					return c.Fail("There's no /" + name + " command.")
				}
				if cmd.Protected {
					return c.Fail("/" + name + " always needs an admin.")
				}
				lv := c.Str("level")
				if lv != "default" && lv != PermOff && permRank[lv] < permRank[cmd.Perm] {
					return c.Fail(fmt.Sprintf("/%s is a %s command: it can be restricted further, but not opened to %s.", name, cmd.Perm, lv))
				}
				g, err := c.B.editConfig(c, fmt.Sprintf("/%s set to %s", name, lv), func(g *GuildConfig) error {
					if lv == "default" {
						delete(g.CmdPerms, name)
					} else {
						g.CmdPerms[name] = lv
					}
					return nil
				})
				if err != nil {
					return err
				}
				go c.B.registerGuild(c.Guild)
				return c.Ok(fmt.Sprintf("/%s: %s.", name, levelFor(g, cmd)))
			}},
		{Name: "cooldown", Desc: "Set a command's per-person cooldown", Category: "Setup", Perm: PermAdmin, Protected: true,
			Options: []*discordgo.ApplicationCommandOption{
				&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "command", Description: "Which command", Required: true, Autocomplete: true},
				optInt("seconds", "Seconds (0 = none; staff never wait)", true, 0, 86400),
			},
			Run: func(c *Ctx) error {
				name := strings.TrimPrefix(strings.ToLower(c.Str("command")), "/")
				if c.B.reg.Get(name) == nil {
					return c.Fail("There's no /" + name + " command.")
				}
				n := c.Int("seconds", 0)
				if _, err := c.B.editConfig(c, fmt.Sprintf("/%s cooldown %ds", name, n), func(g *GuildConfig) error { g.Cooldowns[name] = n; return nil }); err != nil {
					return err
				}
				return c.Ok(fmt.Sprintf("/%s cooldown: %ds.", name, n))
			}},
	}
}

func (b *Bot) cmdConfig(c *Ctx) error {
	g := c.Cfg()
	switch c.Sub {
	case "show":
		e := Embed(colDark, "Settings", fmt.Sprintf("Prefix `%s` · %d alias(es) · %d regex rule(s) · %d FAQ entries", g.Prefix, len(g.Aliases), len(g.Regex), len(g.FAQ)))
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Channels", Value: fmt.Sprintf("Help %s\nDownload %s\nAnnouncements %s\nSuggestions %s\nBug reports %s\nFeedback %s\nStaff alerts %s\nStarboard %s",
				chanOr(g.HelpChannel), chanOr(g.GetLuneChannel), chanOr(g.AnnounceChannel), chanOr(g.SuggestChannel), chanOr(g.BugChannel), chanOr(g.FeedbackChannel), chanOr(g.StaffChannel), chanOr(g.StarboardChan)), Inline: true},
			{Name: "Logs", Value: fmt.Sprintf("Messages %s\nMembers %s\nModeration %s\nServer %s\nVoice %s\nBot %s\nExcluded: %s",
				chanOr(g.Logs.Messages), chanOr(g.Logs.Members), chanOr(g.Logs.Moderation), chanOr(g.Logs.Server), chanOr(g.Logs.Voice), chanOr(g.Logs.Bot), listIDs(g.Logs.Exclude)), Inline: true},
			{Name: "Roles", Value: fmt.Sprintf("Staff %s\nAdmin %s\nUpdates %s", orStr(roleList(g.StaffRoles), "none"), orStr(roleList(g.AdminRoles), "none"), orStr(roleList(ids(g.UpdatesRole)), "none"))},
			{Name: "Features", Value: fmt.Sprintf("Support detection %s · Automod %s · Raid protection %s · DM on actions %s", onOff(g.Help.Enabled), onOff(g.Automod.Enabled), onOff(g.Automod.Raid.Enabled), onOff(g.Mod.DMOnAction))},
		}
		var esc []string
		for _, s := range g.Mod.Escalation {
			x := fmt.Sprintf("%d → %s", s.Warnings, s.Action)
			if s.Action == "timeout" {
				x += " " + durText(time.Duration(s.Minutes)*time.Minute)
			}
			esc = append(esc, x)
		}
		exp := "never"
		if g.Mod.WarnExpireDays > 0 {
			exp = fmt.Sprintf("after %d days", g.Mod.WarnExpireDays)
		}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Warnings", Value: orStr(strings.Join(esc, " · "), "no escalation") + " · expire " + exp})
		if len(g.Ignored.Channels)+len(g.Ignored.Roles)+len(g.Ignored.Users) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Ignored entirely", Value: listIDs(g.Ignored)})
		}
		var over []string
		for k, v := range g.CmdPerms {
			over = append(over, "/"+k+" "+v)
		}
		for k, v := range g.Cooldowns {
			over = append(over, fmt.Sprintf("/%s %ds", k, v))
		}
		if len(over) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Command overrides", Value: trunc(strings.Join(over, " · "), 1024)})
		}
		return c.Reply(e, true)
	case "general":
		_, err := b.editConfig(c, "Changed general settings", func(g *GuildConfig) error {
			if p := c.Str("prefix"); p != "" {
				if err := checkPrefix(p); err != nil {
					return err
				}
				g.Prefix, g.PrefixSet = p, true
			}
			if c.Has("invite") {
				g.InviteURL = c.Str("invite")
			}
			if ch := c.ChannelOpt("starboard"); ch != "" {
				g.StarboardChan = ch
			}
			if c.Has("star_threshold") {
				g.Starboard.Threshold = c.Int("star_threshold", 4)
			}
			if ch := c.ChannelOpt("member_count"); ch != "" {
				g.Stats.MembersChannel = ch
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "ignore", "logexclude":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		var user string
		if u := c.UserOpt("user"); u != nil {
			user = u.ID
		}
		if ch == "" && role == "" && user == "" {
			return c.Fail("Pick a channel, role or user.")
		}
		g, err := b.editConfig(c, "Changed "+c.Sub+" list", func(g *GuildConfig) error {
			ig := &g.Ignored
			if c.Sub == "logexclude" {
				ig = &g.Logs.Exclude
			}
			if ch != "" {
				ig.Channels = toggle(ig.Channels, ch)
			}
			if role != "" {
				ig.Roles = toggle(ig.Roles, role)
			}
			if user != "" {
				ig.Users = toggle(ig.Users, user)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if c.Sub == "logexclude" {
			return c.Ok("Left out of the logs: " + listIDs(g.Logs.Exclude))
		}
		return c.Ok("Ignored entirely: " + listIDs(g.Ignored))
	case "escalation":
		n, act := c.Int("warnings", 3), c.Str("action")
		_, err := b.editConfig(c, fmt.Sprintf("Escalation at %d warnings: %s", n, act), func(g *GuildConfig) error {
			out := g.Mod.Escalation[:0:0]
			for _, s := range g.Mod.Escalation {
				if s.Warnings != n {
					out = append(out, s)
				}
			}
			if act != "none" {
				out = append(out, Escalation{Warnings: n, Action: act, Minutes: c.Int("minutes", 60)})
			}
			g.Mod.Escalation = out
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved. See `/config show`.")
	case "warnexpiry":
		d := c.Int("days", 30)
		if _, err := b.editConfig(c, fmt.Sprintf("Warnings expire after %d days", d), func(g *GuildConfig) error { g.Mod.WarnExpireDays = d; return nil }); err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "reset":
		part := c.Str("part")
		return c.ask("Reset **"+part+"** to the defaults? This can't be undone (export your settings first if you might want them back).", "Reset", true, func(c *Ctx) error {
			d := DefaultConfig()
			_, err := b.editConfig(c, "Reset "+part, func(g *GuildConfig) error {
				switch part {
				case "channels":
					g.HelpChannel, g.GetLuneChannel, g.SuggestChannel, g.BugChannel, g.FeedbackChannel, g.AnnounceChannel, g.StaffChannel, g.StarboardChan = "", "", "", "", "", "", "", ""
				case "logs":
					g.Logs = d.Logs
				case "help":
					g.Help, g.FAQ = d.Help, d.FAQ
				case "automod":
					g.Automod = d.Automod
				case "regex":
					g.Regex = nil
				case "aliases":
					g.Aliases = nil
				case "welcome":
					g.Welcome = d.Welcome
				case "moderation":
					g.Mod = d.Mod
				case "commands":
					g.CmdPerms, g.Cooldowns = map[string]string{}, map[string]int{}
				case "autoresponders":
					g.Responses = nil
				case "everything":
					*g = d
				}
				return nil
			})
			if err != nil {
				return err
			}
			go b.registerGuild(c.Guild)
			return c.Update(Embed(colGood, "", "Reset "+part+"."))
		})
	case "export":
		raw, _ := json.MarshalIndent(g, "", "  ")
		return c.send(&discordgo.InteractionResponseData{Content: "Your settings. Keep this file to restore them with `/config import`.",
			Files: []*discordgo.File{{Name: "lune-bot-settings.json", ContentType: "application/json", Reader: bytes.NewReader(raw)}}}, true)
	case "import":
		a := c.Attachment("file")
		if a == nil || a.Size > 2<<20 {
			return c.Fail("Attach a settings file exported with `/config export`.")
		}
		c.Defer(true)
		resp, err := (&http.Client{Timeout: 15 * time.Second}).Get(a.URL)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		var in GuildConfig
		if err := json.Unmarshal(raw, &in); err != nil {
			return c.Fail("That file isn't a settings export.")
		}
		in.fill()
		for _, r := range in.Regex {
			if err := checkPattern(r.Pattern); err != nil {
				return c.Fail(fmt.Sprintf("Regex rule #%d in the file isn't valid: %s.", r.ID, err))
			}
		}
		if _, err := b.editConfig(c, "Imported settings from a file", func(g *GuildConfig) error { *g = in; return nil }); err != nil {
			return err
		}
		go b.registerGuild(c.Guild)
		return c.Ok("Imported. Channel and role IDs from another server won't match this one, so check `/config show`.")
	}
	return nil
}

// DefaultAliases are the usual short names.
var DefaultAliases = []Alias{{"av", "avatar", true}, {"whois", "userinfo", true}, {"server", "serverinfo", true}, {"warns", "warnings", true}, {"si", "serverinfo", true}}

func (b *Bot) cmdAlias(c *Ctx) error {
	g := c.Cfg()
	name := strings.ToLower(strings.TrimPrefix(c.Str("name"), "/"))
	target := strings.ToLower(strings.TrimPrefix(c.Str("command"), "/"))
	which := strings.ToLower(strings.TrimPrefix(c.Str("alias"), "/"))
	save := func(what string, fn func(g *GuildConfig) error) error {
		if _, err := b.editConfig(c, what, fn); err != nil {
			return err
		}
		go b.registerGuild(c.Guild)
		return nil
	}
	switch c.Sub {
	case "list":
		if len(g.Aliases) == 0 {
			return c.Info("No aliases yet. Add one with `/alias add`, or `/alias defaults` for the usual ones.")
		}
		var lines []string
		for _, a := range g.Aliases {
			lines = append(lines, fmt.Sprintf("`/%s` → `/%s` (%s)", a.Name, a.Target, onOff(a.Enabled)))
		}
		return c.Reply(Embed(colDark, "Aliases", strings.Join(lines, "\n")+"\n\nAliases work as slash commands and message commands, with the same permissions as the command."), true)
	case "add":
		if why := checkAlias(b.reg, g.Aliases, name, target); why != "" {
			return c.Fail(why)
		}
		if err := save(fmt.Sprintf("Added alias /%s → /%s", name, target), func(g *GuildConfig) error {
			g.Aliases = append(g.Aliases, Alias{Name: name, Target: target, Enabled: true})
			return nil
		}); err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Added `/%s` → `/%s`. It can take a minute to show up.", name, target))
	case "edit":
		var cur *Alias
		for i := range g.Aliases {
			if g.Aliases[i].Name == which {
				cur = &g.Aliases[i]
			}
		}
		if cur == nil {
			return c.Fail("There's no alias /" + which + ".")
		}
		newName, newTarget := orStr(name, cur.Name), orStr(target, cur.Target)
		others := []Alias{}
		for _, a := range g.Aliases {
			if a.Name != which {
				others = append(others, a)
			}
		}
		if why := checkAlias(b.reg, others, newName, newTarget); why != "" {
			return c.Fail(why)
		}
		if err := save(fmt.Sprintf("Changed alias /%s to /%s → /%s", which, newName, newTarget), func(g *GuildConfig) error {
			for i := range g.Aliases {
				if g.Aliases[i].Name == which {
					g.Aliases[i].Name, g.Aliases[i].Target = newName, newTarget
				}
			}
			return nil
		}); err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("`/%s` → `/%s`.", newName, newTarget))
	case "remove", "toggle":
		found := false
		if err := save(c.Sub+" alias /"+which, func(g *GuildConfig) error {
			out := g.Aliases[:0]
			for _, a := range g.Aliases {
				if a.Name == which {
					found = true
					if c.Sub == "remove" {
						continue
					}
					a.Enabled = !a.Enabled
				}
				out = append(out, a)
			}
			g.Aliases = out
			return nil
		}); err != nil {
			return err
		}
		if !found {
			return c.Fail("There's no alias /" + which + ".")
		}
		return c.Ok("Done.")
	case "defaults":
		var added []string
		if err := save("Added default aliases", func(g *GuildConfig) error {
			for _, a := range DefaultAliases {
				if checkAlias(b.reg, g.Aliases, a.Name, a.Target) == "" {
					g.Aliases = append(g.Aliases, a)
					added = append(added, "/"+a.Name+" → /"+a.Target)
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if len(added) == 0 {
			return c.Info("The usual aliases are already there.")
		}
		return c.Ok("Added: " + strings.Join(added, ", "))
	}
	return nil
}

// checkPrefix: 1-5 characters, no spaces, and not something that would catch normal chat.
func checkPrefix(p string) error {
	if len([]rune(p)) > 5 || strings.ContainsAny(p, " \n\t") {
		return fmt.Errorf("the prefix should be 1-5 characters with no spaces")
	}
	if strings.HasPrefix(p, "<") || strings.HasPrefix(p, "/") {
		return fmt.Errorf("the prefix can't start with < or / (those are mentions and Discord's own commands)")
	}
	return nil
}
