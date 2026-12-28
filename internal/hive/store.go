package hive

import (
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

// Slot is one hive cell. An empty Bee means the slot is empty.
type Slot struct {
	Bee      string `json:"bee,omitempty"`   // catalog name, e.g. "Tabby"
	Level    int    `json:"level,omitempty"` // 1-25
	Gifted   bool   `json:"gifted,omitempty"`
	Mutation string `json:"mutation,omitempty"` // one of Mutations, or ""
	Beequip  string `json:"beequip,omitempty"`  // one of Beequips, or ""
}

// Hive is one saved hive configuration (partially filled hives are fine).
type Hive struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Updated time.Time `json:"updated"`
	Slots   []Slot    `json:"slots"` // index 0 = slot 1 (bottom-left); always 50 long
	Size    int       `json:"size"`  // unlocked slots, 1-50 (0 in old files = 50)
}

// Meta is a list entry for the hive picker.
type Meta struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Updated time.Time `json:"updated"`
	Bees    int       `json:"bees"`
	Gifted  int       `json:"gifted"`
}

// Normalize makes a hive safe to save: 50 slot entries, 1-50 unlocked, known bees only, sane values.
func Normalize(h Hive) Hive {
	if h.Size <= 0 || h.Size > Slots {
		h.Size = Slots
	}
	if len(h.Slots) > Slots {
		h.Slots = h.Slots[:Slots]
	}
	for len(h.Slots) < Slots {
		h.Slots = append(h.Slots, Slot{})
	}
	for i, s := range h.Slots {
		k, ok := Lookup(s.Bee)
		if !ok || i >= h.Size { // slots past the unlocked count stay empty
			h.Slots[i] = Slot{}
			continue
		}
		s.Bee = k.Name
		s.Level = min(max(s.Level, 1), 25)
		if !contains(Mutations, s.Mutation) {
			s.Mutation = ""
		}
		if !contains(Beequips, s.Beequip) {
			s.Beequip = ""
		}
		h.Slots[i] = s
	}
	h.Name = strings.TrimSpace(h.Name)
	if h.Name == "" {
		h.Name = "My hive"
	}
	if r := []rune(h.Name); len(r) > 40 {
		h.Name = string(r[:40])
	}
	return h
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Counts returns total bees, gifted bees, and bees per type.
func Counts(h Hive) (total, gifted int, byBee map[string]int) {
	byBee = map[string]int{}
	for _, s := range h.Slots {
		if s.Bee == "" {
			continue
		}
		total++
		byBee[s.Bee]++
		if s.Gifted {
			gifted++
		}
	}
	return
}

// Store keeps each hive as a JSON file in Dir.
type Store struct{ Dir string }

var idRe = regexp.MustCompile(`^h[0-9a-z]{6,40}$`)

func newID() string { return fmt.Sprintf("h%x", time.Now().UnixNano()) }

func (s Store) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("invalid hive id")
	}
	return filepath.Join(s.Dir, id+".json"), nil
}

// Save writes a hive (creating an ID for new ones) and returns the stored version.
func (s Store) Save(h Hive) (Hive, error) {
	if h.ID == "" {
		h.ID = newID()
	}
	h = Normalize(h)
	h.Updated = time.Now().UTC()
	p, err := s.path(h.ID)
	if err != nil {
		return h, err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return h, err
	}
	data, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return h, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return h, err
	}
	return h, os.Rename(tmp, p)
}

func (s Store) Load(id string) (Hive, error) {
	var h Hive
	p, err := s.path(id)
	if err != nil {
		return h, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return h, err
	}
	if err := json.Unmarshal(data, &h); err != nil {
		return h, err
	}
	h.ID = id
	return Normalize(h), nil
}

func (s Store) New(name string) (Hive, error) { return s.Save(Hive{Name: name}) }

func (s Store) Rename(id, name string) (Hive, error) {
	h, err := s.Load(id)
	if err != nil {
		return h, err
	}
	h.Name = name
	return s.Save(h)
}

func (s Store) Duplicate(id string) (Hive, error) {
	h, err := s.Load(id)
	if err != nil {
		return h, err
	}
	h.ID = ""
	h.Name = strings.TrimSpace(h.Name) + " (copy)"
	time.Sleep(time.Millisecond) // distinct IDs even when duplicated quickly
	return s.Save(h)
}

func (s Store) Delete(id string) error {
	p, err := s.path(id)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// List returns all saved hives, most recently edited first.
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
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		h, err := s.Load(strings.TrimSuffix(name, ".json"))
		if err != nil {
			continue
		}
		total, gifted, _ := Counts(h)
		out = append(out, Meta{ID: h.ID, Name: h.Name, Updated: h.Updated, Bees: total, Gifted: gifted})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// SetLast remembers which hive was open, so Lune reopens it next launch.
func (s Store) SetLast(id string) error {
	if _, err := s.path(id); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Dir, "last.txt"), []byte(id), 0o644)
}

// Last returns the last opened hive ID if that hive still exists.
func (s Store) Last() string {
	b, err := os.ReadFile(filepath.Join(s.Dir, "last.txt"))
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(b))
	p, err := s.path(id)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return id
}
