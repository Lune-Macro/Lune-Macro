package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Support detection: when someone asks for help in a normal channel ("is lune broken?", "my macro
// keeps crashing"), point them at the help channel. It never opens tickets or private channels.

// HelpRule is one kind of support question. Patterns are matched against the normalized message
// (lowercase, apostrophes dropped, typos fixed, abbreviations expanded).
type HelpRule struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Patterns []string `json:"patterns"` // regex (RE2: no catastrophic backtracking possible)
	Response string   `json:"response"` // {help} {getlune} {user}
	Enabled  bool     `json:"enabled"`
}

// subject: something that's clearly about Lune or the user's own setup.
const subj = `(lune|the macro|my macro|macro|it|the app|lune\.exe|the exe)`

func DefaultHelpRules() []HelpRule {
	return []HelpRule{
		{ID: "install", Name: "Installing / downloading", Enabled: true,
			Patterns: []string{
				`\b(how|where)\b.{0,25}\b(install|download|get|setup|set up)\b.{0,25}\b(lune|the macro|this macro|it)\b`,
				`\b(download|install)\w* link\b`,
				`\bwhere (is|do i get|can i get|to get) (lune|the macro|the download)\b`,
			},
			Response: "Need installation help? Check {getlune}!"},
		{ID: "launch", Name: "Won't open / launch", Enabled: true,
			Patterns: []string{
				`\b` + subj + `\b.{0,25}\b(wont|cant|doesnt|dont|isnt|not|will not|can not|cannot)( even)? (open|launch|start|run|load)\w*`,
				`\b(cant|cannot|can not|unable to)( even)? (open|launch|run|start) (lune|the macro|it|the app)\b`,
				`\b(lune|the macro|it)\b.{0,15}\bwindows protected\b`,
			},
			Response: "Having trouble launching Lune? Head over to {help} and create a help post."},
		{ID: "crash", Name: "Crashes / closing / freezing", Enabled: true,
			Patterns: []string{
				`\b(lune|the macro|my macro|macro|it|the app)\b.{0,25}\b(crash\w*|keeps closing|closes|closing( itself| on its own)?|closed (itself|on its own)|shuts? (down|off)|freez\w*|froze|not responding|stopped responding)\b`,
				`\b(crash\w*|freez\w*)\b.{0,15}\b(lune|the macro|my macro)\b`,
			},
			Response: "Experiencing crashes? Make a help post in {help} and include your error message."},
		{ID: "error", Name: "Error messages", Enabled: true,
			Patterns: []string{
				`\b(i|im|my|lune|the macro|it)\b.{0,30}\b(got|getting|get|gives|giving|says|showing|shows|popped up|throws|threw)\b.{0,15}\b(an |this |the |a )?(error|exception)\b`,
				`\b(lune|macro)\b.{0,15}\berror\b`,
				`\b(error|exception|crash report)\b.{0,40}\b(lune|the macro|my macro|macro)\b`,
			},
			Response: "Got an error? Make a help post in {help} with a screenshot of it and your Lune version."},
		{ID: "broken", Name: "Broken / not working", Enabled: true,
			Patterns: []string{
				`\b(lune|the macro|my macro|macro|it)\b.{0,25}\b(broken|broke|bugged|bugging|glitch\w*|not working|doesnt work|dont work|isnt working|stopped working|wont work|not doing anything|does nothing|messed up|is down)\b`,
				`\b(broken|bugged)\b.{0,10}\b(lune|the macro)\b`,
			},
			Response: "Having issues with Lune? Create a help post in {help} and someone can help you out."},
		{ID: "behaviour", Name: "Not gathering / moving / reading", Enabled: true,
			Patterns: []string{
				`\b(lune|the macro|my macro|macro|it)\b.{0,25}\b(wont|doesnt|isnt|not|dont|never)( even)? (gather\w*|walk\w*|mov\w*|convert\w*|doing quests|do quests|read\w*|detect\w*|plac\w*|go(ing)? to (the )?(field|hive)|find\w* (roblox|the hive))`,
				`\b(lune|macro)\b.{0,20}\b(stuck|walks? into|wrong field|wrong way)\b`,
			},
			Response: "Lune not doing what it should? Make a help post in {help} with your settings and a screenshot."},
		{ID: "general", Name: "Asking for help with Lune", Enabled: true,
			Patterns: []string{
				`^(help|i need help|need help|can (someone|anyone|somebody) help( me)?|anyone (know|able to help))\b.{0,50}\b(lune|the macro|macro)\b`,
				`\bhelp (me )?(with|w) (lune|the macro|my macro)\b`,
			},
			Response: "Need a hand with Lune? Create a help post in {help} and someone can help you out."},
	}
}

// notAProblem: messages that mention a problem but aren't asking for help.
var reNotAProblem = regexp.MustCompile(`\b(fixed|works now|working now|nvm|never ?mind|not broken|isnt broken|no longer|solved|got it working|figured it out|lol jk|jk)\b`)

var abbreviations = map[string]string{
	"pls": "please", "plz": "please", "u": "you", "ur": "your", "r": "are", "y": "why", "dl": "download",
	"instal": "install", "instll": "install", "dwnload": "download", "donwload": "download", "downlaod": "download",
	"wont": "wont", "dosent": "doesnt", "doesent": "doesnt", "dosnt": "doesnt", "doesn": "doesnt", "dnt": "dont",
	"isn": "isnt", "cnt": "cant", "brokn": "broken", "borked": "broken", "wrking": "working", "workin": "working", "wroking": "working",
	"opn": "open", "lauch": "launch", "luanch": "launch", "craash": "crash", "crsh": "crash", "crahs": "crash",
	"crashs": "crashes", "crashin": "crashing", "crashign": "crashing", "eror": "error", "errror": "error", "erorr": "error",
	"macr": "macro", "marco": "macro", "maco": "macro", "luen": "lune", "lnue": "lune", "frezes": "freezes", "freezin": "freezing",
	"rn": "right now", "smth": "something", "sm": "some", "ppl": "people", "idk": "i dont know", "w/": "with",
}

// vocab is fixed for one-letter typos ("crashng", "brokne"...).
var vocab = []string{"crash", "crashes", "crashing", "crashed", "broken", "working", "install", "download", "launch", "opening",
	"freezing", "freezes", "error", "macro", "gathering", "converting", "detecting", "responding"}

var (
	reApos    = regexp.MustCompile(`['’‘` + "`" + `]`)
	reSpaces  = regexp.MustCompile(`\s+`)
	reNonText = regexp.MustCompile(`[^a-z0-9.?!/\s]`)
)

// normalize turns a message into the form the help patterns are written against.
func normalize(s string) string {
	s = strings.ToLower(s)
	s = reApos.ReplaceAllString(s, "")
	s = reNonText.ReplaceAllString(s, " ")
	s = collapseRepeats(s)
	words := strings.Fields(s)
	for i, w := range words {
		core := strings.TrimRight(w, ".?!")
		tail := w[len(core):]
		if v, ok := abbreviations[core]; ok {
			words[i] = v + tail
			continue
		}
		if len(core) >= 5 {
			for _, v := range vocab {
				if core != v && abs(len(core)-len(v)) <= 1 && lev(core, v) == 1 {
					words[i] = v + tail
					break
				}
			}
		}
	}
	return reSpaces.ReplaceAllString(strings.Join(words, " "), " ")
}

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

// compiled help patterns, cached by source text.
var (
	hpMu    sync.Mutex
	hpCache = map[string]*regexp.Regexp{}
)

func helpRe(p string) *regexp.Regexp {
	hpMu.Lock()
	defer hpMu.Unlock()
	if r, ok := hpCache[p]; ok {
		return r
	}
	r, err := regexp.Compile(p)
	if err != nil {
		r = nil
	}
	hpCache[p] = r
	return r
}

// MatchHelp finds the first enabled rule the message matches ("" if none or if it isn't really a
// support question). Rules are tried in the order they're listed.
func MatchHelp(rules []HelpRule, text string) *HelpRule {
	if len(text) < 6 || len(text) > 600 {
		return nil
	}
	n := normalize(text)
	if len(strings.Fields(n)) < 2 || reNotAProblem.MatchString(n) {
		return nil
	}
	for i := range rules {
		r := &rules[i]
		if !r.Enabled {
			continue
		}
		for _, p := range r.Patterns {
			if re := helpRe(p); re != nil && re.MatchString(n) {
				return r
			}
		}
	}
	return nil
}

// phrasesToPattern turns admin-friendly trigger phrases ("wont open; cant launch") into a pattern.
func phrasesToPattern(s string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' }) {
		p = normalize(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		words := strings.Fields(p)
		for i, w := range words {
			words[i] = regexp.QuoteMeta(w)
		}
		parts = append(parts, strings.Join(words, `\s+`))
	}
	if len(parts) == 0 {
		return ""
	}
	return `\b(` + strings.Join(parts, "|") + `)\b`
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
	return map[string]string{"help": help, "getlune": get, "user": "<@" + user + ">"}
}

// helpDetect answers support questions asked outside the help channel.
func (b *Bot) helpDetect(m *discordgo.Message, g GuildConfig, parent string) {
	h := g.Help
	if !h.Enabled || g.HelpChannel == "" || m.ChannelID == g.HelpChannel || parent == g.HelpChannel {
		return
	}
	if ignored(h.Ignore, m.ChannelID, parent, m.Member, m.Author.ID) || (!h.AnswerStaff && b.isStaff(m.GuildID, m.ChannelID, m.Member)) {
		return
	}
	r := MatchHelp(h.Rules, m.Content)
	if r == nil {
		return
	}
	// one answer per user per cooldown, and not the same answer twice in a row in a channel
	if b.hcd.hit("u"+m.GuildID+m.Author.ID, time.Duration(h.CooldownMin)*time.Minute) > 0 {
		return
	}
	if b.hcd.hit("c"+m.ChannelID+r.ID, time.Duration(h.ChannelQuietS)*time.Second) > 0 {
		return
	}
	text := fillTemplate(r.Response, b.helpVars(g, m.Author.ID))
	_, err := b.S.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{Content: text, Reference: m.Reference(),
		AllowedMentions: &discordgo.MessageAllowedMentions{}})
	if err == nil {
		b.stat(m.GuildID, "help", 1)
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
		{Name: "helpdetect", Desc: "Manage support detection rules", Category: "Help", Perm: PermAdmin,
			Options: []*discordgo.ApplicationCommandOption{
				sub("list", "Show the rules"),
				sub("test", "Check which rule a message would trigger", optStr("message", "A sample message", true)),
				sub("add", "Add a rule (opens a form)"),
				sub("edit", "Edit a rule", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "rule", Description: "Which rule", Required: true, Autocomplete: true}),
				sub("toggle", "Turn a rule on or off", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "rule", Description: "Which rule", Required: true, Autocomplete: true}),
				sub("remove", "Remove a rule", &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "rule", Description: "Which rule", Required: true, Autocomplete: true}),
				sub("settings", "Turn detection on/off and set cooldowns", optBool("enabled", "Detection on", false), optInt("user_cooldown", "Minutes before answering the same person again", false, 1, 1440), optInt("channel_quiet", "Seconds before the same answer in the same channel", false, 10, 3600), optBool("answer_staff", "Answer staff too (off by default; handy for testing)", false)),
				sub("ignore", "Ignore (or stop ignoring) a channel or role", optChan("channel", "Channel", false), optRole("role", "Role", false)),
				sub("reset", "Go back to the default rules"),
			},
			Run: b.cmdHelpDetect},
	}
}

func (b *Bot) cmdHelpDetect(c *Ctx) error {
	g := c.Cfg()
	find := func(id string) *HelpRule {
		for i := range g.Help.Rules {
			if g.Help.Rules[i].ID == id || strings.EqualFold(g.Help.Rules[i].Name, id) {
				return &g.Help.Rules[i]
			}
		}
		return nil
	}
	switch c.Sub {
	case "list":
		var lines []string
		for _, r := range g.Help.Rules {
			st := "on"
			if !r.Enabled {
				st = "off"
			}
			lines = append(lines, fmt.Sprintf("`%s` **%s** (%s) · %d pattern(s)\n> %s", r.ID, r.Name, st, len(r.Patterns), trunc(r.Response, 120)))
		}
		state := "on"
		if !g.Help.Enabled {
			state = "**off**"
		}
		head := fmt.Sprintf("Detection is %s. Help channel: %s. Cooldown: %d min per person, %ds per channel. Staff: %s.\n\n", state, chanOr(g.HelpChannel), g.Help.CooldownMin, g.Help.ChannelQuietS, map[bool]string{true: "answered", false: "not answered"}[g.Help.AnswerStaff])
		return c.Reply(Embed(colDark, "Support detection", trunc(head+strings.Join(lines, "\n"), 4000)), true)
	case "test":
		msg := c.Str("message")
		r := MatchHelp(g.Help.Rules, msg)
		norm := "`" + trunc(normalize(msg), 300) + "`"
		if r == nil {
			return c.Info("No rule matches.\nRead as: " + norm)
		}
		return c.Info(fmt.Sprintf("Matches **%s** (`%s`) and would reply:\n> %s\nRead as: %s", r.Name, r.ID, fillTemplate(r.Response, b.helpVars(g, c.User.ID)), norm))
	case "add":
		return c.Modal("hd:new", "New detection rule",
			ti("name", "Name", "", true, false, 60),
			ti("phrases", "Trigger phrases (one per line) or re: regex", "", true, true, 1500),
			ti("response", "Reply ({help}, {getlune}, {user})", "", true, true, 400))
	case "edit":
		r := find(c.Str("rule"))
		if r == nil {
			return c.Fail("No rule with that ID.")
		}
		return c.Modal("hd:edit:"+r.ID, "Edit rule", ti("name", "Name", r.Name, true, false, 60),
			ti("phrases", "Patterns (one per line; re: for regex)", "re: "+strings.Join(r.Patterns, "\nre: "), true, true, 3000),
			ti("response", "Reply ({help}, {getlune}, {user})", r.Response, true, true, 400))
	case "toggle", "remove":
		r := find(c.Str("rule"))
		if r == nil {
			return c.Fail("No rule with that ID.")
		}
		id := r.ID
		_, err := b.editConfig(c, c.Sub+" help rule "+id, func(g *GuildConfig) error {
			out := g.Help.Rules[:0]
			for _, x := range g.Help.Rules {
				if x.ID == id {
					if c.Sub == "remove" {
						continue
					}
					x.Enabled = !x.Enabled
				}
				out = append(out, x)
			}
			g.Help.Rules = out
			return nil
		})
		if err != nil {
			return err
		}
		if c.Sub == "remove" {
			return c.Ok("Removed rule `" + id + "`.")
		}
		return c.Ok("Turned rule `" + id + "` " + map[bool]string{true: "off", false: "on"}[r.Enabled] + ".")
	case "settings":
		_, err := b.editConfig(c, "Changed support detection settings", func(g *GuildConfig) error {
			if c.Has("enabled") {
				g.Help.Enabled = c.Bool("enabled", true)
			}
			if c.Has("user_cooldown") {
				g.Help.CooldownMin = c.Int("user_cooldown", 10)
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
	case "ignore":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		if ch == "" && role == "" {
			return c.Fail("Pick a channel or a role.")
		}
		_, err := b.editConfig(c, "Changed support detection ignore list", func(g *GuildConfig) error {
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
		return c.Ok("Updated. Ignored now: " + listIDs(b.cfg.get(c.Guild).Help.Ignore))
	case "reset":
		return c.confirm("Replace all support detection rules with the defaults?", "hdreset")
	}
	return nil
}

// patternsFromForm reads the form's pattern box: "re: <regex>" lines are kept as regex, other lines
// are trigger phrases. Every regex is checked before saving.
func patternsFromForm(s string) ([]string, error) {
	var out, phrases []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "re:") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "re:"))
			if err := checkPattern(p); err != nil {
				return nil, err
			}
			out = append(out, p)
		} else {
			phrases = append(phrases, line)
		}
	}
	if len(phrases) > 0 {
		out = append(out, phrasesToPattern(strings.Join(phrases, ";")))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("add at least one phrase or pattern")
	}
	return out, nil
}

func (b *Bot) helpForms() {
	b.modals["hd"] = func(c *Ctx, args []string, f map[string]string) error {
		if !b.isAdminCtx(c) {
			return c.Fail("You don't have permission to do that.")
		}
		pats, err := patternsFromForm(f["phrases"])
		if err != nil {
			return c.Fail(capFirst(err.Error()) + ".")
		}
		name, resp := f["name"], f["response"]
		editing := len(args) == 2 && args[0] == "edit"
		_, err = b.editConfig(c, "Saved help rule "+name, func(g *GuildConfig) error {
			if editing {
				for i := range g.Help.Rules {
					if g.Help.Rules[i].ID == args[1] {
						g.Help.Rules[i].Name, g.Help.Rules[i].Patterns, g.Help.Rules[i].Response = name, pats, resp
						return nil
					}
				}
				return fmt.Errorf("that rule doesn't exist anymore")
			}
			id := slug(name)
			for _, r := range g.Help.Rules {
				if r.ID == id {
					id = fmt.Sprintf("%s-%d", id, len(g.Help.Rules)+1)
				}
			}
			// new rules go before the generic ones so specific answers win
			g.Help.Rules = append([]HelpRule{{ID: id, Name: name, Patterns: pats, Response: resp, Enabled: true}}, g.Help.Rules...)
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved **" + name + "**. Try it with `/helpdetect test`.")
	}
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
