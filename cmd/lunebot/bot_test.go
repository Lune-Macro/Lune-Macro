package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

func testBot(t *testing.T) *Bot {
	t.Helper()
	st, err := OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return NewBot(&discordgo.Session{State: discordgo.NewState()}, st, t.TempDir())
}

// Every command must be accepted by Discord: these are Discord's own limits for application commands.
func TestCommandDefinitionsMeetDiscordRules(t *testing.T) {
	b := testBot(t)
	reName := regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	var check func(path string, opts []*discordgo.ApplicationCommandOption)
	check = func(path string, opts []*discordgo.ApplicationCommandOption) {
		if len(opts) > 25 {
			t.Errorf("%s: %d options (max 25)", path, len(opts))
		}
		seen := map[string]bool{}
		optional := false
		for _, o := range opts {
			p := path + " " + o.Name
			if !reName.MatchString(o.Name) {
				t.Errorf("%s: bad option name", p)
			}
			if seen[o.Name] {
				t.Errorf("%s: duplicate option", p)
			}
			seen[o.Name] = true
			if len(o.Description) == 0 || len([]rune(o.Description)) > 100 {
				t.Errorf("%s: description is %d characters (1-100)", p, len([]rune(o.Description)))
			}
			if len(o.Choices) > 25 {
				t.Errorf("%s: %d choices", p, len(o.Choices))
			}
			for _, ch := range o.Choices {
				if len([]rune(ch.Name)) > 100 || ch.Name == "" {
					t.Errorf("%s: choice %q", p, ch.Name)
				}
			}
			if o.Autocomplete && len(o.Choices) > 0 {
				t.Errorf("%s: autocomplete with choices", p)
			}
			if o.Type == discordgo.ApplicationCommandOptionSubCommand {
				check(p, o.Options)
				continue
			}
			if o.Required && optional {
				t.Errorf("%s: required option after an optional one", p)
			}
			if !o.Required {
				optional = true
			}
		}
	}
	for _, c := range b.reg.list {
		if !reName.MatchString(c.Name) {
			t.Errorf("/%s: bad name", c.Name)
		}
		if len(c.Desc) == 0 || len([]rune(c.Desc)) > 100 {
			t.Errorf("/%s: description is %d characters", c.Name, len([]rune(c.Desc)))
		}
		if !contains(categories, c.Category) {
			t.Errorf("/%s: category %q isn't in /help", c.Name, c.Category)
		}
		if c.Run == nil {
			t.Errorf("/%s: no handler", c.Name)
		}
		check("/"+c.Name, c.Options)
		// a command's options are all subcommands or none are
		subs := 0
		for _, o := range c.Options {
			if o.Type == discordgo.ApplicationCommandOptionSubCommand {
				subs++
			}
		}
		if subs != 0 && subs != len(c.Options) {
			t.Errorf("/%s: mixes subcommands and options", c.Name)
		}
	}
	g := DefaultConfig()
	g.Aliases = DefaultAliases
	cmds := b.reg.Slash(g)
	if len(cmds) > 100 {
		t.Fatalf("%d commands, Discord allows 100 per server", len(cmds))
	}
	// the payload Discord gets has to be under 8000 characters of names/descriptions/options per command
	for _, c := range cmds {
		raw, _ := json.Marshal(c)
		if len(raw) > 8000 {
			t.Errorf("/%s: %d bytes", c.Name, len(raw))
		}
	}
	t.Logf("%d commands registered (%d with default aliases)", len(b.reg.list), len(cmds))
}

func TestSpecCommandsExist(t *testing.T) {
	b := testBot(t)
	for _, n := range strings.Fields(`warn warnings clearwarnings timeout untimeout kick ban unban purge slowmode lock unlock modlogs modstats
		avatar banner userinfo serverinfo roleinfo channelinfo botinfo help faq links changelog updates ping invite poll suggest report feedback
		remindme countdown define choose roll afk membercount serverstats setup config alias regex automod announce helpdetect helpguide resolve`) {
		if b.reg.Get(n) == nil {
			t.Errorf("/%s is missing", n)
		}
	}
}

func TestHelpDetection(t *testing.T) {
	rules := DefaultHelpRules()
	want := map[string]string{
		"is lune broken?":                      "broken",
		"is lune brokeeen??":                   "broken",
		"lune not working rn":                  "broken",
		"my macro keeps crashing":              "crash",
		"my macro keeps crashng":               "crash",
		"lune keeps closing itself":            "crash",
		"lune won't open":                      "launch",
		"lune wont open":                       "launch",
		"i cant open lune":                     "launch",
		"how do i install lune":                "install",
		"how do u instal lune":                 "install",
		"where do i download the macro":        "install",
		"got an error when starting the macro": "error",
		"the macro isnt gathering":             "behaviour",
		"my macro wont walk to the field":      "behaviour",
		"can someone help me with lune":        "general",
		"lune.exe doesnt launch":               "launch",
	}
	for msg, id := range want {
		r := MatchHelp(rules, msg)
		if r == nil || r.ID != id {
			got := "nothing"
			if r != nil {
				got = r.ID
			}
			t.Errorf("%q: got %s, want %s (normalized %q)", msg, got, id, normalize(msg))
		}
	}
	// ordinary chat must not trigger
	for _, msg := range []string{"lune is great", "i love lune", "lune", "just updated lune, works now", "lune was broken but i fixed it",
		"nvm lune is not broken", "anyone playing bee swarm?", "my game crashed lol", "how do i get more honey", "is roblox down",
		"the new update looks cool", "what fields should i macro", "lol", "check out my hive"} {
		if r := MatchHelp(rules, msg); r != nil {
			t.Errorf("%q triggered %s", msg, r.ID)
		}
	}
}

func TestHelpRuleFromPhrases(t *testing.T) {
	pats, err := patternsFromForm("cant find the hive\nre: \\bhive\\b.{0,10}\\bmissing\\b")
	if err != nil {
		t.Fatal(err)
	}
	rules := []HelpRule{{ID: "x", Enabled: true, Patterns: pats}}
	for _, m := range []string{"lune cant find the hive", "LUNE CAN'T FIND THE HIVE!!", "my hive is missing"} {
		if MatchHelp(rules, m) == nil {
			t.Errorf("%q should match", m)
		}
	}
	if _, err := patternsFromForm("re: (unclosed"); err == nil {
		t.Error("a broken regex should be refused")
	}
}

func TestRegexSafety(t *testing.T) {
	for _, p := range []string{"(a+)+$", "(x+x+)+y", `(\w+\s?)+!x$`} { // catastrophic in backtracking engines
		if err := checkPattern(p); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		start := time.Now()
		compiled(p).MatchString(strings.Repeat("a", 4000) + "!")
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Errorf("%s took %s", p, d)
		}
	}
	for _, p := range []string{"", "(", strings.Repeat("a", 600), ".*", "a?"} {
		if checkPattern(p) == nil {
			t.Errorf("%q should be refused", p)
		}
	}
	if checkPattern(`(?:[a-z]{1,1000}){1,1000}`) == nil {
		t.Error("a huge pattern should be refused")
	}
}

func TestRegexRulesAndPresets(t *testing.T) {
	var rules []RegexRule
	for i, p := range RegexPresets {
		if err := checkPattern(p.Pattern); err != nil {
			t.Fatalf("preset %q: %v", p.Name, err)
		}
		p.ID, p.Enabled = i+1, true
		rules = append(rules, p)
	}
	hits := map[string]string{
		"FREE NITRO here https://x.y":                        "Free Nitro / gift scams",
		"go to https://dlscord-gift.com/claim":               "Phishing lookalike domains",
		"https://steamcommunlty.com/tradeoffer/new":          "Phishing lookalike domains",
		"click http://192.168.4.20/login":                    "IP / URL-shortener links",
		"dm me for cheap robux":                              "Spam phrases",
		"how do i set up lune":                               "Support question (reply)",
		"hahahahahahahahahahahahahahahahahahahahahahahahaha": "Repeated laughing / keysmash",
	}
	for msg, want := range hits {
		r, _ := MatchRegex(rules, msg, "c", "", nil)
		if r == nil || r.Name != want {
			got := "nothing"
			if r != nil {
				got = r.Name
			}
			t.Errorf("%q: got %s, want %s", msg, got, want)
		}
	}
	for _, msg := range []string{"join https://discord.gg/abc for lune", "https://discord.com/channels/1/2/3", "steam summer sale is good",
		"nitro boost is nice", "haha", "https://github.com/Lune-Macro/Lune-Macro"} {
		if r, _ := MatchRegex(rules, msg, "c", "", nil); r != nil {
			t.Errorf("%q matched %s", msg, r.Name)
		}
	}
	// exclusions
	rules[0].IgnoreChannels = []string{"safe"}
	if r, _ := MatchRegex(rules[:1], "free nitro", "safe", "", nil); r != nil {
		t.Error("excluded channel still matched")
	}
	rules[0].IgnoreRoles = []string{"vip"}
	if r, _ := MatchRegex(rules[:1], "free nitro", "c", "", []string{"vip"}); r != nil {
		t.Error("excluded role still matched")
	}
}

func msg(text string, mentions int) *discordgo.Message {
	m := &discordgo.Message{Content: text, Author: &discordgo.User{ID: "1"}}
	for i := 0; i < mentions; i++ {
		m.Mentions = append(m.Mentions, &discordgo.User{ID: fmt.Sprint(100 + i)})
	}
	return m
}

func TestAutomodRules(t *testing.T) {
	a := DefaultAutomod()
	for _, k := range []string{"caps", "emoji", "repeated", "newaccount"} {
		a.Rules[k].Enabled = true
	}
	a.BannedWords = []string{"badword", "scam"}
	x := amContext{guildInvites: []string{"lune"}, accountAge: 400 * 24 * time.Hour}
	cases := map[string]struct {
		m    *discordgo.Message
		x    amContext
		rule string
	}{
		"spam":            {msg("hi", 0), amContext{inSpam: 6}, "spam"},
		"duplicates":      {msg("buy now", 0), amContext{dups: 4}, "duplicates"},
		"mentions":        {msg("hey", 6), x, "mentions"},
		"everyone":        {msg("@everyone look", 0), x, "rolementions"},
		"invite":          {msg("join discord.gg/othersrv", 0), x, "invites"},
		"phish lookalike": {msg("https://dlscord.com/nitro", 0), x, "phishing"},
		"phish steam":     {msg("trade https://steamcommunlty.com/x", 0), x, "phishing"},
		"phish bait":      {msg("free nitro https://example.net/a", 0), x, "phishing"},
		"phish everyone":  {msg("@everyone https://example.net/a", 0), x, "phishing"},
		"punycode":        {msg("https://xn--dscord-6ra.com", 0), x, "phishing"},
		"iplogger":        {msg("look https://grabify.link/ABC", 0), x, "links"},
		"shortener":       {msg("https://bit.ly/3abc", 0), x, "links"},
		"exe":             {msg("download https://files.example.net/tool.exe", 0), x, "links"},
		"ip link":         {msg("http://45.12.1.9/x", 0), x, "links"},
		"word":            {msg("you are a badword", 0), x, "words"},
		"leet word":       {msg("total 5c4m", 0), x, "words"},
		"spaced word":     {msg("b a d w o r d", 0), x, "words"},
		"caps":            {msg("WHY IS THIS NOT WORKING AT ALL", 0), x, "caps"},
		"emoji":           {msg("😀😀😀😀😀😀😀😀😀😀😀😀😀", 0), x, "emoji"},
		"repeated":        {msg("noooooooooooooooooooooooo", 0), x, "repeated"},
		"new account":     {msg("see https://example.net", 0), amContext{accountAge: 24 * time.Hour}, "newaccount"},
	}
	for name, c := range cases {
		h := checkMessage(a, c.m, c.x)
		if h == nil || h.Rule != c.rule {
			got := "nothing"
			if h != nil {
				got = h.Rule + " (" + h.Why + ")"
			}
			t.Errorf("%s: got %s, want %s", name, got, c.rule)
		}
	}
	// ordinary messages and safe links
	for _, text := range []string{"hello everyone!", "check discord.gg/lune", "https://discord.com/channels/1/2", "https://github.com/Lune-Macro/Lune-Macro/releases",
		"https://lune-macro.github.io/download/Lune-v0.18.0.exe", "https://www.youtube.com/watch?v=abc", "ok", "I'm a scammer? no, a scammy person",
		"discord is down again", "LOL", "nooo", "that's classic"} {
		if h := checkMessage(a, msg(text, 1), x); h != nil {
			t.Errorf("%q triggered %s (%s)", text, h.Rule, h.Why)
		}
	}
	// staff-mention-everyone permission
	if h := checkMessage(a, msg("@everyone meeting", 0), amContext{canEveryone: true}); h != nil {
		t.Errorf("someone allowed to ping everyone was stopped: %s", h.Rule)
	}
}

func TestAMStateCounts(t *testing.T) {
	s := newAMState()
	var spam, dup int
	for i := 0; i < 5; i++ {
		spam, dup = s.note("g1", "same", 5*time.Second, 30*time.Second)
	}
	if spam != 5 || dup != 5 {
		t.Fatalf("spam %d dup %d", spam, dup)
	}
	_, dup = s.note("g1", "different", 5*time.Second, 30*time.Second)
	if dup != 1 {
		t.Fatalf("dup %d", dup)
	}
	r := RaidConfig{Enabled: true, Joins: 3, Window: 10, Minutes: 5}
	s.joined("g", r)
	s.joined("g", r)
	started, active := s.joined("g", r)
	if !started || !active {
		t.Fatal("raid mode should start at 3 joins")
	}
	if started, active = s.joined("g", r); started || !active {
		t.Fatal("raid mode should stay on without starting again")
	}
}

func TestDurations(t *testing.T) {
	for in, want := range map[string]time.Duration{"10": 10 * time.Minute, "10m": 10 * time.Minute, "2h": 2 * time.Hour, "1h30m": 90 * time.Minute,
		"1d": 24 * time.Hour, "1w": 7 * 24 * time.Hour, "3 days": 72 * time.Hour, "45s": 45 * time.Second, "2 hours 5 minutes": 125 * time.Minute} {
		if d, err := parseDur(in); err != nil || d != want {
			t.Errorf("%q: %v %v", in, d, err)
		}
	}
	for _, bad := range []string{"", "soon", "10x", "1h banana"} {
		if _, err := parseDur(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if durText(90*time.Minute) != "1 hour 30 minutes" || durText(24*time.Hour) != "1 day" || durText(26*time.Hour+5*time.Minute) != "1 day 2 hours" {
		t.Error(durText(90*time.Minute), durText(24*time.Hour), durText(26*time.Hour+5*time.Minute))
	}
	if _, err := parseWhen("2020-01-01 10:00"); err == nil {
		t.Error("a past date should fail")
	}
	if tm, err := parseWhen("2099-01-01 18:00 UTC"); err != nil || tm.Year() != 2099 || tm.Hour() != 18 {
		t.Error(tm, err)
	}
}

func TestMessageArgs(t *testing.T) {
	b := testBot(t)
	opts, _, err := parseArgs(b.reg.Get("timeout").Options, strings.Fields("<@123456789012345678> 10m spamming in general"))
	if err != nil || opts["user"] != "123456789012345678" || opts["duration"] != "10m" || opts["reason"] != "spamming in general" {
		t.Fatalf("%v %v", opts, err)
	}
	opts, _, err = parseArgs(b.reg.Get("avatar").Options, nil)
	if err != nil || len(opts) != 0 {
		t.Fatalf("avatar with no args: %v %v", opts, err)
	}
	opts, _, _ = parseArgs(b.reg.Get("avatar").Options, []string{"<@!123456789012345678>"})
	if opts["user"] != "123456789012345678" {
		t.Fatalf("%v", opts)
	}
	if _, _, err = parseArgs(b.reg.Get("warn").Options, []string{"notauser"}); err == nil {
		t.Fatal("warn with a non-user should fail")
	}
	opts, sub, err := parseArgs(b.reg.Get("note").Options, strings.Fields("add 123456789012345678 talks back a lot"))
	if err != nil || sub != "add" || opts["text"] != "talks back a lot" {
		t.Fatalf("%v %s %v", opts, sub, err)
	}
	opts, _, _ = parseArgs(b.reg.Get("slowmode").Options, strings.Fields("5s <#123456789012345678>"))
	if opts["delay"] != "5s" || opts["channel"] != "123456789012345678" {
		t.Fatalf("%v", opts)
	}
}

func TestAliases(t *testing.T) {
	b := testBot(t)
	var as []Alias
	if why := checkAlias(b.reg, as, "whois", "userinfo"); why != "" {
		t.Fatal(why)
	}
	as = append(as, Alias{"whois", "userinfo", true})
	for name, target := range map[string]string{"whois": "avatar", "warn": "kick", "x y": "ping", "ok": "nothere", "cfg": "config", "st": "setup"} {
		if checkAlias(b.reg, as, name, target) == "" {
			t.Errorf("alias %s -> %s should be refused", name, target)
		}
	}
	if c := b.reg.Resolve("whois", as); c == nil || c.Name != "userinfo" {
		t.Fatal("alias didn't resolve")
	}
	as[0].Enabled = false
	if b.reg.Resolve("whois", as) != nil {
		t.Fatal("disabled alias still resolves")
	}
	// permissions follow the command, and can't be lowered below it
	g := DefaultConfig()
	g.CmdPerms["ban"] = PermEveryone
	if levelFor(g, b.reg.Get("ban")) != PermStaff {
		t.Fatal("a staff command was opened to everyone")
	}
	g.CmdPerms["poll"] = PermStaff
	if levelFor(g, b.reg.Get("poll")) != PermStaff {
		t.Fatal("couldn't restrict /poll")
	}
	g.CmdPerms["config"] = PermOff
	if levelFor(g, b.reg.Get("config")) != PermAdmin {
		t.Fatal("a protected command was turned off")
	}
	g.Aliases = []Alias{{"b", "ban", true}}
	for _, c := range b.reg.Slash(g) {
		if c.Name == "b" && (c.DefaultMemberPermissions == nil || *c.DefaultMemberPermissions != int64(discordgo.PermissionModerateMembers)) {
			t.Fatal("alias of a staff command isn't staff-only")
		}
	}
}

func TestStorePersistence(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.db")
	st, err := OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	g := DefaultConfig()
	g.HelpChannel = "123"
	_ = st.Put([]string{"config"}, "g1", g)
	id1, _ := st.NextID([]string{"seq", "g1", "cases"})
	id2, _ := st.NextID([]string{"seq", "g1", "cases"})
	if id1 != 1 || id2 != 2 {
		t.Fatal(id1, id2)
	}
	_ = st.Put([]string{"caseidx", "g1"}, "u1:"+Key(1), 1)
	_ = st.Put([]string{"caseidx", "g1"}, "u2:"+Key(2), 2)
	_ = st.Put([]string{"caseidx", "g1"}, "u1:"+Key(3), 3)
	var n int
	_ = st.Update([]string{"counter"}, "k", &n, func() error { n += 5; return nil })
	_ = st.Update([]string{"counter"}, "k", &n, func() error { n += 5; return nil })
	bp, err := st.Backup(filepath.Join(dir, "bk"), 2)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	// reopen: everything is still there (a restart)
	st, err = OpenStore(p)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var g2 GuildConfig
	if err := st.Get([]string{"config"}, "g1", &g2); err != nil || g2.HelpChannel != "123" {
		t.Fatal("config lost", err)
	}
	var keys []string
	_ = st.EachPrefix([]string{"caseidx", "g1"}, "u1:", func(k string, _ []byte) bool { keys = append(keys, k); return true })
	if len(keys) != 2 {
		t.Fatal("index scan", keys)
	}
	var m int
	_ = st.Get([]string{"counter"}, "k", &m)
	if m != 10 {
		t.Fatal("update", m)
	}
	if id3, _ := st.NextID([]string{"seq", "g1", "cases"}); id3 != 3 {
		t.Fatal("sequence restarted", id3)
	}
	if err := st.Get([]string{"nope"}, "x", &m); err != ErrNotFound {
		t.Fatal(err)
	}
	// the backup opens as a database of its own
	bs, err := OpenStore(bp)
	if err != nil {
		t.Fatal(err)
	}
	var g3 GuildConfig
	if bs.Get([]string{"config"}, "g1", &g3) != nil || g3.HelpChannel != "123" {
		t.Fatal("backup is missing data")
	}
	bs.Close()
}

func TestConfigCacheAndOldConfigs(t *testing.T) {
	b := testBot(t)
	// a config saved by an older version, missing newer settings
	_ = b.st.Put([]string{"config"}, "old", map[string]any{"prefix": "?", "help_channel": "55"})
	g := b.cfg.get("old")
	if g.Prefix != "?" || g.HelpChannel != "55" || g.Automod.Rules["spam"] == nil || g.Help.CooldownMin == 0 || g.CmdPerms == nil {
		t.Fatalf("old config not filled in: %+v", g.Automod.Rules)
	}
	// edit saves, and a failed edit changes nothing
	if _, err := b.cfg.edit("old", func(g *GuildConfig) error { g.Prefix = "!"; return nil }); err != nil {
		t.Fatal(err)
	}
	_, _ = b.cfg.edit("old", func(g *GuildConfig) error {
		g.Prefix = "$"
		g.Automod.Rules["spam"].Threshold = 99
		return fmt.Errorf("nope")
	})
	g = b.cfg.get("old")
	if g.Prefix != "!" || g.Automod.Rules["spam"].Threshold == 99 {
		t.Fatal("a failed edit leaked", g.Prefix, g.Automod.Rules["spam"].Threshold)
	}
	var saved GuildConfig
	_ = b.st.Get([]string{"config"}, "old", &saved)
	if saved.Prefix != "!" {
		t.Fatal("edit not saved")
	}
	// separate servers stay separate
	_, _ = b.cfg.edit("a", func(g *GuildConfig) error { g.HelpChannel = "1"; return nil })
	if b.cfg.get("b").HelpChannel != "" {
		t.Fatal("servers share settings")
	}
}

func TestWarningsAndEscalation(t *testing.T) {
	now := time.Now()
	cases := []*Case{{Action: "warn", At: now.Add(-40 * 24 * time.Hour)}, {Action: "warn", At: now}, {Action: "warn", At: now, Cleared: true}, {Action: "kick", At: now}, {Action: "warn", At: now}}
	if n := activeWarnings(cases, 30, now); n != 2 {
		t.Fatal(n)
	}
	if n := activeWarnings(cases, 0, now); n != 3 {
		t.Fatal(n)
	}
	esc := DefaultConfig().Mod.Escalation
	if e := escalationFor(esc, 3); e == nil || e.Action != "timeout" {
		t.Fatal(e)
	}
	if e := escalationFor(esc, 4); e != nil {
		t.Fatal("no step at 4")
	}
}

func TestCasesIndex(t *testing.T) {
	b := testBot(t)
	for i, u := range []string{"u1", "u2", "u1"} {
		cs := &Case{User: u, Action: "warn", Reason: fmt.Sprint(i), At: time.Now()}
		if err := b.saveCase("g", cs); err != nil {
			t.Fatal(err)
		}
	}
	got := b.userCases("g", "u1")
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
		t.Fatalf("%+v", got)
	}
	got[0].Cleared = true
	_ = b.saveCase("g", got[0])
	if c, _ := b.getCase("g", 1); !c.Cleared {
		t.Fatal("update lost")
	}
	if len(b.userCases("g", "u1")) != 2 {
		t.Fatal("re-saving a case duplicated it")
	}
}

func TestSmallHelpers(t *testing.T) {
	if r, err := rollDice("3d6+2"); err != nil || !strings.Contains(r, "+2") {
		t.Fatal(r, err)
	}
	for _, bad := range []string{"0d6", "d1", "100d6", "abc"} {
		if _, err := rollDice(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if o := splitChoices("a, b ,c"); len(o) != 3 || o[1] != "b" {
		t.Fatal(o)
	}
	if o := splitChoices("pizza, pasta | tacos"); len(o) != 2 {
		t.Fatal("| wins over ,", o)
	}
	if !containsWord("is lune good", "lune") || containsWord("lunes", "lune") || containsWord("alune", "lune") {
		t.Fatal("containsWord")
	}
	rs := []AutoResponder{{ID: 1, Trigger: "ip", Match: "contains", Response: "r", Enabled: true}, {ID: 2, Trigger: "hello", Match: "exact", Enabled: true}}
	if matchResponder(rs, "whats the ip?") == nil || matchResponder(rs, "zip it") != nil || matchResponder(rs, "hello there") != nil || matchResponder(rs, "Hello") == nil {
		t.Fatal("responders")
	}
	if fillTemplate("hi {mention} in {server}", map[string]string{"mention": "<@1>", "server": "Lune"}) != "hi <@1> in Lune" {
		t.Fatal("template")
	}
	if similarity("Lune crashes when opening quests", "Crashes when opening the quests page") < 0.5 || similarity("honey not read", "wrong field chosen") > 0.2 {
		t.Fatal("similarity")
	}
	faq := DefaultFAQ()
	if rel := relatedFAQ(faq, "lune says roblox not found when I start it", 1); len(rel) != 1 || rel[0].Key != "roblox" {
		t.Fatalf("related faq: %+v", rel)
	}
	if collapseRepeats("brokeeeeen") != "broken" || collapseRepeats("good") != "good" {
		t.Fatal(collapseRepeats("brokeeeeen"))
	}
	if trunc("héllo world", 5) != "héll…" {
		t.Fatal(trunc("héllo world", 5))
	}
	if countEmoji("hi <:lune:123> 😀🎉") != 3 || longestRun("aaab   bbbbb") != 5 {
		t.Fatal(countEmoji("hi <:lune:123> 😀🎉"), longestRun("aaab   bbbbb"))
	}
	if c, ok := parseColor("#F7A52F"); !ok || c != 0xF7A52F {
		t.Fatal(c)
	}
	if _, ok := parseColor("orange"); ok {
		t.Fatal("bad colour accepted")
	}
}

func TestPollEmbed(t *testing.T) {
	p := &Poll{ID: 3, Question: "Best field?", Options: []string{"Pine", "Rose"}, Votes: map[string]int{"a": 0, "b": 0, "c": 1}, Ends: time.Now().Add(time.Hour)}
	e := pollEmbed(p)
	if !strings.Contains(e.Description, "66%") || !strings.Contains(e.Description, "33%") || len(pollButtons(p)) != 1 {
		t.Fatal(e.Description)
	}
	p.Closed = true
	if len(pollButtons(p)) != 0 {
		t.Fatal("closed poll still has buttons")
	}
}

func TestReleaseEmbedsFitDiscord(t *testing.T) {
	raw, err := os.ReadFile("/home/claude/arc-macro.github.io/releases.json")
	if err != nil {
		t.Skip("no local site build")
	}
	var f Feed
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.Releases {
		e := ReleaseEmbed(&f, r, true)
		total := len(e.Title) + len(e.Description) + len(e.Footer.Text)
		for _, fl := range e.Fields {
			if len(fl.Value) > 1024 || len(fl.Name) > 256 {
				t.Errorf("v%s: field too long", r.Version)
			}
			total += len(fl.Name) + len(fl.Value)
		}
		if total > 6000 || len(e.Fields) > 25 {
			t.Errorf("v%s: %d characters, %d fields", r.Version, total, len(e.Fields))
		}
	}
	if d := DownloadEmbed(&f); !strings.Contains(d.Description, f.DownloadURL) {
		t.Error("download link missing")
	}
}

func TestLinkVerdicts(t *testing.T) {
	for u, want := range map[string]string{
		"https://discord.com/invite/x": "", "https://cdn.discordapp.com/a.png": "", "https://lune-macro.github.io/download/Lune-v0.18.0.exe": "",
		"https://github.com/a/b/releases/download/v1/x.exe": "", "https://dlscord.com": "phishing", "https://discord-nitro-gift.com": "phishing",
		"https://steamcommunity.com.ru": "phishing", "https://discordpy.readthedocs.io": "", "https://steam-gift-claim.net": "phishing", "https://robloxx.com/login": "phishing",
		"https://bit.ly/x": "suspicious", "https://example.net/setup.exe": "suspicious", "https://example.net/page": "",
	} {
		got, _ := linkVerdict(u, nil)
		if got != want {
			t.Errorf("%s: got %q want %q", u, got, want)
		}
	}
}
