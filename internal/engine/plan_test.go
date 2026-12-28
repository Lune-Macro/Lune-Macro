package engine

import (
	"strings"
	"testing"
	"time"

	"lune/internal/config"
	"lune/internal/natro"
)

// Every field you can pick in Lune must have Natro defaults, both paths and a size for sprinkler placement.
func TestEveryFieldIsCovered(t *testing.T) {
	for _, f := range config.Fields {
		if _, ok := natro.Default(f); !ok {
			t.Errorf("%s: no Natro defaults", f)
		}
		for _, kind := range []string{"gtf", "wf"} {
			if _, err := natro.Path(kind, f); err != nil {
				t.Errorf("%s: %v", f, err)
			}
		}
		if _, ok := fieldSize[strings.ToLower(f)]; !ok {
			t.Errorf("%s: no field size", f)
		}
		d, _ := natro.Default(f)
		if _, err := natro.Pattern(d.Pattern); err != nil {
			t.Errorf("%s: default pattern %q missing", f, d.Pattern)
		}
	}
}

func TestPlanFor(t *testing.T) {
	cfg := config.Defaults()
	s := config.Slot{Field: "Sunflower", Pattern: "default", Size: "default", Minutes: 15, Backpack: 90}
	p := planFor(s, cfg)
	if p.pattern != "CornerXSnake" || p.size != 1 || p.reps != 4 || p.sprinkler != "Upper Left" || p.dist != 8 || !p.invertLR || p.invertFB {
		t.Fatalf("defaults not applied: %+v", p)
	}
	if p.minutes != 15 || p.until != 90 {
		t.Fatalf("slot values lost: %+v", p)
	}
	s.Pattern, s.Size = "Squares", "L"
	cfg.Gather.Sprinkler = "center"
	p = planFor(s, cfg)
	if p.pattern != "Squares" || p.size != 1.5 || p.sprinkler != "center" {
		t.Fatalf("overrides not applied: %+v", p)
	}
}

func TestTilesToTime(t *testing.T) {
	// Natro: HyperSleep(4000/MoveSpeedNum*tiles)
	if got := tilesToTime(10, 40); got != time.Second {
		t.Fatalf("10 tiles at 40 = %v", got)
	}
}

func TestFacingCorner(t *testing.T) {
	if !facingCorner(gatherPlan{field: "Pine Tree", sprinkler: "Upper Left", camera: "Left", turns: 1}) {
		t.Fatal("pine tree upper left + 1 left turn faces the corner")
	}
	if facingCorner(gatherPlan{field: "Pine Tree", sprinkler: "Upper Left", camera: "None", turns: 1}) {
		t.Fatal("no camera turn, no corner")
	}
}
