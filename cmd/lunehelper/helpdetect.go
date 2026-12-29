package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Help detection: notices when someone asks for help with Lune in normal chat and points them to
// the public help channel. It never creates posts, threads, tickets or channels; it only replies.
//
// How a message is judged:
//  1. normalize: lowercase, strip links/mentions/emoji, expand slang ("plz", "ion", "any1", "ts"),
//     split contractions ("isnt" -> "is not"), squash repeated letters, fix common typos.
//  2. veto: messages that say it's fixed ("nvm", "works now"), praise Lune, joke, or ask for help
//     with something else ("help me choose a username", "this game needs help").
//  3. match: hundreds of built-in phrases (plus the server's own) are matched word by word, in
//     order, allowing a word or two in between and small typos ("lune is literally not working").
//  4. context: phrases that name Lune or the macro count on their own. Vague ones ("it closes
//     immediately", "can someone help") only count when the message mentions Lune, or (depending
//     on sensitivity) the same person or the channel was just talking about it.
//  5. answer: the best match's category picks the response.

// Categories, in tie-break order (the more specific answer wins).
const (
	catErrors   = "errors"
	catInstall  = "install"
	catUpdates  = "updates"
	catConfig   = "config"
	catMacro    = "macro"
	catBroken   = "broken"
	catGeneral  = "general"
	catIndirect = "indirect"
)

var helpCategories = []string{catErrors, catInstall, catUpdates, catConfig, catMacro, catBroken, catGeneral, catIndirect}

var categoryNames = map[string]string{
	catGeneral: "General help", catBroken: "Lune not working", catInstall: "Installation and setup", catErrors: "Errors and crashes",
	catMacro: "Macro problems", catConfig: "Configuration", catUpdates: "Updates and versions", catIndirect: "Indirect requests",
}

var defaultResponses = map[string]string{
	catGeneral:  "Need a hand with Lune? Make a public help post in {help} and someone can help you out.",
	catBroken:   "Having issues with Lune? Make a post in {help} with what's happening and someone can take a look.",
	catInstall:  "Having trouble setting up Lune? Post in {help} with where you're getting stuck.",
	catErrors:   "Running into an error? Share the error message in {help} so people can help identify the issue.",
	catMacro:    "Having trouble with the macro? Make a post in {help} and include what it's doing.",
	catConfig:   "Need help with your settings? Ask in {help} and include what you're trying to configure.",
	catUpdates:  "Question about updating Lune? Ask in {help}. The newest version is always at {download}",
	catIndirect: "Sounds like something's off. Make a post in {help} with what's going on and someone can help.",
}

// Sensitivity: how much context a vague phrase needs.
const (
	sensLow    = "low"    // vague phrases need Lune named in the same message
	sensNormal = "normal" // ...or the same person mentioned it in the last few minutes
	sensHigh   = "high"   // ...or the channel was just talking about it; looser matching
)

// ---------------------------------------------------------------------------------------------
// Built-in phrase database. "{s}" expands to each subject: lune, the macro, my macro, macro, it,
// this, and nothing at all, so "{s} will not open" covers "lune wont open", "it wont open" and
// a bare "wont open" (the vague ones need context, see above).

var phraseSource = map[string][]string{
	catGeneral: {
		"can someone help", "can anyone help", "can somebody help", "could someone help", "someone help", "anyone help",
		"i need help", "need help", "need some help", "i need some help", "help me", "please help", "help please",
		"anyone know how to fix this", "anyone know how to fix", "anyone know how to", "anyone know why", "does anyone know",
		"anyone know", "anyone got a fix", "anyone have a fix", "anyone got a solution", "how do i fix this", "how do i fix",
		"how to fix", "how can i fix", "can someone explain", "can anyone explain", "someone explain", "got a question",
		"i have a question", "quick question", "question about {s}", "im confused", "i am so confused", "confused about {s}",
		"what am i doing wrong", "am i doing something wrong", "how do i get this working", "how do i get it to work",
		"how do i make it work", "how do i get {s} working", "how do i get {s} to work", "how do i use {s}", "how do you use {s}",
		"how does {s} work", "can someone help me with {s}", "i need help with {s}", "help with {s}", "{s} help",
		"is there a guide for {s}", "where is the guide", "tutorial for {s}", "how do i do this", "can i get some help",
		"help", "can someone walk me through {s}", "can someone dm me", "i need assistance",
	},
	catBroken: {
		"{s} is not working", "{s} not working", "{s} stopped working", "{s} broke", "{s} is broken", "{s} broken",
		"{s} will not work", "{s} does not work", "{s} keeps stopping", "why does {s} keep stopping", "anyone else having issues with {s}",
		"having issues with {s}", "having problems with {s}", "having trouble with {s}", "issues with {s}", "problem with {s}",
		"is {s} down", "{s} is down", "{s} keeps bugging out", "{s} is bugging", "{s} bugged out", "{s} is glitching", "{s} glitched",
		"is {s} broken", "is {s} working", "{s} not doing anything", "{s} does nothing", "{s} is not responding", "{s} not responding",
		"{s} froze", "{s} keeps freezing", "{s} is freezing", "{s} stopped", "why is {s} not working", "why does {s} not work",
		"why will {s} not work", "{s} is being weird", "{s} acting weird", "{s} is acting up", "{s} messed up", "something wrong with {s}",
		"something is wrong with {s}", "{s} is not working anymore", "{s} not working for me", "{s} does not work for me",
		"{s} is so buggy", "{s} is buggy", "{s} is not doing anything", "is it just me or is {s} broken", "{s} randomly stops",
	},
	catInstall: {
		"how do i install {s}", "how to install {s}", "how do you install {s}", "where do i download {s}", "where can i download {s}",
		"where to download {s}", "how do i download {s}", "how to download {s}", "download link", "where is the download",
		"installation is not working", "install is not working", "installer is not working", "install not working",
		"how do i set this up", "how do i set {s} up", "how to set up {s}", "how do i setup {s}", "can not get {s} installed",
		"can not install {s}", "{s} will not install", "{s} will not launch after installing", "{s} will not open", "{s} does not open",
		"{s} not opening", "{s} will not launch", "{s} not launching", "{s} does not launch", "can not open {s}", "{s} will not start up",
		"where do i get {s}", "how do i get {s}", "how do i run {s}", "first time setup", "windows protected your pc", "smartscreen",
		"antivirus deleted {s}", "virus warning", "{s} flagged as a virus", "nothing happens when i open {s}", "double click does nothing",
		"{s} will not even open", "how do i open {s}", "{s} is not opening", "i installed {s} but", "after installing {s}",
	},
	catErrors: {
		"getting an error", "i got an error", "got an error", "getting this error", "error when starting", "getting an error when starting",
		"error message", "{s} keeps crashing", "{s} crashes", "{s} crashed", "{s} crashing", "why am i getting this error",
		"why do i get this error", "what does this error mean", "does anyone know what this error means", "what is this error",
		"how do i fix this error", "{s} closes immediately", "{s} closes instantly", "{s} closes right away", "{s} keeps closing",
		"{s} closes itself", "{s} just closes", "{s} shuts down", "{s} disappears", "exception", "runtime error", "crash report",
		"error code", "white screen", "black screen", "{s} shows a blank window", "failed to start", "failed to load",
		"{s} will not stay open", "{s} crashes when i start", "{s} crashes on startup", "{s} gives me an error", "{s} says error",
		"it says error", "i keep getting an error", "error popped up", "{s} keeps erroring", "{s} error", "error in {s}", "error with {s}",
	},
	catMacro: {
		"{s} will not start", "{s} does not start", "{s} not starting", "{s} keeps stopping", "{s} is not collecting", "{s} not collecting",
		"{s} is stuck", "{s} keeps getting stuck", "{s} stuck at", "why is {s} not detecting anything", "{s} not detecting anything",
		"{s} not detecting", "{s} keeps doing the wrong thing", "{s} goes to the wrong field", "{s} walks into a wall", "{s} not walking",
		"{s} not moving", "{s} not gathering", "{s} not converting", "{s} will not convert", "{s} not making honey", "{s} not finding the hive",
		"can not find the hive", "{s} not doing quests", "{s} skips quests", "{s} not placing sprinkler", "{s} does not reset",
		"{s} keeps resetting", "{s} walks the wrong way", "{s} misses the field", "{s} keeps drifting", "{s} not pressing keys",
		"hotkeys not working", "f1 not working", "{s} not detecting roblox", "can not find roblox", "roblox not found",
		"{s} keeps going back to the hive", "{s} not using haste", "{s} will not gather", "{s} just stands there", "{s} not doing anything in game",
		"{s} keeps walking", "{s} goes the wrong way", "{s} is not moving", "{s} not reading honey", "{s} not opening the quest menu",
	},
	catConfig: {
		"what settings should i use", "best settings", "what settings", "how do i change this setting", "how do i change the settings",
		"what does this option do", "what does this setting do", "my settings are not saving", "settings will not save", "settings not saving",
		"settings keep resetting", "how do i configure {s}", "how do i configure this", "how to configure", "what should i set",
		"what should my move speed be", "what pattern should i use", "which field should i use", "how do i set my hive slot",
		"how do i add a field", "how do i change the field", "how do i set up the webhook", "webhook not working", "how do i set the hotkeys",
		"where are the settings", "best settings for {s}", "what settings for {s}", "settings for {s}", "how do i change {s} settings",
		"what does this button do", "how do i turn on", "how do i turn off", "where do i change", "{s} webhook not working",
		"{s} webhook is not working", "{s} settings keep resetting", "{s} settings are not saving", "{s} settings not saving",
		"{s} settings will not save", "{s} hotkeys not working", "{s} config not saving", "{s} discord bot not working",
	},
	catUpdates: {
		"how do i update {s}", "how to update {s}", "how do i update", "new update broke {s}", "the update broke {s}", "update broke something",
		"new update broke something", "after updating {s}", "since the update", "what version should i use", "which version", "is this version outdated",
		"is my version outdated", "where can i find the latest version", "latest version of {s}", "newest version", "where is the new version",
		"is there an update for {s}", "is there a new update for {s}", "{s} will not update", "update not working", "old version of {s}",
		"how do i downgrade", "does {s} auto update", "{s} says update available",
	},
	catIndirect: {
		"am i the only one experiencing this", "am i the only one", "is it just me", "anyone else having this", "anyone else getting this",
		"something is not right", "something is wrong", "this makes no sense", "i can not figure this out", "can not figure it out",
		"why is it doing that", "why is it doing this", "what is going on with {s}", "has anyone figured this out", "has anyone figured this out yet",
		"any ideas", "any idea why", "what do i do", "what should i do", "i do not know what is wrong", "no idea what is wrong",
		"it was working before", "it worked yesterday", "why is this happening", "how do i fix this", "why will it not work",
		"why does it not work", "does not work for me", "not working for me", "i do not get it", "what is happening",
		"can not figure out {s}", "{s} was working yesterday", "{s} was working before", "{s} worked yesterday", "{s} worked before",
		"i do not understand {s}", "{s} makes no sense",
	},
}

var subjects = []string{"lune", "the macro", "my macro", "macro", "it", "this", ""}

// domain words: a message containing one is about Lune (or the macro) on its own.
var domainWords = map[string]bool{"lune": true, "macro": true, "macroing": true, "exe": true, "installer": true}

type phrase struct {
	text     string   // as written, for display and admin commands
	toks     []string // normalized, stemmed
	cat      string
	specific bool // names Lune/the macro: needs no extra context
	custom   bool
	re       *regexp.Regexp // custom regex rules
	short    bool           // the bare "help": only for very short messages
}

var builtinPhrases = func() []phrase {
	seen := map[string]bool{}
	var out []phrase
	for _, cat := range helpCategories {
		for _, src := range phraseSource[cat] {
			for _, s := range subjects {
				if !strings.Contains(src, "{s}") && s != "" {
					continue
				}
				// a bare version only where the subject starts the phrase ("wont open"), never
				// where it would leave a dangling generic phrase ("how do i get")
				if s == "" && strings.Contains(src, "{s}") && !strings.HasPrefix(src, "{s}") {
					continue
				}
				text := strings.Join(strings.Fields(strings.ReplaceAll(src, "{s}", s)), " ")
				if text == "" || seen[cat+"|"+text] {
					continue
				}
				seen[cat+"|"+text] = true
				p := newPhrase(text, cat)
				out = append(out, p)
			}
		}
	}
	return out
}()

func newPhrase(text, cat string) phrase {
	toks := tokenize(text)
	p := phrase{text: text, cat: cat, toks: stems(toks)}
	for _, t := range toks {
		if domainWords[t] {
			p.specific = true
		}
	}
	p.short = len(p.toks) == 1
	return p
}

// BuiltinPhraseCount is how many built-in phrases there are (after expanding subjects).
func BuiltinPhraseCount() int { return len(builtinPhrases) }

// ---------------------------------------------------------------------------------------------
// Normalizing

// slang and contractions, expanded before matching ("ion know" -> "i do not know").
var slang = map[string]string{
	"pls": "please", "plz": "please", "plez": "please", "pleas": "please", "plis": "please", "pl0x": "please",
	"u": "you", "ya": "you", "ur": "your", "r": "are", "y": "why", "wy": "why", "wat": "what", "wut": "what", "wht": "what",
	"idk": "i do not know", "ion": "i do not", "iont": "i do not", "dk": "do not know", "dunno": "do not know", "idek": "i do not even know",
	"ts": "this", "dis": "this", "dat": "that", "tht": "that", "thx": "thanks", "ty": "thanks",
	"any1": "anyone", "ne1": "anyone", "anyon": "anyone", "anybody": "anyone", "any0ne": "anyone",
	"sum1": "someone", "some1": "someone", "somebody": "someone", "smone": "someone", "sm1": "someone",
	"smth": "something", "sth": "something", "smthn": "something", "somethin": "something", "sumn": "something", "summ": "something",
	"rn": "right now", "atm": "right now", "wtf": "what", "wth": "what", "wdym": "what do you mean", "hwo": "how", "hw": "how",
	"dont": "do not", "doesnt": "does not", "didnt": "did not", "isnt": "is not", "wasnt": "was not", "arent": "are not",
	"cant": "can not", "cannot": "can not", "couldnt": "could not", "wont": "will not", "wouldnt": "would not", "aint": "is not",
	"dosent": "does not", "doesent": "does not", "dosnt": "does not", "dnt": "do not", "cnt": "can not", "doesn": "does not",
	"wanna": "want to", "gonna": "going to", "gotta": "have to", "tryna": "trying to", "im": "i am", "ive": "i have", "ill": "i will",
	"whats": "what is", "hows": "how is", "wheres": "where is", "whys": "why is", "thats": "that is", "its": "it is", "theres": "there is",
	"dl": "download", "instal": "install", "instll": "install", "dwnload": "download", "donwload": "download", "downlaod": "download",
	"workin": "working", "wrking": "working", "wroking": "working", "brokn": "broken", "borked": "broken", "busted": "broken",
	"crashin": "crashing", "crashs": "crashes", "eror": "error", "errror": "error", "erorr": "error", "err": "error",
	"marco": "macro", "maco": "macro", "luen": "lune", "lnue": "lune", "lune.exe": "lune exe", "settigns": "settings", "setings": "settings",
	"cfg": "config", "updt": "update", "upd": "update", "ver": "version", "vers": "version", "q": "question", "qs": "question",
	"setup": "set up", "frozen": "froze", "glitchy": "glitching", "laggy": "lagging",
}

// filler words dropped before matching (they never change what's being asked).
var filler = map[string]bool{"bro": true, "bruh": true, "fr": true, "ngl": true, "tbh": true, "lol": true, "lmao": true, "lmfao": true,
	"omg": true, "ong": true, "like": true, "just": true, "really": true, "literally": true, "actually": true, "even": true, "so": true,
	"guys": true, "yall": true, "dude": true, "man": true, "rq": true, "real": true, "quick": false, "um": true, "uh": true, "hey": true,
	"yo": true, "hello": true, "hi": true, "ok": true, "okay": true, "pls": true, "kinda": true, "still": true, "again": true,
	"now": true, "anymore": false, "the": false, "a": true, "an": true}

// vocab: words typos get fixed toward ("crashng", "hepl", "brokne").
var helpVocab = []string{"help", "lune", "macro", "crash", "crashing", "crashes", "crashed", "error", "errors", "broken", "broke",
	"working", "work", "install", "installing", "installed", "download", "launch", "launching", "open", "opening", "update", "updated",
	"version", "settings", "setting", "config", "configure", "start", "starting", "stuck", "issue", "issues", "problem", "problems",
	"freeze", "freezing", "detect", "detecting", "collecting", "gathering", "converting", "explain", "confused", "anyone", "someone",
	"please", "know", "wrong", "happening", "figure", "closes", "closing", "immediately", "keeps", "stopped", "stopping", "question",
	"webhook", "hotkeys", "quests", "sprinkler", "glitching", "bugging", "responding", "outdated", "latest", "newest"}

// words that look like typos of vocab words but aren't.
var notTypos = map[string]bool{"hell": true, "held": true, "helm": true, "heap": true, "hold": true, "june": true, "tune": true, "dune": true,
	"luna": true, "lone": true, "line": true, "lane": true, "lure": true, "love": true, "live": true, "life": true, "oven": true, "over": true,
	"even": true, "ever": true, "word": true, "worm": true, "worn": true, "wore": true, "fork": true, "pork": true, "cork": true, "york": true,
	"star": true, "stat": true, "stare": true, "state": true, "stark": true, "smart": true, "issued": true, "update": true, "know": true,
	"knew": true, "known": true, "knows": true, "wrong": true, "brake": true, "broker": true, "brook": true, "spoke": true, "token": true,
	"lunar": true, "tunes": true, "lines": true, "loves": true, "opens": true, "works": true, "worker": true, "crush": true, "crust": true,
	"clash": true, "trash": true, "crass": true, "error": true, "terror": true, "mirror": true, "micro": true, "marcos": true}

var (
	reCodeBlock = regexp.MustCompile("(?s)```.*?```")
	reHelpURL   = regexp.MustCompile(`https?://\S+`)
	reMentionX  = regexp.MustCompile(`<a?:\w+:\d+>|<[@#&!:]+\d+>`)
	reApostr    = regexp.MustCompile(`['’‘` + "`" + `]`)
	reNonWord   = regexp.MustCompile(`[^a-z0-9?]+`)
)

// tokenize normalizes a message into words ("?" kept as its own word), without filler words.
func tokenize(s string) []string { return tokenizeKeep(s, false) }

// tokenizeKeep is tokenize, optionally keeping filler words (the vetoes read "works now", "i like lune").
func tokenizeKeep(s string, keepFiller bool) []string {
	s = strings.ToLower(s)
	s = reCodeBlock.ReplaceAllString(s, " error ") // a pasted code block is almost always an error/log
	s = reHelpURL.ReplaceAllString(s, " ")
	s = reMentionX.ReplaceAllString(s, " ")
	s = reApostr.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "lune.exe", "lune exe")
	s = strings.ReplaceAll(s, "?", " ? ")
	s = reNonWord.ReplaceAllString(s, " ")
	s = collapseRepeats(s)
	var out []string
	for _, w := range strings.Fields(s) {
		if v, ok := slang[w]; ok {
			out = append(out, strings.Fields(v)...)
			continue
		}
		w = fixTypo(w)
		if v, ok := slang[w]; ok {
			out = append(out, strings.Fields(v)...)
			continue
		}
		if filler[w] && !keepFiller {
			continue
		}
		out = append(out, w)
	}
	return out
}

// fixTypo maps a likely typo of a vocab word onto it: a swapped pair ("hepl"), a doubled or
// missing letter ("helpp", "crashng"), or one wrong letter in a longer word ("brokan").
func fixTypo(w string) string {
	if len(w) < 4 || notTypos[w] {
		return w
	}
	for _, v := range helpVocab {
		if w == v {
			return w
		}
	}
	for _, v := range helpVocab {
		if len(v) < 4 || abs(len(w)-len(v)) > 1 {
			continue
		}
		if len(w) == len(v) {
			if isSwap(w, v) || (len(w) >= 6 && lev(w, v) == 1) {
				return v
			}
			continue
		}
		if lev(w, v) == 1 && len(v) >= 4 && (len(w) >= 5 || strings.HasPrefix(w, v)) {
			return v
		}
	}
	return w
}

func isSwap(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	var diff []int
	for i := range a {
		if a[i] != b[i] {
			diff = append(diff, i)
		}
	}
	return len(diff) == 2 && diff[1] == diff[0]+1 && a[diff[0]] == b[diff[1]] && a[diff[1]] == b[diff[0]]
}

// stem reduces a word to a rough root so "crashes", "crashing" and "crashed" match.
func stem(w string) string {
	if len(w) <= 4 || strings.HasSuffix(w, "thing") {
		return w
	}
	switch { // plurals first, so "settings" -> "setting" -> "set"
	case strings.HasSuffix(w, "es") && len(w) > 4 && !strings.HasSuffix(w, "ies"):
		w = w[:len(w)-2]
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && len(w) > 4:
		w = w[:len(w)-1]
	}
	switch {
	case strings.HasSuffix(w, "ing") && len(w) > 5:
		w = w[:len(w)-3]
	case strings.HasSuffix(w, "ed") && len(w) > 4:
		w = w[:len(w)-2]
	}
	if len(w) > 3 && strings.HasSuffix(w, "e") {
		w = w[:len(w)-1]
	}
	if n := len(w); n > 3 && w[n-1] == w[n-2] && !strings.ContainsRune("aeiou", rune(w[n-1])) {
		w = w[:n-1]
	}
	return w
}

func stems(toks []string) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = stem(t)
	}
	return out
}

func sameWord(a, b string) bool {
	return a == b || (len(a) >= 5 && len(b) >= 5 && lev(a, b) == 1)
}

var negators = map[string]bool{"not": true, "never": true, "no": true}

// matchPhrase finds the phrase's words in order in the message, with at most gap words between
// each, and without a "not" in front of a word the phrase doesn't negate ("lune is not broken").
func matchPhrase(msg, ph []string, gap int) bool {
	var try func(mi, pi, last int) bool
	try = func(mi, pi, last int) bool {
		if pi == len(ph) {
			return true
		}
		for i := mi; i < len(msg); i++ {
			if last >= 0 && i-last-1 > gap {
				return false
			}
			if !sameWord(msg[i], ph[pi]) {
				continue
			}
			if !negators[ph[pi]] && i > 0 && negators[msg[i-1]] && (pi == 0 || !negators[ph[pi-1]]) {
				continue
			}
			if try(i+1, pi+1, i) {
				return true
			}
		}
		return false
	}
	return try(0, 0, -1)
}

// ---------------------------------------------------------------------------------------------
// Vetoes: things that look like help requests but aren't.

var (
	// it's fixed / not a problem anymore
	reResolved = regexp.MustCompile(`\b(nvm|never mind|nevermind|fixed it|i fixed|got it working|got it to work|works now|working now|it works|all good now|solved it|sorted it|figured it out|no longer|false alarm|my bad|was broken but|used to)\b`)
	// asking whether someone else figured it out isn't resolved
	reAskFigured = regexp.MustCompile(`\b(has|did|have) (anyone|someone|any of you|you) (figured|fixed|solved)`)
	// praise
	rePraise = regexp.MustCompile(`\b(lune|macro|it) (is|works|working) (so |very |really )?(great|good|amazing|fire|goated|the best|awesome|perfect|fine|well|sick|insane|nice|clean|smooth)\b|\b(love|loving|like) (lune|the macro|this macro)\b|\bthanks? (for|to) (the )?(help|lune|macro|you)\b|\bthanks\b.*\b(works|working|fixed)\b`)
	// jokes / sarcasm markers
	reJoke = regexp.MustCompile(`\b(jk|just kidding|joking|/s)\b`)
	// help with something that isn't Lune
	reOffTopic = regexp.MustCompile(`\bhelp (me )?(to )?(choose|pick|decide|deciding|name|think of|come up with)\b|\b(find|think of|come up with|pick|choose) (a |an )?(good |cool |new |better )?name\b|\bhelp (me )?(deciding|choosing|picking)\b|\b(homework|essay|school|math|exam|assignment|username|outfit|girlfriend|boyfriend|crush|dating|relationship)\b|\b(game|server|roblox|bee swarm|bss|world|economy|team|community|this place|my life|life) (really )?(needs?|could use) (some )?help\b|\bhelp (him|her|them|my friend|my brother|my sister|my mom|my dad)\b`)
	// third-party subject: the problem is with Roblox/Discord/the game, not Lune
	// the conversation is about something else (the game, Roblox, Discord): vague phrases don't count
	reOtherTopic   = regexp.MustCompile(`\b(bss|bee swarm|roblox|discord|the game|game update|honey|stickers?|trade|trading|bees?|gifted)\b`)
	reOtherSubject = regexp.MustCompile(`^(is )?(roblox|discord|bee swarm|bss|the game|my game|my wifi|my internet|wifi|internet|my pc|my computer|my phone|youtube|spotify) (is )?`)
)

// ---------------------------------------------------------------------------------------------
// Detecting

type helpSignals struct {
	UserContext    bool // the same person mentioned Lune recently in this channel
	ChannelContext bool // the channel was talking about Lune in the last few minutes
}

type Detection struct {
	Category string
	Phrase   string
	Score    int
	Specific bool // named Lune / the macro, no context needed
	Custom   bool
	Context  string // what context it relied on, if any
}

// helpPhrases is the active phrase list for a server: built-ins (minus disabled ones and
// categories) plus the server's own.
func helpPhrases(h HelpConfig) []phrase {
	off := map[string]bool{}
	for _, d := range h.Disabled {
		off[d] = true
	}
	var out []phrase
	for _, p := range builtinPhrases {
		if off[p.text] || off["cat:"+p.cat] {
			continue
		}
		out = append(out, p)
	}
	for _, c := range h.Custom {
		if !c.Enabled || off["cat:"+c.Category] {
			continue
		}
		var p phrase
		if c.Regex {
			re := compiled(c.Text)
			if re == nil {
				continue
			}
			p = phrase{text: c.Text, cat: c.Category, re: re, specific: true}
		} else {
			p = newPhrase(c.Text, c.Category)
			if len(p.toks) == 0 {
				continue
			}
		}
		p.custom = true
		out = append(out, p)
	}
	return out
}

// DetectHelp judges one message. It returns the detection, or nil and why not (for /helpdetect test).
func DetectHelp(h HelpConfig, text string, sig helpSignals) (*Detection, string) {
	if len(text) < 2 || len(text) > 1000 {
		return nil, "too short or too long"
	}
	toks := tokenize(text)
	if len(toks) == 0 {
		return nil, "nothing to read"
	}
	joined := strings.Join(toks, " ")
	full := strings.Join(tokenizeKeep(text, true), " ")
	if reResolved.MatchString(full) && !reAskFigured.MatchString(full) {
		return nil, "sounds like it's already fixed"
	}
	if rePraise.MatchString(full) {
		return nil, "sounds positive, not a problem"
	}
	if reJoke.MatchString(full) {
		return nil, "sounds like a joke"
	}
	domain := false
	for _, t := range toks {
		if domainWords[t] {
			domain = true
		}
	}
	if !domain && reOffTopic.MatchString(full) {
		return nil, "asks for help with something other than Lune"
	}
	if !domain && reOtherSubject.MatchString(full) {
		return nil, "about something other than Lune"
	}
	sens := h.Sensitivity
	if sens == "" {
		sens = sensNormal
	}
	gap := 2
	if sens == sensHigh {
		gap = 3
	}
	context := ""
	switch {
	case !domain && reOtherTopic.MatchString(full):
		// talking about the game or another app: only phrases naming Lune count
	case domain:
		context = "mentions Lune"
	case sens != sensLow && sig.UserContext:
		context = "they mentioned Lune just before"
	case sens == sensHigh && sig.ChannelContext:
		context = "the channel was just talking about Lune"
	}
	msg := stems(toks)
	var best *Detection
	bestPri := 0
	for _, p := range helpPhrases(h) {
		if p.re != nil {
			if !p.re.MatchString(joined) {
				continue
			}
		} else {
			if p.short && len(msg) > 4 {
				continue
			}
			if !matchPhrase(msg, p.toks, gap) {
				continue
			}
		}
		if !p.specific && context == "" {
			continue
		}
		score := len(p.toks) * 2
		if p.re != nil {
			score = 8
		}
		if p.specific {
			score += 3
		}
		if p.custom {
			score += 2
		}
		pri := len(helpCategories) - indexOf(helpCategories, p.cat)
		if best == nil || score > best.Score || (score == best.Score && pri > bestPri) {
			d := &Detection{Category: p.cat, Phrase: p.text, Score: score, Specific: p.specific, Custom: p.custom}
			if !p.specific {
				d.Context = context
			}
			best, bestPri = d, pri
		}
	}
	if best == nil {
		if !domain && context == "" {
			return nil, "no Lune-related help request found (vague phrases need Lune mentioned, or recent context)"
		}
		return nil, "no help request found"
	}
	return best, ""
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return len(list)
}

// helpResponse is the server's template for a category (or the default).
func helpResponse(h HelpConfig, cat string) string {
	if r := strings.TrimSpace(h.Responses[cat]); r != "" {
		return r
	}
	return defaultResponses[cat]
}

// ---------------------------------------------------------------------------------------------
// Conversation memory: who mentioned Lune recently, which staff are already helping whom, and
// what we've already answered.

type helpMemory struct {
	mu      sync.Mutex
	user    map[string]time.Time // guild/channel/user -> last time they mentioned Lune
	channel map[string]time.Time // guild/channel -> last time anyone mentioned Lune
	staff   map[string]time.Time // guild/channel/user -> last time staff replied to or mentioned them
	seen    map[string]time.Time // guild/user/text-hash -> when we judged it
	warned  map[string]time.Time // guild -> last "help channel missing" warning
}

func newHelpMemory() *helpMemory {
	return &helpMemory{user: map[string]time.Time{}, channel: map[string]time.Time{}, staff: map[string]time.Time{},
		seen: map[string]time.Time{}, warned: map[string]time.Time{}}
}

const (
	userContextFor    = 10 * time.Minute
	channelContextFor = 5 * time.Minute
	staffBusyFor      = 3 * time.Minute
	repeatFor         = time.Hour
)

func (hm *helpMemory) signals(guild, channel, user string, now time.Time) helpSignals {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	return helpSignals{
		UserContext:    now.Sub(hm.user[guild+"/"+channel+"/"+user]) < userContextFor,
		ChannelContext: now.Sub(hm.channel[guild+"/"+channel]) < channelContextFor,
	}
}

// note remembers a message's context (call after judging it, so a message isn't its own context).
func (hm *helpMemory) note(guild, channel, user, text string, staff bool, engaged []string, now time.Time) {
	domain := false
	for _, t := range tokenize(text) {
		if domainWords[t] {
			domain = true
			break
		}
	}
	hm.mu.Lock()
	defer hm.mu.Unlock()
	if domain {
		hm.user[guild+"/"+channel+"/"+user] = now
		hm.channel[guild+"/"+channel] = now
	}
	if staff {
		for _, u := range engaged {
			hm.staff[guild+"/"+channel+"/"+u] = now
		}
	}
	if len(hm.user) > 20000 || len(hm.seen) > 20000 {
		hm.prune(now)
	}
}

func (hm *helpMemory) staffBusy(guild, channel, user string, now time.Time) bool {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	return now.Sub(hm.staff[guild+"/"+channel+"/"+user]) < staffBusyFor
}

// repeatWindow is how long the same message from the same person isn't answered again: six times
// the per-person cooldown, between that cooldown and an hour (short cooldowns are for testing).
func repeatWindow(h HelpConfig) time.Duration {
	cd := time.Duration(h.CooldownS) * time.Second
	return min(max(cd*6, cd), repeatFor)
}

// repeat says whether this person already sent this same message within window (and records it).
func (hm *helpMemory) repeat(guild, user, text string, now time.Time, window time.Duration) bool {
	sum := sha1.Sum([]byte(strings.Join(tokenize(text), " ")))
	k := guild + "/" + user + "/" + hex.EncodeToString(sum[:8])
	hm.mu.Lock()
	defer hm.mu.Unlock()
	if now.Sub(hm.seen[k]) < window {
		return true
	}
	hm.seen[k] = now
	return false
}

func (hm *helpMemory) shouldWarn(guild string, now time.Time) bool {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	if now.Sub(hm.warned[guild]) < 6*time.Hour {
		return false
	}
	hm.warned[guild] = now
	return true
}

func (hm *helpMemory) prune(now time.Time) {
	for k, t := range hm.user {
		if now.Sub(t) > userContextFor {
			delete(hm.user, k)
		}
	}
	for k, t := range hm.channel {
		if now.Sub(t) > channelContextFor {
			delete(hm.channel, k)
		}
	}
	for k, t := range hm.staff {
		if now.Sub(t) > staffBusyFor {
			delete(hm.staff, k)
		}
	}
	for k, t := range hm.seen {
		if now.Sub(t) > repeatFor {
			delete(hm.seen, k)
		}
	}
}

// ---------------------------------------------------------------------------------------------
// Admin helpers

// phraseList is the built-in phrases of a category (sorted), for /helpdetect phrases.
func phraseList(cat string) []string {
	var out []string
	for _, p := range builtinPhrases {
		if p.cat == cat {
			out = append(out, p.text)
		}
	}
	sort.Strings(out)
	return out
}

// findBuiltin is the built-in phrase with this text (any category).
func findBuiltin(text string) *phrase {
	t := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	for i := range builtinPhrases {
		if builtinPhrases[i].text == t {
			return &builtinPhrases[i]
		}
	}
	return nil
}

func catChoiceList() []string {
	out := make([]string, len(helpCategories))
	copy(out, helpCategories)
	return out
}

func catLabel(cat string) string {
	if n, ok := categoryNames[cat]; ok {
		return n
	}
	return cat
}

func validCategory(cat string) bool { return categoryNames[cat] != "" }

func describeDetection(d *Detection) string {
	s := fmt.Sprintf("**%s**, matched `%s`", catLabel(d.Category), d.Phrase)
	if d.Custom {
		s += " (your phrase)"
	}
	if d.Context != "" {
		s += "\nVague phrase, counted because " + d.Context + "."
	}
	return s
}
