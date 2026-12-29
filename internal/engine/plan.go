package engine

// Gather planning that doesn't touch the screen or keyboard (testable on any OS).

import (
	"strings"
	"time"

	"lune/internal/config"
	"lune/internal/natro"
	"lune/internal/patterns"
)

func tilesToTime(tiles, speed float64) time.Duration {
	return time.Duration(4000 * tiles / speed * float64(time.Millisecond))
}

// fieldSize is Natro's field dimensions table, used to place the sprinkler (milliseconds at speed 18).
var fieldSize = map[string][2]float64{ // length, width
	"sunflower": {1250, 2000}, "dandelion": {2500, 1000}, "mushroom": {1250, 1750}, "blue flower": {2750, 750},
	"clover": {2000, 1500}, "spider": {2000, 2000}, "strawberry": {1500, 2000}, "bamboo": {3000, 1250},
	"pineapple": {1750, 3000}, "stump": {1500, 1500}, "cactus": {1500, 2500}, "pumpkin": {1500, 2500},
	"pine tree": {2500, 1750}, "rose": {2500, 1500}, "mountain top": {2250, 1500}, "pepper": {1500, 2250}, "coconut": {1500, 2250},
}

// gatherPlan is one slot's settings merged with Natro's defaults for that field.
type gatherPlan struct {
	field, pattern, sprinkler, camera string
	size, reps, dist                  float64
	turns                             int
	minutes                           int
	until                             int
	invertFB, invertLR                bool
	shiftLock                         bool   // gather with Shift Lock on (Natro's "Gather w/Shift-Lock")
	digiStops                         bool   // passed to the pattern as digistops
	fieldDrift                        bool   // re-centre on the Supreme Saturator after each pattern loop
	ret                               string // walk | reset
}

func planFor(s config.Slot, cfg config.Config) gatherPlan {
	d, _ := natro.Default(s.Field)
	p := gatherPlan{field: s.Field, pattern: d.Pattern, sprinkler: d.Sprinkler, camera: d.Camera,
		size: config.PatternSizes[d.Size], reps: max(d.Width, 1), dist: d.Distance, turns: int(d.Turns),
		minutes: s.Minutes, until: s.Backpack, invertFB: d.InvertFB == 1, invertLR: d.InvertLR == 1}
	if s.Pattern != "default" {
		p.pattern = s.Pattern
	}
	if v, ok := config.PatternSizes[s.Size]; ok {
		p.size = v
	}
	if p.size == 0 {
		p.size = 1
	}
	if cfg.Gather.Sprinkler != "default" {
		p.sprinkler = cfg.Gather.Sprinkler
	}
	// the slot's own overrides win
	if s.Reps > 0 {
		p.reps = float64(s.Reps)
	}
	switch s.Camera {
	case "none":
		p.camera, p.turns = "None", 0
	case "left", "right":
		p.camera = strings.ToUpper(s.Camera[:1]) + s.Camera[1:]
		if s.Turns > 0 {
			p.turns = s.Turns
		}
	}
	if s.Sprinkler != "" && s.Sprinkler != "default" {
		p.sprinkler = s.Sprinkler
	}
	if s.SprinklerDist > 0 {
		p.dist = float64(s.SprinklerDist)
	}
	if s.InvertFB == "on" || s.InvertFB == "off" {
		p.invertFB = s.InvertFB == "on"
	}
	if s.InvertLR == "on" || s.InvertLR == "off" {
		p.invertLR = s.InvertLR == "on"
	}
	// Shift Lock: the field's default, or what the pattern itself asks for in its @Settings
	// (Kettle asks for it), unless the slot says otherwise
	p.shiftLock = d.ShiftLock == 1 || patterns.WantsShiftLock(p.pattern)
	if s.ShiftLock == "on" || s.ShiftLock == "off" {
		p.shiftLock = s.ShiftLock == "on"
	}
	p.digiStops = s.DigiStops
	p.fieldDrift = s.FieldDrift
	p.ret = cfg.Gather.Return
	if s.Return == "walk" || s.Return == "reset" {
		p.ret = s.Return
	}
	if p.dist == 0 {
		p.dist = 1
	}
	return p
}

// facingCorner is Natro's special case for a few fields and sprinkler spots.
func facingCorner(p gatherPlan) bool {
	f, l := strings.ToLower(p.field), strings.ToLower(p.sprinkler)
	left1 := strings.EqualFold(p.camera, "left") && p.turns == 1
	return left1 && ((f == "pine tree" || f == "spider") && (l == "upper" || l == "upper left") || f == "pineapple" && l == "upper left")
}
