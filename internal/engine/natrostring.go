package engine

// Natro's copy/paste field settings string, e.g.
// {"Name":"Pine Tree","Pattern":"Kettle","PatternSize":"M","SprinklerLoc":"Upper Left",...}

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"lune/internal/config"
	"lune/internal/patterns"
)

// natroSettings uses Natro's key order, so a copied string looks exactly like Natro's.
type natroSettings struct {
	Name            string  `json:"Name"`
	Pattern         string  `json:"Pattern"`
	DriftCheck      int     `json:"DriftCheck"`
	PatternInvertFB int     `json:"PatternInvertFB"`
	PatternInvertLR int     `json:"PatternInvertLR"`
	PatternReps     float64 `json:"PatternReps"`
	PatternShift    int     `json:"PatternShift"`
	PatternSize     string  `json:"PatternSize"`
	ReturnType      string  `json:"ReturnType"`
	RotateDirection string  `json:"RotateDirection"`
	RotateTimes     float64 `json:"RotateTimes"`
	SprinklerDist   float64 `json:"SprinklerDist"`
	SprinklerLoc    string  `json:"SprinklerLoc"`
	UntilMins       float64 `json:"UntilMins"`
	UntilPack       float64 `json:"UntilPack"`
}

func titleWords(s string) string {
	w := strings.Fields(s)
	for i, x := range w {
		w[i] = strings.ToUpper(x[:1]) + x[1:]
	}
	return strings.Join(w, " ")
}

// SlotString writes a slot as a Natro settings string, with every field-default filled in.
func SlotString(s config.Slot, cfg config.Config) (string, error) {
	if s.Field == "None" {
		return "", errors.New("this slot has no field")
	}
	p := planFor(s, cfg)
	size := "M"
	for k, v := range config.PatternSizes {
		if v == p.size {
			size = k
		}
	}
	ret := cfg.Gather.Return
	if s.Return != "default" && s.Return != "" {
		ret = s.Return
	}
	cam := p.camera
	if cam == "" || p.turns == 0 {
		cam = "None"
	}
	b2i := map[bool]int{true: 1, false: 0}
	shift := b2i[p.shiftLock]
	out, err := json.Marshal(natroSettings{
		Name: s.Field, Pattern: p.pattern, PatternInvertFB: b2i[p.invertFB], PatternInvertLR: b2i[p.invertLR],
		PatternReps: p.reps, PatternShift: shift, PatternSize: size, ReturnType: titleWords(ret),
		RotateDirection: titleWords(cam), RotateTimes: float64(p.turns), SprinklerDist: p.dist,
		SprinklerLoc: titleWords(p.sprinkler), UntilMins: float64(p.minutes), UntilPack: float64(p.until),
	})
	return string(out), err
}

// ParseSlotString reads a Natro settings string into a slot. notes lists anything Lune doesn't
// support or had to change.
func ParseSlotString(str string) (s config.Slot, notes []string, err error) {
	str = strings.TrimSpace(str)
	if i := strings.Index(str, "{"); i > 0 { // allow "@Settings {...}" copied from a pattern file
		str = str[i:]
	}
	if j := strings.LastIndex(str, "}"); j >= 0 {
		str = str[:j+1]
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(str), &raw); err != nil {
		return s, nil, errors.New("that isn't a settings string (it should start with { and end with })")
	}
	get := func(k string) (any, bool) {
		for key, v := range raw {
			if strings.EqualFold(key, k) {
				return v, true
			}
		}
		return nil, false
	}
	text := func(k string) string {
		v, _ := get(k)
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x)
		case float64:
			return fmt.Sprint(x)
		}
		return ""
	}
	num := func(k string) (float64, bool) {
		v, ok := get(k)
		switch x := v.(type) {
		case float64:
			return x, ok
		case string:
			var f float64
			_, e := fmt.Sscan(x, &f)
			return f, e == nil
		}
		return 0, false
	}

	s = config.Slot{Field: "None", Mode: "pattern", Pattern: "default", Size: "default", Minutes: 10, Backpack: 95,
		Camera: "default", Sprinkler: "default", InvertFB: "default", InvertLR: "default", Return: "default", ShiftLock: "default"}
	name := text("Name")
	for _, f := range config.Fields {
		if strings.EqualFold(f, name) {
			s.Field = f
		}
	}
	if s.Field == "None" {
		return s, nil, fmt.Errorf("unknown field %q", name)
	}
	if pat := text("Pattern"); pat != "" {
		if config.PatternExists(pat) {
			for _, info := range patterns.List() {
				if strings.EqualFold(info.Name, pat) {
					s.Pattern = info.Name
				}
			}
		} else {
			notes = append(notes, fmt.Sprintf("Lune doesn't have the %s pattern yet. Import it in Patterns, then paste again (using the field default for now).", pat))
		}
	}
	if z := strings.ToUpper(text("PatternSize")); z != "" {
		if _, ok := config.PatternSizes[z]; ok {
			s.Size = z
		}
	}
	if v, ok := num("PatternReps"); ok {
		s.Reps = min(max(int(v), 1), 9)
	}
	switch strings.ToLower(text("RotateDirection")) {
	case "left":
		s.Camera = "left"
	case "right":
		s.Camera = "right"
	case "none":
		s.Camera = "none"
	}
	if v, ok := num("RotateTimes"); ok {
		s.Turns = min(max(int(v), 0), 4)
	}
	if loc := strings.ToLower(text("SprinklerLoc")); slices.Contains(config.SprinklerSpots, loc) && loc != "default" {
		s.Sprinkler = loc
	}
	if v, ok := num("SprinklerDist"); ok {
		s.SprinklerDist = min(max(int(v), 1), 10)
	}
	onOff := map[bool]string{true: "on", false: "off"}
	if v, ok := num("PatternInvertFB"); ok {
		s.InvertFB = onOff[v != 0]
	}
	if v, ok := num("PatternInvertLR"); ok {
		s.InvertLR = onOff[v != 0]
	}
	if v, ok := num("PatternShift"); ok {
		s.ShiftLock = onOff[v != 0]
	}
	if v, ok := num("UntilMins"); ok && v > 0 {
		s.Minutes = min(int(v), 240)
	}
	if v, ok := num("UntilPack"); ok && v > 0 {
		s.Backpack = min(max(int(v), 5), 100)
	}
	switch strings.ToLower(text("ReturnType")) {
	case "walk":
		s.Return = "walk"
	case "reset":
		s.Return = "reset"
	case "rejoin":
		s.Return = "reset"
		notes = append(notes, "Lune can't rejoin to get home, so it'll reset instead.")
	}
	if v, ok := num("DriftCheck"); ok && v != 0 {
		notes = append(notes, "Drift check isn't in Lune yet, so it's skipped.")
	}
	return s, notes, nil
}
