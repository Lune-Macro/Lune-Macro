package quests

import (
	"regexp"
	"strconv"
	"strings"
)

// BSS's Quest Menu (and the pinned list it leaves on the left when it's closed) shows each quest as
// a header ("Polar Bear's Beesmas Feast", "Tickle The Wind") followed by goal bars whose text ends
// in their progress: "1,314,208/10,000,000", "(0%)" or "Complete!". Long goals wrap onto two
// lines. ParseMenu turns OCR lines of that list into quests, from the text alone.

// MenuQuest is one quest read from the menu or the pinned list.
type MenuQuest struct {
	Header string // as read, e.g. "Polar Bear's Beesmas Feast"
	Giver  Giver  // "" for givers Lune doesn't do quests for (Panda Bear...)
	Name   string // quest name without the giver
	Goals  []Goal
}

var (
	reProgress  = regexp.MustCompile(`(?i)(\d[\d,. ]*\d|\d)\s*/\s*(\d[\d,. ]*\d|\d)|\(\s*(\d+(?:[.,]\d+)?)\s*%\s*\)|\bcomplete\s*!?`)
	reOCRNum    = regexp.MustCompile(`[0-9OoIl|.,]+\s*/\s*[0-9OoIl|.,]+`) // "71.528.552/l.OOO.OOO"
	reGoalWords = regexp.MustCompile(`\b(pollen|tokens?|from the|field|flowers?|goo|bubbles?|honey|defeat)\b|\b(from|the|of)$`)
	reLetters   = regexp.MustCompile(`[A-Za-z]{3}`)
	reCutNum    = regexp.MustCompile(`[.,]\d{1,2}$`) // a number whose last group lost digits
	reNoise     = regexp.MustCompile(`[×✓☑✔☐□■]`)
	reBoxEnd    = regexp.MustCompile(`\s+[0oO@vVxX✓]$`)                             // a pin box read as a letter
	rePossess   = regexp.MustCompile(`(?i)^[a-z]+ (bear|bee|bug|cub|mole)['’]?s\b`) // "Panda Bear's ...", any giver
	goalVerbs   = []string{"collect", "pop", "defeat", "earn", "use", "craft", "feed", "make", "plant", "kill", "gather",
		"grab", "complete", "convert", "hit", "hatch", "talk", "claim", "buy", "visit", "score", "destroy", "get",
		"find", "catch", "harvest", "spend", "donate", "give", "open", "level", "discover", "reach", "upgrade",
		"apply", "beat", "obtain", "smash", "stomp", "summon", "produce", "build", "help", "eat", "throw"}
)

// fixOCRNumbers turns letters OCR reads in place of digits back into digits, inside "x/y" progress:
// "71.528.552/l.OOO.OOO" -> "71.528.552/1.000.000".
func fixOCRNumbers(s string) string {
	return reOCRNum.ReplaceAllStringFunc(s, func(m string) string {
		// a real progress has digits, or at least a few zeros read as O ("l.OOO.OOO/l.OOO.OOO")
		if !strings.ContainsAny(m, "0123456789") && strings.Count(strings.ToLower(m), "o") < 3 {
			return m
		}
		return strings.NewReplacer("O", "0", "o", "0", "I", "1", "l", "1", "|", "1").Replace(m)
	})
}

func startsWithVerb(s string) bool {
	w := strings.ToLower(strings.TrimLeft(s, " -•*"))
	for _, v := range goalVerbs {
		if strings.HasPrefix(w, v+" ") || w == v {
			return true
		}
	}
	// OCR slips on the first word ("oilect Pollen from the"): close to a long verb, and the line
	// reads like a goal
	if f := strings.Fields(w); len(f) >= 2 && len(f[0]) >= 5 && reGoalWords.MatchString(w) {
		for _, v := range goalVerbs {
			if len(v) >= 6 && Lev(f[0], v) <= 2 {
				return true
			}
		}
	}
	return false
}

// giverOf works out whose quest a header is.
func giverOf(header string) (Giver, string) {
	h := strings.TrimSpace(header)
	low := strings.ToLower(strings.NewReplacer("’", "'", "`", "'").Replace(h))
	for _, g := range All {
		n := strings.ToLower(g.Name())
		for _, form := range []string{n + "'s ", n + "s ", n + " "} {
			if i := strings.Index(low, form); i >= 0 && i <= 2 {
				return g, strings.TrimSpace(h[i+len(form):])
			}
		}
		// OCR slips: compare the first two words
		if w := strings.Fields(low); len(w) >= 2 && Lev(strings.TrimSuffix(strings.TrimSuffix(w[0]+" "+w[1], "'s"), "s"), n) <= 2 {
			return g, strings.TrimSpace(strings.Join(strings.Fields(h)[2:], " "))
		}
	}
	if IsSpiritTitle(h) {
		return Spirit, h
	}
	for _, g := range []Giver{Polar, Black, Riley, Bucko} {
		if name := MatchName(g, h); name != "" {
			return g, name
		}
	}
	return "", h
}

// looksLikeHeader: a line on its own that isn't a goal: no progress, doesn't start with a verb,
// short, no numbers.
func looksLikeHeader(s string) bool {
	if s == "" || reProgress.MatchString(s) || startsWithVerb(s) {
		return false
	}
	if g, _ := giverOf(s); g != "" || rePossess.MatchString(s) {
		return true
	}
	w := strings.Fields(s)
	if len(w) == 0 || len(w) > 7 || strings.ContainsAny(s, "0123456789") {
		return false
	}
	low := strings.ToLower(s)
	if reGoalWords.MatchString(low) { // the start of a goal whose verb OCR mangled
		return false
	}
	return low != "quest menu" && !strings.Contains(low, "always pin")
}

func progressState(m []string) State {
	switch {
	case strings.Contains(strings.ToLower(m[0]), "complete"):
		return Complete
	case m[3] != "":
		if p, err := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", "."), 64); err == nil && p >= 100 {
			return Complete
		}
		return Incomplete
	}
	num := func(s string) float64 {
		f, _ := strconv.ParseFloat(strings.NewReplacer(",", "", ".", "", " ", "").Replace(s), 64)
		return f
	}
	if a, b := num(m[1]), num(m[2]); b > 0 && a >= b {
		return Complete
	}
	return Incomplete
}

// ParseMenu reads OCR lines (top to bottom) of the Quest Menu or the pinned list.
func ParseMenu(lines []string) []MenuQuest {
	var out []MenuQuest
	var cur *MenuQuest
	buf := ""
	noProgress := -1 // index of the last goal read without its progress
	flush := func() { buf = "" }
	for _, raw := range lines {
		line := fixOCRNumbers(strings.TrimSpace(reSpaces.ReplaceAllString(reNoise.ReplaceAllString(raw, " "), " ")))
		if line == "" {
			continue
		}
		if hl := reBoxEnd.ReplaceAllString(line, ""); buf == "" && looksLikeHeader(hl) {
			g, name := giverOf(hl)
			out = append(out, MenuQuest{Header: hl, Giver: g, Name: name})
			cur = &out[len(out)-1]
			noProgress = -1
			continue
		}
		if cur == nil {
			continue // text above the first quest (the menu's title, the world behind)
		}
		// a new goal starting while the last one never showed its progress (some goals have none, or
		// OCR missed it): the buffered text is a goal of its own. It counts as not done, so Lune still
		// works on it; a later read with its progress showing corrects that.
		if reLetters.MatchString(buf) && startsWithVerb(line) {
			text := strings.TrimSpace(strings.TrimRight(buf, "."))
			k, where := Classify(text)
			cur.Goals = append(cur.Goals, Goal{Text: text + ".", Kind: k, Where: where, State: Incomplete})
			noProgress = len(cur.Goals) - 1
			buf = ""
		}
		buf = strings.TrimSpace(buf + " " + line)
		// one line can hold the end of a goal and the start of the next
		for {
			loc := reProgress.FindStringSubmatchIndex(buf)
			if loc == nil {
				break
			}
			m := reProgress.FindStringSubmatch(buf)
			text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(buf[:loc[0]]), "."))
			after := strings.TrimSpace(buf[loc[1]:])
			cut := m[2] != "" && (reCutNum.MatchString(strings.TrimSpace(m[2])) || strings.HasPrefix(after, "..") || strings.HasPrefix(after, "…"))
			if text != "" {
				k, where := Classify(text)
				st := progressState(m)
				if cut {
					st = Incomplete // the real target is bigger than what's showing
				}
				cur.Goals = append(cur.Goals, Goal{Text: text + ".", Kind: k, Where: where, State: st, Cut: cut})
				noProgress = -1
			} else if len(cur.Goals) > 0 && (cur.Goals[len(cur.Goals)-1].State == Unknown || noProgress == len(cur.Goals)-1) {
				cur.Goals[len(cur.Goals)-1].State = progressState(m) // progress on a line of its own
				noProgress = -1
			}
			buf = strings.TrimSpace(buf[loc[1]:])
			if !reLetters.MatchString(buf) { // only leftovers like "..." or "•" after the progress
				buf = ""
			}
		}
		if len(buf) > 160 { // runaway text without progress: drop it
			flush()
		}
	}
	return out
}

// MenuToQuests keeps the givers Lune does quests for. The same quest seen twice (pinned list and
// menu, or two scroll positions) keeps the read with more goals.
func MenuToQuests(mq []MenuQuest) map[Giver]Quest {
	out := map[Giver]Quest{}
	for _, m := range mq {
		if m.Giver == "" {
			continue
		}
		if old, ok := out[m.Giver]; ok && len(old.Goals) >= len(m.Goals) {
			continue
		}
		out[m.Giver] = Quest{Giver: m.Giver, Name: m.Name, Found: true, Goals: m.Goals}
	}
	return out
}
