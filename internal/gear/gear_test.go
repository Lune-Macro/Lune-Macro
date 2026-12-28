package gear

import "testing"

func TestCatalog(t *testing.T) {
	c := Load()
	if len(c.Items) < 100 {
		t.Fatalf("catalog too small: %d", len(c.Items))
	}
	cats := map[string]bool{}
	for _, k := range c.Categories {
		cats[k.ID] = true
	}
	for _, it := range c.Items {
		if !cats[it.Cat] || it.Name == "" || it.Slot == "" {
			t.Fatalf("bad item %+v", it)
		}
	}
	if len(BeequipNames()) != 41 {
		t.Fatalf("beequips %d", len(BeequipNames()))
	}
	if it, _ := c.Item("stick-bug-amulet"); len(it.Tiers) != 4 {
		t.Fatal("stick bug amulet has 4 tiers")
	}
}

func TestSlots(t *testing.T) {
	if !SlotAccepts("guard_right", "elite-blue-guard") || SlotAccepts("guard_left", "elite-blue-guard") {
		t.Fatal("blue guards go on the right shoulder")
	}
	if !SlotAccepts("guard_left", "crimson-guard") || !SlotAccepts("guard_left", "brave-guard") || !SlotAccepts("guard_right", "brave-guard") {
		t.Fatal("guard shoulders")
	}
	if SlotAccepts("tool", "honey-mask") || !SlotAccepts("tool", "petal-wand") || !SlotAccepts("amulet:star-amulet", "star-amulet") || SlotAccepts("amulet:star-amulet", "moon-amulet") {
		t.Fatal("slot kinds")
	}
}

func TestNormalizeAndStore(t *testing.T) {
	p := Normalize(Profile{
		Owned:    map[string]Owned{"petal-wand": {Count: 5}, "nope": {}, "star-amulet": {Tier: "Mega", Stats: []Stat{{"", ""}, {"Capacity", "+25%"}}}, "thimble": {}},
		Equipped: map[string]string{"tool": "petal-wand", "mask": "honey-mask", "bag": "petal-wand", "amulet:star-amulet": "star-amulet"},
	})
	if _, ok := p.Owned["nope"]; ok || p.Owned["petal-wand"].Count != 0 || p.Owned["thimble"].Count != 1 {
		t.Fatalf("owned %+v", p.Owned)
	}
	if a := p.Owned["star-amulet"]; a.Tier != "Bronze" || len(a.Stats) != 1 {
		t.Fatalf("amulet %+v", a)
	}
	if len(p.Equipped) != 2 || p.Equipped["tool"] != "petal-wand" {
		t.Fatalf("equipped %+v (unowned mask and wrong-slot bag must drop)", p.Equipped)
	}
	st := Store{Dir: t.TempDir()}
	a, err := st.Save(p)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Duplicate(a.ID)
	if b.ID == a.ID || b.Equipped["tool"] != "petal-wand" {
		t.Fatal("duplicate")
	}
	st.SetLast(b.ID)
	if st.Last() != b.ID {
		t.Fatal("last")
	}
	l, _ := st.List()
	if len(l) != 2 || l[0].Owned != 3 {
		t.Fatalf("list %+v", l)
	}
	if _, err := st.Load("../x"); err == nil {
		t.Fatal("bad id must fail")
	}
}
