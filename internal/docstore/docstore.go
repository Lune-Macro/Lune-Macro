// Package docstore keeps small named JSON documents (macro profiles, custom themes), one file each.
package docstore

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

type Doc struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Updated time.Time       `json:"updated"`
	Used    time.Time       `json:"used,omitempty"` // last time it was loaded (for "recent")
	Data    json.RawMessage `json:"data"`
}

type Meta struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Updated time.Time `json:"updated"`
	Used    time.Time `json:"used,omitempty"`
}

type Store struct {
	Dir    string
	Prefix string // id prefix, e.g. "p" or "t"
}

var idRe = regexp.MustCompile(`^[a-z][0-9a-z]{6,40}$`)

func (s Store) path(id string) (string, error) {
	if !idRe.MatchString(id) || !strings.HasPrefix(id, s.Prefix) {
		return "", errors.New("invalid id")
	}
	return filepath.Join(s.Dir, id+".json"), nil
}

func cleanName(n string) string {
	n = strings.TrimSpace(n)
	if r := []rune(n); len(r) > 40 {
		n = string(r[:40])
	}
	if n == "" {
		n = "Untitled"
	}
	return n
}

func (s Store) write(d Doc) (Doc, error) {
	p, err := s.path(d.ID)
	if err != nil {
		return d, err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return d, err
	}
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return d, err
	}
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return d, err
	}
	return d, os.Rename(p+".tmp", p)
}

// Save creates (empty id) or updates a document.
func (s Store) Save(id, name string, data json.RawMessage) (Doc, error) {
	if !json.Valid(data) {
		return Doc{}, errors.New("not valid JSON")
	}
	d := Doc{ID: id, Name: cleanName(name), Updated: time.Now().UTC(), Data: data}
	if id == "" {
		d.ID = fmt.Sprintf("%s%x", s.Prefix, time.Now().UnixNano())
	} else if old, err := s.Load(id); err == nil {
		d.Used = old.Used
	}
	return s.write(d)
}

func (s Store) Load(id string) (Doc, error) {
	var d Doc
	p, err := s.path(id)
	if err != nil {
		return d, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("this file is damaged: %w", err)
	}
	d.ID = id
	return d, nil
}

// Use loads a document and marks it as recently used.
func (s Store) Use(id string) (Doc, error) {
	d, err := s.Load(id)
	if err != nil {
		return d, err
	}
	d.Used = time.Now().UTC()
	return s.write(d)
}

func (s Store) Rename(id, name string) (Doc, error) {
	d, err := s.Load(id)
	if err != nil {
		return d, err
	}
	d.Name, d.Updated = cleanName(name), time.Now().UTC()
	return s.write(d)
}

func (s Store) Duplicate(id string) (Doc, error) {
	d, err := s.Load(id)
	if err != nil {
		return d, err
	}
	time.Sleep(time.Millisecond)
	return s.Save("", d.Name+" (copy)", d.Data)
}

func (s Store) Delete(id string) error {
	p, err := s.path(id)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// List returns documents, most recently used (or edited) first. Damaged files are skipped.
func (s Store) List() ([]Meta, error) {
	es, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Meta{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Meta{}
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		d, err := s.Load(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil {
			continue
		}
		out = append(out, Meta{d.ID, d.Name, d.Updated, d.Used})
	}
	last := func(m Meta) time.Time {
		if m.Used.After(m.Updated) {
			return m.Used
		}
		return m.Updated
	}
	sort.Slice(out, func(i, j int) bool { return last(out[i]).After(last(out[j])) })
	return out, nil
}
