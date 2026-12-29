package engine

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestSpeedTraits(t *testing.T) {
	for _, c := range []struct {
		ms            float64
		base          float64
		guard, gifted bool
	}{
		{28, 28, false, false}, {30.8, 28, true, false}, {32.2, 28, false, true}, {35.42, 28, true, true}, {31.05, 27, false, true}, {33.35, 29, false, true}, {33.4, 33.4, false, false},
	} {
		b, g, gf := speedTraits(c.ms)
		if !near(b, c.base) || g != c.guard || gf != c.gifted {
			t.Errorf("%g: got %g %v %v, want %g %v %v", c.ms, b, g, gf, c.base, c.guard, c.gifted)
		}
	}
}

func TestBuffedSpeed(t *testing.T) {
	if v := buffedSpeed(31.05, speedBuffs{}); v != 31.05 {
		t.Errorf("no buffs: %g", v)
	}
	if v := buffedSpeed(28, speedBuffs{haste: 10}); !near(v, 56) {
		t.Errorf("haste x10: %g", v)
	}
	if v := buffedSpeed(30.8, speedBuffs{haste: 1, coconut: true}); !near(v, (28+10)*1.1*1.1) {
		t.Errorf("guard + haste + coconut: %g", v)
	}
	if v := buffedSpeed(28, speedBuffs{plus: true, oil: true, smoothie: true, bear: true}); !near(v, 32*2*1.2*1.25) {
		t.Errorf("haste+, oil, smoothie, bear: %g", v)
	}
}

func TestReadBuffsEmptyAndHastePlus(t *testing.T) {
	area := image.NewRGBA(image.Rect(0, 0, 1000, buffAreaH))
	paint(area, area.Bounds(), color.RGBA{90, 120, 160, 255})
	if s := readBuffs(area); s.any() {
		t.Fatalf("buffs on an empty bar: %+v", s)
	}
	paint(area, image.Rect(400, 26, 430, 27), color.RGBA{0xed, 0xdb, 0x4c, 255})
	if s := readBuffs(area); !s.plus || s.haste != 0 {
		t.Fatalf("want haste+ only: %+v", s)
	}
}

// A haste icon: the white bar at row y, no number = 1 stack; with a "5" drawn where Natro looks.
func TestReadBuffsHasteStacks(t *testing.T) {
	loadBuffs()
	area := image.NewRGBA(image.Rect(0, 0, 1000, buffAreaH))
	paint(area, area.Bounds(), color.RGBA{90, 120, 160, 255})
	x, y := 300, 20
	paint(area, image.Rect(x, y, x+12, y+1), color.RGBA{0xf0, 0xf0, 0xf0, 255})
	if s := readBuffs(area); s.haste != 1 || s.coconut {
		t.Fatalf("want 1 haste: %+v", s)
	}
	// draw digit 5's opaque pixels inside the number area (x1+2y1-44 .. x1+2y1-14, y1-18 .. y1-1)
	n := nDigits[5]
	ox, oy := x+2*y-30, y-14
	for _, p := range n.Pixels() {
		area.SetRGBA(ox+p.X, oy+p.Y, color.RGBA{p.R, p.G, p.B, 255})
	}
	if s := readBuffs(area); s.haste != 5 {
		t.Fatalf("want 5 haste: %+v", s)
	}
}
