package main

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Custom commands: admins make their own message commands (",rules", ",ip"), with variables,
// embed replies, aliases, role/channel restrictions and cooldowns. They run through the same
// prefix/mention handling as built-in commands and can't take a built-in command's name.

type CustomCommand struct {
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Response string   `json:"response"`
	Embed    bool     `json:"embed"`
	Title    string   `json:"title"`
	Roles    []string `json:"roles"`    // only members with one of these (empty = everyone)
	Channels []string `json:"channels"` // only in these channels (empty = anywhere)
	Cooldown int      `json:"cooldown"` // seconds per person
	Delete   bool     `json:"delete"`   // delete the message that ran it
	Enabled  bool     `json:"enabled"`
}

var reRandom = regexp.MustCompile(`\{random:([^{}]+)\}`)

// richVars are the variables custom commands and autoresponders can use.
func (b *Bot) richVars(guild, channel string, u *discordgo.User, args []string) map[string]string {
	g := b.cfg.get(guild)
	v := b.helpVars(g, u.ID)
	v["user"] = u.Username
	v["user.name"] = u.Username
	v["user.display"] = orStr(u.GlobalName, u.Username)
	v["mention"] = u.Mention()
	v["user.mention"] = u.Mention()
	v["user.id"] = u.ID
	v["user.avatar"] = u.AvatarURL("512")
	v["channel"] = "<#" + channel + ">"
	v["channel.id"] = channel
	v["date"] = time.Now().UTC().Format("Jan 2, 2006")
	v["args"] = strings.Join(args, " ")
	for i := 0; i < 9; i++ {
		v[fmt.Sprintf("arg%d", i+1)] = ""
		if i < len(args) {
			v[fmt.Sprintf("arg%d", i+1)] = args[i]
		}
	}
	if gg, err := b.S.State.Guild(guild); err == nil {
		v["server"] = gg.Name
		v["server.name"] = gg.Name
		v["server.id"] = gg.ID
		v["server.members"] = commas(gg.MemberCount)
		v["count"] = commas(gg.MemberCount)
	}
	return v
}

// renderTemplate fills variables and picks {random:a|b|c}.
func renderTemplate(text string, vars map[string]string) string {
	text = reRandom.ReplaceAllStringFunc(text, func(m string) string {
		opts := strings.Split(reRandom.FindStringSubmatch(m)[1], "|")
		return strings.TrimSpace(opts[rand.Intn(len(opts))])
	})
	return fillTemplate(text, vars)
}

func findCustom(g GuildConfig, name string) *CustomCommand {
	name = strings.ToLower(name)
	for i := range g.CustomCmds {
		c := &g.CustomCmds[i]
		if c.Name == name || contains(c.Aliases, name) {
			return c
		}
	}
	return nil
}

var reCustomName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// checkCustomName: a free name that isn't a built-in command, alias or shortcut.
func (b *Bot) checkCustomName(g GuildConfig, name, except string) string {
	if !reCustomName.MatchString(name) {
		return "Names are 1-32 lowercase letters, numbers, - or _."
	}
	if b.reg.Get(name) != nil || messageShortcuts[name] != "" {
		return "That's a built-in command's name."
	}
	for _, a := range g.Aliases {
		if a.Name == name {
			return "That's already an alias of /" + a.Target + "."
		}
	}
	if c := findCustom(g, name); c != nil && c.Name != except {
		return "There's already a custom command called that."
	}
	return ""
}

// runCustom runs a custom command from a message. True if it was one.
func (b *Bot) runCustom(m *discordgo.Message, g GuildConfig, name string, args []string) bool {
	cc := findCustom(g, name)
	if cc == nil || !cc.Enabled {
		return false
	}
	if len(cc.Channels) > 0 && !contains(cc.Channels, m.ChannelID) && !contains(cc.Channels, b.parentOf(m.ChannelID)) {
		return true // not here: stay quiet
	}
	if len(cc.Roles) > 0 && !b.isStaff(m.GuildID, m.ChannelID, m.Member) {
		ok := false
		if m.Member != nil {
			for _, r := range m.Member.Roles {
				if contains(cc.Roles, r) {
					ok = true
				}
			}
		}
		if !ok {
			return true
		}
	}
	if cc.Cooldown > 0 && b.cd.hit("cc"+m.GuildID+cc.Name+m.Author.ID, time.Duration(cc.Cooldown)*time.Second) > 0 {
		return true
	}
	text := renderTemplate(cc.Response, b.richVars(m.GuildID, m.ChannelID, m.Author, args))
	ms := &discordgo.MessageSend{AllowedMentions: &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeUsers}}}
	if cc.Embed {
		ms.Embeds = []*discordgo.MessageEmbed{Embed(colLune, renderTemplate(cc.Title, b.richVars(m.GuildID, m.ChannelID, m.Author, args)), trunc(text, 4000))}
	} else {
		ms.Content = trunc(text, 2000)
	}
	if !cc.Delete {
		ms.Reference = &discordgo.MessageReference{MessageID: m.ID, ChannelID: m.ChannelID, GuildID: m.GuildID, FailIfNotExists: new(bool)}
	}
	if _, err := b.S.ChannelMessageSendComplex(m.ChannelID, ms); err == nil {
		b.stat(m.GuildID, "custom_commands", 1)
	}
	if cc.Delete {
		b.msgs.markBotDeleted(m.ID, "custom command")
		_ = b.S.ChannelMessageDelete(m.ChannelID, m.ID)
	}
	return true
}

func (b *Bot) customCommand() *Command {
	name := func(req bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "name", Description: "The command's name", Required: req, Autocomplete: true}
	}
	b.modals["cc"] = b.customForm
	return &Command{Name: "customcommand", Desc: "Make your own commands (,rules, ,ip...) with variables and embeds", Category: "Setup", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("add", "Make a command (leave the reply out to write it in a form)", optStr("name", "Its name, e.g. rules", true),
				optStr("response", "What it says. Variables: {user} {mention} {server} {channel} {args} {random:a|b}", false),
				optBool("embed", "Reply with an embed", false), optStr("title", "Embed title", false)),
			sub("edit", "Change a command's reply (opens a form)", name(true)),
			sub("delete", "Delete a command", name(true)),
			sub("list", "List the custom commands"),
			sub("info", "Show a command's settings", name(true)),
			sub("alias", "Add or remove another name for a command", name(true), optStr("alias", "The other name", true)),
			sub("restrict", "Limit a command to a role or channel (again to undo)", name(true), optRole("role", "Only members with this role", false), optChan("channel", "Only in this channel", false)),
			sub("options", "Cooldown, embed and other options", name(true), optInt("cooldown", "Seconds per person", false, 0, 86400),
				optBool("embed", "Reply with an embed", false), optBool("delete", "Delete the message that ran it", false), optBool("enabled", "On", false)),
		},
		Run: b.cmdCustom}
}

func (b *Bot) cmdCustom(c *Ctx) error {
	g := c.Cfg()
	n := strings.ToLower(strings.TrimPrefix(c.Str("name"), g.Prefix))
	switch c.Sub {
	case "add":
		if why := b.checkCustomName(g, n, ""); why != "" {
			return c.Fail(why)
		}
		if len(g.CustomCmds) >= 100 {
			return c.Fail("A server can have up to 100 custom commands.")
		}
		resp := c.Str("response")
		if resp == "" {
			return c.Modal("cc:new:"+n, "New command: "+g.Prefix+n, ti("title", "Embed title (leave empty for a plain reply)", c.Str("title"), false, false, 200),
				ti("response", "Reply", "", true, true, 2000))
		}
		cc := CustomCommand{Name: n, Response: resp, Embed: c.Bool("embed", false), Title: c.Str("title"), Enabled: true}
		if _, err := b.editConfig(c, "Added custom command "+n, func(g *GuildConfig) error { g.CustomCmds = append(g.CustomCmds, cc); return nil }); err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Made `%s%s`.", g.Prefix, n))
	case "list":
		if len(g.CustomCmds) == 0 {
			return c.Info("No custom commands yet. Make one with `/customcommand add`.")
		}
		var lines []string
		for _, cc := range g.CustomCmds {
			extra := ""
			if len(cc.Aliases) > 0 {
				extra = " (also " + strings.Join(cc.Aliases, ", ") + ")"
			}
			if !cc.Enabled {
				extra += " · off"
			}
			lines = append(lines, fmt.Sprintf("`%s%s`%s: %s", g.Prefix, cc.Name, extra, trunc(strings.ReplaceAll(cc.Response, "\n", " "), 60)))
		}
		return c.Reply(Embed(colLune, fmt.Sprintf("Custom commands (%d)", len(g.CustomCmds)), trunc(strings.Join(lines, "\n"), 4000)), true)
	}
	cc := findCustom(g, n)
	if cc == nil {
		return c.Fail("There's no custom command called that.")
	}
	n = cc.Name
	switch c.Sub {
	case "edit":
		return c.Modal("cc:edit:"+n, "Edit "+g.Prefix+n, ti("title", "Embed title (leave empty for a plain reply)", cc.Title, false, false, 200),
			ti("response", "Reply", cc.Response, true, true, 2000))
	case "info":
		e := Embed(colLune, g.Prefix+cc.Name, "```\n"+trunc(cc.Response, 1500)+"\n```")
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Aliases", Value: orStr(strings.Join(cc.Aliases, ", "), "none"), Inline: true},
			{Name: "Embed", Value: onOff(cc.Embed), Inline: true},
			{Name: "Cooldown", Value: fmt.Sprintf("%ds", cc.Cooldown), Inline: true},
			{Name: "Roles", Value: orStr(roleList(cc.Roles), "everyone"), Inline: true},
			{Name: "Channels", Value: orStr(chanList(cc.Channels), "anywhere"), Inline: true},
			{Name: "On", Value: onOff(cc.Enabled), Inline: true},
		}
		return c.Reply(e, true)
	}
	var msg string
	_, err := b.editConfig(c, c.Sub+" custom command "+n, func(g *GuildConfig) error {
		for i := range g.CustomCmds {
			x := &g.CustomCmds[i]
			if x.Name != n {
				continue
			}
			switch c.Sub {
			case "delete":
				g.CustomCmds = append(g.CustomCmds[:i], g.CustomCmds[i+1:]...)
				msg = "Deleted `" + n + "`."
			case "alias":
				a := strings.ToLower(c.Str("alias"))
				if contains(x.Aliases, a) {
					x.Aliases = remove(x.Aliases, a)
					msg = "Removed the alias `" + a + "`."
				} else {
					if why := b.checkCustomName(*g, a, ""); why != "" {
						return fmt.Errorf("%s", strings.TrimSuffix(why, "."))
					}
					x.Aliases = append(x.Aliases, a)
					msg = fmt.Sprintf("`%s%s` now runs `%s`.", g.Prefix, a, n)
				}
			case "restrict":
				if r := c.RoleOpt("role"); r != "" {
					x.Roles = toggle(x.Roles, r)
				}
				if ch := c.ChannelOpt("channel"); ch != "" {
					x.Channels = toggle(x.Channels, ch)
				}
				msg = fmt.Sprintf("Roles: %s. Channels: %s.", orStr(roleList(x.Roles), "everyone"), orStr(chanList(x.Channels), "anywhere"))
			case "options":
				if c.Has("cooldown") {
					x.Cooldown = c.Int("cooldown", 0)
				}
				if c.Has("embed") {
					x.Embed = c.Bool("embed", false)
				}
				if c.Has("delete") {
					x.Delete = c.Bool("delete", false)
				}
				if c.Has("enabled") {
					x.Enabled = c.Bool("enabled", true)
				}
				msg = "Saved."
			}
			return nil
		}
		return fmt.Errorf("that command doesn't exist anymore")
	})
	if err != nil {
		return c.Fail(capFirst(err.Error()) + ".")
	}
	return c.Ok(msg)
}

func (b *Bot) customForm(c *Ctx, args []string, f map[string]string) error {
	if !b.isAdminCtx(c) || len(args) != 2 {
		return c.Fail("You don't have permission to do that.")
	}
	n := args[1]
	_, err := b.editConfig(c, "Saved custom command "+n, func(g *GuildConfig) error {
		if args[0] == "new" {
			if why := b.checkCustomName(*g, n, ""); why != "" {
				return fmt.Errorf("%s", strings.TrimSuffix(why, "."))
			}
			g.CustomCmds = append(g.CustomCmds, CustomCommand{Name: n, Response: f["response"], Title: f["title"], Embed: f["title"] != "", Enabled: true})
			return nil
		}
		for i := range g.CustomCmds {
			if g.CustomCmds[i].Name == n {
				g.CustomCmds[i].Response, g.CustomCmds[i].Title = f["response"], f["title"]
				if f["title"] != "" {
					g.CustomCmds[i].Embed = true
				}
				return nil
			}
		}
		return fmt.Errorf("that command doesn't exist anymore")
	})
	if err != nil {
		return c.Fail(capFirst(err.Error()) + ".")
	}
	return c.Ok(fmt.Sprintf("Saved `%s%s`.", c.Cfg().Prefix, n))
}

func chanList(ids []string) string {
	var out []string
	for _, id := range ids {
		out = append(out, "<#"+id+">")
	}
	return strings.Join(out, " ")
}
