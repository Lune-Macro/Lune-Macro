package main

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/bwmarrin/discordgo"
)

// Automod checks every message from non-staff members against the server's rules and takes the
// rule's actions. Thresholds default to values that ordinary chatting doesn't reach.

type AMRule struct {
	Enabled   bool     `json:"enabled"`
	Threshold int      `json:"threshold"` // what counts depends on the rule (messages, mentions, %...)
	Window    int      `json:"window"`    // seconds, for rules that count over time
	Actions   []string `json:"actions"`   // delete, warn, timeout, kick, ban, tempban, notify
	Minutes   int      `json:"minutes"`   // timeout / tempban length
}

type RaidConfig struct {
	Enabled bool   `json:"enabled"`
	Joins   int    `json:"joins"`   // this many joins...
	Window  int    `json:"window"`  // ...within this many seconds starts raid mode
	Action  string `json:"action"`  // during raid mode, new accounts (under 7 days) are: none | timeout | kick
	Minutes int    `json:"minutes"` // how long raid mode lasts
}

type AutomodConfig struct {
	Enabled        bool               `json:"enabled"`
	Rules          map[string]*AMRule `json:"rules"`
	BannedWords    []string           `json:"banned_words"`
	AllowedInvites []string           `json:"allowed_invites"` // invite codes that are fine (e.g. this server's)
	AllowedDomains []string           `json:"allowed_domains"`
	Ignore         Ignore             `json:"ignore"`
	Raid           RaidConfig         `json:"raid"`
}

// AMRuleInfo describes each rule for /automod.
var AMRuleInfo = []struct{ Key, Name, Unit string }{
	{"spam", "Message spam", "messages within the window"},
	{"duplicates", "Duplicate messages", "identical messages within the window"},
	{"mentions", "Mass mentions", "user mentions in one message"},
	{"rolementions", "Role / @everyone mentions", "role mentions in one message"},
	{"invites", "Discord invites", "(other servers' invites)"},
	{"links", "Suspicious links", "(IP links, shorteners, IP loggers, risky downloads)"},
	{"phishing", "Phishing", "(lookalike Discord/Steam/Roblox sites, gift scams)"},
	{"words", "Banned words", "(see /automod words)"},
	{"caps", "Excessive caps", "% capital letters (messages of 15+ letters)"},
	{"emoji", "Emoji spam", "emoji in one message"},
	{"repeated", "Repeated characters", "of the same character in a row"},
	{"newaccount", "New accounts posting links", "days: accounts younger than this can't post links"},
}

func DefaultAutomod() AutomodConfig {
	return AutomodConfig{Enabled: true, Rules: map[string]*AMRule{
		"spam":         {Enabled: true, Threshold: 6, Window: 5, Actions: []string{"delete", "timeout", "notify"}, Minutes: 5},
		"duplicates":   {Enabled: true, Threshold: 4, Window: 30, Actions: []string{"delete", "warn"}},
		"mentions":     {Enabled: true, Threshold: 6, Actions: []string{"delete", "timeout", "notify"}, Minutes: 10},
		"rolementions": {Enabled: true, Threshold: 3, Actions: []string{"delete", "notify"}},
		"invites":      {Enabled: true, Actions: []string{"delete"}},
		"links":        {Enabled: true, Actions: []string{"delete", "notify"}},
		"phishing":     {Enabled: true, Actions: []string{"delete", "timeout", "notify"}, Minutes: 60},
		"words":        {Enabled: true, Actions: []string{"delete"}},
		"caps":         {Enabled: false, Threshold: 80, Actions: []string{"delete"}},
		"emoji":        {Enabled: false, Threshold: 12, Actions: []string{"delete"}},
		"repeated":     {Enabled: false, Threshold: 20, Actions: []string{"delete"}},
		"newaccount":   {Enabled: false, Threshold: 3, Actions: []string{"delete", "notify"}},
	}, Raid: RaidConfig{Enabled: true, Joins: 10, Window: 20, Action: "none", Minutes: 10}}
}

func (a *AutomodConfig) fill() {
	d := DefaultAutomod()
	if a.Rules == nil {
		a.Rules = map[string]*AMRule{}
	}
	for k, v := range d.Rules {
		if _, ok := a.Rules[k]; !ok {
			a.Rules[k] = v
		}
	}
	if a.Raid.Joins == 0 {
		a.Raid = d.Raid
	}
}

func cloneRules(m map[string]*AMRule) map[string]*AMRule {
	out := map[string]*AMRule{}
	for k, v := range m {
		cp := *v
		cp.Actions = append([]string(nil), v.Actions...)
		out[k] = &cp
	}
	return out
}

// amState is the short-term memory automod needs (recent messages per user, joins).
type amState struct {
	mu    sync.Mutex
	msgs  map[string][]amMsg // guild+user -> recent messages
	joins map[string][]time.Time
	raid  map[string]time.Time // guild -> raid mode until
}

type amMsg struct {
	at   time.Time
	text string
}

func newAMState() *amState {
	return &amState{msgs: map[string][]amMsg{}, joins: map[string][]time.Time{}, raid: map[string]time.Time{}}
}

// note records a message and returns how many messages and identical messages the user sent
// within the windows.
func (s *amState) note(key, text string, spamWin, dupWin time.Duration) (inSpam, dups int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	keep := s.msgs[key][:0]
	maxWin := spamWin
	if dupWin > maxWin {
		maxWin = dupWin
	}
	for _, m := range s.msgs[key] {
		if now.Sub(m.at) <= maxWin {
			keep = append(keep, m)
		}
	}
	keep = append(keep, amMsg{now, strings.ToLower(strings.TrimSpace(text))})
	if len(keep) > 50 {
		keep = keep[len(keep)-50:]
	}
	s.msgs[key] = keep
	t := keep[len(keep)-1].text
	for _, m := range keep {
		if now.Sub(m.at) <= spamWin {
			inSpam++
		}
		if t != "" && now.Sub(m.at) <= dupWin && m.text == t {
			dups++
		}
	}
	if len(s.msgs) > 5000 {
		for k, v := range s.msgs {
			if len(v) == 0 || now.Sub(v[len(v)-1].at) > 10*time.Minute {
				delete(s.msgs, k)
			}
		}
	}
	return
}

func (s *amState) clear(key string) { s.mu.Lock(); delete(s.msgs, key); s.mu.Unlock() }

// joined records a join and says whether raid mode just started.
func (s *amState) joined(guild string, r RaidConfig) (started bool, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	keep := s.joins[guild][:0]
	for _, t := range s.joins[guild] {
		if now.Sub(t) <= time.Duration(r.Window)*time.Second {
			keep = append(keep, t)
		}
	}
	keep = append(keep, now)
	s.joins[guild] = keep
	if until, ok := s.raid[guild]; ok && now.Before(until) {
		return false, true
	}
	if r.Enabled && len(keep) >= r.Joins {
		s.raid[guild] = now.Add(time.Duration(r.Minutes) * time.Minute)
		return true, true
	}
	return false, false
}

// Detection --------------------------------------------------------------------------------

var (
	reURL      = regexp.MustCompile(`(?i)\bhttps?://[^\s<>()]+`)
	reInvite   = regexp.MustCompile(`(?i)(discord\.gg|discord(app)?\.com/invite|dsc\.gg|invite\.gg)/([a-z0-9-]+)`)
	reEmoji    = regexp.MustCompile(`<a?:\w+:\d+>`)
	reHostIP   = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)
	reGiftBait = regexp.MustCompile(`(?i)\b(free\s+(discord\s+)?nitro|nitro\s+(for\s+)?free|steam\s+gift|claim\s+(your\s+)?(gift|nitro|reward)|airdrop|i\s+(accidentally\s+)?reported\s+you)\b`)
)

var safeDomains = []string{"discord.com", "discord.gg", "discordapp.com", "discordapp.net", "discord.media", "roblox.com", "rbxcdn.com",
	"github.com", "githubusercontent.com", "github.io", "youtube.com", "youtu.be", "google.com", "steamcommunity.com", "steampowered.com",
	"twitch.tv", "x.com", "twitter.com", "reddit.com", "imgur.com", "tenor.com", "giphy.com", "medal.tv", "wikipedia.org", "fandom.com",
	"microsoft.com", "lune-macro.github.io"}

var shorteners = []string{"bit.ly", "tinyurl.com", "cutt.ly", "is.gd", "rebrand.ly", "shorturl.at", "t.ly", "rb.gy", "tiny.cc", "ow.ly", "s.id", "v.gd"}
var ipLoggers = []string{"grabify.link", "iplogger.org", "iplogger.com", "2no.co", "yip.su", "blasze.tk", "ps3cfw.com", "iplis.ru"}
var brands = []string{"discord", "discordapp", "steamcommunity", "steampowered", "roblox", "nitro"}

func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimRight(raw, ".,!?)]>\"'"))
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
}

func domainIs(host, d string) bool { return host == d || strings.HasSuffix(host, "."+d) }

func inList(host string, list []string) bool {
	for _, d := range list {
		if domainIs(host, d) {
			return true
		}
	}
	return false
}

// linkVerdict says whether a link is phishing, suspicious, or fine.
func linkVerdict(raw string, allowed []string) (kind, why string) {
	host := hostOf(raw)
	if host == "" || inList(host, safeDomains) || inList(host, allowed) {
		return "", ""
	}
	if strings.Contains(host, "xn--") {
		return "phishing", "lookalike (punycode) domain " + host
	}
	// a label that's almost a brand ("dlscord", "steamcommunlty") or a brand plus bait words
	for _, label := range strings.FieldsFunc(host, func(r rune) bool { return r == '.' || r == '-' }) {
		for _, br := range brands {
			d := lev(label, br)
			if label != br && len(label) >= 5 && abs(len(label)-len(br)) <= 1 && (d == 1 || (d == 2 && len(label) == len(br))) {
				return "phishing", "lookalike of " + br + " (" + host + ")"
			}
		}
		// the real name on someone else's domain (steamcommunity.com.ru)
		if (label == "steamcommunity" || label == "steampowered" || label == "discordapp") && !inList(host, safeDomains) {
			return "phishing", "pretends to be " + label + " (" + host + ")"
		}
	}
	for _, br := range []string{"discord", "steam", "roblox"} {
		if strings.Contains(host, br) && regexp.MustCompile(`gift|nitro|free|promo|airdrop|claim|login|verify|auth`).MatchString(host) {
			return "phishing", "fake " + br + " site (" + host + ")"
		}
	}
	if inList(host, ipLoggers) {
		return "suspicious", "IP logger (" + host + ")"
	}
	if inList(host, shorteners) {
		return "suspicious", "link shortener (" + host + ")"
	}
	if reHostIP.MatchString(host) {
		return "suspicious", "link to a bare IP address"
	}
	if p := strings.ToLower(raw); regexp.MustCompile(`\.(exe|scr|bat|cmd|msi|vbs|ps1|jar)(\?|$)`).MatchString(p) {
		return "suspicious", "download of a program from " + host
	}
	return "", ""
}

// AMHit is one automod rule a message broke.
type AMHit struct {
	Rule string
	Why  string
}

// amContext is what checkMessage needs beyond the text.
type amContext struct {
	inSpam, dups int
	accountAge   time.Duration
	canEveryone  bool
	guildInvites []string
}

// checkMessage returns the first rule a message breaks (rules in a fixed order, worst first).
func checkMessage(a AutomodConfig, m *discordgo.Message, x amContext) *AMHit {
	on := func(k string) *AMRule {
		if r := a.Rules[k]; r != nil && r.Enabled {
			return r
		}
		return nil
	}
	text := m.Content
	urls := reURL.FindAllString(text, 20)
	if r := on("phishing"); r != nil {
		for _, u := range urls {
			if k, why := linkVerdict(u, a.AllowedDomains); k == "phishing" {
				return &AMHit{"phishing", why}
			}
		}
		if len(urls) > 0 && reGiftBait.MatchString(text) {
			return &AMHit{"phishing", "gift/nitro bait with a link"}
		}
		if (strings.Contains(text, "@everyone") || strings.Contains(text, "@here")) && len(urls) > 0 && !x.canEveryone {
			return &AMHit{"phishing", "@everyone with a link"}
		}
	}
	if r := on("spam"); r != nil && x.inSpam >= r.Threshold {
		return &AMHit{"spam", fmt.Sprintf("%d messages in %ds", x.inSpam, r.Window)}
	}
	if r := on("duplicates"); r != nil && x.dups >= r.Threshold && len(strings.TrimSpace(text)) > 0 {
		return &AMHit{"duplicates", fmt.Sprintf("same message %d times", x.dups)}
	}
	if r := on("mentions"); r != nil {
		n := len(uniqueUsers(m.Mentions))
		if n >= r.Threshold {
			return &AMHit{"mentions", fmt.Sprintf("%d mentions", n)}
		}
	}
	if r := on("rolementions"); r != nil {
		n := len(m.MentionRoles)
		if !x.canEveryone && (strings.Contains(text, "@everyone") || strings.Contains(text, "@here")) {
			n += r.Threshold
		}
		if n >= r.Threshold {
			return &AMHit{"rolementions", fmt.Sprintf("%d role mentions", len(m.MentionRoles))}
		}
	}
	if r := on("invites"); r != nil {
		for _, mm := range reInvite.FindAllStringSubmatch(text, 5) {
			code := strings.ToLower(mm[3])
			if !contains(lowerAll(a.AllowedInvites), code) && !contains(x.guildInvites, code) {
				return &AMHit{"invites", "invite to another server (" + mm[3] + ")"}
			}
		}
	}
	if r := on("links"); r != nil {
		for _, u := range urls {
			if k, why := linkVerdict(u, a.AllowedDomains); k == "suspicious" {
				return &AMHit{"links", why}
			}
		}
	}
	if r := on("newaccount"); r != nil && len(urls) > 0 && x.accountAge > 0 && x.accountAge < days(r.Threshold) {
		allSafe := true
		for _, u := range urls {
			if h := hostOf(u); !inList(h, safeDomains) && !inList(h, a.AllowedDomains) {
				allSafe = false
			}
		}
		if !allSafe {
			return &AMHit{"newaccount", fmt.Sprintf("link from an account %s old", durText(x.accountAge))}
		}
	}
	if r := on("words"); r != nil {
		if w := bannedWord(a.BannedWords, text); w != "" {
			return &AMHit{"words", "banned word (" + w + ")"}
		}
	}
	if r := on("caps"); r != nil {
		letters, caps := 0, 0
		for _, ch := range reEmoji.ReplaceAllString(reURL.ReplaceAllString(text, ""), "") {
			if unicode.IsLetter(ch) {
				letters++
				if unicode.IsUpper(ch) {
					caps++
				}
			}
		}
		if letters >= 15 && caps*100 >= r.Threshold*letters {
			return &AMHit{"caps", fmt.Sprintf("%d%% caps", caps*100/letters)}
		}
	}
	if r := on("emoji"); r != nil {
		if n := countEmoji(text); n >= r.Threshold {
			return &AMHit{"emoji", fmt.Sprintf("%d emoji", n)}
		}
	}
	if r := on("repeated"); r != nil {
		if n := longestRun(reURL.ReplaceAllString(text, "")); n >= r.Threshold {
			return &AMHit{"repeated", fmt.Sprintf("same character %d times in a row", n)}
		}
	}
	return nil
}

func uniqueUsers(us []*discordgo.User) map[string]bool {
	m := map[string]bool{}
	for _, u := range us {
		if u != nil && !u.Bot {
			m[u.ID] = true
		}
	}
	return m
}

func lowerAll(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = strings.ToLower(v)
	}
	return out
}

// bannedWord finds a banned word as a whole word, also when spaced or dotted out ("b.a.d"), or
// with letters swapped for look-alike digits ("b4d").
func bannedWord(words []string, text string) string {
	if len(words) == 0 {
		return ""
	}
	t := strings.ToLower(text)
	leet := strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t", "@", "a", "$", "s", "!", "i")
	norm := leet.Replace(t)
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" {
			continue
		}
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(w) + `\b`)
		if re.MatchString(t) || re.MatchString(norm) {
			return w
		}
		// spaced or dotted out ("b a d w o r d"): only for longer words, so short ones can't
		// match across ordinary words
		if len([]rune(w)) >= 4 && regexp.MustCompile(spacedPattern(w)).MatchString(norm) {
			return w
		}
	}
	return ""
}

// spacedPattern matches a word written with separators between every letter ("b a d", "b.a.d").
func spacedPattern(w string) string {
	var parts []string
	for _, r := range w {
		parts = append(parts, regexp.QuoteMeta(string(r)))
	}
	return `\b` + strings.Join(parts, `[\s._\-*]+`) + `\b`
}

// countEmoji counts custom and Unicode emoji.
func countEmoji(s string) int {
	n := len(reEmoji.FindAllString(s, -1))
	for _, r := range reEmoji.ReplaceAllString(s, "") {
		if (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) || (r >= 0x1F1E6 && r <= 0x1F1FF) {
			n++
		}
	}
	return n
}

func longestRun(s string) int {
	best, run := 0, 0
	var last rune
	for i, r := range s {
		if i > 0 && r == last && !unicode.IsSpace(r) {
			run++
		} else {
			run = 1
		}
		last = r
		if run > best {
			best = run
		}
	}
	return best
}

// automod runs on every message. True if the message was removed.
func (b *Bot) automod(m *discordgo.Message, g GuildConfig) bool {
	a := g.Automod
	if !a.Enabled || b.isStaff(m.GuildID, m.ChannelID, m.Member) {
		return false
	}
	if ignored(a.Ignore, m.ChannelID, b.parentOf(m.ChannelID), m.Member, m.Author.ID) {
		return false
	}
	spam, dup := a.Rules["spam"], a.Rules["duplicates"]
	inSpam, dups := b.am.note(m.GuildID+m.Author.ID, m.Content, time.Duration(max(1, spam.Window))*time.Second, time.Duration(max(1, dup.Window))*time.Second)
	x := amContext{inSpam: inSpam, dups: dups, guildInvites: b.ownInvites(m.GuildID)}
	if t, err := discordgo.SnowflakeTimestamp(m.Author.ID); err == nil {
		x.accountAge = time.Since(t)
	}
	x.canEveryone = b.memberPerms(m.GuildID, m.ChannelID, m.Member)&discordgo.PermissionMentionEveryone != 0
	hit := checkMessage(a, m, x)
	if hit == nil {
		return false
	}
	r := a.Rules[hit.Rule]
	b.stat(m.GuildID, "automod", 1)
	b.stat(m.GuildID, "automod_"+hit.Rule, 1)
	if hit.Rule == "spam" || hit.Rule == "duplicates" {
		b.am.clear(m.GuildID + m.Author.ID) // don't punish the same burst again for every message
	}
	name := hit.Rule
	for _, info := range AMRuleInfo {
		if info.Key == hit.Rule {
			name = info.Name
		}
	}
	removed := false
	for _, act := range r.Actions {
		switch act {
		case "notify":
			if g.StaffChannel != "" {
				e := Embed(colWarn, "Automod: "+name, fmt.Sprintf("%s in <#%s>: %s\n> %s", userTag(m.Author), m.ChannelID, hit.Why, trunc(strings.ReplaceAll(m.Content, "\n", " "), 300)))
				_, _ = b.S.ChannelMessageSendEmbed(g.StaffChannel, e)
			}
		default:
			if b.punish(m, g, act, r.Minutes, "Automod: "+name, hit.Why) {
				removed = true
			}
		}
	}
	return removed
}

// ownInvites are this server's invite codes (cached a few minutes), so its own invites are fine.
var inviteCache sync.Map // guild -> struct{at time.Time; codes []string}

type cachedInvites struct {
	at    time.Time
	codes []string
}

func (b *Bot) ownInvites(guild string) []string {
	if v, ok := inviteCache.Load(guild); ok && time.Since(v.(cachedInvites).at) < 10*time.Minute {
		return v.(cachedInvites).codes
	}
	var codes []string
	if inv, err := b.S.GuildInvites(guild); err == nil {
		for _, i := range inv {
			codes = append(codes, strings.ToLower(i.Code))
		}
	}
	if g, err := b.S.State.Guild(guild); err == nil && g.VanityURLCode != "" {
		codes = append(codes, strings.ToLower(g.VanityURLCode))
	}
	inviteCache.Store(guild, cachedInvites{time.Now(), codes})
	return codes
}

// Commands ---------------------------------------------------------------------------------

func (b *Bot) automodCommand() *Command {
	var ruleChoices []string
	for _, r := range AMRuleInfo {
		ruleChoices = append(ruleChoices, r.Key+"="+r.Name)
	}
	actChoices := []string{"delete=Delete", "delete,warn=Delete + warn", "delete,timeout=Delete + timeout", "delete,timeout,notify=Delete + timeout + tell staff",
		"delete,notify=Delete + tell staff", "delete,kick=Delete + kick", "delete,ban=Delete + ban", "delete,tempban=Delete + temporary ban", "notify=Only tell staff", "warn=Only warn"}
	return &Command{Name: "automod", Desc: "Configure automatic moderation", Category: "Automod", Perm: PermAdmin,
		Options: []*discordgo.ApplicationCommandOption{
			sub("status", "Show every rule and its settings"),
			sub("toggle", "Turn automod on or off for the whole server", optBool("enabled", "On", true)),
			sub("rule", "Change a rule", optStr("rule", "Which rule", true, ruleChoices...), optBool("enabled", "On", false),
				optInt("threshold", "Its threshold (see /automod status)", false, 1, 1000), optInt("window", "Seconds (for spam/duplicates)", false, 1, 600),
				optStr("actions", "What to do", false, actChoices...), optInt("minutes", "Timeout / temporary ban length", false, 1, 40320)),
			sub("words", "Add or remove banned words", optStr("add", "Words to add, separated by commas", false), optStr("remove", "Words to remove, separated by commas", false)),
			sub("allow", "Allow (or stop allowing) a domain or invite code", optStr("domain", "e.g. example.com", false), optStr("invite", "An invite code, e.g. lune", false)),
			sub("ignore", "Exempt (or stop exempting) a channel, role or user", optChan("channel", "Channel", false), optRole("role", "Role", false), optUser("user", "User", false)),
			sub("raid", "Raid protection", optBool("enabled", "On", false), optInt("joins", "Joins...", false, 3, 200), optInt("window", "...within this many seconds", false, 5, 600),
				optStr("action", "During raid mode, accounts under 7 days old are", false, "none=Only alert staff", "timeout=Timed out", "kick=Kicked"), optInt("minutes", "How long raid mode lasts", false, 1, 240)),
			sub("stats", "What automod has caught (last 30 days)"),
		},
		Run: b.cmdAutomod}
}

func (b *Bot) cmdAutomod(c *Ctx) error {
	g := c.Cfg()
	switch c.Sub {
	case "status":
		var lines []string
		for _, info := range AMRuleInfo {
			r := g.Automod.Rules[info.Key]
			if r == nil {
				continue
			}
			st := "off"
			if r.Enabled {
				st = "on"
			}
			th := ""
			if r.Threshold > 0 {
				th = fmt.Sprintf(" · %d %s", r.Threshold, info.Unit)
				if r.Window > 0 {
					th += fmt.Sprintf(" (%ds)", r.Window)
				}
			}
			acts := strings.Join(r.Actions, ", ")
			if contains(r.Actions, "timeout") || contains(r.Actions, "tempban") {
				acts += fmt.Sprintf(" (%s)", durText(time.Duration(r.Minutes)*time.Minute))
			}
			lines = append(lines, fmt.Sprintf("**%s** `%s` · %s%s\n→ %s", info.Name, info.Key, st, th, acts))
		}
		head := "Automod is **on**."
		if !g.Automod.Enabled {
			head = "Automod is **off**."
		}
		head += " Staff are never affected. Alerts go to " + chanOr(g.StaffChannel) + ".\n"
		if len(g.Automod.BannedWords) > 0 {
			head += fmt.Sprintf("%d banned word(s). ", len(g.Automod.BannedWords))
		}
		ra := g.Automod.Raid
		head += fmt.Sprintf("Raid protection: %s (%d joins in %ds → %s for %d min).\n\n", onOff(ra.Enabled), ra.Joins, ra.Window, ra.Action, ra.Minutes)
		return c.Reply(Embed(colDark, "Automod", trunc(head+strings.Join(lines, "\n"), 4000)), true)
	case "toggle":
		on := c.Bool("enabled", true)
		if _, err := b.editConfig(c, "Automod "+onOff(on), func(g *GuildConfig) error { g.Automod.Enabled = on; return nil }); err != nil {
			return err
		}
		return c.Ok("Automod is " + onOff(on) + ".")
	case "rule":
		key := c.Str("rule")
		_, err := b.editConfig(c, "Changed automod rule "+key, func(g *GuildConfig) error {
			r := g.Automod.Rules[key]
			if r == nil {
				return fmt.Errorf("no rule %q", key)
			}
			if c.Has("enabled") {
				r.Enabled = c.Bool("enabled", true)
			}
			if c.Has("threshold") {
				r.Threshold = c.Int("threshold", r.Threshold)
			}
			if c.Has("window") {
				r.Window = c.Int("window", r.Window)
			}
			if c.Has("actions") {
				r.Actions = strings.Split(c.Str("actions"), ",")
			}
			if c.Has("minutes") {
				r.Minutes = c.Int("minutes", r.Minutes)
			}
			if (contains(r.Actions, "timeout") || contains(r.Actions, "tempban")) && r.Minutes == 0 {
				r.Minutes = 10
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved. See `/automod status`.")
	case "words":
		split := func(s string) []string {
			var out []string
			for _, w := range strings.Split(s, ",") {
				if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
					out = append(out, w)
				}
			}
			return out
		}
		add, rem := split(c.Str("add")), split(c.Str("remove"))
		if len(add)+len(rem) == 0 {
			if len(g.Automod.BannedWords) == 0 {
				return c.Info("No banned words yet. Add some with `/automod words add:word1, word2`.")
			}
			return c.Info("Banned words: ||" + strings.Join(g.Automod.BannedWords, ", ") + "||")
		}
		_, err := b.editConfig(c, "Changed banned words", func(g *GuildConfig) error {
			for _, w := range add {
				if !contains(g.Automod.BannedWords, w) {
					g.Automod.BannedWords = append(g.Automod.BannedWords, w)
				}
			}
			for _, w := range rem {
				g.Automod.BannedWords = remove(g.Automod.BannedWords, w)
			}
			sort.Strings(g.Automod.BannedWords)
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok(fmt.Sprintf("Saved. %d banned word(s).", len(b.cfg.get(c.Guild).Automod.BannedWords)))
	case "allow":
		d, inv := strings.ToLower(strings.TrimSpace(c.Str("domain"))), strings.ToLower(strings.TrimSpace(c.Str("invite")))
		d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
		inv = reInvite.ReplaceAllString(inv, "$3")
		if d == "" && inv == "" {
			return c.Info(fmt.Sprintf("Allowed domains: %s\nAllowed invites: %s", orStr(strings.Join(g.Automod.AllowedDomains, ", "), "none"), orStr(strings.Join(g.Automod.AllowedInvites, ", "), "none (this server's own invites are always fine)")))
		}
		_, err := b.editConfig(c, "Changed automod allow list", func(g *GuildConfig) error {
			if d != "" {
				g.Automod.AllowedDomains = toggle(g.Automod.AllowedDomains, d)
			}
			if inv != "" {
				g.Automod.AllowedInvites = toggle(g.Automod.AllowedInvites, inv)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "ignore":
		ch, role := c.ChannelOpt("channel"), c.RoleOpt("role")
		var user string
		if u := c.UserOpt("user"); u != nil {
			user = u.ID
		}
		if ch == "" && role == "" && user == "" {
			return c.Info("Exempt from automod: " + listIDs(g.Automod.Ignore))
		}
		_, err := b.editConfig(c, "Changed automod exemptions", func(g *GuildConfig) error {
			if ch != "" {
				g.Automod.Ignore.Channels = toggle(g.Automod.Ignore.Channels, ch)
			}
			if role != "" {
				g.Automod.Ignore.Roles = toggle(g.Automod.Ignore.Roles, role)
			}
			if user != "" {
				g.Automod.Ignore.Users = toggle(g.Automod.Ignore.Users, user)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Exempt now: " + listIDs(b.cfg.get(c.Guild).Automod.Ignore))
	case "raid":
		_, err := b.editConfig(c, "Changed raid protection", func(g *GuildConfig) error {
			r := &g.Automod.Raid
			if c.Has("enabled") {
				r.Enabled = c.Bool("enabled", true)
			}
			if c.Has("joins") {
				r.Joins = c.Int("joins", r.Joins)
			}
			if c.Has("window") {
				r.Window = c.Int("window", r.Window)
			}
			if c.Has("action") {
				r.Action = c.Str("action")
			}
			if c.Has("minutes") {
				r.Minutes = c.Int("minutes", r.Minutes)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return c.Ok("Saved.")
	case "stats":
		tot := b.statSum(c.Guild, 30)
		var lines []string
		for _, info := range AMRuleInfo {
			if n := tot["automod_"+info.Key]; n > 0 {
				lines = append(lines, fmt.Sprintf("%s: **%d**", info.Name, n))
			}
		}
		if len(lines) == 0 {
			return c.Info("Automod hasn't caught anything in the last 30 days.")
		}
		return c.Reply(Embed(colDark, fmt.Sprintf("Automod, last 30 days: %d", tot["automod"]), strings.Join(lines, "\n")+fmt.Sprintf("\nRegex rules: **%d**", tot["regex"])), true)
	}
	return nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
