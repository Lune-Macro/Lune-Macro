package main

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Bot ties everything together: the Discord session, the database, every server's config and the
// command registry.
type Bot struct {
	S           *discordgo.Session
	st          *Store
	cfg         *configs
	reg         *Registry
	cd          cooldowns // command cooldowns
	hcd         cooldowns // help detection cooldowns
	start       time.Time
	dir         string // where the database, backups and logs live
	feedChannel string // fallback channel for new-version posts (from lunehelper.json)

	comps  map[string]func(c *Ctx, args []string) error // buttons/selects by custom ID prefix
	modals map[string]func(c *Ctx, args []string, f map[string]string) error

	msgs  *msgCache         // recent messages, for delete/edit logs
	am    *amState          // automod counters
	regMu sync.Mutex        // command registration
	regd  map[string]string // guild -> hash of the commands last registered

	hooks []any // every event handler, so tests can feed events through them

	hmem *helpMemory // help detection's conversation memory
}

// on registers an event handler with the session (and remembers it for tests).
func (b *Bot) on(h any) {
	b.hooks = append(b.hooks, h)
	b.S.AddHandler(h)
}

func NewBot(s *discordgo.Session, st *Store, dir string) *Bot {
	b := &Bot{S: s, st: st, cfg: &configs{m: map[string]*GuildConfig{}, st: st}, reg: &Registry{}, start: time.Now(), dir: dir,
		comps: map[string]func(*Ctx, []string) error{}, modals: map[string]func(*Ctx, []string, map[string]string) error{},
		msgs: newMsgCache(5000), am: newAMState(), regd: map[string]string{}, hmem: newHelpMemory()}
	b.addCommands()
	return b
}

// safe runs fn and turns a panic into a logged error, so one bad event can't take the bot down.
func (b *Bot) safe(what, guild string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in %s: %v\n%s", what, r, debug.Stack())
			if guild != "" {
				b.botLog(guild, colBad, "Error", fmt.Sprintf("Something went wrong in %s: `%v`", what, r))
			}
		}
	}()
	fn()
}

// Wire registers every event handler.
func (b *Bot) Wire() {
	b.on(func(s *discordgo.Session, r *discordgo.Ready) {
		log.Printf("connected as %s to %d servers", r.User.Username, len(r.Guilds))
		_ = s.UpdateCustomStatus("lune-macro.github.io")
	})
	b.on(func(s *discordgo.Session, g *discordgo.GuildCreate) {
		go b.safe("registering commands", g.ID, func() { b.registerGuild(g.ID) })
		// ask for the full member list (for /membercount, /roleinfo and member logs)
		_ = s.RequestGuildMembers(g.ID, "", 0, "", false)
	})
	b.on(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		b.safe("an interaction", i.GuildID, func() { b.onInteraction(i) })
	})
	b.on(func(s *discordgo.Session, m *discordgo.MessageCreate) {
		b.safe("a message", m.GuildID, func() { b.onMessage(m.Message) })
	})
	b.wireLogs()
	b.wireWelcome()
	b.wireStarboard()
	b.wireSecurity()
	b.wireReactionRoles()
	b.wireVoice()
	b.wireGuildLog()
}

// registerGuild puts the server's slash commands (and aliases) on Discord, only when they changed.
func (b *Bot) registerGuild(guild string) {
	b.regMu.Lock()
	defer b.regMu.Unlock()
	cmds := b.reg.Slash(b.cfg.get(guild))
	sig := commandsSig(cmds)
	if b.regd[guild] == sig {
		return
	}
	if _, err := b.S.ApplicationCommandBulkOverwrite(b.S.State.User.ID, guild, cmds); err != nil {
		log.Printf("couldn't register commands in %s: %v", guild, err)
		b.botLog(guild, colBad, "Couldn't register commands", err.Error())
		return
	}
	b.regd[guild] = sig
}

func commandsSig(cmds []*discordgo.ApplicationCommand) string {
	var sb strings.Builder
	for _, c := range cmds {
		sb.WriteString(c.Name)
		if c.DefaultMemberPermissions != nil {
			fmt.Fprint(&sb, *c.DefaultMemberPermissions)
		}
		sb.WriteByte(';')
	}
	return sb.String()
}

// Permissions -------------------------------------------------------------------

// memberPerms are the member's permissions in a channel (from the session's cache).
func (b *Bot) memberPerms(guild, channel string, m *discordgo.Member) int64 {
	if m == nil || m.User == nil {
		return 0
	}
	if channel != "" {
		if p, err := b.S.State.UserChannelPermissions(m.User.ID, channel); err == nil {
			return p
		}
	}
	g, err := b.S.State.Guild(guild)
	if err != nil {
		return 0
	}
	if g.OwnerID == m.User.ID {
		return discordgo.PermissionAll
	}
	var p int64
	for _, r := range g.Roles {
		if r.ID == guild || contains(m.Roles, r.ID) {
			p |= r.Permissions
		}
	}
	return p
}

// level is what a member is: admin (Manage Server or an admin role), staff (moderation
// permissions or a staff role) or everyone.
func (b *Bot) level(guild, channel string, m *discordgo.Member) string {
	if m == nil {
		return PermEveryone
	}
	g := b.cfg.get(guild)
	p := b.memberPerms(guild, channel, m)
	if p&discordgo.PermissionAdministrator != 0 || p&discordgo.PermissionManageGuild != 0 {
		return PermAdmin
	}
	for _, r := range m.Roles {
		if contains(g.AdminRoles, r) {
			return PermAdmin
		}
	}
	if p&(discordgo.PermissionModerateMembers|discordgo.PermissionKickMembers|discordgo.PermissionBanMembers|discordgo.PermissionManageMessages) != 0 {
		return PermStaff
	}
	for _, r := range m.Roles {
		if contains(g.StaffRoles, r) {
			return PermStaff
		}
	}
	return PermEveryone
}

func (b *Bot) isStaff(guild, channel string, m *discordgo.Member) bool {
	return permRank[b.level(guild, channel, m)] >= permRank[PermStaff]
}

// ignored says whether the bot should leave this message's author/channel alone entirely.
func ignored(ig Ignore, channel, parent string, m *discordgo.Member, user string) bool {
	if contains(ig.Channels, channel) || (parent != "" && contains(ig.Channels, parent)) || contains(ig.Users, user) {
		return true
	}
	if m != nil {
		for _, r := range m.Roles {
			if contains(ig.Roles, r) {
				return true
			}
		}
	}
	return false
}

// parentOf is a thread's parent channel ("" for normal channels).
func (b *Bot) parentOf(channel string) string {
	if ch, err := b.S.State.Channel(channel); err == nil && ch.IsThread() {
		return ch.ParentID
	}
	return ""
}

// Running commands ----------------------------------------------------------------

// run checks permissions and cooldowns, then runs the command.
func (b *Bot) run(c *Ctx) {
	g := c.Cfg()
	lv := levelFor(g, c.Cmd)
	if lv == PermOff {
		_ = c.Fail("That command is turned off in this server.")
		return
	}
	if permRank[b.level(c.Guild, c.Channel, c.Member)] < permRank[lv] {
		_ = c.Fail("You don't have permission to use that.")
		return
	}
	secs := c.Cmd.Cooldown
	if v, ok := g.Cooldowns[c.Cmd.Name]; ok {
		secs = v
	}
	if secs > 0 && !b.isStaff(c.Guild, c.Channel, c.Member) {
		if left := b.cd.hit(c.Guild+c.User.ID+c.Cmd.Name, time.Duration(secs)*time.Second); left > 0 {
			_ = c.Fail(fmt.Sprintf("Slow down: try again in %ds.", int(left.Seconds())+1))
			return
		}
	}
	b.stat(c.Guild, "commands", 1)
	b.stat(c.Guild, "cmd_"+c.Cmd.Name, 1)
	err := c.Cmd.Run(c)
	if err != nil {
		if !c.replied || c.deferred {
			_ = c.Fail(err.Error())
		}
		b.botLog(c.Guild, colWarn, "Command failed", fmt.Sprintf("/%s by %s in <#%s>: %s", c.Cmd.Name, userTag(c.User), c.Channel, err))
		return
	}
	b.botLogQuiet(c.Guild, "Command used", fmt.Sprintf("/%s by %s in <#%s>", c.Cmd.Name, userTag(c.User), c.Channel))
}

func (b *Bot) onInteraction(i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		if i.Type == discordgo.InteractionApplicationCommand {
			_ = b.S.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{Content: "Use me in the Lune server.", Flags: discordgo.MessageFlagsEphemeral}})
		}
		return
	}
	c := &Ctx{B: b, S: b.S, Guild: i.GuildID, Channel: i.ChannelID, I: i, Member: i.Member, opts: map[string]any{}}
	if i.Member != nil {
		c.User = i.Member.User
	}
	if c.User == nil {
		return
	}
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		d := i.ApplicationCommandData()
		if d.CommandType == discordgo.MessageApplicationCommand && d.Name == "Translate to English" {
			c.Cmd = b.reg.Get("translate")
			if d.Resolved != nil && d.Resolved.Messages[d.TargetID] != nil {
				if left := b.cd.hit("translate"+c.User.ID, 5*time.Second); left > 0 {
					_ = c.Fail("Slow down a little.")
					return
				}
				_ = b.translateMessage(c, d.Resolved.Messages[d.TargetID])
			}
			return
		}
		if target, ok := contextMenus[d.Name]; ok && d.CommandType == discordgo.UserApplicationCommand {
			c.Cmd = b.reg.Get(target)
			if d.Resolved != nil && d.Resolved.Users[d.TargetID] != nil {
				c.opts["user"] = d.Resolved.Users[d.TargetID]
			}
			b.run(c)
			return
		}
		cmd := b.reg.Resolve(d.Name, c.Cfg().Aliases)
		if cmd == nil {
			_ = c.Fail("That command isn't available anymore.")
			return
		}
		c.Cmd = cmd
		opts := d.Options
		if len(opts) == 1 && (opts[0].Type == discordgo.ApplicationCommandOptionSubCommand) {
			c.Sub = opts[0].Name
			opts = opts[0].Options
		}
		for _, o := range opts {
			switch o.Type {
			case discordgo.ApplicationCommandOptionUser:
				c.opts[o.Name] = o.UserValue(b.S)
			case discordgo.ApplicationCommandOptionChannel, discordgo.ApplicationCommandOptionRole, discordgo.ApplicationCommandOptionMentionable:
				c.opts[o.Name] = fmt.Sprint(o.Value)
			case discordgo.ApplicationCommandOptionAttachment:
				if d.Resolved != nil {
					c.opts[o.Name] = d.Resolved.Attachments[fmt.Sprint(o.Value)]
				}
			case discordgo.ApplicationCommandOptionInteger:
				c.opts[o.Name] = int(o.IntValue())
			case discordgo.ApplicationCommandOptionBoolean:
				c.opts[o.Name] = o.BoolValue()
			default:
				c.opts[o.Name] = o.Value
			}
		}
		b.run(c)
	case discordgo.InteractionApplicationCommandAutocomplete:
		b.autocomplete(c, i)
	case discordgo.InteractionMessageComponent:
		d := i.MessageComponentData()
		parts := strings.Split(d.CustomID, ":")
		if h := b.comps[parts[0]]; h != nil {
			c.opts["values"] = d.Values
			if err := h(c, parts[1:]); err != nil && !c.replied {
				_ = c.Fail(err.Error())
			}
		}
	case discordgo.InteractionModalSubmit:
		d := i.ModalSubmitData()
		parts := strings.Split(d.CustomID, ":")
		fields := map[string]string{}
		for _, row := range d.Components {
			if ar, ok := row.(*discordgo.ActionsRow); ok {
				for _, comp := range ar.Components {
					if ti, ok := comp.(*discordgo.TextInput); ok {
						fields[ti.CustomID] = strings.TrimSpace(ti.Value)
					}
				}
			}
		}
		if h := b.modals[parts[0]]; h != nil {
			if err := h(c, parts[1:], fields); err != nil && !c.replied {
				_ = c.Fail(err.Error())
			}
		}
	}
}

// selected is the values picked in a select menu.
func (c *Ctx) Selected() []string { v, _ := c.opts["values"].([]string); return v }

// onMessage handles every message: commands, AFK, automod, regex rules, help detection,
// autoresponders and stats, in that order (automod first so spam doesn't get answered).
func (b *Bot) onMessage(m *discordgo.Message) {
	if m.GuildID == "" || m.Author == nil || m.Author.Bot || m.WebhookID != "" {
		return
	}
	b.msgs.put(m)
	b.stat(m.GuildID, "messages", 1)
	if m.Member != nil && m.Member.User == nil {
		m.Member.User = m.Author
	}
	g := b.cfg.get(m.GuildID)
	parent := b.parentOf(m.ChannelID)
	if ignored(g.Ignored, m.ChannelID, parent, m.Member, m.Author.ID) {
		return
	}
	if b.automod(m, g) { // the message was removed
		return
	}
	if b.regexRules(m, g) {
		return
	}
	b.afkCheck(m)
	b.giveXP(m, g)
	if b.messageCommand(m, g) {
		return
	}
	b.helpDetect(m, g, parent)
	b.autorespond(m, g)
}

// messageCommand runs "!cmd args" or "@Lune cmd args". True if it was a command.
func (b *Bot) messageCommand(m *discordgo.Message, g GuildConfig) bool {
	text := strings.TrimSpace(m.Content)
	me := b.S.State.User.ID
	rest := ""
	switch {
	case strings.HasPrefix(text, "<@"+me+">"):
		rest = strings.TrimSpace(strings.TrimPrefix(text, "<@"+me+">"))
	case strings.HasPrefix(text, "<@!"+me+">"):
		rest = strings.TrimSpace(strings.TrimPrefix(text, "<@!"+me+">"))
	case g.Prefix != "" && strings.HasPrefix(text, g.Prefix):
		rest = strings.TrimSpace(strings.TrimPrefix(text, g.Prefix))
	default:
		return false
	}
	words := strings.Fields(rest)
	if len(words) == 0 {
		if strings.HasPrefix(text, "<@") { // just pinged the bot
			_, _ = b.S.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{
				Embed(colLune, "", "Hi! Try `/help`, or `"+g.Prefix+"help` for message commands.")}, Reference: m.Reference()})
			return true
		}
		return false
	}
	name := strings.ToLower(words[0])
	if alt, ok := messageShortcuts[name]; ok {
		name = alt
	}
	cmd := b.reg.Resolve(name, g.Aliases)
	if cmd == nil || !cmd.Prefix {
		return b.runCustom(m, g, name, words[1:]) // a custom command, or not ours: let help detection look at it
	}
	c := &Ctx{B: b, S: b.S, Cmd: cmd, Guild: m.GuildID, Channel: m.ChannelID, User: m.Author, Member: m.Member, M: m}
	opts, sub, err := parseArgsWith(cmd.Options, words[1:], b.lookupIn(m.GuildID))
	var amb *ambiguousErr
	if errors.As(err, &amb) {
		b.offerPick(c, m, amb)
		return true
	}
	if err != nil {
		// replying to someone's message counts as naming them ("reply + ,warn spamming")
		if r := m.ReferencedMessage; r != nil && r.Author != nil {
			args := words[1:]
			at := 0
			if hasSub(cmd.Options) && len(args) > 0 {
				at = 1
			}
			retry := append(append(append([]string{}, args[:at]...), "<@"+r.Author.ID+">"), args[at:]...)
			if o2, s2, err2 := parseArgsWith(cmd.Options, retry, b.lookupIn(m.GuildID)); err2 == nil {
				opts, sub, err = o2, s2, nil
			}
		}
	}
	if err != nil {
		_ = c.Fail(fmt.Sprintf("%s. Usage: `%s%s %s`", capFirst(err.Error()), g.Prefix, cmd.Name, usage(cmd.Options)))
		return true
	}
	// a reply fills a user option that wasn't given ("reply + ,av")
	if r := m.ReferencedMessage; r != nil && r.Author != nil {
		for _, o := range leafOptions(cmd.Options, sub) {
			if o.Type == discordgo.ApplicationCommandOptionUser {
				if _, given := opts[o.Name]; !given {
					opts[o.Name] = r.Author.ID
				}
				break
			}
		}
	}
	c.opts, c.Sub = opts, sub
	for _, a := range m.Attachments {
		for _, o := range cmd.Options {
			if o.Type == discordgo.ApplicationCommandOptionAttachment {
				c.opts[o.Name] = a
			}
		}
	}
	b.run(c)
	return true
}

func hasSub(opts []*discordgo.ApplicationCommandOption) bool {
	return len(opts) > 0 && opts[0].Type == discordgo.ApplicationCommandOptionSubCommand
}

// leafOptions are a command's options, or its subcommand's.
func leafOptions(opts []*discordgo.ApplicationCommandOption, sub string) []*discordgo.ApplicationCommandOption {
	for _, o := range opts {
		if o.Type == discordgo.ApplicationCommandOptionSubCommand && o.Name == sub {
			return o.Options
		}
	}
	if hasSub(opts) {
		return nil
	}
	return opts
}

// lookupIn finds members, roles and channels by name in one server (for message commands).
func (b *Bot) lookupIn(guild string) lookupFunc {
	return func(kind, text string) (string, []string) {
		exact := strings.HasSuffix(kind, "=")
		switch strings.TrimSuffix(kind, "=") {
		case "role":
			return b.findRole(guild, text, exact)
		case "channel":
			return b.findChannel(guild, text, exact)
		}
		return b.findMember(guild, text, exact)
	}
}

// Picking between several matches ------------------------------------------------------------

type pendingPick struct {
	msg  discordgo.Message
	text string
	kind string
	user string
	at   time.Time
}

var (
	pickMu sync.Mutex
	picks  = map[string]*pendingPick{}
)

// offerPick answers an ambiguous name with a menu of what it matched; picking one re-runs the
// command with that choice.
func (b *Bot) offerPick(c *Ctx, m *discordgo.Message, amb *ambiguousErr) {
	tok := newToken()
	pickMu.Lock()
	for k, p := range picks {
		if time.Since(p.at) > 10*time.Minute {
			delete(picks, k)
		}
	}
	picks[tok] = &pendingPick{msg: *m, text: amb.Text, kind: amb.Kind, user: m.Author.ID, at: time.Now()}
	pickMu.Unlock()
	var opts []discordgo.SelectMenuOption
	for _, id := range amb.IDs {
		if len(opts) == 25 {
			break
		}
		opts = append(opts, discordgo.SelectMenuOption{Label: trunc(b.describeID(c.Guild, amb.Kind, id), 100), Value: id, Description: id})
	}
	_ = c.Reply(Embed(colLune, "", fmt.Sprintf("More than one %s matches **%s**. Which one?", amb.Kind, amb.Text)), true,
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{discordgo.SelectMenu{CustomID: "pick:" + tok, Placeholder: "Pick one", Options: opts}}})
}

func (b *Bot) describeID(guild, kind, id string) string {
	switch kind {
	case "role":
		if r, err := b.S.State.Role(guild, id); err == nil {
			return "@" + r.Name
		}
	case "channel":
		if ch, err := b.S.State.Channel(id); err == nil {
			return "#" + ch.Name
		}
	default:
		if mm, err := b.S.State.Member(guild, id); err == nil && mm.User != nil {
			name := mm.User.Username
			if mm.Nick != "" {
				name = mm.Nick + " (" + mm.User.Username + ")"
			} else if mm.User.GlobalName != "" && mm.User.GlobalName != mm.User.Username {
				name = mm.User.GlobalName + " (" + mm.User.Username + ")"
			}
			return name
		}
	}
	return id
}

func (b *Bot) pickChosen(c *Ctx, args []string) error {
	if len(args) != 1 || len(c.Selected()) == 0 {
		return nil
	}
	pickMu.Lock()
	p := picks[args[0]]
	if p != nil && p.user == c.User.ID {
		delete(picks, args[0])
	}
	pickMu.Unlock()
	if p == nil {
		return c.Update(Embed(colLune, "", "That menu expired. Run the command again."))
	}
	if p.user != c.User.ID {
		return c.Fail("That menu isn't for you.")
	}
	id := c.Selected()[0]
	ref := map[string]string{"role": "<@&" + id + ">", "channel": "<#" + id + ">"}[p.kind]
	if ref == "" {
		ref = "<@" + id + ">"
	}
	m := p.msg
	m.Content = replaceFold(m.Content, p.text, ref)
	_ = c.Update(Embed(colLune, "", "Picked "+b.describeID(c.Guild, p.kind, id)+"."))
	b.messageCommand(&m, b.cfg.get(c.Guild))
	return nil
}

// replaceFold replaces the first case-insensitive match of old in s.
func replaceFold(s, old, repl string) string {
	if i := strings.Index(strings.ToLower(s), strings.ToLower(old)); i >= 0 {
		return s[:i] + repl + s[i+len(old):]
	}
	return s
}

// messageShortcuts are extra names that only make sense typed ("@Lune pfp").
var messageShortcuts = map[string]string{"av": "avatar", "pfp": "avatar", "whois": "userinfo", "ui": "userinfo", "si": "serverinfo", "warns": "warnings"}

func usage(opts []*discordgo.ApplicationCommandOption) string {
	var parts []string
	for _, o := range opts {
		n := o.Name
		if o.Type == discordgo.ApplicationCommandOptionSubCommand {
			return subNames(opts)
		}
		if o.Type == discordgo.ApplicationCommandOptionUser {
			n = "@" + n
		}
		if o.Required {
			parts = append(parts, "<"+n+">")
		} else {
			parts = append(parts, "["+n+"]")
		}
	}
	return strings.Join(parts, " ")
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func userTag(u *discordgo.User) string {
	if u == nil {
		return "unknown"
	}
	return fmt.Sprintf("%s (`%s`)", u.Username, u.ID)
}

func ts(t time.Time, style string) string { return fmt.Sprintf("<t:%d:%s>", t.Unix(), style) }

// autocomplete answers as-you-type suggestions (FAQ topics, versions...).
func (b *Bot) autocomplete(c *Ctx, i *discordgo.InteractionCreate) {
	d := i.ApplicationCommandData()
	opts := d.Options
	if len(opts) == 1 && opts[0].Type == discordgo.ApplicationCommandOptionSubCommand {
		opts = opts[0].Options
	}
	var focused *discordgo.ApplicationCommandInteractionDataOption
	for _, o := range opts {
		if o.Focused {
			focused = o
		}
	}
	if focused == nil {
		return
	}
	q := strings.ToLower(fmt.Sprint(focused.Value))
	var ch []*discordgo.ApplicationCommandOptionChoice
	add := func(name, val string) {
		if len(ch) < 25 && (q == "" || strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(val), q)) {
			ch = append(ch, &discordgo.ApplicationCommandOptionChoice{Name: trunc(name, 100), Value: val})
		}
	}
	g := c.Cfg()
	switch focused.Name {
	case "topic":
		for _, f := range g.FAQ {
			add(f.Title, f.Key)
		}
	case "query":
		if d, _ := getDocs(); d != nil {
			for _, sec := range d.Sections {
				add(sec.Group+" · "+sec.Title, sec.Title)
			}
		}
	case "version":
		if f, _ := getFeed(); f != nil {
			for _, r := range f.Releases {
				add("v"+r.Version+" · "+r.Summary, r.Version)
			}
		}
	case "phrase":
		q := strings.ToLower(focused.StringValue())
		for _, p := range g.Help.Custom {
			if q == "" || strings.Contains(strings.ToLower(p.Text), q) {
				add("yours · "+p.Text, fmt.Sprintf("c:%d", p.ID))
			}
		}
		for _, p := range builtinPhrases {
			if len(ch) >= 25 {
				break
			}
			if q != "" && strings.Contains(p.text, q) {
				state := catLabel(p.cat)
				if contains(g.Help.Disabled, p.text) {
					state += " · off"
				}
				add(p.text+" · "+state, p.text)
			}
		}
	case "rule":
		for _, r := range g.Regex {
			add(fmt.Sprintf("#%d %s", r.ID, r.Name), fmt.Sprint(r.ID))
		}
	case "command":
		for _, cmd := range b.reg.Sorted() {
			add("/"+cmd.Name, cmd.Name)
		}
	case "name":
		for _, cc := range g.CustomCmds {
			add(cc.Name, cc.Name)
		}
	case "alias":
		for _, a := range g.Aliases {
			add("/"+a.Name+" → /"+a.Target, a.Name)
		}
	}
	_ = b.S.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionApplicationCommandAutocompleteResult,
		Data: &discordgo.InteractionResponseData{Choices: ch}})
}
