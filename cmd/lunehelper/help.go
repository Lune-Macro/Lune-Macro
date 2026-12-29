package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Support detection: when someone asks for help in a normal channel ("is lune broken?", "my macro
// keeps crashing"), point them at the help channel. It never opens tickets or private channels.

// HelpRule is one kind of support question. Patterns are matched against the normalized message
// (lowercase, apostrophes dropped, typos fixed, abbreviations expanded).
// HelpRule is how older versions stored detection rules (per server, as regex). They're read once
// and turned into custom phrases; see GuildConfig.fill.
type HelpRule struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Patterns []string `json:"patterns"`
	Response string   `json:"response"`
	Enabled  bool     `json:"enabled"`
}

// legacyHelpRule: the default rules older versions saved into every server (not admin-made).
var legacyHelpRule = map[string]bool{"install": true, "launch": true, "crash": true, "error": true, "broken": true, "behaviour": true, "general": true}

// normalize is the detector's normalized text as one string (also used for FAQ and duplicate matching).
func normalize(s string) string { return strings.Join(tokenize(s), " ") }

// collapseRepeats turns 3+ of the same letter into one ("brokeeeen" -> "broken").
func collapseRepeats(s string) string {
	r := []rune(s)
	out := make([]rune, 0, len(r))
	for i := 0; i < len(r); {
		j := i
		for j < len(r) && r[j] == r[i] {
			j++
		}
		if j-i >= 3 {
			out = append(out, r[i])
		} else {
			out = append(out, r[i:j]...)
		}
		i = j
	}
	return string(out)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// lev is the edit distance between two short strings.
func lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func (b *Bot) helpVars(g GuildConfig, user string) map[string]string {
	help := "the help channel"
	if g.HelpChannel != "" {
		help = "<#" + g.HelpChannel + ">"
	}
	get := site + "/download/"
	if g.GetLuneChannel != "" {
		get = "<#" + g.GetLuneChannel + ">"
	}
	dl := site + "/download/"
	if f, _ := getFeed(); f != nil && f.DownloadURL != "" {
		dl = f.DownloadURL
	}
	return map[string]string{"help": help, "getlune": get, "user": "<@" + user + ">", "download": dl}
}

// helpDetect answers support questions asked outside the help channel: it only ever replies with a
// pointer to the help channel (it never creates posts, threads or channels).
func (b *Bot) helpDetect(m *discordgo.Message, g GuildConfig, parent string) {
	now := time.Now()
	staff := b.isStaff(m.GuildID, m.ChannelID, m.Member)
	var engaged []string
	for _, u := range m.Mentions {
		engaged = append(engaged, u.ID)
	}
	if m.ReferencedMessage != nil && m.ReferencedMessage.Author != nil {
		engaged = append(engaged, m.ReferencedMessage.Author.ID)
	}
	// remember this message's context afterwards, so it isn't its own context
	defer b.hmem.note(m.GuildID, m.ChannelID, m.Author.ID, m.Content, staff, engaged, now)

	h := g.Help
	if !h.Enabled || g.HelpChannel == "" || m.ChannelID == g.HelpChannel || parent == g.HelpChannel {
		return
	}
	if _, err := b.S.State.Channel(g.HelpChannel); err != nil {
		if _, err := b.S.Channel(g.HelpChannel); err != nil {
			if b.hmem.shouldWarn(m.GuildID, now) {
				b.botLog(m.GuildID, colBad, "Help channel missing", "Help detection is paused: the help channel no longer exists. Pick a new one in `/setup`.")
			}
			return
		}
	}
	if ignored(h.Ignore, m.ChannelID, parent, m.Member, m.Author.ID) || (!h.AnswerStaff && staff) {
		return
	}
	// someone from staff is already helping them, or they're replying to staff: don't interrupt
	if b.hmem.staffBusy(m.GuildID, m.ChannelID, m.Author.ID, now) {
		return
	}
	if r := m.ReferencedMessage; r != nil && r.Author != nil && !r.Author.Bot && r.Author.ID != m.Author.ID {
		if rm, err := b.S.State.Member(m.GuildID, r.Author.ID); err == nil && b.isStaff(m.GuildID, m.ChannelID, rm) {
			return
		}
	}
	d, _ := DetectHelp(h, m.Content, b.hmem.signals(m.GuildID, m.ChannelID, m.Author.ID, now))
	if d == nil {
		return
	}
	// the same message again (copy-paste, spam) is never answered twice
	if b.hmem.repeat(m.GuildID, m.Author.ID, m.Content, now, repeatWindow(h)) {
		return
	}
	if b.hcd.hit("u"+m.GuildID+m.Author.ID, time.Duration(h.CooldownS)*time.Second) > 0 {
		return
	}
	if b.hcd.hit("c"+m.ChannelID+d.Category, time.Duration(h.ChannelQuietS)*time.Second) > 0 {
		return
	}
	if b.hcd.hit("ch"+m.ChannelID, min(20*time.Second, time.Duration(h.ChannelQuietS)*time.Second)) > 0 { // never flood one channel
		return
	}
	text := fillTemplate(helpResponse(h, d.Category), b.helpVars(g, m.Author.ID))
	_, err := b.S.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{Content: text, Reference: m.Reference(),
		AllowedMentions: &discordgo.MessageAllowedMentions{}})
	if err == nil {
		b.stat(m.GuildID, "help", 1)
		b.stat(m.GuildID, "help_"+d.Category, 1)
	}
}

// Help posts ---------------------------------------------------------------------------

func helpGuide(b *Bot, g GuildConfig) *discordgo.MessageEmbed {
	e := Embed(colLune, "Getting help with Lune", "Make a post here and someone will help you out. To get help faster, include:")
	e.Fields = []*discordgo.MessageEmbedField{
		{Name: "What to include", Value: "• Your **Lune version** (shown under the sidebar in Lune)\n• What you expected and what happened instead\n• **Screenshots**, and the exact **error message** if there is one\n• Your log: `%APPDATA%\\Lune\\logs\\lune.log` (and any `crash-….txt` there)"},
		{Name: "Try these first", Value: "• Update to the newest version: `/download`\n• Keep Bee Swarm visible and not minimized\n• Run **Home → Tools → Find Roblox** and **Read honey** in Lune\n• Check the FAQ: `/faq`"},
		{Name: "When it's fixed", Value: "Use `/resolve` in your post so others know it's solved."},
	}
	return e
}

// helpThreadCreated greets new help posts with what to include and FAQ entries that look related.
func (b *Bot) helpThreadCreated(t *discordgo.Channel) {
	if !t.IsThread() || t.ParentID == "" {
		return
	}
	g := b.cfg.get(t.GuildID)
	if t.ParentID != g.HelpChannel || t.Name == "" {
		return
	}
	time.Sleep(2 * time.Second) // let the starter message arrive first
	text := t.Name
	if msgs, err := b.S.ChannelMessages(t.ID, 1, "", "", ""); err == nil && len(msgs) > 0 {
		text += " " + msgs[0].Content
	}
	e := Embed(colDark, "", "Thanks for posting. If you haven't yet, add your **Lune version**, a **screenshot**, and any **error message**. When it's sorted, use `/resolve`.")
	if rel := relatedFAQ(g.FAQ, text, 2); len(rel) > 0 {
		var lines []string
		for _, f := range rel {
			lines = append(lines, "**"+f.Title+"**: `/faq "+f.Key+"`")
		}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "These might help", Value: strings.Join(lines, "\n")})
	}
	_, _ = b.S.ChannelMessageSendEmbed(t.ID, e)
}

// relatedFAQ scores FAQ entries by shared words with the text (stop words ignored).
func relatedFAQ(faq []FAQEntry, text string, n int) []FAQEntry {
	stop := map[string]bool{"the": true, "and": true, "lune": true, "macro": true, "with": true, "you": true, "your": true, "this": true,
		"that": true, "for": true, "its": true, "from": true, "have": true, "what": true, "how": true, "does": true, "dont": true, "help": true}
	words := map[string]bool{}
	for _, w := range strings.Fields(normalize(text)) {
		w = strings.Trim(w, ".?!")
		if len(w) >= 4 && !stop[w] {
			words[w] = true
		}
	}
	type scored struct {
		f FAQEntry
		s int
	}
	var out []scored
	for _, f := range faq {
		s := 0
		seen := map[string]bool{}
		count := func(text string, weight int) {
			for _, w := range strings.Fields(normalize(text)) {
				w = strings.Trim(w, ".?!")
				if words[w] && !seen[w] {
					s += weight
					seen[w] = true
				}
			}
		}
		count(f.Title+" "+f.Key, 2) // a match in the title counts double
		count(f.Text, 1)
		if s >= 2 {
			out = append(out, scored{f, s})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].s > out[j].s })
	var res []FAQEntry
	for i := 0; i < len(out) && i < n; i++ {
		res = append(res, out[i].f)
	}
	return res
}

// Commands ---------------------------------------------------------------------------------

func (b *Bot) helpCommands() []*Command {
	return []*Command{
		{Name: "faq", Desc: "Quick answers about Lune", Category: "Help", Prefix: true, Cooldown: 3,
			Options: []*discordgo.ApplicationCommandOption{{Type: discordgo.ApplicationCommandOptionString, Name: "topic", Description: "What it's about", Autocomplete: true}},
			Run: func(c *Ctx) error {
				g := c.Cfg()
				q := strings.ToLower(c.Str("topic"))
				if q == "" {
					var lines []string
					for _, f := range g.FAQ {
						lines = append(lines, "`"+f.Key+"`  "+f.Title)
					}
					return c.Reply(Embed(colLune, "FAQ", strings.Join(lines, "\n")+"\n\nUse `/faq <topic>`."), false)
				}
				for _, f := range g.FAQ {
					if f.Key == q {
						return c.Reply(faqEmbed(f), false)
					}
				}
				if rel := relatedFAQ(g.FAQ, q, 1); len(rel) == 1 {
					return c.Reply(faqEmbed(rel[0]), false)
				}
				return c.Fail("No FAQ entry for that. Try `/faq` to see them all.")
			}},
		{Name: "faqadmin", Desc: "Add, edit or remove FAQ entries", Category: "Help", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				sub("add", "Add an entry"), sub("edit", "Edit an entry", optStr("topic", "Its key", true)),
				sub("remove", "Remove an entry", optStr("topic", "Its key", true)), sub("reset", "Go back to the default FAQ"),
			},
			Run: func(c *Ctx) error {
				switch c.Sub {
				case "add":
					return c.Modal("faq:new", "New FAQ entry", ti("key", "Short key (e.g. install)", "", true, false, 32), ti("title", "Title", "", true, false, 100), ti("text", "Answer", "", true, true, 2000))
				case "edit":
					for _, f := range c.Cfg().FAQ {
						if f.Key == strings.ToLower(c.Str("topic")) {
							return c.Modal("faq:edit:"+f.Key, "Edit FAQ entry", ti("key", "Short key", f.Key, true, false, 32), ti("title", "Title", f.Title, true, false, 100), ti("text", "Answer", f.Text, true, true, 2000))
						}
					}
					return c.Fail("No entry with that key.")
				case "remove":
					k := strings.ToLower(c.Str("topic"))
					found := false
					_, err := c.B.editConfig(c, "Removed FAQ entry "+k, func(g *GuildConfig) error {
						out := g.FAQ[:0]
						for _, f := range g.FAQ {
							if f.Key == k {
								found = true
								continue
							}
							out = append(out, f)
						}
						g.FAQ = out
						return nil
					})
					if err != nil {
						return err
					}
					if !found {
						return c.Fail("No entry with that key.")
					}
					return c.Ok("Removed `" + k + "`.")
				case "reset":
					return c.confirm("Reset the FAQ to the default entries?", "faqreset")
				}
				return nil
			}},
		{Name: "helpguide", Desc: "Post and pin the help guide in the help channel", Category: "Help", Perm: PermAdmin,
			Run: func(c *Ctx) error {
				g := c.Cfg()
				if g.HelpChannel == "" {
					return c.Fail("Set the help channel first: `/config channels`.")
				}
				ch, err := c.S.Channel(g.HelpChannel)
				if err != nil {
					return err
				}
				e := helpGuide(c.B, g)
				var msgID string
				if ch.Type == discordgo.ChannelTypeGuildForum {
					th, err := c.S.ForumThreadStartComplex(ch.ID, &discordgo.ThreadStart{Name: "Read this before posting"}, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{e}})
					if err != nil {
						return fmt.Errorf("couldn't make the guide post: %w", err)
					}
					msgID = th.ID
					// pin the post to the top of the forum (thread flag 2 = pinned)
					_, _ = c.S.ChannelEditComplex(th.ID, &discordgo.ChannelEdit{Flags: ptrFlags(discordgo.ChannelFlagPinned)})
				} else {
					m, err := c.S.ChannelMessageSendEmbed(ch.ID, e)
					if err != nil {
						return err
					}
					msgID = m.ID
					if err := c.S.ChannelMessagePin(ch.ID, m.ID); err != nil {
						return fmt.Errorf("posted, but couldn't pin it (the bot needs Manage Messages there): %w", err)
					}
				}
				_, _ = c.B.editConfig(c, "Posted the help guide", func(g *GuildConfig) error { g.Help.GuideMessage = msgID; return nil })
				return c.Ok("Posted and pinned the help guide in <#" + g.HelpChannel + ">.")
			}},
		{Name: "resolve", Desc: "Mark this help post as resolved", Category: "Help", Prefix: true,
			Run: func(c *Ctx) error {
				ch, err := c.S.Channel(c.Channel)
				if err != nil || !ch.IsThread() {
					return c.Fail("Use this inside a help post.")
				}
				g := c.Cfg()
				if g.HelpChannel != "" && ch.ParentID != g.HelpChannel {
					return c.Fail("Use this inside a help post in <#" + g.HelpChannel + ">.")
				}
				if ch.OwnerID != c.User.ID && !c.B.isStaff(c.Guild, c.Channel, c.Member) {
					return c.Fail("Only the person who made the post or staff can resolve it.")
				}
				edit := &discordgo.ChannelEdit{}
				name := ch.Name
				if !strings.HasPrefix(strings.ToLower(name), "[solved]") {
					name = trunc("[Solved] "+name, 100)
					edit.Name = name
				}
				if parent, err := c.S.Channel(ch.ParentID); err == nil && parent.Type == discordgo.ChannelTypeGuildForum {
					for _, t := range parent.AvailableTags {
						if n := strings.ToLower(t.Name); n == "resolved" || n == "solved" || n == "fixed" {
							tags := append([]string(nil), ch.AppliedTags...)
							if !contains(tags, t.ID) && len(tags) < 5 {
								tags = append(tags, t.ID)
							}
							edit.AppliedTags = &tags
						}
					}
				}
				if err := c.Reply(Embed(colGood, "", "Marked as resolved by "+c.User.Mention()+". Thanks!"), false); err != nil {
					return err
				}
				archived := true
				edit.Archived = &archived
				if _, err := c.S.ChannelEditComplex(c.Channel, edit); err != nil {
					return fmt.Errorf("couldn't close the post (the bot needs Manage Threads): %w", err)
				}
				return nil
			}},
		{Name: "helpdetect", Desc: "Manage help detection (points people asking for help to the help channel)", Category: "Help", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				sub("status", "Show how help detection is set up"),
				sub("test", "Check whether a message would be detected", optStr("message", "A sample message", true),
					optBool("context", "Pretend they mentioned Lune just before", false)),
				sub("settings", "Turn detection on/off and set cooldowns", optBool("enabled", "Detection on", false),
					optInt("user_cooldown", "Seconds before answering the same person again (default 600)", false, 1, 86400),
					optInt("channel_quiet", "Seconds before the same kind of answer in the same channel (default 120)", false, 1, 3600),
					optBool("answer_staff", "Answer staff too (off by default; handy for testing)", false)),
				sub("sensitivity", "How much context vague messages need", optStr("level", "Low, normal or high", true, sensLow, sensNormal, sensHigh)),
				sub("add", "Add your own phrase (or regex) on top of the built-in ones",
					optStr("phrase", "e.g. \"cant find my hive\" (start with re: for a regex)", true), optStr("category", "Which kind of answer it gets", true, catChoiceList()...)),
				sub("remove", "Turn off a built-in phrase, or delete one of yours", phraseOpt()),
				sub("restore", "Turn a built-in phrase back on", phraseOpt()),
				sub("edit", "Change a phrase (a built-in one is turned off and replaced by yours)", phraseOpt(),
					optStr("new_phrase", "The new wording", true), optStr("category", "Which kind of answer it gets", false, catChoiceList()...)),
				sub("phrases", "List the phrases in a category", optStr("category", "Which category", true, catChoiceList()...), optInt("page", "Page", false, 1, 100)),
				sub("category", "Turn a whole category on or off", optStr("category", "Which category", true, catChoiceList()...), optBool("enabled", "On", true)),
				sub("response", "Change the answer for a category ({help} {user} {download}); leave text out to reset",
					optStr("category", "Which category", true, catChoiceList()...), optStr("text", "The new answer", false)),
				sub("ignore", "Ignore (or stop ignoring) a channel or role", optChan("channel", "Channel", false), optRole("role", "Role", false)),
				sub("stats", "How often it answered, by category", optInt("days", "Days to count (default 30)", false, 1, 365)),
				sub("reset", "Remove your phrases, responses and changes, back to the defaults"),
			},
			Run: b.cmdHelpDetect},
	}
}

func phraseOpt() *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "phrase", Description: "Which phrase", Required: true, Autocomplete: true}
}

func (b *Bot) cmdHelpDetect(c *Ctx) error {
	g := c.Cfg()
	h := g.Help
	switch c.Sub {
	case "status", "":
		state := "**on**"
		if !h.Enabled {
			state = "**off**"
		}
		var offCats []string
		disabledPhrases := 0
		for _, d := range h.Disabled {
			if strings.HasPrefix(d, "cat:") {
				offCats = append(offCats, catLabel(strings.TrimPrefix(d, "cat:")))
			} else {
				disabledPhrases++
			}
		}
		e := Embed(colLune, "Help detection", fmt.Sprintf("Detection is %s. Help channel: %s.\nSensitivity: **%s**. Cooldown: %s per person, %s per channel. Staff: %s.",
			state, chanOr(g.HelpChannel), h.Sensitivity, durText(time.Duration(h.CooldownS)*time.Second), durText(time.Duration(h.ChannelQuietS)*time.Second), map[bool]string{true: "answered", false: "not answered"}[h.AnswerStaff]))
		if g.HelpChannel == "" {
			e.Description += "\n\n**Pick a help channel in `/setup` to turn it on.**"
		}
		var custom []string
		for _, p := range h.Custom {
			flag := ""
			if !p.Enabled {
				flag = " (off)"
			}
			if p.Regex {
				flag += " (regex)"
			}
			custom = append(custom, fmt.Sprintf("`%s` → %s%s", trunc(p.Text, 60), catLabel(p.Category), flag))
		}
		e.Fields = []*discordgo.MessageEmbedField{
			{Name: "Phrases", Value: fmt.Sprintf("%d built-in (%d turned off), %d of yours", BuiltinPhraseCount(), disabledPhrases, len(h.Custom)), Inline: true},
			{Name: "Categories off", Value: orStr(strings.Join(offCats, ", "), "none"), Inline: true},
			{Name: "Ignored", Value: listIDs(h.Ignore), Inline: true},
		}
		if len(custom) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Your phrases", Value: trunc(strings.Join(custom, "\n"), 1024)})
		}
		var changed []string
		for _, cat := range helpCategories {
			if strings.TrimSpace(h.Responses[cat]) != "" {
				changed = append(changed, catLabel(cat))
			}
		}
		if len(changed) > 0 {
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Custom answers", Value: strings.Join(changed, ", ")})
		}
		return c.Reply(e, true)
	case "test":
		sig := helpSignals{UserContext: c.Bool("context", false), ChannelContext: c.Bool("context", false)}
		d, why := DetectHelp(h, c.Str("message"), sig)
		e := Embed(colLune, "Detection test", "")
		e.Fields = []*discordgo.MessageEmbedField{{Name: "Read as", Value: "`" + trunc(orStr(normalize(c.Str("message")), " "), 900) + "`"}}
		if d == nil {
			e.Description = "Not detected: " + why + "."
		} else {
			e.Description = "Detected: " + describeDetection(d)
			e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "It would answer", Value: fillTemplate(helpResponse(h, d.Category), c.B.helpVars(g, c.User.ID))})
			if g.HelpChannel == "" {
				e.Fields = append(e.Fields, &discordgo.MessageEmbedField{Name: "Note", Value: "No help channel is set, so it won't answer yet. Pick one in `/setup`."})
			}
		}
		return c.Reply(e, true)
	case "settings":
		_, err := b.editConfig(c, "Changed help detection settings", func(g *GuildConfig) error {
			if c.Has("enabled") {
				g.Help.Enabled = c.Bool("enabled", true)
			}
			if c.Has("user_cooldown") {
				g.Help.CooldownS = c.Int("user_cooldown", 600)
			}
			if c.Has("channel_quiet") {
				g.Help.ChannelQuietS = c.Int("channel_quiet", 120)
			}
			if c.Has("answer_staff") {
				g.Help.AnswerStaff = c.Bool("answer_staff", false)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "sensitivity":
		lvl := c.Str("level")
		if lvl != sensLow && lvl != sensNormal && lvl != sensHigh {
			return c.Fail("Pick low, normal or high.")
		}
		if _, err := b.editConfig(c, "Set help detection sensitivity to "+lvl, func(g *GuildConfig) error { g.Help.Sensitivity = lvl; return nil }); err != nil {
			return err
		}
		return c.Ok(map[string]string{
			sensLow:    "Sensitivity is **low**: vague messages are only answered when they name Lune or the macro.",
			sensNormal: "Sensitivity is **normal**: vague messages are answered when they name Lune, or the person mentioned it in the last few minutes.",
			sensHigh:   "Sensitivity is **high**: vague messages are also answered when the channel was just talking about Lune, and matching is looser.",
		}[lvl])
	case "add":
		text, cat := strings.TrimSpace(c.Str("phrase")), c.Str("category")
		if !validCategory(cat) {
			return c.Fail("Pick a category.")
		}
		hp := HelpPhrase{Text: text, Category: cat, Enabled: true}
		if strings.HasPrefix(strings.ToLower(text), "re:") {
			hp.Regex, hp.Text = true, strings.TrimSpace(text[3:])
			if err := checkPattern(hp.Text); err != nil {
				return c.Fail(capFirst(err.Error()) + ".")
			}
		} else if len(tokenize(text)) == 0 {
			return c.Fail("That phrase has no words left after cleaning it up. Try something more specific.")
		} else {
			hp.Text = strings.Join(strings.Fields(strings.ToLower(text)), " ")
		}
		_, err := b.editConfig(c, "Added help phrase "+hp.Text, func(g *GuildConfig) error {
			for _, p := range g.Help.Custom {
				if p.Text == hp.Text && p.Regex == hp.Regex {
					return fmt.Errorf("you already have that phrase")
				}
				if p.ID >= hp.ID {
					hp.ID = p.ID + 1
				}
			}
			if hp.ID == 0 {
				hp.ID = 1
			}
			g.Help.Custom = append(g.Help.Custom, hp)
			return nil
		})
		if err != nil {
			return c.Fail(capFirst(err.Error()) + ".")
		}
		note := ""
		if !hp.Regex {
			if p := newPhrase(hp.Text, cat); !p.specific {
				note = "\nIt doesn't name Lune or the macro, so it only counts when the message mentions Lune (or there's recent context, depending on sensitivity)."
			}
		}
		return c.Ok(fmt.Sprintf("Added `%s` → %s.%s Try it with `/helpdetect test`.", hp.Text, catLabel(cat), note))
	case "remove", "restore", "edit":
		key := strings.TrimSpace(c.Str("phrase"))
		if strings.HasPrefix(key, "c:") { // one of the server's own (from autocomplete)
			id := 0
			_, _ = fmt.Sscanf(key, "c:%d", &id)
			return b.editCustomPhrase(c, id)
		}
		for _, p := range h.Custom {
			if strings.EqualFold(p.Text, key) {
				return b.editCustomPhrase(c, p.ID)
			}
		}
		bp := findBuiltin(key)
		if bp == nil {
			return c.Fail("No phrase like that. Start typing and pick one from the list.")
		}
		switch c.Sub {
		case "remove":
			if _, err := b.editConfig(c, "Turned off help phrase "+bp.text, func(g *GuildConfig) error {
				if !contains(g.Help.Disabled, bp.text) {
					g.Help.Disabled = append(g.Help.Disabled, bp.text)
				}
				return nil
			}); err != nil {
				return err
			}
			return c.Ok("Turned off the built-in phrase `" + bp.text + "`. `/helpdetect restore` brings it back.")
		case "restore":
			if _, err := b.editConfig(c, "Turned on help phrase "+bp.text, func(g *GuildConfig) error { g.Help.Disabled = remove(g.Help.Disabled, bp.text); return nil }); err != nil {
				return err
			}
			return c.Ok("`" + bp.text + "` is on again.")
		default: // edit a built-in: turn it off and add the new wording as the server's own
			cat := bp.cat
			if c.Str("category") != "" {
				cat = c.Str("category")
			}
			nt := strings.Join(strings.Fields(strings.ToLower(c.Str("new_phrase"))), " ")
			if len(tokenize(nt)) == 0 {
				return c.Fail("The new wording has no words left after cleaning it up.")
			}
			_, err := b.editConfig(c, "Replaced help phrase "+bp.text, func(g *GuildConfig) error {
				if !contains(g.Help.Disabled, bp.text) {
					g.Help.Disabled = append(g.Help.Disabled, bp.text)
				}
				id := 1
				for _, p := range g.Help.Custom {
					if p.ID >= id {
						id = p.ID + 1
					}
				}
				g.Help.Custom = append(g.Help.Custom, HelpPhrase{ID: id, Text: nt, Category: cat, Enabled: true})
				return nil
			})
			if err != nil {
				return err
			}
			return c.Ok(fmt.Sprintf("Replaced `%s` with `%s` → %s.", bp.text, nt, catLabel(cat)))
		}
	case "phrases":
		cat := c.Str("category")
		if !validCategory(cat) {
			return c.Fail("Pick a category.")
		}
		list := phraseList(cat)
		var lines []string
		for _, t := range list {
			if contains(h.Disabled, t) {
				lines = append(lines, "~~"+t+"~~")
			} else {
				lines = append(lines, t)
			}
		}
		for _, p := range h.Custom {
			if p.Category == cat {
				lines = append(lines, "**"+p.Text+"** (yours)")
			}
		}
		const per = 40
		pages := (len(lines) + per - 1) / per
		page := min(max(c.Int("page", 1), 1), max(pages, 1))
		from := (page - 1) * per
		to := min(from+per, len(lines))
		e := Embed(colLune, catLabel(cat)+" phrases", trunc(strings.Join(lines[from:to], "\n"), 4000))
		e.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Page %d of %d · %d phrases · crossed out = turned off", page, pages, len(lines))}
		if contains(h.Disabled, "cat:"+cat) {
			e.Description = "**This whole category is turned off.**\n\n" + e.Description
		}
		return c.Reply(e, true)
	case "category":
		cat := c.Str("category")
		if !validCategory(cat) {
			return c.Fail("Pick a category.")
		}
		on := c.Bool("enabled", true)
		if _, err := b.editConfig(c, fmt.Sprintf("Turned help category %s %s", cat, onOff(on)), func(g *GuildConfig) error {
			g.Help.Disabled = remove(g.Help.Disabled, "cat:"+cat)
			if !on {
				g.Help.Disabled = append(g.Help.Disabled, "cat:"+cat)
			}
			return nil
		}); err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("%s is now %s.", catLabel(cat), onOff(on)))
	case "response":
		cat, text := c.Str("category"), strings.TrimSpace(c.Str("text"))
		if !validCategory(cat) {
			return c.Fail("Pick a category.")
		}
		if text != "" && !strings.Contains(text, "{help}") {
			return c.Fail("Include `{help}` so the answer points to the help channel.")
		}
		if _, err := b.editConfig(c, "Changed the help answer for "+cat, func(g *GuildConfig) error {
			if text == "" {
				delete(g.Help.Responses, cat)
			} else {
				g.Help.Responses[cat] = trunc(text, 1500)
			}
			return nil
		}); err != nil {
			return err
		}
		g = c.Cfg()
		return c.Ok("The answer for " + catLabel(cat) + " is now:\n> " + fillTemplate(helpResponse(g.Help, cat), c.B.helpVars(g, c.User.ID)))
	case "ignore":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		if ch == "" && role == "" {
			return c.Fail("Pick a channel or a role.")
		}
		_, err := b.editConfig(c, "Changed the help detection ignore list", func(g *GuildConfig) error {
			if ch != "" {
				g.Help.Ignore.Channels = toggle(g.Help.Ignore.Channels, ch)
			}
			if role != "" {
				g.Help.Ignore.Roles = toggle(g.Help.Ignore.Roles, role)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Updated. Ignored now: " + listIDs(c.Cfg().Help.Ignore))
	case "stats":
		days := c.Int("days", 30)
		sum := c.B.statSum(c.Guild, days)
		var lines []string
		for _, cat := range helpCategories {
			if n := sum["help_"+cat]; n > 0 {
				lines = append(lines, fmt.Sprintf("%s: **%d**", catLabel(cat), n))
			}
		}
		e := Embed(colLune, fmt.Sprintf("Help detection · last %d days", days), fmt.Sprintf("Answered **%d** times.", sum["help"]))
		if len(lines) > 0 {
			e.Description += "\n\n" + strings.Join(lines, "\n")
		}
		e.Description += "\n" + sparkline(c.B.statDays(c.Guild, "help", min(days, 30)))
		return c.Reply(e, true)
	case "reset":
		return c.confirm("Remove your own phrases, custom answers, turned-off phrases and categories, and set sensitivity back to normal? Cooldowns and the help channel stay.", "hdreset")
	}
	return nil
}

// editCustomPhrase removes, restores (turns on) or edits one of the server's own phrases.
func (b *Bot) editCustomPhrase(c *Ctx, id int) error {
	var found *HelpPhrase
	for _, p := range c.Cfg().Help.Custom {
		if p.ID == id {
			p := p
			found = &p
		}
	}
	if found == nil {
		return c.Fail("That phrase doesn't exist anymore.")
	}
	var msg string
	_, err := b.editConfig(c, "Changed help phrase "+found.Text, func(g *GuildConfig) error {
		for i := range g.Help.Custom {
			p := &g.Help.Custom[i]
			if p.ID != id {
				continue
			}
			switch c.Sub {
			case "remove":
				g.Help.Custom = append(g.Help.Custom[:i], g.Help.Custom[i+1:]...)
				msg = "Deleted your phrase `" + found.Text + "`."
			case "restore":
				p.Enabled = true
				msg = "`" + p.Text + "` is on."
			case "edit":
				nt := strings.TrimSpace(c.Str("new_phrase"))
				if p.Regex {
					nt = strings.TrimSpace(strings.TrimPrefix(nt, "re:"))
					if err := checkPattern(nt); err != nil {
						return err
					}
				} else {
					nt = strings.Join(strings.Fields(strings.ToLower(nt)), " ")
					if len(tokenize(nt)) == 0 {
						return fmt.Errorf("the new wording has no words left after cleaning it up")
					}
				}
				p.Text = nt
				if cat := c.Str("category"); validCategory(cat) {
					p.Category = cat
				}
				msg = fmt.Sprintf("Changed it to `%s` → %s.", p.Text, catLabel(p.Category))
			}
			return nil
		}
		return fmt.Errorf("that phrase doesn't exist anymore")
	})
	if err != nil {
		return c.Fail(capFirst(err.Error()) + ".")
	}
	return c.Ok(msg)
}

func (b *Bot) helpForms() {
	b.modals["faq"] = func(c *Ctx, args []string, f map[string]string) error {
		if !b.isAdminCtx(c) {
			return c.Fail("You don't have permission to do that.")
		}
		key := slug(f["key"])
		entry := FAQEntry{Key: key, Title: f["title"], Text: f["text"]}
		_, err := b.editConfig(c, "Saved FAQ entry "+key, func(g *GuildConfig) error {
			old := ""
			if len(args) == 2 {
				old = args[1]
			}
			for i, x := range g.FAQ {
				if x.Key == old || (old == "" && x.Key == key) {
					g.FAQ[i] = entry
					return nil
				}
			}
			g.FAQ = append(g.FAQ, entry)
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved `/faq " + key + "`.")
	}
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.Trim(reSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		s = "rule"
	}
	return trunc(s, 32)
}

func chanOr(id string) string {
	if id == "" {
		return "not set"
	}
	return "<#" + id + ">"
}

func listIDs(ig Ignore) string {
	var parts []string
	for _, c := range ig.Channels {
		parts = append(parts, "<#"+c+">")
	}
	for _, r := range ig.Roles {
		parts = append(parts, "<@&"+r+">")
	}
	for _, u := range ig.Users {
		parts = append(parts, "<@"+u+">")
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}

func ptrFlags(f discordgo.ChannelFlags) *discordgo.ChannelFlags { return &f }

// ti makes a form text box.
func ti(id, label, value string, required, long bool, max int) discordgo.TextInput {
	style := discordgo.TextInputShort
	if long {
		style = discordgo.TextInputParagraph
	}
	return discordgo.TextInput{CustomID: id, Label: trunc(label, 45), Value: value, Required: required, Style: style, MaxLength: max}
}
