package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"lune/internal/config"
)

const kettle = `{"Name":"Pine Tree","Pattern":"Snake","DriftCheck":0,"PatternInvertFB":0,"PatternInvertLR":1,"PatternReps":3,"PatternShift":1,"PatternSize":"L","ReturnType":"Reset","RotateDirection":"Right","RotateTimes":4,"SprinklerDist":7,"SprinklerLoc":"Upper Left","UntilMins":12,"UntilPack":90}`

func TestNatroStringRoundTrip(t *testing.T) {
	s, notes, err := ParseSlotString("@Settings " + kettle + "  ")
	if err != nil || len(notes) != 0 {
		t.Fatal(err, notes)
	}
	if s.Field != "Pine Tree" || s.Pattern != "Snake" || s.Size != "L" || s.Reps != 3 || s.Camera != "right" || s.Turns != 4 ||
		s.Sprinkler != "upper left" || s.SprinklerDist != 7 || s.InvertLR != "on" || s.InvertFB != "off" || s.Minutes != 12 || s.Backpack != 90 || s.Return != "reset" {
		t.Fatalf("parsed %+v", s)
	}
	cfg := config.Sanitize(config.Defaults())
	p := planFor(s, cfg)
	if p.reps != 3 || p.camera != "Right" || p.turns != 4 || p.sprinkler != "upper left" || p.dist != 7 || !p.invertLR || p.ret != "reset" || p.size != 1.5 {
		t.Fatalf("plan %+v", p)
	}
	out, err := SlotString(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	json.Unmarshal([]byte(out), &a)
	json.Unmarshal([]byte(kettle), &b)
	for k, v := range b {
		if a[k] != v {
			t.Errorf("%s: got %v want %v", k, a[k], v)
		}
	}
	if s.ShiftLock != "on" || !planFor(s, cfg).shiftLock {
		t.Errorf("PatternShift 1 should turn Shift Lock on, got %q", s.ShiftLock)
	}
	if !strings.HasPrefix(out, `{"Name":"Pine Tree","Pattern":"Snake","DriftCheck":0`) {
		t.Errorf("key order: %s", out)
	}
}

func TestNatroStringNotes(t *testing.T) {
	s, notes, err := ParseSlotString(`{"Name":"rose","Pattern":"NoSuchPattern","ReturnType":"Rejoin","DriftCheck":1}`)
	if err != nil || s.Field != "Rose" || s.Pattern != "default" || s.Return != "reset" || !s.FieldDrift || len(notes) != 2 {
		t.Fatal(s, notes, err)
	}
	if _, _, err := ParseSlotString(`{"Name":"Moon"}`); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, _, err := ParseSlotString(`hello`); err == nil {
		t.Fatal("junk accepted")
	}
	// a field-default slot still exports a full string
	d := config.Sanitize(config.Defaults())
	slot := d.Gather.Slots[0]
	slot.Field = "Sunflower"
	out, err := SlotString(slot, d)
	if err != nil || !strings.Contains(out, `"Pattern":"CornerXSnake"`) {
		t.Fatal(out, err)
	}
}
