package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// The last honey record is kept in %APPDATA%\Lune\honey.json, so the dashboard shows it again
// after Lune is closed and reopened. It's written whole to a temporary file and renamed into
// place, so a crash mid-write leaves the previous file intact.

type savedHoney struct {
	HoneyInfo
	Saved int64 `json:"saved"` // unix ms
}

// SaveHoney writes the record. A record with no good reading (total 0) never replaces a saved one.
func SaveHoney(path string, i HoneyInfo, nowMs int64) error {
	if i.Total <= 0 {
		return nil
	}
	i.State, i.PerSec = "stopped", 0 // on reopening nothing is live yet
	b, err := json.MarshalIndent(savedHoney{i, nowMs}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadHoney reads the record (ok=false if there's none or it's unusable).
func LoadHoney(path string) (HoneyInfo, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return HoneyInfo{}, false
	}
	var s savedHoney
	if json.Unmarshal(b, &s) != nil || s.Total <= 0 {
		return HoneyInfo{}, false
	}
	s.State, s.PerSec = "stopped", 0
	return s.HoneyInfo, true
}
