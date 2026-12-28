package hive

import (
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	h := Normalize(Hive{Name: "   ", Slots: []Slot{
		{Bee: "tabby bee", Level: 99, Mutation: "Attack", Beequip: "Thimble"},
		{Bee: "Not A Bee", Level: 5},
		{Bee: "Rad", Level: 0, Mutation: "bogus", Beequip: "bogus"},
	}})
	if len(h.Slots) != Slots {
		t.Fatalf("want %d slots, got %d", Slots, len(h.Slots))
	}
	if h.Name != "My hive" {
		t.Fatalf("default name: %q", h.Name)
	}
	if s := h.Slots[0]; s.Bee != "Tabby" || s.Level != 25 || s.Mutation != "Attack" || s.Beequip != "Thimble" {
		t.Fatalf("slot 1: %+v", s)
	}
	if h.Slots[1].Bee != "" {
		t.Fatalf("unknown bee should clear the slot: %+v", h.Slots[1])
	}
	if s := h.Slots[2]; s.Level != 1 || s.Mutation != "" || s.Beequip != "" {
		t.Fatalf("slot 3: %+v", s)
	}
}

func TestCounts(t *testing.T) {
	h := Normalize(Hive{Slots: []Slot{{Bee: "Tabby", Gifted: true}, {Bee: "Tabby"}, {Bee: "Precise", Gifted: true}, {}}})
	total, gifted, by := Counts(h)
	if total != 3 || gifted != 2 || by["Tabby"] != 2 || by["Precise"] != 1 {
		t.Fatalf("counts: %d %d %v", total, gifted, by)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	list, err := st.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("empty list: %v %v", list, err)
	}
	a, err := st.New("Main")
	if err != nil {
		t.Fatal(err)
	}
	a.Slots[0] = Slot{Bee: "Tabby", Level: 20, Gifted: true}
	if a, err = st.Save(a); err != nil {
		t.Fatal(err)
	}
	got, err := st.Load(a.ID)
	if err != nil || got.Slots[0].Bee != "Tabby" || !got.Slots[0].Gifted || got.Name != "Main" {
		t.Fatalf("load: %+v %v", got.Slots[0], err)
	}
	time.Sleep(2 * time.Millisecond)
	b, err := st.Duplicate(a.ID)
	if err != nil || b.ID == a.ID || b.Name != "Main (copy)" || b.Slots[0].Bee != "Tabby" {
		t.Fatalf("duplicate: %+v %v", b, err)
	}
	if b, err = st.Rename(b.ID, "Alt"); err != nil || b.Name != "Alt" {
		t.Fatalf("rename: %v %v", b.Name, err)
	}
	list, _ = st.List()
	if len(list) != 2 || list[0].ID != b.ID || list[1].Bees != 1 || list[1].Gifted != 1 {
		t.Fatalf("list order/counts: %+v", list)
	}
	if err := st.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = st.List()
	if len(list) != 1 {
		t.Fatalf("after delete: %+v", list)
	}
	if _, err := st.Load("../../etc/passwd"); err == nil {
		t.Fatal("path traversal id must be rejected")
	}
}

func TestLast(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	if st.Last() != "" {
		t.Fatal("no last yet")
	}
	h, _ := st.New("A")
	if err := st.SetLast(h.ID); err != nil || st.Last() != h.ID {
		t.Fatalf("last: %v %q", err, st.Last())
	}
	st.Delete(h.ID)
	if st.Last() != "" {
		t.Fatal("deleted hive must not be returned as last")
	}
}

func TestCatalogComplete(t *testing.T) {
	if len(Catalog) != 46 {
		t.Fatalf("catalog has %d bees, want 46", len(Catalog))
	}
	seen := map[string]bool{}
	for _, k := range Catalog {
		if seen[k.Name] {
			t.Fatalf("duplicate %s", k.Name)
		}
		seen[k.Name] = true
	}
}

func TestHiveSize(t *testing.T) {
	h := Normalize(Hive{Name: "x"})
	if h.Size != 50 || len(h.Slots) != 50 {
		t.Fatalf("old hives default to 50 slots: size %d len %d", h.Size, len(h.Slots))
	}
	h.Slots[0] = Slot{Bee: "Basic", Level: 5}
	h.Slots[30] = Slot{Bee: "Basic", Level: 5}
	h.Size = 20
	h = Normalize(h)
	if h.Size != 20 || h.Slots[0].Bee != "Basic" || h.Slots[30].Bee != "" || len(h.Slots) != 50 {
		t.Fatalf("size 20: %+v", h.Slots[30])
	}
	h.Size = 99
	if Normalize(h).Size != 50 {
		t.Fatal("size is capped at 50")
	}
}
