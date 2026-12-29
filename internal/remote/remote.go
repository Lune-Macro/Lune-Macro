// Package remote is Lune's Discord bot: slash commands that start, pause and stop the macro and show
// its status, honey, log and a screenshot, for the Discord users you allow.
package remote

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Status is what /status shows.
type Status struct {
	State     string // Ready, Starting, Running, Paused, Stopping, Error
	Field     string // where it's gathering, if it is
	Why       string // why that field (a quest goal, a slot)
	Since     time.Time
	Honey     int64
	Session   int64
	PerSec    float64
	LastError string
	Version   string
}

// Controller is what the bot drives (Lune's App).
type Controller interface {
	Start()
	Pause() // pauses, or resumes when paused
	Stop()
	Status() Status
	Screenshot() ([]byte, error) // PNG of the Roblox window
	LogTail(n int) []string
	Quests() []string // one line per quest
}

// Bot is a running Discord connection.
type Bot struct {
	s     *discordgo.Session
	ctl   Controller
	users map[string]bool
	log   func(kind, text string)
	mu    sync.Mutex
	name  string
}

// Colours match Lune's webhook.
const (
	colGreen  = 48128
	colYellow = 14408468
	colRed    = 15085139
	colBlue   = 3426654
	colGrey   = 3223350
)

// ParseUsers turns "123, 456" into a set of IDs, ignoring anything that isn't a number.
func ParseUsers(s string) map[string]bool {
	out := map[string]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' }) {
		f = strings.Trim(f, "<@!>")
		if f != "" && strings.Trim(f, "0123456789") == "" {
			out[f] = true
		}
	}
	return out
}

var commands = []*discordgo.ApplicationCommand{
	{Name: "status", Description: "What Lune is doing: state, field, run time and honey"},
	{Name: "start", Description: "Start the macro"},
	{Name: "pause", Description: "Pause the macro, or resume it if it's paused"},
	{Name: "stop", Description: "Stop the macro"},
	{Name: "honey", Description: "Honey now, this session and per hour"},
	{Name: "screenshot", Description: "A screenshot of Roblox right now"},
	{Name: "quests", Description: "The quests Lune last read"},
	{Name: "log", Description: "The last lines of Lune's log", Options: []*discordgo.ApplicationCommandOption{{
		Type: discordgo.ApplicationCommandOptionInteger, Name: "lines", Description: "How many lines (default 15, up to 40)",
		MinValue: func() *float64 { v := 1.0; return &v }(), MaxValue: 40,
	}}},
}

// Start connects the bot and registers its commands. It works in servers it's added to and, as a
// user-installed app, in any DM or server for the people allowed.
func Start(token, users string, ctl Controller, log func(kind, text string)) (*Bot, error) {
	token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(token), "Bot "))
	if token == "" {
		return nil, errors.New("no bot token set")
	}
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	s.Identify.Intents = discordgo.IntentsGuilds
	b := &Bot{s: s, ctl: ctl, users: ParseUsers(users), log: log}
	s.AddHandler(func(_ *discordgo.Session, i *discordgo.InteractionCreate) { b.handle(i) })
	if err := s.Open(); err != nil {
		return nil, fmt.Errorf("couldn't connect: %w (is the token right?)", err)
	}
	if s.State != nil && s.State.User != nil {
		b.name = s.State.User.Username
		ctx := []discordgo.InteractionContextType{discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM, discordgo.InteractionContextPrivateChannel}
		it := []discordgo.ApplicationIntegrationType{discordgo.ApplicationIntegrationGuildInstall, discordgo.ApplicationIntegrationUserInstall}
		for _, c := range commands {
			c.Contexts, c.IntegrationTypes = &ctx, &it
		}
		if _, err := s.ApplicationCommandBulkOverwrite(s.State.User.ID, "", commands); err != nil {
			log("warn", "Discord bot: couldn't register its commands: "+err.Error())
		}
	}
	return b, nil
}

// Name is the bot's Discord username.
func (b *Bot) Name() string { return b.name }

// Close disconnects.
func (b *Bot) Close() {
	if b != nil && b.s != nil {
		_ = b.s.Close()
	}
}

func userOf(i *discordgo.InteractionCreate) *discordgo.User {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User
	}
	return i.User
}

func (b *Bot) handle(i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			b.log("error", fmt.Sprintf("Discord bot: a command crashed: %v", r))
		}
	}()
	u := userOf(i)
	name := i.ApplicationCommandData().Name
	if u == nil || !b.users[u.ID] {
		id := ""
		if u != nil {
			id = u.ID
		}
		b.reply(i, embed(colRed, "Not allowed", "Only the Discord users listed in Lune's settings can use this bot. Your user ID is `"+id+"`: add it in Lune → Settings → Discord bot."), true)
		if u != nil {
			b.log("warn", fmt.Sprintf("Discord bot: %s (%s) tried /%s but isn't on the allowed list", u.Username, u.ID, name))
		}
		return
	}
	b.log("info", fmt.Sprintf("Discord bot: /%s from %s", name, u.Username))
	switch name {
	case "status":
		b.reply(i, statusEmbed(b.ctl.Status()), false)
	case "start":
		st := b.ctl.Status()
		if st.State != "Ready" && st.State != "Stopped" && st.State != "Error" {
			b.reply(i, embed(colYellow, "Already "+strings.ToLower(st.State), "Use /stop first, or /pause to pause it."), false)
			return
		}
		b.ctl.Start()
		b.reply(i, embed(colGreen, "Starting Lune", "Use /status to see how it's going."), false)
	case "pause":
		st := b.ctl.Status()
		switch st.State {
		case "Running":
			b.ctl.Pause()
			b.reply(i, embed(colYellow, "Paused", "Use /pause again to resume."), false)
		case "Paused":
			b.ctl.Pause()
			b.reply(i, embed(colGreen, "Resumed", ""), false)
		default:
			b.reply(i, embed(colGrey, "Not running", "Lune is "+strings.ToLower(st.State)+", so there's nothing to pause."), false)
		}
	case "stop":
		st := b.ctl.Status()
		if st.State == "Ready" || st.State == "Stopped" {
			b.reply(i, embed(colGrey, "Already stopped", ""), false)
			return
		}
		b.ctl.Stop()
		b.reply(i, embed(colRed, "Stopping Lune", ""), false)
	case "honey":
		st := b.ctl.Status()
		b.reply(i, embed(colYellow, "Honey", honeyText(st)), false)
	case "quests":
		q := b.ctl.Quests()
		text := "No quests read yet. Lune reads them while it runs (with quests turned on)."
		if len(q) > 0 {
			text = strings.Join(q, "\n")
		}
		b.reply(i, embed(colBlue, "Quests", clip(text, 4000)), false)
	case "log":
		n := 15
		for _, o := range i.ApplicationCommandData().Options {
			if o.Name == "lines" {
				n = int(o.IntValue())
			}
		}
		lines := b.ctl.LogTail(n)
		text := "Nothing logged yet."
		if len(lines) > 0 {
			text = "```\n" + clip(strings.Join(lines, "\n"), 3900) + "\n```"
		}
		b.reply(i, embed(colGrey, "Log", text), false)
	case "screenshot":
		// taking and uploading a screenshot can take longer than Discord's 3 seconds
		_ = b.s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource})
		png, err := b.ctl.Screenshot()
		if err != nil {
			e := embed(colRed, "Couldn't take a screenshot", err.Error())
			_, _ = b.s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{Embeds: []*discordgo.MessageEmbed{e}})
			return
		}
		e := embed(colBlue, "Screenshot", "")
		e.Image = &discordgo.MessageEmbedImage{URL: "attachment://roblox.png"}
		e.Timestamp = time.Now().Format(time.RFC3339)
		_, err = b.s.FollowupMessageCreate(i.Interaction, true, &discordgo.WebhookParams{
			Embeds: []*discordgo.MessageEmbed{e},
			Files:  []*discordgo.File{{Name: "roblox.png", ContentType: "image/png", Reader: bytes.NewReader(png)}},
		})
		if err != nil {
			b.log("warn", "Discord bot: couldn't send the screenshot: "+err.Error())
		}
	}
}

func (b *Bot) reply(i *discordgo.InteractionCreate, e *discordgo.MessageEmbed, private bool) {
	d := &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{e}}
	if private {
		d.Flags = discordgo.MessageFlagsEphemeral
	}
	if err := b.s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: d}); err != nil {
		b.log("warn", "Discord bot: couldn't reply: "+err.Error())
	}
}

func embed(color int, title, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Title: title, Description: text, Color: color, Footer: &discordgo.MessageEmbedFooter{Text: "Lune"}}
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// StateColor picks the embed colour for a state.
func StateColor(state string) int {
	switch state {
	case "Running":
		return colGreen
	case "Paused", "Starting", "Stopping":
		return colYellow
	case "Error":
		return colRed
	}
	return colGrey
}

func statusEmbed(st Status) *discordgo.MessageEmbed {
	e := embed(StateColor(st.State), "Lune is "+strings.ToLower(st.State), "")
	add := func(name, value string, inline bool) {
		if value != "" {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: name, Value: value, Inline: inline})
		}
	}
	if st.Field != "" && (st.State == "Running" || st.State == "Paused") {
		f := st.Field
		if st.Why != "" {
			f += " (" + st.Why + ")"
		}
		add("Field", f, true)
	}
	if !st.Since.IsZero() && st.State != "Ready" && st.State != "Stopped" {
		add("Run time", Duration(time.Since(st.Since)), true)
	}
	add("Honey", honeyText(st), false)
	if st.State == "Error" {
		add("Error", st.LastError, false)
	}
	if st.Version != "" {
		e.Footer.Text = "Lune " + st.Version
	}
	return e
}

func honeyText(st Status) string {
	if st.Honey <= 0 {
		return "Not read yet"
	}
	t := Commas(st.Honey)
	if st.Session != 0 {
		sign := "+"
		if st.Session < 0 {
			sign = ""
		}
		t += "\nThis session: " + sign + Commas(st.Session)
	}
	if st.PerSec > 0 {
		t += "\nPer hour: " + Commas(int64(st.PerSec*3600))
	}
	return t
}

// Commas formats 1234567 as 1,234,567.
func Commas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// Duration formats a run time as 1h 05m or 4m 12s.
func Duration(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm %02ds", m, s)
}
