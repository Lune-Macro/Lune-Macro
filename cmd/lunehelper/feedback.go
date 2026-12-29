package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Suggestions (public, voted on with buttons, reviewed by staff) and bug reports (sent to a
// staff channel, with a status staff can change). Both are stored and survive restarts.

type Suggestion struct {
	ID        int            `json:"id"`
	Author    string         `json:"author"`
	AuthorTag string         `json:"author_tag"`
	Text      string         `json:"text"`
	Status    string         `json:"status"` // open, considering, approved, rejected, implemented
	Response  string         `json:"response"`
	Staff     string         `json:"staff"`
	Votes     map[string]int `json:"votes"` // user -> +1/-1
	Channel   string         `json:"channel"`
	Message   string         `json:"message"`
	At        time.Time      `json:"at"`
}

var suggestStatus = map[string]struct {
	label string
	color int
}{
	"open": {"Open", colDark}, "considering": {"Under consideration", colBlue}, "approved": {"Approved", colGood},
	"rejected": {"Rejected", colBad}, "implemented": {"Implemented", colLune},
}

func (s *Suggestion) tally() (up, down int) {
	for _, v := range s.Votes {
		if v > 0 {
			up++
		} else if v < 0 {
			down++
		}
	}
	return
}

func suggestionEmbed(s *Suggestion) *discordgo.MessageEmbed {
	st := suggestStatus[s.Status]
	e := Embed(st.color, fmt.Sprintf("Suggestion #%d", s.ID), s.Text)
	e.Author = &discordgo.MessageEmbedAuthor{Name: s.AuthorTag}
	up, down := s.tally()
	e.Fields = []*discordgo.MessageEmbedField{{Name: "Status", Value: st.label, Inline: true}, {Name: "Votes", Value: fmt.Sprintf("▲ %d  ▼ %d", up, down), Inline: true}}
	if s.Response != "" {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Staff response", Value: trunc(s.Response, 1024) + "\n— <@" + s.Staff + ">"})
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: "User ID " + s.Author}
	e.Timestamp = s.At.Format(time.RFC3339)
	return e
}

func suggestionButtons(s *Suggestion) []discordgo.MessageComponent {
	if s.Status == "rejected" || s.Status == "implemented" {
		return []discordgo.MessageComponent{}
	}
	up, down := s.tally()
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.Button{Label: fmt.Sprintf("▲ %d", up), Style: discordgo.SecondaryButton, CustomID: fmt.Sprintf("sg:%d:up", s.ID)},
		discordgo.Button{Label: fmt.Sprintf("▼ %d", down), Style: discordgo.SecondaryButton, CustomID: fmt.Sprintf("sg:%d:down", s.ID)},
	}}}
}

func (b *Bot) postSuggestion(c *Ctx, text string) error {
	g := c.Cfg()
	if g.SuggestChannel == "" {
		return c.Fail("Suggestions aren't set up yet.")
	}
	if len(text) < 10 {
		return c.Fail("Add a bit more detail to your suggestion.")
	}
	id, err := c.B.st.NextID([]string{"seq", c.Guild, "suggestions"})
	if err != nil {
		return err
	}
	s := &Suggestion{ID: id, Author: c.User.ID, AuthorTag: c.User.Username, Text: trunc(text, 3500), Status: "open", Votes: map[string]int{}, Channel: g.SuggestChannel, At: time.Now().UTC()}
	ch, m, err := c.B.post(g.SuggestChannel, trunc(fmt.Sprintf("Suggestion #%d: %s", id, text), 90), &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{suggestionEmbed(s)}, Components: suggestionButtons(s)})
	if err != nil {
		return friendlyErr(err)
	}
	s.Message, s.Channel = m.ID, ch
	// a thread to discuss it in (fine if it can't be made)
	if ch == g.SuggestChannel { // a text channel: open a discussion thread on it (a forum post already is one)
		_, _ = c.S.MessageThreadStartComplex(g.SuggestChannel, m.ID, &discordgo.ThreadStart{Name: trunc(fmt.Sprintf("Suggestion #%d: %s", id, text), 90), AutoArchiveDuration: 10080})
	}
	if err := c.B.st.Put([]string{"suggestions", c.Guild}, Key(id), s); err != nil {
		return err
	}
	c.B.stat(c.Guild, "suggestions", 1)
	return c.Ok(fmt.Sprintf("Posted suggestion #%d in <#%s>.", id, ch))
}

func (b *Bot) feedbackCommands() []*Command {
	b.comps["sg"] = func(c *Ctx, args []string) error {
		if len(args) != 2 {
			return nil
		}
		id, _ := strconv.Atoi(args[0])
		var s Suggestion
		err := c.B.st.Update([]string{"suggestions", c.Guild}, Key(id), &s, func() error {
			if s.Votes == nil {
				s.Votes = map[string]int{}
			}
			v := 1
			if args[1] == "down" {
				v = -1
			}
			if s.Votes[c.User.ID] == v {
				delete(s.Votes, c.User.ID) // clicking again removes the vote
			} else {
				s.Votes[c.User.ID] = v
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Update(suggestionEmbed(&s), suggestionButtons(&s)...)
	}
	b.modals["suggest"] = func(c *Ctx, args []string, f map[string]string) error { return b.postSuggestion(c, f["text"]) }
	b.modals["bug"] = b.bugSubmitted
	b.comps["bugst"] = b.bugStatus

	statusChoices := []string{"considering=Under consideration", "approved=Approved", "rejected=Rejected", "implemented=Implemented", "open=Open"}
	return []*Command{
		{Name: "suggest", Desc: "Suggest something for Lune or the server", Category: "Community", Prefix: true, Cooldown: 60,
			Options: []*discordgo.ApplicationCommandOption{optStr("suggestion", "Your idea (leave empty to open a form)", false)},
			Run: func(c *Ctx) error {
				if t := c.Str("suggestion"); t != "" {
					return c.B.postSuggestion(c, t)
				}
				if c.Cfg().SuggestChannel == "" {
					return c.Fail("Suggestions aren't set up yet.")
				}
				return c.Modal("suggest", "Suggestion", ti("text", "Your idea", "", true, true, 3000))
			}},
		{Name: "suggestion", Desc: "Review a suggestion", Category: "Community", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optInt("id", "Suggestion number", true, 1, 1e9), optStr("status", "New status", true, statusChoices...), optStr("response", "A note for everyone (optional)", false)},
			Run: func(c *Ctx) error {
				id := c.Int("id", 0)
				var s Suggestion
				err := c.B.st.Update([]string{"suggestions", c.Guild}, Key(id), &s, func() error {
					if s.ID == 0 {
						return fmt.Errorf("there's no suggestion #%d", id)
					}
					s.Status = c.Str("status")
					if r := c.Str("response"); r != "" {
						s.Response, s.Staff = r, c.User.ID
					}
					return nil
				})
				if err != nil {
					return err
				}
				comps := suggestionButtons(&s)
				_, _ = c.S.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: s.Channel, ID: s.Message, Embeds: &[]*discordgo.MessageEmbed{suggestionEmbed(&s)}, Components: &comps})
				if ch, err := c.S.UserChannelCreate(s.Author); err == nil {
					note := fmt.Sprintf("Your suggestion #%d in **%s** is now **%s**.", s.ID, guildName(c.S, c.Guild), suggestStatus[s.Status].label)
					if s.Response != "" {
						note += "\n> " + trunc(s.Response, 500)
					}
					note += "\n" + msgLink(c.Guild, s.Channel, s.Message)
					_, _ = c.S.ChannelMessageSendEmbed(ch.ID, Embed(suggestStatus[s.Status].color, "", note))
				}
				return c.Ok(fmt.Sprintf("Suggestion #%d is now **%s**.", id, suggestStatus[s.Status].label))
			}},
		{Name: "report", Desc: "Report a bug in Lune", Category: "Community", Cooldown: 120,
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "version", Description: "Your Lune version (shown under the sidebar in Lune)", Required: true, Autocomplete: true},
				optStr("os", "Your Windows version", true, "win11=Windows 11", "win10=Windows 10", "other=Other"),
				optFile("screenshot", "A screenshot or log file (optional)", false)},
			Run: func(c *Ctx) error {
				if c.Cfg().BugChannel == "" {
					return c.Fail("Bug reports aren't set up yet. Make a help post instead.")
				}
				if a := c.Attachment("screenshot"); a != nil {
					bugAttach.Store(c.Guild+c.User.ID, a.URL)
				} else {
					bugAttach.Delete(c.Guild + c.User.ID)
				}
				bugAttach.Store(c.Guild+c.User.ID+"/v", trunc(strings.TrimPrefix(c.Str("version"), "v"), 40))
				bugAttach.Store(c.Guild+c.User.ID+"/os", map[string]string{"win11": "Windows 11", "win10": "Windows 10", "other": "Other"}[c.Str("os")])
				return c.Modal("bug", "Bug report",
					ti("title", "Short title", "", true, false, 100),
					ti("desc", "What happened? (steps to reproduce)", "", true, true, 1500),
					ti("expected", "What did you expect to happen?", "", true, true, 500),
					ti("actual", "What happened instead? (error text)", "", true, true, 1000))
			}},
		{Name: "bugs", Desc: "Bug reports by status", Category: "Community", Perm: PermStaff,
			Options: []*discordgo.ApplicationCommandOption{optStr("status", "Which (default: everything not closed)", false, "new=Received", "reviewing=Investigating", "confirmed=Confirmed", "fixed=Fixed", "closed=Closed")},
			Run: func(c *Ctx) error {
				want := c.Str("status")
				var lines []string
				_ = c.B.st.Each([]string{"bugs", c.Guild}, func(_ string, raw []byte) bool {
					var r BugReport
					if json.Unmarshal(raw, &r) == nil && ((want == "" && r.Status != "closed" && r.Status != "fixed") || r.Status == want) {
						lines = append(lines, fmt.Sprintf("**#%d** [%s](%s) · %s · <@%s>", r.ID, trunc(r.Title, 60), msgLink(c.Guild, r.Channel, r.Message), bugStatuses[r.Status].label, r.Reporter))
					}
					return true
				})
				if len(lines) == 0 {
					return c.Info("No bug reports there.")
				}
				return c.Reply(Embed(colDark, "Bug reports", trunc(strings.Join(lines, "\n"), 4000)), true)
			}},
	}
}

// Bug reports ------------------------------------------------------------------------------------

type BugReport struct {
	ID          int       `json:"id"`
	Reporter    string    `json:"reporter"`
	ReporterTag string    `json:"reporter_tag"`
	Title       string    `json:"title"`
	Desc        string    `json:"desc"`
	Expected    string    `json:"expected"`
	Actual      string    `json:"actual"`
	Version     string    `json:"version"`
	OS          string    `json:"os"`
	Attachment  string    `json:"attachment"`
	Status      string    `json:"status"`
	Channel     string    `json:"channel"`
	Message     string    `json:"message"`
	At          time.Time `json:"at"`
	DupeOf      int       `json:"dupe_of,omitempty"`
}

var bugStatuses = map[string]struct {
	label string
	color int
}{
	"new": {"Received", colBlue}, "reviewing": {"Investigating", colWarn}, "confirmed": {"Confirmed", colBad}, "fixed": {"Fixed", colGood}, "closed": {"Closed", colDark},
}

var bugAttach = &syncMapStr{}

func bugEmbed(r *BugReport) *discordgo.MessageEmbed {
	st := bugStatuses[r.Status]
	e := Embed(st.color, fmt.Sprintf("Bug #%d: %s", r.ID, r.Title), trunc(r.Desc, 1500))
	e.Fields = []*discordgo.MessageEmbedField{
		{Name: "Expected", Value: trunc(r.Expected, 1024)},
		{Name: "Actual", Value: trunc(r.Actual, 1024)},
		{Name: "Lune version", Value: orStr(trunc(r.Version, 1024), "not given"), Inline: true},
		{Name: "System", Value: orStr(trunc(r.OS, 1024), "not given"), Inline: true},
		{Name: "Status", Value: st.label, Inline: true},
		{Name: "Reporter", Value: fmt.Sprintf("<@%s> %s\n`%s`", r.Reporter, r.ReporterTag, r.Reporter), Inline: true},
	}
	if r.DupeOf > 0 {
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Possible duplicate", Value: fmt.Sprintf("Looks like bug #%d", r.DupeOf)})
	}
	if r.Attachment != "" {
		e.Image = &discordgo.MessageEmbedImage{URL: r.Attachment}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Attachment", Value: "[Open](" + r.Attachment + ")"})
	}
	e.Timestamp = r.At.Format(time.RFC3339)
	return e
}

func bugMenu(r *BugReport) []discordgo.MessageComponent {
	var opts []discordgo.SelectMenuOption
	for _, k := range []string{"new", "reviewing", "confirmed", "fixed", "closed"} {
		opts = append(opts, discordgo.SelectMenuOption{Label: bugStatuses[k].label, Value: k, Default: k == r.Status})
	}
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.SelectMenu{CustomID: fmt.Sprintf("bugst:%d", r.ID), Placeholder: "Status", Options: opts}}}}
}

func (b *Bot) bugSubmitted(c *Ctx, args []string, f map[string]string) error {
	g := c.Cfg()
	if g.BugChannel == "" {
		return c.Fail("Bug reports aren't set up yet.")
	}
	id, err := c.B.st.NextID([]string{"seq", c.Guild, "bugs"})
	if err != nil {
		return err
	}
	r := &BugReport{ID: id, Reporter: c.User.ID, ReporterTag: c.User.Username, Title: f["title"], Desc: f["desc"], Expected: f["expected"], Actual: f["actual"],
		Version: f["version"], Status: "new", Channel: g.BugChannel, At: time.Now().UTC()}
	if v, ok := bugAttach.Load(c.Guild + c.User.ID + "/v"); ok {
		r.Version = v
	}
	if v, ok := bugAttach.Load(c.Guild + c.User.ID + "/os"); ok {
		r.OS = v
	}
	if v, ok := bugAttach.Load(c.Guild + c.User.ID); ok {
		r.Attachment = v
		bugAttach.Delete(c.Guild + c.User.ID)
	}
	// duplicate detection: an open report whose title shares most of its words
	_ = c.B.st.Each([]string{"bugs", c.Guild}, func(_ string, raw []byte) bool {
		var o BugReport
		if json.Unmarshal(raw, &o) == nil && o.Status != "closed" && similarity(o.Title+" "+o.Actual, r.Title+" "+r.Actual) >= 0.5 {
			r.DupeOf = o.ID
		}
		return true
	})
	ch, m, err := c.B.post(g.BugChannel, trunc(fmt.Sprintf("Bug #%d: %s", id, r.Title), 90), &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{bugEmbed(r)}, Components: bugMenu(r)})
	if err != nil {
		return friendlyErr(err)
	}
	r.Message, r.Channel = m.ID, ch
	if err := c.B.st.Put([]string{"bugs", c.Guild}, Key(id), r); err != nil {
		return err
	}
	c.B.stat(c.Guild, "bugs", 1)
	return c.Ok(fmt.Sprintf("Thanks! Your report is bug #%d. Staff will look at it, and you'll get a DM when its status changes.", id))
}

func (b *Bot) bugStatus(c *Ctx, args []string) error {
	if !c.B.isStaff(c.Guild, c.Channel, c.Member) {
		return c.Fail("Only staff can change a report's status.")
	}
	if len(args) != 1 || len(c.Selected()) == 0 {
		return nil
	}
	id, _ := strconv.Atoi(args[0])
	st := c.Selected()[0]
	var r BugReport
	if err := c.B.st.Update([]string{"bugs", c.Guild}, Key(id), &r, func() error { r.Status = st; return nil }); err != nil {
		return err
	}
	if ch, err := c.S.UserChannelCreate(r.Reporter); err == nil {
		_, _ = c.S.ChannelMessageSendEmbed(ch.ID, Embed(bugStatuses[st].color, "", fmt.Sprintf("Your bug report #%d (**%s**) in %s is now **%s**.", r.ID, r.Title, guildName(c.S, c.Guild), bugStatuses[st].label)))
	}
	c.B.botLogQuiet(c.Guild, "Bug report updated", fmt.Sprintf("#%d → %s by %s", r.ID, bugStatuses[st].label, userTag(c.User)))
	return c.Update(bugEmbed(&r), bugMenu(&r)...)
}

// similarity is the share of significant words two texts have in common (0-1).
func similarity(a, b string) float64 {
	words := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(normalize(s)) {
			w = strings.Trim(w, ".?!")
			if len(w) >= 4 {
				m[w] = true
			}
		}
		return m
	}
	wa, wb := words(a), words(b)
	if len(wa) == 0 || len(wb) == 0 {
		return 0
	}
	shared := 0
	for w := range wa {
		if wb[w] {
			shared++
		}
	}
	return float64(shared) / float64(min(len(wa), len(wb)))
}

// post sends a message to a text channel, or, when the channel is a forum, starts a forum post
// with it. It returns the channel the message is in (the new post's thread, for a forum).
func (b *Bot) post(channel, title string, msg *discordgo.MessageSend) (string, *discordgo.Message, error) {
	ch, err := b.S.State.Channel(channel)
	if err != nil {
		ch, err = b.S.Channel(channel)
	}
	if err == nil && ch.Type == discordgo.ChannelTypeGuildForum {
		if title == "" {
			title = "New post"
		}
		th, err := b.S.ForumThreadStartComplex(channel, &discordgo.ThreadStart{Name: title, AutoArchiveDuration: 10080}, msg)
		if err != nil {
			return "", nil, err
		}
		// a forum post's first message has the same ID as the post
		return th.ID, &discordgo.Message{ID: th.ID, ChannelID: th.ID}, nil
	}
	m, err := b.S.ChannelMessageSendComplex(channel, msg)
	if err != nil {
		return "", nil, err
	}
	return channel, m, nil
}
