package quests

import (
	"strings"
	"testing"
)

var pinnedLines = []string{
	"Polar Bear's Beesmas Feast ×",
	"Collect 10,000,000 Pollen from the Pumpkin",
	"Patch. 1,314,208/10,000,000",
	"Collect 2 Hours of Satisfying Nectar. (0%)",
	"Pop 10 Puffshrooms in the Pumpkin Patch.",
	"0/10",
	"Pop 10 Puffshrooms in the Strawberry Field.",
	"0/10",
	"Pop 1 Rare Puffshroom. 0/1",
	"Collect 500 Sunflower Seeds. 51/500",
	"Collect 10 Gingerbread Bears. 0/10",
	"Brown Bear's Stockings ×",
	"Collect 1,000,000 Pollen from the Clover Field.",
	"935,313/1,000,000",
	"Collect 250 Tokens from Sprouts. 247/250",
	"Collect 25 Bitterberries. 19/25",
	"Collect 5 Micro-Converters. 1/5",
	"Panda Bear's Snowbear ×",
	"Defeat 5 Spiders. 3/5",
	"Defeat 5 Vicious Bees. 0/5",
	"Collect 100 Snowflake Tokens. 99/100",
	"Tickle The Wind ×",
	"Collect 1,000,000,000 Pollen from the",
	"Mountain Top Field. 11,964,702/1,000,000,000",
	"Collect 150,000,000 Pollen from the Dandelion",
	"Field. 4,677,568/150,000,000",
	"Collect 500 Tokens from Wild Windy Bee.",
	"180/500",
}

var menuLines = []string{
	"Quest Menu",
	"Always Pin",
	"Polar Bear's Beesmas Feast",
	"Collect 10,000,000 Pollen from the Pumpkin",
	"Patch. 1,314,208/10,000,000",
	"Collect 2 Hours of Satisfying Nectar.",
	"(0%)",
	"Brown Bear's Stockings",
	"Collect 1,000,000 Pollen from the Clover",
	"Field. 935,313/1,000,000",
	"Collect 500 Ability Tokens.",
	"Complete!",
	"Collect 250 Tokens from Sprouts.",
	"247/250",
	"Collect 5 Field Dice.",
	"Complete!",
}

func TestParsePinned(t *testing.T) {
	mq := ParseMenu(pinnedLines)
	if len(mq) != 4 {
		t.Fatalf("got %d quests: %+v", len(mq), mq)
	}
	want := []struct {
		g     Giver
		goals int
	}{{Polar, 7}, {Brown, 4}, {"", 3}, {Spirit, 3}}
	for i, w := range want {
		if mq[i].Giver != w.g || len(mq[i].Goals) != w.goals {
			t.Errorf("quest %d %q: giver %q, %d goals; want %q, %d", i, mq[i].Header, mq[i].Giver, len(mq[i].Goals), w.g, w.goals)
		}
	}
	qs := MenuToQuests(mq)
	sp := qs[Spirit]
	if sp.Name != "Tickle The Wind" || sp.Goals[0].Where != "Mountain Top" || sp.Goals[1].Where != "Dandelion" || sp.Goals[0].State != Incomplete {
		t.Errorf("spirit: %+v", sp)
	}
	if f, _ := sp.Field(50, "Sunflower"); f != "Mountain Top" {
		t.Errorf("spirit field %q", f)
	}
	if qs[Polar].Goals[0].Where != "Pumpkin" || qs[Brown].Goals[0].Where != "Clover" {
		t.Errorf("polar %+v brown %+v", qs[Polar].Goals[0], qs[Brown].Goals[0])
	}
	if _, ok := qs[""]; ok {
		t.Error("Panda Bear kept")
	}
}

func TestParseMenuComplete(t *testing.T) {
	qs := MenuToQuests(ParseMenu(menuLines))
	br := qs[Brown]
	if len(br.Goals) != 4 || br.Goals[1].State != Complete || br.Goals[3].State != Complete || br.Goals[0].State != Incomplete {
		t.Fatalf("brown: %+v", br)
	}
	if qs[Polar].Goals[1].State != Incomplete {
		t.Errorf("nectar 0%%: %+v", qs[Polar].Goals[1])
	}
	done := ParseMenu([]string{"Brown Bear's X", "Collect 5 Field Dice. 5/5"})
	if done[0].Goals[0].State != Complete {
		t.Error("5/5 should be complete")
	}
}

func TestParseHeaderBoxes(t *testing.T) {
	mq := ParseMenu([]string{"Brown Bear's Stockings v", "Collect 25 Bitterberries. 19/25", "Panda Bear's Snowbear 0",
		"Defeat 5 Spiders. 3/5", "Tickle The Wind O", "Collect 150,000,000 Pollen from the Dandelion", "Field. 4,677,568/150,000,000"})
	if len(mq) != 3 || mq[0].Giver != Brown || len(mq[0].Goals) != 1 || mq[1].Giver != "" || len(mq[1].Goals) != 1 || mq[2].Giver != Spirit || mq[2].Name != "Tickle The Wind" {
		t.Fatalf("%+v", mq)
	}
}

func TestParseMenuGoalsWithoutProgress(t *testing.T) {
	got := MenuToQuests(ParseMenu([]string{
		"Tickle The Wind",
		"Collect Pollen from the Mountain Top Field.",
		"Collect Pollen from the Dandelion Field.",
		"Collect 500 Tokens from Wild Windy Bee. 12/500",
	}))
	q, ok := got[Spirit]
	if !ok || len(q.Goals) != 3 {
		t.Fatalf("want 3 Spirit goals, got %+v", got)
	}
	if q.Goals[0].Kind != Collect || q.Goals[0].Where != "Mountain Top" || q.Goals[0].State != Incomplete {
		t.Errorf("goal 1: %+v", q.Goals[0])
	}
	if q.Goals[1].Kind != Collect || q.Goals[1].Where != "Dandelion" {
		t.Errorf("goal 2: %+v", q.Goals[1])
	}
	if q.Goals[2].Kind != Manual || q.Goals[2].State != Incomplete {
		t.Errorf("goal 3: %+v", q.Goals[2])
	}
	if q.OnlyManualLeft() {
		t.Error("the pollen goals are Lune's, so it isn't only manual goals left")
	}
}

func TestParseMenuOCRDigits(t *testing.T) {
	got := MenuToQuests(ParseMenu([]string{
		"Tickle The Wind",
		"Collect Pollen from the Mountain Top Field. 71.528.552/l.OOO.OOO",
		"Collect Pollen from the Dandelion Field. l.OOO.OOO/l.OOO.OOO",
	}))
	q := got[Spirit]
	if len(q.Goals) != 2 || q.Goals[0].State != Incomplete || !q.Goals[0].Cut || q.Goals[1].State != Complete {
		t.Fatalf("%+v", q.Goals)
	}
	if strings.Contains(q.Goals[0].Text, "71") {
		t.Errorf("progress left in the goal text: %q", q.Goals[0].Text)
	}
	if (Quest{Giver: Spirit, Found: true}).OnlyManualLeft() {
		t.Error("a quest with no goals read isn't 'only manual left'")
	}
}

func TestParseMenuRealTickleTheWind(t *testing.T) {
	got := MenuToQuests(ParseMenu([]string{
		"Tickle The Wind",
		"oilect Pollen from the",
		"Mo tain Top Field. 95.495.705/1.000.000.0...",
		"Collect 150,000,000 Pollen from the Dandelion",
		"Field. 5.435.348/150.OOO.OOO •",
		"Collect 500 Tokens from Wild Wibdy Bee.",
		"370/500",
	}))
	q, ok := got[Spirit]
	if !ok || len(q.Goals) != 3 {
		t.Fatalf("want 3 goals, got %+v", got)
	}
	if g := q.Goals[0]; g.Kind != Collect || g.Where != "Mountain Top" || g.State != Incomplete || !g.Cut {
		t.Errorf("Mountain Top goal: %+v", g)
	}
	if g := q.Goals[1]; g.Where != "Dandelion" || g.State != Incomplete || g.Cut {
		t.Errorf("Dandelion goal: %+v", g)
	}
	if g := q.Goals[2]; g.Kind != Manual || g.State != Incomplete {
		t.Errorf("tokens goal: %+v", g)
	}
	if f, _ := q.Field(50, "Sunflower"); f != "Mountain Top" {
		t.Errorf("field: %q, want Mountain Top first", f)
	}
}

func TestParseMenuCutTarget(t *testing.T) {
	for _, first := range []string{"Collect 1,000,000,000 Pollen from the", "Collect 1,OOO,OOO,OOO Pollen from the", "oilect Pollen from the"} {
		for _, tgt := range []string{"1,000,000.0..", "1,000,000,0", "1,000,000 0", "1,000,0000", "1,000,000", "1,000,000.C..",
			"1,000,000.(", "1,000,000,00", "1.OOO.OOO", "1,000,000 0 .", "1,000,000...", "1,000,000,000"} {
			for prog, want := range map[string]State{"867,175,136": Incomplete, "95.495.705": Incomplete, "1,000,000,000": Complete} {
				q := MenuToQuests(ParseMenu([]string{"Tickle The Wind", first, "Mountain Top Field. " + prog + "/" + tgt,
					"Collect 150,000,000 Pollen from the Dandelion", "Field. 34,918,950/150,000,000"}))[Spirit]
				if len(q.Goals) != 2 || q.Goals[0].State != want {
					t.Errorf("%q %s/%s: want %s, got %+v", first, prog, tgt, want, q.Goals)
					continue
				}
				field := map[State]string{Incomplete: "Mountain Top", Complete: "Dandelion"}[want]
				if f, _ := q.Field(50, "Sunflower"); f != field {
					t.Errorf("%q %s/%s: field %q, want %q", first, prog, tgt, f, field)
				}
			}
		}
	}
}
