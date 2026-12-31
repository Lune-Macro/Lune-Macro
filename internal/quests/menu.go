package quests

import (
	"regexp"
	"strconv"
	"strings"
)

type MenuQuest struct {
	Header string
	Giver  Giver
	Name   string
	Goals  []Goal
}

var (
	reProgress  = regexp.MustCompile(`(?i)(\d[\d,. ]*\d|\d)\s*/\s*(\d[\d,. ]*\d|\d)|\(\s*(\d+(?:[.,]\d+)?)\s*%\s*\)|\bcomplete\s*!?`)
	reOCRNum    = regexp.MustCompile(`[0-9OoIl|.,]+\s*/\s*[0-9OoIl|.,]+`)
	reGoalWords = regexp.MustCompile(`\b(pollen|tokens?|from the|field|flowers?|goo|bubbles?|honey|defeat)\b|\b(from|the|of)$`)
	reLetters   = regexp.MustCompile(`[A-Za-z]{3}`)
	reWholeNum  = regexp.MustCompile(`^(\d+|\d{1,3}(?:[., ]+\d{3})+)$`)
	reTarget    = regexp.MustCompile(`^\S+\s+([0-9OoIl|][0-9OoIl|.,]*)\s`)
	reNoise     = regexp.MustCompile(`[×✓☑✔☐□■]`)
	reBoxEnd    = regexp.MustCompile(`\s+[0oO@vVxX✓]$`)
	rePossess   = regexp.MustCompile(`(?i)^[a-z]+ (bear|bee|bug|cub|mole)['’]?s\b`)
	goalVerbs   = []string{"collect", "pop", "defeat", "earn", "use", "craft", "feed", "make", "plant", "kill", "gather",
		"grab", "complete", "convert", "hit", "hatch", "talk", "claim", "buy", "visit", "score", "destroy", "get",
		"find", "catch", "harvest", "spend", "donate", "give", "open", "level", "discover", "reach", "upgrade",
		"apply", "beat", "obtain", "smash", "stomp", "summon", "produce", "build", "help", "eat", "throw"}
)

func fixOCRNumbers(s string) string {
	return reOCRNum.ReplaceAllStringFunc(s, func(m string) string {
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
	if f := strings.Fields(w); len(f) >= 2 && len(f[0]) >= 5 && reGoalWords.MatchString(w) {
		for _, v := range goalVerbs {
			if len(v) >= 6 && Lev(f[0], v) <= 2 {
				return true
			}
		}
	}
	return false
}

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
	if reGoalWords.MatchString(low) {
		return false
	}
	return low != "quest menu" && !strings.Contains(low, "always pin")
}

func ocrNum(s string) float64 {
	f, _ := strconv.ParseFloat(strings.NewReplacer(",", "", ".", "", " ", "").Replace(s), 64)
	return f
}

func textTarget(text string) float64 {
	m := reTarget.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	n := strings.NewReplacer("O", "0", "o", "0", "I", "1", "l", "1", "|", "1").Replace(m[1])
	if !reWholeNum.MatchString(n) {
		return 0
	}
	return ocrNum(n)
}

func readProgress(m []string, after, text string) (st State, cut bool) {
	switch {
	case strings.Contains(strings.ToLower(m[0]), "complete"):
		return Complete, false
	case m[3] != "":
		if p, err := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", "."), 64); err == nil && p >= 100 {
			return Complete, false
		}
		return Incomplete, false
	}
	tgt := strings.TrimSpace(m[2])
	a, b, want := ocrNum(m[1]), ocrNum(tgt), textTarget(text)
	if want > 0 && a >= want && reWholeNum.MatchString(strings.TrimSpace(m[1])) {
		return Complete, false
	}
	cut = !reWholeNum.MatchString(tgt) || strings.HasPrefix(after, "..") || strings.HasPrefix(after, "…") ||
		(b >= 1000 && a > b) || want > b
	if cut {
		if da, db := digits(m[1]), digits(tgt); want == 0 && a > 0 && strings.HasPrefix(da, db) && strings.Trim(da[len(db):], "0") == "" {
			return Complete, false
		}
		return Incomplete, true
	}
	if b > 0 && a >= b {
		return Complete, false
	}
	return Incomplete, false
}

func digits(s string) string { return strings.NewReplacer(",", "", ".", "", " ", "").Replace(s) }

func ParseMenu(lines []string) []MenuQuest {
	var out []MenuQuest
	var cur *MenuQuest
	buf := ""
	noProgress := -1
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
			continue
		}
		if reLetters.MatchString(buf) && startsWithVerb(line) {
			text := strings.TrimSpace(strings.TrimRight(buf, "."))
			k, where := Classify(text)
			cur.Goals = append(cur.Goals, Goal{Text: text + ".", Kind: k, Where: where, State: Incomplete})
			noProgress = len(cur.Goals) - 1
			buf = ""
		}
		buf = strings.TrimSpace(buf + " " + line)
		for {
			loc := reProgress.FindStringSubmatchIndex(buf)
			if loc == nil {
				break
			}
			m := reProgress.FindStringSubmatch(buf)
			text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(buf[:loc[0]]), "."))
			after := strings.TrimSpace(buf[loc[1]:])
			if text != "" {
				k, where := Classify(text)
				st, cut := readProgress(m, after, text)
				cur.Goals = append(cur.Goals, Goal{Text: text + ".", Kind: k, Where: where, State: st, Cut: cut})
				noProgress = -1
			} else if len(cur.Goals) > 0 && (cur.Goals[len(cur.Goals)-1].State == Unknown || noProgress == len(cur.Goals)-1) {
				g := &cur.Goals[len(cur.Goals)-1]
				g.State, g.Cut = readProgress(m, after, g.Text)
				noProgress = -1
			}
			buf = strings.TrimSpace(buf[loc[1]:])
			if !reLetters.MatchString(buf) {
				buf = ""
			}
		}
		if len(buf) > 160 {
			flush()
		}
	}
	return out
}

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
