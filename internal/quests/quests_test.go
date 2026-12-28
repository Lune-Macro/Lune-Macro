package quests

import (
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		text  string
		kind  Kind
		where string
	}{
		{"Collect 1,500,000 Pollen from the Pumpkin Patch.", Collect, "Pumpkin"},
		{"Collect 2.5M pollen from the Pine Tree Forest", Collect, "Pine Tree"},
		{"Collect 50,000 Pollen frorn the Mountain Top Field", Collect, "Mountain Top"},
		{"Collect 300,000 ooop lien from White Flowers", Collect, "White"},
		{"Collect 800,000 Pollen from Blue Flowers", Collect, "Blue"},
		{"Collect 400,000 Pollen from Red Flowers", Collect, "Red"},
		{"Collect 25,000 Goo", Collect, "Goo"},
		{"Collect 25,000 Goo from the Sunflower Field", Collect, "Sunflower"},
		{"Collect 10,000 Pollen", Collect, "Any"},
		{"Defeat 3 Rhino Beetles", Kill, "RhinoBeetles"},
		{"Defeat 1 Werewolf", Kill, "Werewolf"},
		{"Defeat King Beetle", Manual, ""},
		{"Use the Wealth Clock", Clock, "Clock"},
		{"Use 5 Field Dice", Item, "FieldDice"},
		{"Use 3 Glitter", Manual, ""},
		{"Collect 50 Honey Tokens", Manual, ""},
		{"Donate to the Wind Shrine", Manual, ""},
		{"", Manual, ""},
	}
	for _, c := range cases {
		k, w := Classify(c.text)
		if k != c.kind || w != c.where {
			t.Errorf("%q: got %s %q, want %s %q", c.text, k, w, c.kind, c.where)
		}
	}
}

func TestTablesAndFields(t *testing.T) {
	for _, g := range []Giver{Polar, Black, Riley, Bucko} {
		if len(g.Table()) < 15 {
			t.Fatalf("%s: only %d quests", g, len(g.Table()))
		}
	}
	goals := GoalsFromTable(PolarQuests["Aromatic Pie"])
	if len(goals) != 4 || goals[0].Where != "Rose" || goals[2].Kind != Kill {
		t.Fatalf("aromatic pie: %+v", goals)
	}
	if FieldFor(Black, White, 12) != "Pineapple" || FieldFor(Spirit, White, 40) != "Coconut" || FieldFor(Riley, Red, 40) != "Pepper" || FieldFor(Bucko, Blue, 3) != "Blue Flower" {
		t.Fatal("colour fields")
	}
	if MatchName(Polar, "Aromatlc Pie") != "Aromatic Pie" || MatchName(Black, "Stroll in the Strawberrles") != "Stroll In The Strawberries" || MatchName(Polar, "Polar Bear") != "" {
		t.Fatal("quest names")
	}
	if !IsSpiritTitle("Ways Ot The Wind") || !IsSpiritTitle("Spirit Bear") || IsSpiritTitle("Aromatic Pie") {
		t.Fatal("spirit titles")
	}
}

func TestPickAndVisit(t *testing.T) {
	spirit := Quest{Giver: Spirit, Found: true, Goals: []Goal{
		{Kind: Kill, Where: "Ladybugs", State: Incomplete},
		{Kind: Collect, Where: White, State: Incomplete},
		{Kind: Collect, Where: "Rose", State: Incomplete},
	}}
	polar := Quest{Giver: Polar, Found: true, Goals: GoalsFromTable(PolarQuests["Prickly Pears"])}
	polar.Goals[0].State = Incomplete
	qs := map[Giver]Quest{Spirit: spirit, Polar: polar}
	if g, f, _ := Pick(qs, Order(false), 50, "Sunflower"); g != Spirit || f != "Rose" { // field goals before colours
		t.Fatalf("spirit first: %s %s", g, f)
	}
	if g, f, _ := Pick(qs, Order(true), 50, "Sunflower"); g != Polar || f != "Cactus" {
		t.Fatalf("polar first: %s %s", g, f)
	}
	spirit.Goals[2].State = Complete
	if f, _ := spirit.Field(40, ""); f != "Coconut" {
		t.Fatalf("colour goal: %s", f)
	}
	spirit.Goals[1].State = Complete
	if !spirit.OnlyManualLeft() || spirit.Done() {
		t.Fatal("only the kill is left")
	}
	now := time.Now()
	if !NeedsVisit(spirit, time.Time{}, now) || NeedsVisit(spirit, now.Add(-30*time.Minute), now) {
		t.Fatal("spirit hourly visit while only manual goals are left")
	}
	black := Quest{Giver: Black, Found: true, Goals: []Goal{{Kind: Collect, Where: Red, State: Complete}}}
	if !NeedsVisit(black, time.Time{}, now) || NeedsVisit(black, now.Add(-30*time.Minute), now) {
		t.Fatal("black waits an hour")
	}
	if !NeedsVisit(Quest{Giver: Polar}, now.Add(-11*time.Minute), now) {
		t.Fatal("no polar quest: go get one")
	}
}
