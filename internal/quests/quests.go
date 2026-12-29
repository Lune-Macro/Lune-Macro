// Package quests holds Lune's quest knowledge: who gives quests, what their goals mean, and which
// field to gather in next. Reading the quest log and walking to givers is in the engine.
//
// Ported from Natro Macro's quest code and the Spirit Bear quest mode in Jaxman's Natro fork.
package quests

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Giver is a quest giver.
type Giver string

const (
	Spirit Giver = "spirit"
	Polar  Giver = "polar"
	Black  Giver = "black"
	Brown  Giver = "brown"
	Riley  Giver = "riley"
	Bucko  Giver = "bucko"
	Honey  Giver = "honey"
)

// All lists every giver Lune knows.
var All = []Giver{Spirit, Polar, Black, Brown, Riley, Bucko, Honey}

// Name is how the giver appears in the quest log.
func (g Giver) Name() string {
	return map[Giver]string{Spirit: "Spirit Bear", Polar: "Polar Bear", Black: "Black Bear", Brown: "Brown Bear",
		Riley: "Riley Bee", Bucko: "Bucko Bee", Honey: "Honey Bee"}[g]
}

// Table is the giver's known quests (nil for givers whose goals are read from the text).
func (g Giver) Table() map[string][]Objective {
	switch g {
	case Polar:
		return PolarQuests
	case Black:
		return BlackQuests
	case Riley:
		return RileyQuests
	case Bucko:
		return BuckoQuests
	}
	return nil
}

// Spirit Bear quest names, lower case, as fragments OCR reliably keeps (from the fork).
var SpiritTitles = []string{"lieve in mag", "ways of the", "the winds", "wind and its", "beauty duty", "witness gran", "beetern",
	"breath of", "glory of", "tickle the", "rhubarb", "dreams of being", "sky over", "over the stump",
	"oblivion", "pollenpal", "dancing with", "stick bug", "bear without", "without despair",
	"spirit spree", "echoing", "spring out", "out of the mountain"}

// State of one goal.
type State string

const (
	Unknown    State = "unknown"
	Incomplete State = "incomplete"
	Complete   State = "complete"
)

// Goal is one bar of a quest.
type Goal struct {
	Text  string `json:"text"`
	Kind  Kind   `json:"kind"`
	Where string `json:"where"` // field, colour, mob or item
	State State  `json:"state"`
	Cut   bool   `json:"cut,omitempty"` // its progress was cut off on screen ("1,000,000,0..."), so not trusted
}

// Quest is what Lune read for one giver.
type Quest struct {
	Giver Giver     `json:"giver"`
	Name  string    `json:"name"`  // quest name, or "" if not known
	Found bool      `json:"found"` // false: no quest from this giver in the log
	Goals []Goal    `json:"goals"`
	Read  time.Time `json:"read"`
}

// Done: every goal shows complete.
func (q Quest) Done() bool {
	if !q.Found || len(q.Goals) == 0 {
		return false
	}
	for _, g := range q.Goals {
		if g.State != Complete {
			return false
		}
	}
	return true
}

// Cut says some goal's progress was cut off, so the full Quest Menu should be read.
func (q Quest) Cut() bool {
	for _, g := range q.Goals {
		if g.Cut {
			return true
		}
	}
	return false
}

// Lune can do collect goals; everything else is up to you for now.
func canDo(k Kind) bool { return k == Collect }

// OnlyManualLeft: nothing Lune can do is left, but the quest isn't done.
func (q Quest) OnlyManualLeft() bool {
	if !q.Found || q.Done() || len(q.Goals) == 0 { // no goals read: not sure of anything
		return false
	}
	for _, g := range q.Goals {
		if g.State == Incomplete && canDo(g.Kind) {
			return false
		}
	}
	return true
}

// Left lists goals that aren't complete.
func (q Quest) Left() []Goal {
	var out []Goal
	for _, g := range q.Goals {
		if g.State != Complete {
			out = append(out, g)
		}
	}
	return out
}

// Field is the field to gather in for this quest, or "" if no collect goal is left. Field goals
// come before colour goals (a colour goal can be finished anywhere of that colour). anyField is
// used for "any pollen" goals.
func (q Quest) Field(bees int, anyField string) (field string, goal Goal) {
	var colour *Goal
	for i, g := range q.Goals {
		if g.State != Incomplete || g.Kind != Collect {
			continue
		}
		switch g.Where {
		case Red, Blue, White, Goo, Any:
			if colour == nil {
				colour = &q.Goals[i]
			}
		default:
			return g.Where, g
		}
	}
	if colour == nil {
		return "", Goal{}
	}
	f := FieldFor(q.Giver, colour.Where, bees)
	if f == "" {
		f = anyField
	}
	return f, *colour
}

// Summary is a short line for the log.
func (q Quest) Summary() string {
	if !q.Found {
		return q.Giver.Name() + ": no quest"
	}
	done := 0
	for _, g := range q.Goals {
		if g.State == Complete {
			done++
		}
	}
	name := q.Name
	if name == "" {
		name = "quest"
	}
	return fmt.Sprintf("%s: %s, %d/%d goals done", q.Giver.Name(), name, done, len(q.Goals))
}

// GoalsFromTable turns a known quest's objectives into goals in bar order (states unknown).
func GoalsFromTable(objs []Objective) []Goal {
	sorted := append([]Objective(nil), objs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Bar < sorted[j].Bar })
	out := make([]Goal, len(sorted))
	for i, o := range sorted {
		k := Manual
		switch strings.ToLower(o.Action) {
		case "collect":
			k = Collect
		case "kill":
			k = Kill
		case "get":
			k = Get
		case "feed":
			k = Feed
		}
		out[i] = Goal{Text: o.Action + " " + o.Where, Kind: k, Where: o.Where, State: Unknown}
	}
	return out
}

// MatchName finds a known quest name in OCR text (closest within a few letters), or "".
func MatchName(g Giver, text string) string {
	t := clean(text)
	best, bestD := "", 99
	for name := range g.Table() {
		n := clean(name)
		if strings.Contains(t, n) {
			return name
		}
		// compare against same-length windows of the text
		words := strings.Fields(t)
		nw := len(strings.Fields(n))
		for i := 0; i+nw <= len(words); i++ {
			if d := Lev(strings.Join(words[i:i+nw], " "), n); d < bestD {
				best, bestD = name, d
			}
		}
	}
	if best != "" && bestD <= max(1, len(best)/6) {
		return best
	}
	return ""
}

// IsSpiritTitle reports whether an OCR line looks like a Spirit Bear quest title.
func IsSpiritTitle(line string) bool {
	t := " " + strings.ToLower(line) + " "
	t = strings.NewReplacer("0", "o", "1", "l", "|", "l").Replace(t)
	t = reNonAlpha.ReplaceAllString(t, "")
	t = reSpaces.ReplaceAllString(t, " ")
	for i := 0; i < 2; i++ {
		for _, w := range []string{" ot ", " oi ", " ol ", " o "} {
			t = strings.ReplaceAll(t, w, " of ")
		}
	}
	if strings.Contains(t, "spirit") && strings.Contains(t, "bear") {
		return true
	}
	for _, n := range SpiritTitles {
		if strings.Contains(t, n) {
			return true
		}
	}
	return false
}

// Order is the order quests get to pick the gather field (Natro's: Spirit, Polar, Black, Bucko,
// Riley, Brown). polarFirst swaps the first two.
func Order(polarFirst bool) []Giver {
	if polarFirst {
		return []Giver{Polar, Spirit, Black, Bucko, Riley, Brown}
	}
	return []Giver{Spirit, Polar, Black, Bucko, Riley, Brown}
}

// Pick chooses the field to gather for quests: the first quest in order with a collect goal left.
func Pick(qs map[Giver]Quest, order []Giver, bees int, anyField string) (Giver, string, Goal) {
	for _, g := range order {
		q, ok := qs[g]
		if !ok || !q.Found {
			continue
		}
		if f, goal := q.Field(bees, anyField); f != "" {
			return g, f, goal
		}
	}
	return "", "", Goal{}
}

// NeedsVisit: the giver should be visited to hand in or pick up a quest. lastVisit is when Lune last
// talked to them; a giver that had nothing new is left alone for an hour (Black Bear always waits an
// hour between quests, Spirit Bear is visited hourly while only manual goals are left).
func NeedsVisit(q Quest, lastVisit time.Time, now time.Time) bool {
	wait := time.Hour
	if q.Giver != Black && (q.Done() || !q.Found) {
		wait = 10 * time.Minute
	}
	if !lastVisit.IsZero() && now.Sub(lastVisit) < wait {
		return false
	}
	if q.Done() || !q.Found {
		return true
	}
	return q.Giver == Spirit && q.OnlyManualLeft()
}
