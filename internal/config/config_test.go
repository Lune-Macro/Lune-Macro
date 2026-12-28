package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCorruptConfigIsKept(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	os.MkdirAll(filepath.Join(dir, "Lune"), 0o755)
	os.WriteFile(filepath.Join(dir, "Lune", "config.json"), []byte(`{"gather": {"slots": [`), 0o644)
	c, warn := Load()
	if warn == "" || c.Settings.UIScale != 100 || c.Hotkeys.Start != "F1" {
		t.Fatalf("want defaults + warning, got %q %+v", warn, c.Settings)
	}
	m, _ := filepath.Glob(filepath.Join(dir, "Lune", "config.corrupt-*.json"))
	if len(m) != 1 {
		t.Fatal("damaged file must be kept")
	}
}

func TestSanitize(t *testing.T) {
	c := Defaults()
	c.Hotkeys.Start, c.Hotkeys.Pause, c.Hotkeys.Stop = "f5", "F5", "X"
	c.Settings.UIScale, c.Settings.LogLimit = 500, 3
	c.Gather.Slots = c.Gather.Slots[:1]
	c = Sanitize(c)
	if c.Hotkeys.Start != "F5" || c.Hotkeys.Pause != "F2" || c.Hotkeys.Stop != "F3" {
		t.Fatalf("hotkeys %+v", c.Hotkeys)
	}
	if c.Settings.UIScale != 175 || c.Settings.LogLimit != 100 || len(c.Gather.Slots) != 3 {
		t.Fatalf("ranges %+v", c.Settings)
	}
	if !ValidHotkey("F12") || ValidHotkey("F13") || ValidHotkey("F") {
		t.Fatal("ValidHotkey")
	}
}

func TestSaveRoundTrip(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	c := Defaults()
	c.Theme = map[string]any{"name": "Midnight"}
	c.Hotkeys.Start = "F6"
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	got, warn := Load()
	if warn != "" || got.Hotkeys.Start != "F6" || !strings.Contains(got.Theme["name"].(string), "Midnight") {
		t.Fatalf("%q %+v", warn, got.Hotkeys)
	}
}

func TestMoveSpeedDecimals(t *testing.T) {
	c := Defaults()
	c.Settings.MoveSpeed = 33.35
	c = Sanitize(c)
	b, _ := json.Marshal(c)
	var back Config
	if err := json.Unmarshal(b, &back); err != nil || back.Settings.MoveSpeed != 33.35 {
		t.Fatalf("move speed %v (err %v)", back.Settings.MoveSpeed, err)
	}
}
