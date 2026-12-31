package config

import (
	"encoding/json"
	"fmt"
	"lune/internal/natro"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

var Fields = []string{"Sunflower", "Dandelion", "Mushroom", "Blue Flower", "Clover", "Strawberry", "Spider",
	"Bamboo", "Pineapple", "Stump", "Cactus", "Pumpkin", "Pine Tree", "Rose", "Mountain Top", "Pepper", "Coconut"}

type Slot struct {
	Field    string `json:"field"`
	Mode     string `json:"mode"`
	Pattern  string `json:"pattern"`
	Size     string `json:"size"`
	Minutes  int    `json:"minutes"`
	Backpack int    `json:"backpack"`

	Reps          int    `json:"reps"`
	Camera        string `json:"camera"`
	Turns         int    `json:"turns"`
	Sprinkler     string `json:"sprinkler"`
	SprinklerDist int    `json:"sprinkler_dist"`
	InvertFB      string `json:"invert_fb"`
	InvertLR      string `json:"invert_lr"`
	Return        string `json:"return"`
	ShiftLock     string `json:"shift_lock"`
	DigiStops     bool   `json:"digi_stops"`
	FieldDrift    bool   `json:"field_drift"`
}

var PatternExists = func(name string) bool {
	return slices.ContainsFunc(natro.Patterns(), func(p string) bool { return strings.EqualFold(p, name) })
}

var SprinklerSpots = []string{"default", "center", "upper", "lower", "left", "right", "upper left", "upper right", "lower left", "lower right"}

var PatternSizes = map[string]float64{"XS": 0.25, "S": 0.5, "M": 1, "L": 1.5, "XL": 2}

func (c Config) WebhookTarget() (url, name, avatar string) {
	return c.Webhook.URL, c.Webhook.Name, c.Webhook.Avatar
}

var SprinklerTypes = []string{"none", "basic", "silver", "golden", "diamond", "supreme"}

type Config struct {
	Version int `json:"version"`
	Gather  struct {
		Slots         []Slot `json:"slots"`
		Return        string `json:"return"`
		Sprinkler     string `json:"sprinkler"`
		SprinklerType string `json:"sprinkler_type"`
		Travel        string `json:"travel"`
		HiveBees      int    `json:"hive_bees"`
	} `json:"gather"`
	Quests struct {
		Spirit bool   `json:"spirit"`
		Polar  bool   `json:"polar"`
		Black  bool   `json:"black"`
		Brown  bool   `json:"brown"`
		Riley  bool   `json:"riley"`
		Bucko  bool   `json:"bucko"`
		Honey  bool   `json:"honey"`
		Order  string `json:"order"`
	} `json:"quests"`
	Collect struct {
		Clock        bool   `json:"clock"`
		WealthShrine bool   `json:"wealth_shrine"`
		Dispensers   bool   `json:"dispensers"`
		AntPass      bool   `json:"ant_pass"`
		Boosters     bool   `json:"boosters"`
		ShrineItem   string `json:"shrine_item"`
		ShrineAmount int    `json:"shrine_amount"`
	} `json:"collect"`
	Kill struct {
		Ladybugs  bool `json:"ladybugs"`
		Rhinos    bool `json:"rhinos"`
		Spider    bool `json:"spider"`
		Mantis    bool `json:"mantis"`
		Scorpions bool `json:"scorpions"`
		Werewolf  bool `json:"werewolf"`
	} `json:"kill"`
	Webhook struct {
		URL         string `json:"url"`
		EveryMin    int    `json:"every_min"`
		Screenshots bool   `json:"screenshots"`
		PingUser    string `json:"ping_user"`
		QuestPings  bool   `json:"quest_pings"`
		Name        string `json:"name"`
		Avatar      string `json:"avatar"`
	} `json:"webhook"`
	Bot struct {
		Enabled bool   `json:"enabled"`
		Token   string `json:"token"`
		Users   string `json:"users"`
	} `json:"bot"`
	Phone struct {
		Enabled bool `json:"enabled"`
	} `json:"phone"`
	Settings struct {
		HiveSlot   int     `json:"hive_slot"`
		MoveSpeed  float64 `json:"move_speed"`
		HasteComp  bool    `json:"haste_comp"`
		KeyDelayMs int     `json:"key_delay_ms"`
		Accent     string  `json:"accent"`
		UIScale    int     `json:"ui_scale"`
		HiveOrient string  `json:"hive_orient"`
		LastTab    string  `json:"last_tab"`
		LogLimit   int     `json:"log_limit"`
		AutoBackup bool    `json:"auto_backup"`
		Profile    string  `json:"profile"`
		ReopenLast bool    `json:"reopen_last"`
		WinSize    string  `json:"window_size"`
		OnTop      bool    `json:"stay_on_top"`
	} `json:"settings"`
	Hotkeys struct {
		Start string `json:"start"`
		Pause string `json:"pause"`
		Stop  string `json:"stop"`
	} `json:"hotkeys"`
	Window struct {
		W, H, X, Y int
		Max        bool
		Saved      bool
	} `json:"window"`
	Theme map[string]any `json:"theme,omitempty"`
}

var WinSizes = map[string][2]int{"compact": {880, 560}, "small": {1000, 620}, "medium": {1180, 720}, "large": {1360, 840}}

func WinSize(c Config) (int, int) {
	s, ok := WinSizes[c.Settings.WinSize]
	if !ok {
		s = WinSizes["compact"]
	}
	return s[0], s[1]
}

func Defaults() Config {
	var c Config
	c.Version = 1
	slot := Slot{Field: "None", Mode: "pattern", Pattern: "default", Size: "default", Minutes: 10, Backpack: 95,
		Camera: "default", Sprinkler: "default", InvertFB: "default", InvertLR: "default", Return: "default", ShiftLock: "default"}
	c.Gather.Slots = []Slot{slot, slot, slot}
	c.Gather.Slots[0].Field = "Pine Tree"
	c.Gather.Return, c.Gather.Sprinkler, c.Gather.SprinklerType = "walk", "default", "basic"
	c.Gather.Travel, c.Gather.HiveBees = "walk", 50
	c.Quests.Order = "spirit_first"
	c.Collect.Clock, c.Collect.Dispensers = true, true
	c.Collect.ShrineItem, c.Collect.ShrineAmount = "Treat", 15000
	c.Webhook.EveryMin, c.Webhook.Screenshots, c.Webhook.QuestPings = 5, true, true
	c.Settings.HiveSlot, c.Settings.MoveSpeed, c.Settings.KeyDelayMs, c.Settings.Accent = 1, 28, 20, "#F7A52F"
	c.Settings.UIScale, c.Settings.HiveOrient, c.Settings.LogLimit, c.Settings.AutoBackup, c.Settings.ReopenLast = 100, "vertical", 1000, true, true
	c.Settings.WinSize, c.Settings.OnTop, c.Settings.HasteComp = "compact", false, true
	c.Hotkeys.Start, c.Hotkeys.Pause, c.Hotkeys.Stop = "F1", "F2", "F3"
	return c
}

var mu sync.Mutex

func Dir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	d := filepath.Join(base, "Lune")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func path() string { return filepath.Join(Dir(), "config.json") }

func Load() (Config, string) {
	mu.Lock()
	defer mu.Unlock()
	c, warn := Defaults(), ""
	data, err := os.ReadFile(path())
	if err != nil {
		data, err = os.ReadFile(filepath.Join(filepath.Dir(Dir()), "Arc", "config.json"))
	}
	if err == nil {
		if jerr := json.Unmarshal(data, &c); jerr != nil {
			keep := filepath.Join(Dir(), "config.corrupt-"+time.Now().Format("20060102-150405")+".json")
			_ = os.WriteFile(keep, data, 0o644)
			c = Defaults()
			warn = fmt.Sprintf("Your settings file was damaged, so Lune started with default settings. The old file was kept as %s. You can restore a backup in Settings → Data.", filepath.Base(keep))
		}
	}
	return Sanitize(c), warn
}

func Sanitize(c Config) Config {
	d := Defaults()
	if strings.EqualFold(c.Settings.Accent, "#86E36A") || c.Settings.Accent == "" {
		c.Settings.Accent = "#F7A52F"
	}
	if c.Settings.UIScale == 0 {
		c.Settings.UIScale = 100
	}
	c.Settings.UIScale = min(max(c.Settings.UIScale, 90), 175)
	if c.Settings.HiveOrient != "horizontal" {
		c.Settings.HiveOrient = "vertical"
	}
	if c.Settings.LogLimit == 0 {
		c.Settings.LogLimit = d.Settings.LogLimit
	}
	c.Settings.LogLimit = min(max(c.Settings.LogLimit, 100), 10000)
	if _, ok := WinSizes[c.Settings.WinSize]; !ok {
		c.Settings.WinSize = "compact"
	}

	c.Settings.HiveSlot = min(max(c.Settings.HiveSlot, 1), 6)
	if c.Settings.MoveSpeed <= 0 {
		c.Settings.MoveSpeed = d.Settings.MoveSpeed
	}
	c.Settings.KeyDelayMs = min(max(c.Settings.KeyDelayMs, 0), 500)
	hk := []*string{&c.Hotkeys.Start, &c.Hotkeys.Pause, &c.Hotkeys.Stop}
	def := []string{"F1", "F2", "F3"}
	seen := map[string]bool{}
	for i, k := range hk {
		*k = strings.ToUpper(strings.TrimSpace(*k))
		if !ValidHotkey(*k) || seen[*k] {
			*k = def[i]
		}
		seen[*k] = true
	}
	c.Settings.MoveSpeed = min(max(c.Settings.MoveSpeed, 10), 100)
	c.Webhook.Name = strings.TrimSpace(c.Webhook.Name)
	if r := []rune(c.Webhook.Name); len(r) > 80 {
		c.Webhook.Name = string(r[:80])
	}
	c.Webhook.Avatar = strings.TrimSpace(c.Webhook.Avatar)
	if c.Webhook.Avatar != "" && !strings.HasPrefix(c.Webhook.Avatar, "https://") {
		c.Webhook.Avatar = ""
	}
	if c.Gather.Return != "reset" {
		c.Gather.Return = "walk"
	}
	if c.Gather.Travel != "cannon" {
		c.Gather.Travel = "walk"
	}
	if !slices.Contains(SprinklerTypes, c.Gather.SprinklerType) {
		c.Gather.SprinklerType = "basic"
	}
	if !slices.Contains(SprinklerSpots, c.Gather.Sprinkler) {
		c.Gather.Sprinkler = "default"
	}
	if c.Gather.HiveBees <= 0 {
		c.Gather.HiveBees = 50
	}
	c.Gather.HiveBees = min(c.Gather.HiveBees, 50)
	if len(c.Gather.Slots) > 3 {
		c.Gather.Slots = c.Gather.Slots[:3]
	}
	for len(c.Gather.Slots) < 3 {
		c.Gather.Slots = append(c.Gather.Slots, d.Gather.Slots[1])
	}
	for i := range c.Gather.Slots {
		s := &c.Gather.Slots[i]
		s.Mode = "pattern"
		if s.Field != "None" && !slices.Contains(Fields, s.Field) {
			s.Field = "None"
		}
		if s.Pattern != "default" && !PatternExists(s.Pattern) {
			s.Pattern = "default"
		}
		if _, ok := PatternSizes[s.Size]; !ok {
			s.Size = "default"
		}
		if s.Minutes <= 0 {
			s.Minutes = 10
		}
		s.Minutes = min(s.Minutes, 240)
		if s.Backpack <= 0 {
			s.Backpack = 95
		}
		s.Backpack = min(max(s.Backpack, 5), 100)
		s.Reps = min(max(s.Reps, 0), 9)
		if !slices.Contains([]string{"none", "left", "right"}, s.Camera) {
			s.Camera = "default"
		}
		s.Turns = min(max(s.Turns, 0), 4)
		if !slices.Contains(SprinklerSpots, s.Sprinkler) {
			s.Sprinkler = "default"
		}
		s.SprinklerDist = min(max(s.SprinklerDist, 0), 10)
		for _, v := range []*string{&s.InvertFB, &s.InvertLR, &s.ShiftLock} {
			if *v != "on" && *v != "off" {
				*v = "default"
			}
		}
		if s.Return != "walk" && s.Return != "reset" {
			s.Return = "default"
		}
	}
	return c
}

func ValidHotkey(k string) bool {
	if len(k) < 2 || k[0] != 'F' {
		return false
	}
	n := 0
	for _, r := range k[1:] {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n >= 1 && n <= 12
}

func Save(c Config) error {
	mu.Lock()
	defer mu.Unlock()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path())
}
