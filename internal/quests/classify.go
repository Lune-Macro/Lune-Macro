package quests

// Reading a goal from its text. Ported from the Spirit Bear goal reader in Jaxman's Natro fork
// (nm_SpiritClassifyGoal), which works on Windows OCR output, so it tolerates misread letters.

import (
	"regexp"
	"strings"
)

// Kind is what a goal asks for.
type Kind string

const (
	Collect Kind = "collect" // pollen or goo from a field or colour (Where says which)
	Kill    Kind = "kill"    // mobs (Where: Ladybugs, RhinoBeetles, Spider, Mantis, Scorpions, Werewolf, All)
	Item    Kind = "item"    // use an item (Where: item key)
	Clock   Kind = "clock"   // use the Wealth Clock
	Get     Kind = "get"     // Ant pass / field boost
	Feed    Kind = "feed"    // feed treats
	Manual  Kind = "manual"  // tokens, badges, bosses... anything Lune leaves to you
)

// Colours a Collect goal can name instead of a field.
const (
	Red   = "Red"
	Blue  = "Blue"
	White = "White"
	Any   = "Any"
	Goo   = "Goo" // "Collect N Goo" with no field named
)

var fieldNames = [][2]string{{"dandelion", "Dandelion"}, {"sunflower", "Sunflower"}, {"mushroom", "Mushroom"}, {"blue flower", "Blue Flower"},
	{"clover", "Clover"}, {"strawberry", "Strawberry"}, {"spider", "Spider"}, {"bamboo", "Bamboo"}, {"pineapple", "Pineapple"},
	{"stump", "Stump"}, {"cactus", "Cactus"}, {"pumpkin", "Pumpkin"}, {"pine tree", "Pine Tree"}, {"rose", "Rose"},
	{"mountain top", "Mountain Top"}, {"pepper", "Pepper"}, {"coconut", "Coconut"}}

var mobNames = [][2]string{{"ladybug", "Ladybugs"}, {"rhino", "RhinoBeetles"}, {"mantis", "Mantis"}, {"scorpion", "Scorpions"},
	{"werewol", "Werewolf"}, {"spider", "Spider"}}

// only cheap consumables: crafting materials (glitter, glue, extracts, oils, enzymes...) are never used for quests
var itemNames = [][2]string{{"field dice", "FieldDice"}, {"jelly bean", "JellyBeans"}, {"night bell", "NightBell"}, {"snowflake", "Snowflake"},
	{"micro converter", "MicroConverter"}, {"honeysuckle", "Honeysuckle"}, {"whirligig", "Whirligig"}, {"gumdrop", "Gumdrops"},
	{"coconut", "Coconut"}, {"box o frogs", "BoxOFrogs"}, {"stinger", "Stinger"}}

// Lev is the edit distance between two strings.
func Lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			sub := 1
			if ra[i-1] == rb[j-1] {
				sub = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+sub)
		}
		prev = cur
	}
	return prev[len(rb)]
}

var (
	reDigits   = regexp.MustCompile(`[0-9]`)
	reNonAlpha = regexp.MustCompile(`[^a-z ]`)
	reSpaces   = regexp.MustCompile(` +`)
	reClock    = regexp.MustCompile(`wealth|\bclock\b`)
	reKill     = regexp.MustCompile(`\b(defeat|defeal|kill|slay|destroy|beat)\b`)
	reBoss     = regexp.MustCompile(`crab|snail|king beetle|tunnel bear|commando|chick|vicious|mondo`)
	reUse      = regexp.MustCompile(`\b(use|uses)\b (.*)$`)
	reFiller   = regexp.MustCompile(`\b(the|times|time|a|an|of|your)\b`)
	reManual   = regexp.MustCompile(`token|donate|feed|seed|sparkle|catch|match`)
	rePollen   = regexp.MustCompile(`\bpol|ollen|olen|lien|llen|\bg[o0]{2}\b|from (red|blue|white) flower|\bcollect\b.* from `)
	reGoo      = regexp.MustCompile(`\bg[o0]{2}\b`)
	reFromAny  = regexp.MustCompile(`\b(from|rom|fron) `)
	reFrom     = regexp.MustCompile(`\b(from|rom|fron|frorn|frcm) (the |he |tne )?(.*)$`)
	reColours  = regexp.MustCompile(`^(red|blue|white) flowers`)
	reRedWord  = regexp.MustCompile(`\bred\b`)
	reAnyPoll  = regexp.MustCompile(`\bpollen\b$|\bpollen (from )?(any|all)\b|any field`)
)

func clean(text string) string {
	t := strings.ToLower(text)
	t = reDigits.ReplaceAllString(t, " ")
	t = reNonAlpha.ReplaceAllString(t, " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(t, " "))
}

// Classify reads one goal's OCR text. Where is a field name, a colour (Red, Blue, White, Goo, Any),
// a mob, or an item key, depending on the kind.
func Classify(text string) (Kind, string) {
	t := clean(text)
	if t == "" {
		return Manual, ""
	}
	if reClock.MatchString(t) {
		return Clock, "Clock"
	}
	if reKill.MatchString(t) {
		if reBoss.MatchString(t) {
			return Manual, "" // bosses are never forced
		}
		for _, m := range mobNames {
			if strings.Contains(t, m[0]) {
				return Kill, m[1]
			}
		}
		return Manual, ""
	}
	if m := reUse.FindStringSubmatch(t); m != nil {
		phrase := strings.TrimSpace(reSpaces.ReplaceAllString(reFiller.ReplaceAllString(m[2], " "), " "))
		bestD, bestK, bestN := 99, "", ""
		for _, it := range itemNames {
			p := phrase
			if len(p) > len(it[0]) {
				p = p[:len(it[0])]
			}
			if d := Lev(p, it[0]); d < bestD {
				bestD, bestK, bestN = d, it[1], it[0]
			}
		}
		if bestK != "" && bestD <= max(1, len(bestN)/4) {
			return Item, bestK
		}
		return Manual, ""
	}
	if reManual.MatchString(t) || !rePollen.MatchString(t) {
		return Manual, ""
	}
	if reGoo.MatchString(t) && !reFromAny.MatchString(t) {
		return Collect, Goo
	}
	src := t
	if m := reFrom.FindStringSubmatch(t); m != nil {
		rest := strings.TrimSpace(m[3])
		src = rest
		if !reColours.MatchString(rest) {
			words := strings.Fields(rest)
			bestD, bestF, bestN := 99, "", ""
			for k := 1; k <= min(4, len(words)); k++ {
				cand := strings.Join(words[:k], " ")
				for _, n := range fieldNames {
					if d := Lev(cand, n[0]); d < bestD {
						bestD, bestF, bestN = d, n[1], n[0]
					}
				}
			}
			if bestF != "" && bestD <= max(2, len(bestN)/3) {
				return Collect, bestF
			}
		}
	}
	switch {
	case strings.Contains(src, "hite"):
		return Collect, White
	case reRedWord.MatchString(src):
		return Collect, Red
	case strings.Contains(src, "lue"):
		return Collect, Blue
	case reAnyPoll.MatchString(t):
		return Collect, Any
	}
	return Manual, ""
}

// FieldFor picks the field for a colour goal, by how many bees the hive has (Natro's rules; Spirit
// Bear uses the fork's own picks). Any returns "" (Lune uses your first gather field).
func FieldFor(giver Giver, colour string, bees int) string {
	switch colour {
	case Red:
		switch {
		case bees >= 35:
			return "Pepper"
		case bees >= 15:
			return "Rose"
		case bees >= 5:
			return "Strawberry"
		}
		return "Mushroom"
	case Blue:
		switch {
		case bees >= 15:
			return "Pine Tree"
		case bees >= 5:
			return "Bamboo"
		}
		return "Blue Flower"
	case White:
		if giver == Spirit {
			switch {
			case bees >= 35:
				return "Coconut"
			case bees >= 5:
				return "Spider"
			}
			return "Sunflower"
		}
		switch {
		case bees >= 10:
			return "Pineapple"
		case bees >= 5:
			return "Spider"
		}
		return "Sunflower"
	case Goo:
		if bees >= 15 {
			return "Pine Tree"
		}
		return "Sunflower"
	case Any:
		return ""
	}
	return colour // already a field
}
