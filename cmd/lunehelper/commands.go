package main

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Every command is defined once (a Command) and runs the same way whether it came in as a slash
// command, a message command ("!warn @user spam", "@Lune av") or an alias of either.

// Permission levels, lowest to highest.
const (
	PermEveryone = "everyone"
	PermStaff    = "staff"
	PermAdmin    = "admin"
	PermOff      = "off" // disabled by an admin
)

var permRank = map[string]int{PermEveryone: 0, PermStaff: 1, PermAdmin: 2}

type Command struct {
	Name      string
	Desc      string
	Category  string // shown in /help
	Perm      string // default level; admins can raise it (never lower it below staff for staff commands)
	Options   []*discordgo.ApplicationCommandOption
	Run       func(c *Ctx) error
	Prefix    bool // also usable as a message command
	Cooldown  int  // default seconds per user (0 = none)
	Protected bool // can't be aliased, disabled or given a lower level (config, setup...)
}

// Ctx is one run of a command.
type Ctx struct {
	B        *Bot
	S        *discordgo.Session
	Cmd      *Command
	Guild    string
	Channel  string
	User     *discordgo.User
	Member   *discordgo.Member
	I        *discordgo.InteractionCreate // slash command / component / modal (nil for message commands)
	M        *discordgo.Message           // message command (nil for slash commands)
	Sub      string                       // subcommand
	opts     map[string]any
	replied  bool
	deferred bool
	mu       sync.Mutex
}

func (c *Ctx) Cfg() GuildConfig { return c.B.cfg.get(c.Guild) }

// option getters ------------------------------------------------------------

func (c *Ctx) Str(name string) string {
	if v, ok := c.opts[name].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func (c *Ctx) Int(name string, def int) int {
	switch v := c.opts[name].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return def
}

func (c *Ctx) Bool(name string, def bool) bool {
	if v, ok := c.opts[name].(bool); ok {
		return v
	}
	return def
}

func (c *Ctx) Has(name string) bool { _, ok := c.opts[name]; return ok }

// UserOpt resolves a user option (a mention, an ID or a slash user).
func (c *Ctx) UserOpt(name string) *discordgo.User {
	switch v := c.opts[name].(type) {
	case *discordgo.User:
		return v
	case string:
		if u, err := c.S.User(v); err == nil {
			return u
		}
	}
	return nil
}

func (c *Ctx) ChannelOpt(name string) string { s, _ := c.opts[name].(string); return s }
func (c *Ctx) RoleOpt(name string) string    { s, _ := c.opts[name].(string); return s }

func (c *Ctx) Attachment(name string) *discordgo.MessageAttachment {
	a, _ := c.opts[name].(*discordgo.MessageAttachment)
	return a
}

// replies -------------------------------------------------------------------

// Reply answers the command. Private replies are only visible to the user for slash commands; for
// message commands they're sent normally (Discord has no private replies to messages).
func (c *Ctx) Reply(e *discordgo.MessageEmbed, private bool, comps ...discordgo.MessageComponent) error {
	return c.send(&discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{e}, Components: comps}, private)
}

func (c *Ctx) Text(text string, private bool) error {
	return c.send(&discordgo.InteractionResponseData{Content: text, AllowedMentions: &discordgo.MessageAllowedMentions{}}, private)
}

func (c *Ctx) Ok(text string) error   { return c.Reply(Embed(colGood, "", text), true) }
func (c *Ctx) Fail(text string) error { return c.Reply(Embed(colBad, "", text), true) }
func (c *Ctx) Info(text string) error { return c.Reply(Embed(colDark, "", text), true) }

func (c *Ctx) send(d *discordgo.InteractionResponseData, private bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d.AllowedMentions == nil {
		d.AllowedMentions = &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeUsers}}
	}
	if c.I != nil {
		if private {
			d.Flags |= discordgo.MessageFlagsEphemeral
		}
		var err error
		switch {
		case c.deferred && !c.replied:
			_, err = c.S.FollowupMessageCreate(c.I.Interaction, true, &discordgo.WebhookParams{Content: d.Content, Embeds: d.Embeds, Components: d.Components, Flags: d.Flags, AllowedMentions: d.AllowedMentions})
		case c.replied:
			_, err = c.S.FollowupMessageCreate(c.I.Interaction, true, &discordgo.WebhookParams{Content: d.Content, Embeds: d.Embeds, Components: d.Components, Flags: d.Flags, AllowedMentions: d.AllowedMentions})
		default:
			err = c.S.InteractionRespond(c.I.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: d})
		}
		c.replied = true
		return err
	}
	ms := &discordgo.MessageSend{Content: d.Content, Embeds: d.Embeds, Components: d.Components, AllowedMentions: d.AllowedMentions}
	if c.M != nil {
		ms.Reference = &discordgo.MessageReference{MessageID: c.M.ID, ChannelID: c.M.ChannelID, GuildID: c.Guild, FailIfNotExists: new(bool)}
	}
	_, err := c.S.ChannelMessageSendComplex(c.Channel, ms)
	c.replied = true
	return err
}

// Defer tells Discord a slow command is working on it (it must answer within 3 seconds).
func (c *Ctx) Defer(private bool) {
	if c.I == nil || c.deferred || c.replied {
		return
	}
	d := &discordgo.InteractionResponseData{}
	if private {
		d.Flags = discordgo.MessageFlagsEphemeral
	}
	if c.S.InteractionRespond(c.I.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource, Data: d}) == nil {
		c.deferred = true
	}
}

// Modal opens a form (slash commands and buttons only).
func (c *Ctx) Modal(id, title string, inputs ...discordgo.TextInput) error {
	if c.I == nil {
		return errors.New("this needs the slash command version (forms only open from slash commands and buttons)")
	}
	var rows []discordgo.MessageComponent
	for i := range inputs {
		rows = append(rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{inputs[i]}})
	}
	c.replied = true
	return c.S.InteractionRespond(c.I.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{CustomID: id, Title: title, Components: rows}})
}

// Update edits the message a button/select is on.
func (c *Ctx) Update(e *discordgo.MessageEmbed, comps ...discordgo.MessageComponent) error {
	if c.I == nil {
		return nil
	}
	c.replied = true
	d := &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{e}, Components: comps}
	if comps == nil {
		d.Components = []discordgo.MessageComponent{}
	}
	err := c.S.InteractionRespond(c.I.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseUpdateMessage, Data: d})
	if err != nil {
		log.Printf("Discord refused an update (%s): %v", c.I.MessageComponentData().CustomID, err)
	}
	return err
}

// Registry -----------------------------------------------------------------

type Registry struct {
	list []*Command
	by   map[string]*Command
}

func (r *Registry) Add(cmds ...*Command) {
	if r.by == nil {
		r.by = map[string]*Command{}
	}
	for _, c := range cmds {
		if c.Perm == "" {
			c.Perm = PermEveryone
		}
		c.Prefix = true // every command also works as a message command (",purge 10", "@Lune warn @x spam")
		if _, dup := r.by[c.Name]; dup {
			panic("duplicate command " + c.Name)
		}
		r.list = append(r.list, c)
		r.by[c.Name] = c
	}
}

func (r *Registry) Get(name string) *Command { return r.by[name] }

func (r *Registry) Sorted() []*Command {
	out := append([]*Command(nil), r.list...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Alias is an extra name for a command (both "/whois" and "!whois").
type Alias struct {
	Name    string `json:"name"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
}

var reCmdName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// checkAlias says why an alias can't be added (empty if it can).
func checkAlias(r *Registry, aliases []Alias, name, target string) string {
	name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	target = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(target), "/"))
	if !reCmdName.MatchString(name) {
		return "Alias names are 1-32 lowercase letters, numbers, - or _."
	}
	t := r.Get(target)
	if t == nil {
		return "There's no /" + target + " command."
	}
	if t.Protected {
		return "/" + target + " can't have aliases."
	}
	if r.Get(name) != nil {
		return "/" + name + " is already a command."
	}
	for _, a := range aliases {
		if a.Name == name {
			return "/" + name + " is already an alias of /" + a.Target + "."
		}
	}
	return ""
}

// Resolve turns a name (a command or an enabled alias) into its command.
func (r *Registry) Resolve(name string, aliases []Alias) *Command {
	name = strings.ToLower(name)
	if c := r.Get(name); c != nil {
		return c
	}
	for _, a := range aliases {
		if a.Enabled && a.Name == name {
			return r.Get(a.Target)
		}
	}
	return nil
}

// Slash builds the application commands for a server: every command (except disabled ones) plus
// an alias for each enabled alias, each a copy of its command under the new name.
func (r *Registry) Slash(g GuildConfig) []*discordgo.ApplicationCommand {
	var out []*discordgo.ApplicationCommand
	mk := func(name string, c *Command) *discordgo.ApplicationCommand {
		ac := &discordgo.ApplicationCommand{Name: name, Description: c.Desc, Options: c.Options}
		dm := false
		ac.DMPermission = &dm
		switch levelFor(g, c) {
		case PermAdmin:
			p := int64(discordgo.PermissionManageGuild)
			ac.DefaultMemberPermissions = &p
		case PermStaff:
			p := int64(discordgo.PermissionModerateMembers)
			ac.DefaultMemberPermissions = &p
		}
		return ac
	}
	for _, c := range r.Sorted() {
		if levelFor(g, c) == PermOff {
			continue
		}
		out = append(out, mk(c.Name, c))
	}
	for _, a := range g.Aliases {
		if c := r.Get(a.Target); a.Enabled && c != nil && levelFor(g, c) != PermOff && len(out) < 100 {
			ac := mk(a.Name, c)
			ac.Description = trunc("Alias of /"+c.Name+": "+c.Desc, 100)
			out = append(out, ac)
		}
	}
	if len(out) > 100 { // Discord's limit per server
		out = out[:100]
	}
	// right-click menus on a member (these don't count toward the 100)
	for name := range contextMenus {
		out = append(out, &discordgo.ApplicationCommand{Name: name, Type: discordgo.UserApplicationCommand})
	}
	out = append(out, &discordgo.ApplicationCommand{Name: "Translate to English", Type: discordgo.MessageApplicationCommand})
	return out
}

// contextMenus: right-click → Apps entries on a member, and the command each runs on them.
var contextMenus = map[string]string{"Avatar": "avatar", "User info": "userinfo", "Banner": "banner"}

// levelFor is the level a command needs in this server: its default, raised (never lowered for
// staff/admin commands) by the server's settings, or "off".
func levelFor(g GuildConfig, c *Command) string {
	lv := c.Perm
	if o, ok := g.CmdPerms[c.Name]; ok && !c.Protected {
		if o == PermOff {
			return PermOff
		}
		if permRank[o] > permRank[lv] || c.Perm == PermEveryone {
			lv = o
		}
	}
	return lv
}

// Message commands ---------------------------------------------------------

var (
	reUserMention = regexp.MustCompile(`^<@!?(\d{15,21})>$`)
	reRoleMention = regexp.MustCompile(`^<@&(\d{15,21})>$`)
	reChanMention = regexp.MustCompile(`^<#(\d{15,21})>$`)
	reID          = regexp.MustCompile(`^\d{15,21}$`)
)

// parseArgs fills a command's options from the words after a message command, in order: users,
// channels and roles accept mentions or IDs, numbers and yes/no are parsed, and the last text
// option takes the rest of the line.
func parseArgs(opts []*discordgo.ApplicationCommandOption, words []string) (map[string]any, string, error) {
	return parseArgsWith(opts, words, nil)
}

// lookupFunc finds a member ("user"), role ("role") or channel ("channel") by name in the server.
// It returns the one match's ID, or "" and the IDs of everything that matched equally well (so the
// person can pick: nothing is ever chosen at random). A kind ending in "=" wants exact names only.
type lookupFunc func(kind, text string) (string, []string)

// ambiguousErr: a name matched several members/roles/channels; the caller offers a menu.
type ambiguousErr struct {
	Kind, Text string
	IDs        []string
}

func (e *ambiguousErr) Error() string {
	return fmt.Sprintf("%q matches more than one %s", e.Text, strings.TrimSuffix(e.Kind, "="))
}

// parseArgsWith is parseArgs that can also find people and roles by name ("robmyblox", "Bob",
// "mod", "Bee Expert"), not just by mention or ID.
func parseArgsWith(opts []*discordgo.ApplicationCommandOption, words []string, lookup lookupFunc) (map[string]any, string, error) {
	out := map[string]any{}
	sub := ""
	if len(opts) > 0 && opts[0].Type == discordgo.ApplicationCommandOptionSubCommand {
		if len(words) == 0 {
			return nil, "", fmt.Errorf("pick one: %s", subNames(opts))
		}
		for _, o := range opts {
			if strings.EqualFold(o.Name, words[0]) {
				sub = o.Name
				opts = o.Options
				words = words[1:]
				break
			}
		}
		if sub == "" {
			return nil, "", fmt.Errorf("pick one: %s", subNames(opts))
		}
	}
	for i, o := range opts {
		if len(words) == 0 {
			if o.Required {
				return nil, sub, fmt.Errorf("missing %s", o.Name)
			}
			continue
		}
		w := words[0]
		switch o.Type {
		case discordgo.ApplicationCommandOptionUser, discordgo.ApplicationCommandOptionMentionable:
			if m := reUserMention.FindStringSubmatch(w); m != nil {
				out[o.Name] = m[1]
			} else if reID.MatchString(w) {
				out[o.Name] = w
			} else if id, n, amb := lookupWords(lookup, "user", words, len(opts)-i-1, o.Required); id != "" {
				out[o.Name] = id // a username, display name or nickname (up to 4 words)
				words = words[n:]
				continue
			} else if amb != nil {
				return nil, sub, amb
			} else if o.Required {
				if lookup != nil {
					return nil, sub, fmt.Errorf("I couldn't find a member called %q (try their @mention, username or ID)", w)
				}
				return nil, sub, fmt.Errorf("%s should be a mention or a user ID", o.Name)
			} else {
				continue // optional user not given: the word belongs to the next option
			}
		case discordgo.ApplicationCommandOptionChannel:
			if m := reChanMention.FindStringSubmatch(w); m != nil {
				out[o.Name] = m[1]
			} else if reID.MatchString(w) {
				out[o.Name] = w
			} else if id, n, amb := lookupWords(lookup, "channel", words, len(opts)-i-1, o.Required); id != "" {
				out[o.Name] = id // a channel name, with or without #
				words = words[n:]
				continue
			} else if amb != nil {
				return nil, sub, amb
			} else if o.Required {
				if lookup != nil {
					return nil, sub, fmt.Errorf("I couldn't find a channel called %q", w)
				}
				return nil, sub, fmt.Errorf("%s should be a #channel", o.Name)
			} else {
				continue
			}
		case discordgo.ApplicationCommandOptionRole:
			if m := reRoleMention.FindStringSubmatch(w); m != nil {
				out[o.Name] = m[1]
			} else if reID.MatchString(w) {
				out[o.Name] = w
			} else if id, n, amb := lookupWords(lookup, "role", words, len(opts)-i-1, o.Required); id != "" {
				out[o.Name] = id // a role name, which can be several words
				words = words[n:]
				continue
			} else if amb != nil {
				return nil, sub, amb
			} else if o.Required {
				if lookup != nil {
					return nil, sub, fmt.Errorf("I couldn't find a role called %q", strings.Join(words, " "))
				}
				return nil, sub, fmt.Errorf("%s should be a @role", o.Name)
			} else {
				continue
			}
		case discordgo.ApplicationCommandOptionInteger, discordgo.ApplicationCommandOptionNumber:
			n, err := strconv.Atoi(w)
			if err != nil {
				if o.Required {
					return nil, sub, fmt.Errorf("%s should be a number", o.Name)
				}
				continue
			}
			out[o.Name] = n
		case discordgo.ApplicationCommandOptionBoolean:
			switch strings.ToLower(w) {
			case "yes", "y", "true", "on", "1":
				out[o.Name] = true
			case "no", "n", "false", "off", "0":
				out[o.Name] = false
			default:
				continue
			}
		case discordgo.ApplicationCommandOptionAttachment:
			continue // attachments come from the message itself
		default: // text: the last option, if it's text, takes the rest of the line
			last := i == len(opts)-1
			if last {
				out[o.Name] = strings.Join(words, " ")
				words = nil
				continue
			}
			out[o.Name] = w
		}
		words = words[1:]
	}
	return out, sub, nil
}

// lookupWords tries the longest run of words (up to 4, or all that's left for the last option)
// that names one member, role or channel. It returns the ID and how many words it used, or the
// longest ambiguous match.
func lookupWords(lookup lookupFunc, kind string, words []string, after int, required bool) (string, int, *ambiguousErr) {
	if lookup == nil || len(words) == 0 {
		return "", 0, nil
	}
	most := min(len(words), 4)
	if after == 0 {
		most = len(words) // the last option can use the rest of the line
	}
	if !required {
		kind += "=" // an optional one could just as well be the next option's text: exact names only
	}
	var amb *ambiguousErr
	for n := most; n >= 1; n-- {
		text := strings.Join(words[:n], " ")
		id, cands := lookup(kind, text)
		if id != "" {
			return id, n, nil
		}
		if amb == nil && len(cands) > 1 {
			amb = &ambiguousErr{Kind: strings.TrimSuffix(kind, "="), Text: text, IDs: cands}
		}
	}
	return "", 0, amb
}

func subNames(opts []*discordgo.ApplicationCommandOption) string {
	var n []string
	for _, o := range opts {
		n = append(n, o.Name)
	}
	return strings.Join(n, ", ")
}

// Option helpers for command definitions ------------------------------------

func optUser(name, desc string, req bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionUser, Name: name, Description: desc, Required: req}
}
func optStr(name, desc string, req bool, choices ...string) *discordgo.ApplicationCommandOption {
	o := &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: name, Description: desc, Required: req}
	for _, ch := range choices {
		parts := strings.SplitN(ch, "=", 2)
		if len(parts) == 1 {
			parts = append(parts, parts[0])
		}
		o.Choices = append(o.Choices, &discordgo.ApplicationCommandOptionChoice{Name: parts[1], Value: parts[0]})
	}
	return o
}
func optInt(name, desc string, req bool, min, max float64) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionInteger, Name: name, Description: desc, Required: req, MinValue: &min, MaxValue: max}
}
func optBool(name, desc string, req bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: name, Description: desc, Required: req}
}
func optChan(name, desc string, req bool, types ...discordgo.ChannelType) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionChannel, Name: name, Description: desc, Required: req, ChannelTypes: types}
}
func optRole(name, desc string, req bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionRole, Name: name, Description: desc, Required: req}
}
func optFile(name, desc string, req bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionAttachment, Name: name, Description: desc, Required: req}
}
func sub(name, desc string, opts ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: desc, Options: opts}
}

// Cooldowns ------------------------------------------------------------------

type cooldowns struct {
	mu sync.Mutex
	m  map[string]time.Time
}

// hit says how long is left if key was used within d, and starts the cooldown otherwise.
func (c *cooldowns) hit(key string, d time.Duration) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]time.Time{}
	}
	now := time.Now()
	if t, ok := c.m[key]; ok && now.Sub(t) < d {
		return d - now.Sub(t)
	}
	c.m[key] = now
	if len(c.m) > 20000 { // forget old entries now and then
		for k, t := range c.m {
			if now.Sub(t) > time.Hour {
				delete(c.m, k)
			}
		}
	}
	return 0
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}
