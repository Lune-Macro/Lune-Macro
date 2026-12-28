// Package gear is Lune's manual equipment database and loadout profiles.
// The item list lives in catalog.json so new items can be added without touching code.
// Nothing here reads or changes the game: every value is entered by the user.
package gear

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed catalog.json
var catalogJSON []byte

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SlotDef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cat  string `json:"cat"`
}

type Item struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Cat        string   `json:"cat"`
	Slot       string   `json:"slot"`               // equip slot kind: tool, mask, bag, guard, ... "bee" for beequips, "amulet:<id>"
	Stats      []string `json:"stats,omitempty"`    // known stats (from the wiki); empty = not filled in
	Tiers      []string `json:"tiers,omitempty"`    // amulets only
	Shoulder   string   `json:"shoulder,omitempty"` // guards: "left", "right" or "" (either)
	Group      string   `json:"group,omitempty"`    // beequips: Year-round / Beesmas
	Unverified bool     `json:"unverified,omitempty"`
	Note       string   `json:"note,omitempty"`
}

type Catalog struct {
	Categories []Category `json:"categories"`
	Slots      []SlotDef  `json:"slots"`
	Items      []Item     `json:"items"`
	byID       map[string]Item
}

var cat *Catalog

// Load parses the embedded catalog once.
func Load() *Catalog {
	if cat != nil {
		return cat
	}
	c := &Catalog{}
	if err := json.Unmarshal(catalogJSON, c); err != nil {
		panic("gear catalog.json is invalid: " + err.Error())
	}
	c.byID = map[string]Item{}
	for _, it := range c.Items {
		c.byID[it.ID] = it
	}
	cat = c
	return c
}

func (c *Catalog) Item(id string) (Item, bool) { it, ok := c.byID[id]; return it, ok }

// BeequipNames lists beequips in catalog order (used by the Hive Builder too).
func BeequipNames() []string {
	out := []string{}
	for _, it := range Load().Items {
		if it.Cat == "beequips" {
			out = append(out, it.Name)
		}
	}
	return out
}

// Stat is a user-entered stat line (amulets, or custom notes on any item).
type Stat struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Owned is the user's record for one item they own.
type Owned struct {
	Tier  string `json:"tier,omitempty"` // amulets
	Notes string `json:"notes,omitempty"`
	Stats []Stat `json:"stats,omitempty"` // custom / amulet stats
	Count int    `json:"count,omitempty"` // beequips can be owned more than once
}

// Profile is one saved loadout.
type Profile struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Updated  time.Time         `json:"updated"`
	Owned    map[string]Owned  `json:"owned"`    // item id -> record
	Equipped map[string]string `json:"equipped"` // slot id -> item id (amulets: "amulet:<id>" -> id)
	HiveID   string            `json:"hive_id,omitempty"`
}

// Normalize drops unknown items, keeps equipped items owned and in a matching slot.
func Normalize(p Profile) Profile {
	c := Load()
	if p.Owned == nil {
		p.Owned = map[string]Owned{}
	}
	if p.Equipped == nil {
		p.Equipped = map[string]string{}
	}
	for id, o := range p.Owned {
		it, ok := c.Item(id)
		if !ok {
			delete(p.Owned, id)
			continue
		}
		if len(it.Tiers) == 0 {
			o.Tier = ""
		} else if !has(it.Tiers, o.Tier) {
			o.Tier = it.Tiers[0]
		}
		if it.Cat == "beequips" {
			o.Count = min(max(o.Count, 1), 99)
		} else {
			o.Count = 0
		}
		if len(o.Notes) > 500 {
			o.Notes = o.Notes[:500]
		}
		clean := o.Stats[:0]
		for _, s := range o.Stats {
			s.Name, s.Value = strings.TrimSpace(s.Name), strings.TrimSpace(s.Value)
			if s.Name != "" || s.Value != "" {
				clean = append(clean, s)
			}
		}
		if len(clean) > 20 {
			clean = clean[:20]
		}
		o.Stats = clean
		p.Owned[id] = o
	}
	for slot, id := range p.Equipped {
		if !SlotAccepts(slot, id) {
			delete(p.Equipped, slot)
			continue
		}
		if _, ok := p.Owned[id]; !ok {
			delete(p.Equipped, slot)
		}
	}
	if p.Equipped["guard_left"] != "" && p.Equipped["guard_left"] == p.Equipped["guard_right"] {
		delete(p.Equipped, "guard_right")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = "My gear"
	}
	if r := []rune(p.Name); len(r) > 40 {
		p.Name = string(r[:40])
	}
	return p
}

// SlotAccepts reports whether item id can go in slot.
func SlotAccepts(slot, id string) bool {
	it, ok := Load().Item(id)
	if !ok {
		return false
	}
	switch {
	case strings.HasPrefix(slot, "amulet:"):
		return it.Slot == slot
	case slot == "guard_left":
		return it.Slot == "guard" && it.Shoulder != "right"
	case slot == "guard_right":
		return it.Slot == "guard" && it.Shoulder != "left"
	}
	for _, s := range Load().Slots {
		if s.ID == slot {
			return it.Slot == slot
		}
	}
	return false
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// ---------- storage (one JSON file per profile) ----------

type Store struct{ Dir string }

type Meta struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Updated  time.Time `json:"updated"`
	Owned    int       `json:"owned"`
	Equipped int       `json:"equipped"`
}

var idRe = regexp.MustCompile(`^g[0-9a-z]{6,40}$`)

func (s Store) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("invalid profile id")
	}
	return filepath.Join(s.Dir, id+".json"), nil
}

func (s Store) Save(p Profile) (Profile, error) {
	if p.ID == "" {
		p.ID = fmt.Sprintf("g%x", time.Now().UnixNano())
	}
	p = Normalize(p)
	p.Updated = time.Now().UTC()
	path, err := s.path(p.ID)
	if err != nil {
		return p, err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return p, err
	}
	data, err := json.MarshalIndent(p, "", " ")
	if err != nil {
		return p, err
	}
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return p, err
	}
	return p, os.Rename(path+".tmp", path)
}

func (s Store) Load(id string) (Profile, error) {
	var p Profile
	path, err := s.path(id)
	if err != nil {
		return p, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	p.ID = id
	return Normalize(p), nil
}

func (s Store) New(name string) (Profile, error) { return s.Save(Profile{Name: name}) }

func (s Store) Rename(id, name string) (Profile, error) {
	p, err := s.Load(id)
	if err != nil {
		return p, err
	}
	p.Name = name
	return s.Save(p)
}

func (s Store) Duplicate(id string) (Profile, error) {
	p, err := s.Load(id)
	if err != nil {
		return p, err
	}
	p.ID, p.Name = "", strings.TrimSpace(p.Name)+" (copy)"
	time.Sleep(time.Millisecond)
	return s.Save(p)
}

func (s Store) Delete(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (s Store) List() ([]Meta, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Meta{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Meta{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p, err := s.Load(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		out = append(out, Meta{p.ID, p.Name, p.Updated, len(p.Owned), len(p.Equipped)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

func (s Store) SetLast(id string) error {
	if _, err := s.path(id); err != nil {
		return err
	}
	os.MkdirAll(s.Dir, 0o755)
	return os.WriteFile(filepath.Join(s.Dir, "last.txt"), []byte(id), 0o644)
}

func (s Store) Last() string {
	b, err := os.ReadFile(filepath.Join(s.Dir, "last.txt"))
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(b))
	path, err := s.path(id)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return id
}
