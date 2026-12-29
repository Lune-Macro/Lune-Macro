package main

import (
	"strings"
	"testing"
	"time"
)

func defaultHelp() HelpConfig { return DefaultConfig().Help }

// hit: messages that must be detected on their own (no earlier context), with the category the
// answer should come from. Several categories are allowed where a message fairly fits more than one.
var helpHits = []struct {
	msg  string
	cats string // space-separated acceptable categories
}{
	// general help (naming Lune)
	{"can someone help me with lune", "general"},
	{"i need help with lune", "general"},
	{"anyone know how to use lune?", "general"},
	{"how does lune work", "general"},
	{"can someone help me install lune", "install general"},
	{"help my macro wont start", "macro"},
	{"lune help pls", "general"},
	{"can anyone explain how lune works", "general"},
	{"quick question about lune", "general"},
	{"got a question about the macro", "general"},
	{"im confused about lune", "general"},
	{"how do i get lune working", "general"},
	{"how do i get the macro to work", "general"},
	{"is there a guide for lune", "general"},
	{"can somebody help me with the macro", "general"},
	{"i need some help with my macro", "general macro"},
	{"plz help with lune", "general"},
	{"sum1 help me with lune", "general"},
	{"any1 know how to use the macro", "general"},
	{"can some1 walk me through lune", "general"},
	{"helpp with lune", "general"},
	{"hepl with lune pls", "general"},
	{"how do you use lune", "general"},
	{"anyone got a fix for lune", "general broken"},
	// Lune not working
	{"lune isnt working", "broken"},
	{"lune stopped working", "broken"},
	{"lune broke", "broken"},
	{"lune wont work", "broken"},
	{"why does lune keep stopping", "broken macro"},
	{"anyone else having issues with lune", "broken"},
	{"is lune down", "broken"},
	{"lune keeps bugging out", "broken"},
	{"is lune broken?", "broken"},
	{"is lune brokeeeen??", "broken"},
	{"lune not working rn", "broken"},
	{"lune isnt workin", "broken"},
	{"lune is literally not working at all", "broken"},
	{"bro lune is broken", "broken"},
	{"my macro is broken", "broken"},
	{"the macro stopped working after a while", "broken"},
	{"lune doesnt work for me", "broken"},
	{"lune is not responding", "broken"},
	{"lune froze", "broken"},
	{"lune keeps freezing", "broken"},
	{"why is lune not working", "broken"},
	{"lune is acting weird", "broken"},
	{"something is wrong with lune", "broken"},
	{"lune is so buggy today", "broken"},
	{"having problems with lune", "broken"},
	{"lune is glitching", "broken"},
	{"lune isn't working anymore", "broken"},
	{"is it just me or is lune broken", "broken indirect"},
	{"LUNE NOT WORKING", "broken"},
	{"lune wont wrok", "broken"},
	{"lune isnt wroking", "broken"},
	// installation and setup
	{"how do i install lune", "install"},
	{"where do i download lune", "install"},
	{"where can i download lune?", "install"},
	{"how do u instal lune", "install"},
	{"installation isnt working for lune", "install"},
	{"how do i set lune up", "install"},
	{"cant get lune installed", "install"},
	{"lune wont launch after installing", "install"},
	{"lune won't open", "install"},
	{"lune wont open", "install"},
	{"i cant open lune", "install"},
	{"lune.exe doesnt launch", "install"},
	{"lune not opening", "install"},
	{"how do i run lune", "install"},
	{"windows protected your pc when i opened lune", "install"},
	{"my antivirus deleted lune", "install"},
	{"lune got flagged as a virus", "install"},
	{"nothing happens when i open lune", "install"},
	{"how to download lune", "install"},
	{"where do i get lune", "install"},
	{"i installed lune but nothing happens", "install"},
	{"lune wont even open", "install"},
	{"how do i setup lune", "install"},
	{"lune wont launch", "install"},
	// errors and crashes
	{"lune keeps crashing", "errors"},
	{"my macro keeps crashing", "errors"},
	{"my macro keeps crashng", "errors"},
	{"lune keeps closing itself", "errors"},
	{"lune closes immediately", "errors"},
	{"lune closes instantly when i open it", "errors"},
	{"getting an error when starting lune", "errors"},
	{"got an error when starting the macro", "errors"},
	{"lune crashed", "errors"},
	{"lune crashes on startup", "errors"},
	{"why am i getting this error in lune", "errors"},
	{"does anyone know what this error means in lune", "errors"},
	{"lune gives me an error", "errors"},
	{"lune just closes", "errors"},
	{"the macro keeps crashing after like 5 min", "errors"},
	{"lune shows a blank window", "errors"},
	{"lune wont stay open", "errors"},
	{"lune crashin", "errors"},
	{"i keep getting an error with lune", "errors"},
	{"lune says error", "errors"},
	{"lune ```panic: runtime error```", "errors"},
	// macro problems
	{"macro wont start", "macro"},
	{"my macro keeps stopping", "macro broken"},
	{"macro isnt collecting", "macro"},
	{"my macro is stuck", "macro"},
	{"the macro isnt gathering", "macro"},
	{"my macro wont walk to the field", "macro"},
	{"macro keeps doing the wrong thing", "macro"},
	{"lune goes to the wrong field", "macro"},
	{"the macro walks into a wall", "macro"},
	{"macro not converting", "macro"},
	{"lune cant find the hive", "macro"},
	{"lune isnt doing quests", "macro"},
	{"macro not placing sprinkler", "macro"},
	{"lune keeps resetting", "macro"},
	{"the macro keeps going back to the hive", "macro"},
	{"lune isnt detecting roblox", "macro"},
	{"lune says roblox not found", "macro"},
	{"lune just stands there", "macro"},
	{"lune isnt reading honey", "macro"},
	{"macro keeps drifting", "macro"},
	{"lune wont gather", "macro"},
	{"why isnt lune detecting anything", "macro"},
	// configuration
	{"what settings should i use for lune", "config"},
	{"best settings for lune?", "config"},
	{"how do i change lune settings", "config"},
	{"my lune settings arent saving", "config"},
	{"how do i configure lune", "config"},
	{"what pattern should i use in lune", "config"},
	{"lune webhook not working", "config"},
	{"how do i set my hive slot in lune", "config"},
	{"what does this option do in lune", "config"},
	{"lune settings keep resetting", "config"},
	{"how do i set the hotkeys in the macro", "config"},
	{"what should my move speed be in lune", "config"},
	// updates and versions
	{"how do i update lune", "updates"},
	{"new update broke lune", "updates"},
	{"the update broke the macro", "updates"},
	{"what version of lune should i use", "updates"},
	{"is my lune version outdated", "updates"},
	{"where can i find the latest version of lune", "updates"},
	{"lune wont update", "updates"},
	{"since the update lune is broken", "updates broken"},
	{"how to update the macro", "updates"},
	{"is there an update for lune", "updates"},
	{"does lune auto update", "updates"},
	// indirect (naming Lune)
	{"what is going on with lune", "indirect"},
	{"whats going on with lune", "indirect"},
	{"am i the only one experiencing this with lune", "indirect"},
	{"something isnt right with lune", "indirect broken"},
	{"i cant figure out lune", "indirect general"},
	{"has anyone figured this out yet? lune", "indirect"},
	{"ion know whats wrong with lune", "indirect broken"},
	{"lune was working yesterday and now it isnt", "broken indirect"},
}

// Vague messages: detected only when the same person was just talking about Lune.
var helpVague = []struct {
	msg  string
	cats string
}{
	{"can someone help", "general"},
	{"i need help", "general"},
	{"anyone know how to fix this", "general"},
	{"can someone explain", "general"},
	{"im confused", "general"},
	{"what am i doing wrong", "general"},
	{"how do i get this working", "general"},
	{"it closes immediately", "errors"},
	{"it keeps crashing", "errors"},
	{"getting an error", "errors"},
	{"why am i getting this error", "errors"},
	{"it wont open", "install"},
	{"wont open", "install"},
	{"ts isnt working", "broken"},
	{"why wont it work", "broken indirect"},
	{"bro why wont it work", "broken indirect"},
	{"how do i fix dis", "general indirect"},
	{"any1 know", "general"},
	{"anyone got a fix", "general"},
	{"helpp", "general"},
	{"hepl", "general"},
	{"plz help", "general"},
	{"am i the only one experiencing this", "indirect"},
	{"something isnt right", "indirect"},
	{"this makes no sense", "indirect"},
	{"i cant figure this out", "indirect"},
	{"why is it doing that", "indirect"},
	{"has anyone figured this out yet", "indirect"},
	{"what settings should i use", "config"},
	{"how do i update", "updates"},
	{"its stuck", "macro"},
	{"it isnt detecting anything", "macro"},
	{"it keeps stopping", "macro broken"},
	{"is it just me", "indirect"},
	{"any ideas?", "indirect"},
}

// Never detected, with or without context.
var helpMisses = []string{
	"lune is great", "i love lune", "lune", "just updated lune, works now", "lune was broken but i fixed it", "nvm lune is not broken",
	"lune isnt broken", "lune is not broken lol", "lune works fine for me", "lune works great now", "thanks for the help with lune",
	"lune is goated", "the macro is so good", "nvm i fixed it", "never mind got it working", "it works now thanks",
	"help me choose a username", "this game needs help", "I need help with my homework", "help", "can someone help me with my math homework",
	"bee swarm needs help", "roblox is down", "is roblox down", "my wifi isnt working", "discord is broken again", "my game crashed lol",
	"anyone playing bee swarm?", "how do i get more honey", "what fields are good for blue hive", "check out my hive", "the new update looks cool",
	"lol", "ok", "gg", "good morning", "what time is it", "i just got a gifted bee", "anyone wanna trade", "who wants to do a sticker trade",
	"jk lune is broken", "lune is broken jk", "i used to have lune crashing but not anymore", "help my friend pick a name",
	"can someone help me find a good name for my hive", "my phone keeps crashing", "my pc is not working", "youtube is down",
	"spotify keeps crashing", "this server needs help with moderation", "i need help deciding what to eat", "my life needs help",
	"is the game down", "does anyone know when the next bss update is", "what is lune", "is lune free", "who made lune",
	"lune looks clean", "the macro looks sick", "brb", "dinner time", "hi everyone", "i got 1 billion honey today", "wow nice hive",
}

func TestHelpDetectionHits(t *testing.T) {
	h := defaultHelp()
	for _, c := range helpHits {
		d, why := DetectHelp(h, c.msg, helpSignals{})
		if d == nil {
			t.Errorf("not detected: %q (%s; read as %q)", c.msg, why, normalize(c.msg))
			continue
		}
		if !contains(strings.Fields(c.cats), d.Category) {
			t.Errorf("%q: category %s (matched %q), want %s", c.msg, d.Category, d.Phrase, c.cats)
		}
	}
}

func TestHelpDetectionVague(t *testing.T) {
	h := defaultHelp()
	for _, c := range helpVague {
		if d, _ := DetectHelp(h, c.msg, helpSignals{}); d != nil {
			t.Errorf("vague message detected without context: %q (matched %q)", c.msg, d.Phrase)
		}
		d, why := DetectHelp(h, c.msg, helpSignals{UserContext: true})
		if d == nil {
			t.Errorf("vague message not detected with context: %q (%s; read as %q)", c.msg, why, normalize(c.msg))
			continue
		}
		if !contains(strings.Fields(c.cats), d.Category) {
			t.Errorf("%q: category %s (matched %q), want %s", c.msg, d.Category, d.Phrase, c.cats)
		}
	}
}

func TestHelpDetectionMisses(t *testing.T) {
	h := defaultHelp()
	h.Sensitivity = sensHigh
	for _, msg := range helpMisses {
		for _, sig := range []helpSignals{{}, {UserContext: true, ChannelContext: true}} {
			if d, _ := DetectHelp(h, msg, sig); d != nil {
				// a few misses are fine with context ("help"), but not these
				if sig.UserContext && (msg == "help" || msg == "lune") {
					continue
				}
				t.Errorf("false positive (context %v): %q → %s via %q", sig.UserContext, msg, d.Category, d.Phrase)
			}
		}
	}
}

func TestHelpDetectionCount(t *testing.T) {
	total := len(helpHits) + len(helpVague)*2 + len(helpMisses)*2
	if total < 200 {
		t.Fatalf("only %d test messages", total)
	}
	if BuiltinPhraseCount() < 300 {
		t.Fatalf("only %d built-in phrases", BuiltinPhraseCount())
	}
	t.Logf("%d phrases, %d message checks", BuiltinPhraseCount(), total)
}

func TestHelpSensitivity(t *testing.T) {
	h := defaultHelp()
	h.Sensitivity = sensLow
	if d, _ := DetectHelp(h, "it keeps crashing", helpSignals{UserContext: true, ChannelContext: true}); d != nil {
		t.Error("low sensitivity used context")
	}
	if d, _ := DetectHelp(h, "lune keeps crashing", helpSignals{}); d == nil {
		t.Error("low sensitivity missed a clear message")
	}
	h.Sensitivity = sensNormal
	if d, _ := DetectHelp(h, "it keeps crashing", helpSignals{ChannelContext: true}); d != nil {
		t.Error("normal sensitivity used channel context")
	}
	h.Sensitivity = sensHigh
	if d, _ := DetectHelp(h, "it keeps crashing", helpSignals{ChannelContext: true}); d == nil {
		t.Error("high sensitivity ignored channel context")
	}
}

func TestHelpCustomAndDisabled(t *testing.T) {
	h := defaultHelp()
	h.Custom = []HelpPhrase{{ID: 1, Text: "cant find my sprinkler", Category: catMacro, Enabled: true},
		{ID: 2, Text: `\bhive\b.{0,10}\bmissing\b`, Regex: true, Category: catMacro, Enabled: true}}
	if d, _ := DetectHelp(h, "lune cant find my sprinkler", helpSignals{}); d == nil || !d.Custom {
		t.Errorf("custom phrase: %+v", d)
	}
	if d, _ := DetectHelp(h, "my hive is missing", helpSignals{}); d == nil || d.Category != catMacro {
		t.Errorf("custom regex: %+v", d)
	}
	// custom phrases add to the built-in ones
	if d, _ := DetectHelp(h, "lune keeps crashing", helpSignals{}); d == nil {
		t.Error("custom phrases replaced the built-in ones")
	}
	// turning off a whole category
	h.Disabled = []string{"cat:" + catErrors}
	if d, _ := DetectHelp(h, "lune keeps crashing", helpSignals{}); d != nil && d.Category == catErrors {
		t.Error("disabled category still answered")
	}
	// turning off one phrase
	h.Disabled = []string{"lune broke"}
	if d, _ := DetectHelp(h, "lune broke", helpSignals{}); d != nil && d.Phrase == "lune broke" {
		t.Error("disabled phrase still matched")
	}
	// responses
	h.Responses = map[string]string{catErrors: "Post it in {help}!"}
	if helpResponse(h, catErrors) != "Post it in {help}!" || helpResponse(h, catMacro) != defaultResponses[catMacro] {
		t.Error("responses")
	}
	for _, cat := range helpCategories {
		if !strings.Contains(defaultResponses[cat], "{help}") || categoryNames[cat] == "" || len(phraseList(cat)) == 0 {
			t.Errorf("category %s is incomplete", cat)
		}
	}
}

func TestHelpNormalizing(t *testing.T) {
	for in, want := range map[string]string{
		"lune isnt workin":  "lune is not working",
		"ion know":          "i do not know",
		"any1 got a fix??":  "anyone got fix ? ?",
		"helpp":             "help",
		"hepl":              "help",
		"lune.exe wont opn": "lune exe will not opn",
		"sum1 plz help":     "someone please help",
		"its brokeeeen":     "it is broken",
	} {
		if got := normalize(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	for a, b := range map[string]string{"crashing": "crashes", "crashed": "crash", "stopping": "stopped", "closes": "closing", "working": "works", "settings": "setting"} {
		if stem(a) != stem(b) {
			t.Errorf("stem %s=%s but %s=%s", a, stem(a), b, stem(b))
		}
	}
	if !matchPhrase(stems(tokenize("lune is literally not working at all")), stems(tokenize("lune not working")), 2) {
		t.Error("gap matching")
	}
	if matchPhrase(stems(tokenize("lune is not broken")), stems(tokenize("lune broken")), 2) {
		t.Error("negation guard")
	}
}

func TestHelpMemory(t *testing.T) {
	hm := newHelpMemory()
	now := time.Now()
	if s := hm.signals("g", "c", "u", now); s.UserContext || s.ChannelContext {
		t.Fatal("context out of nowhere")
	}
	hm.note("g", "c", "u", "trying lune for the first time", false, nil, now)
	if s := hm.signals("g", "c", "u", now.Add(time.Minute)); !s.UserContext || !s.ChannelContext {
		t.Fatal("context not remembered")
	}
	if s := hm.signals("g", "c", "other", now.Add(time.Minute)); s.UserContext || !s.ChannelContext {
		t.Fatal("user context leaked to someone else")
	}
	if s := hm.signals("g", "c", "u", now.Add(11*time.Minute)); s.UserContext {
		t.Fatal("context didn't expire")
	}
	hm.note("g", "c", "staff", "go to settings", true, []string{"u"}, now)
	if !hm.staffBusy("g", "c", "u", now.Add(time.Minute)) || hm.staffBusy("g", "c", "u", now.Add(5*time.Minute)) {
		t.Fatal("staff engagement")
	}
	if hm.repeat("g", "u", "lune broke", now, time.Hour) || !hm.repeat("g", "u", "Lune  broke!!", now.Add(time.Minute), time.Hour) || hm.repeat("g", "u", "lune broke", now.Add(time.Minute+10*time.Second), 6*time.Second) {
		t.Fatal("repeat detection")
	}
}

func TestOldHelpConfigMigrates(t *testing.T) {
	b := testBot(t)
	_ = b.st.Put([]string{"config"}, "old", map[string]any{"help": map[string]any{"enabled": true, "rules": []map[string]any{
		{"id": "crash", "name": "Crashes", "patterns": []string{"x"}, "enabled": true},
		{"id": "my-rule", "name": "Mine", "patterns": []string{`\bhive\b.{0,10}\bgone\b`}, "enabled": true},
	}}})
	g := b.cfg.get("old")
	if g.Help.Version != 2 || len(g.Help.Rules) != 0 || len(g.Help.Custom) != 1 || !g.Help.Custom[0].Regex || g.Help.Sensitivity != sensNormal {
		t.Fatalf("%+v", g.Help)
	}
}
