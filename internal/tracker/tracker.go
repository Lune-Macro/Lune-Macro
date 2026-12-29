// Package tracker stores the Kill and Collect planners' data (manual entries) as JSON files.
package tracker

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Names that may be stored (one file each).
var Names = map[string]bool{"kill": true, "collect": true, "progress": true, "home": true, "notifications": true}

type Store struct{ Dir string }

func (s Store) path(name string) (string, error) {
	if !Names[name] {
		return "", errors.New("unknown data name")
	}
	return filepath.Join(s.Dir, name+".json"), nil
}

// Load returns the saved JSON ("{}" when nothing is saved yet).
// A damaged file is kept as <name>.corrupt-<time>.json and "{}" is returned with an error message.
func (s Store) Load(name string) (string, error) {
	p, err := s.path(name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "{}", nil
	}
	if err != nil {
		return "", err
	}
	if !json.Valid(b) {
		keep := filepath.Join(s.Dir, name+".corrupt-"+time.Now().Format("20060102-150405")+".json")
		_ = os.Rename(p, keep)
		return "{}", errors.New("your " + name + " data was damaged; it was kept as " + filepath.Base(keep) + " and Lune started fresh (restore a backup in Settings → Data)")
	}
	return string(b), nil
}

// Save writes JSON atomically. Max 5 MB.
func (s Store) Save(name, data string) error {
	p, err := s.path(name)
	if err != nil {
		return err
	}
	if len(data) > 5<<20 {
		return errors.New("too much data")
	}
	if !json.Valid([]byte(data)) {
		return errors.New("not valid JSON")
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", []byte(data), 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
