package engine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"sync"

	"lune/internal/vision"
)

// Haste compensation: Natro's DetectMovespeed (lib/Walk.ahk). The buff bar is read from the screen
// on every step of a walk, and the walk is timed from the speed the buffs give, so haste, coconut
// haste, haste+, bear morphs, oil and super smoothie don't make Lune overshoot. Only pixels on the
// screen are read.

// buffArea is the strip of the screen Natro reads: the full window width, 30 pixels tall, starting
// 48 pixels below the top offset.
const buffAreaTop, buffAreaH = 48, 30

type speedBuffs struct {
	haste    int  // haste stacks, 0-10
	coconut  bool // coconut haste (+10 speed)
	plus     bool // haste+ (x2)
	oil      bool // x1.2
	smoothie bool // super smoothie, x1.25
	bear     bool // a bear morph (+4)
}

func (s speedBuffs) any() bool {
	return s.haste > 0 || s.coconut || s.plus || s.oil || s.smoothie || s.bear
}

var (
	buffOnce   sync.Once
	nHaste     *vision.Needle // 10x1 of #f0f0f0
	nMelody    *vision.Needle // 3x2 of #242424
	nHastePlus *vision.Needle // 20x1 of #eddb4c
	nOil       *vision.Needle
	nSmoothie  *vision.Needle
	nBears     []*vision.Needle
	nDigits    [10]*vision.Needle
)

func solidNeedle(name string, w, h int, c color.NRGBA) *vision.Needle {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	return vision.FromImage(name, img)
}

func pngNeedle(name, b64 string) *vision.Needle {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		panic(err)
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		panic(err)
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return vision.FromImage(name, img)
}

func loadBuffs() {
	buffOnce.Do(func() {
		nHaste = solidNeedle("haste", 10, 1, color.NRGBA{0xf0, 0xf0, 0xf0, 0xff})
		nMelody = solidNeedle("melody", 3, 2, color.NRGBA{0x24, 0x24, 0x24, 0xff})
		nHastePlus = solidNeedle("haste+", 20, 1, color.NRGBA{0xed, 0xdb, 0x4c, 0xff})
		nOil = pngNeedle("oil", buffPNG["Oil"])
		nSmoothie = pngNeedle("smoothie", buffPNG["Smoothie"])
		for _, b := range []string{"Brown", "Black", "Panda", "Polar", "Gummy", "Science", "Mother"} {
			nBears = append(nBears, pngNeedle("bear "+b, buffPNG["Bear"+b]))
		}
		for i, s := range buffDigitPNG {
			nDigits[i] = pngNeedle("digit", s)
		}
	})
}

// readBuffs reads the movement buffs from the buff strip (see buffArea).
func readBuffs(area *image.RGBA) speedBuffs {
	loadBuffs()
	var s speedBuffs
	W, H := area.Bounds().Dx(), area.Bounds().Dy()
	// Natro's search bounds are inclusive outer corners the needle has to fit inside
	all := func(x1, y1, x2, y2 int) image.Rectangle { return image.Rect(x1, y1, x2+1, y2+1) }

	// haste and coconut haste share an icon with a white bar; melody has one too but also a dark spot
	x, hastes, x1, y1 := 0, 0, 0, 0
	for i := 0; i < 3; i++ {
		p, ok := vision.Find(area, nHaste, all(x, 14, W, H), 6)
		if !ok {
			break
		}
		x, y := p.X, p.Y
		if !vision.Has(area, nMelody, all(x+2, 0, x+max(16, 2*y-24), y), 12) {
			hastes++
			if hastes == 1 {
				x1, y1 = x, y // normal haste is always the leftmost
			}
		}
		x += 2*y - 14
		if x >= W {
			break
		}
	}
	s.coconut = hastes == 2
	if hastes > 0 {
		s.haste = 1 // no number: 1 stack
		r := all(max(0, x1+2*y1-44), max(0, y1-18), x1+2*y1-14, y1-1)
		for d := 9; d >= 1; d-- {
			n := nDigits[d]
			if vision.Has(area, n, r, 0) {
				s.haste = d
				if d == 1 { // a "1" means 10: 1 stack has no number at all
					s.haste = 10
				}
				break
			}
		}
	}
	row := all(0, 25, W, 27)
	s.plus = vision.Has(area, nHastePlus, row, 2)
	s.oil = vision.Has(area, nOil, row, 4)
	s.smoothie = vision.Has(area, nSmoothie, row, 4)
	for _, n := range nBears {
		if vision.Has(area, n, row, 8) {
			s.bear = true
			break
		}
	}
	return s
}

// buffText describes the buffs for the log, e.g. "haste x5, coconut haste".
func buffText(s speedBuffs) string {
	var parts []string
	if s.haste > 0 {
		parts = append(parts, fmt.Sprintf("haste x%d", s.haste))
	}
	for _, b := range []struct {
		on   bool
		name string
	}{{s.coconut, "coconut haste"}, {s.plus, "haste+"}, {s.bear, "bear morph"}, {s.oil, "oil"}, {s.smoothie, "super smoothie"}} {
		if b.on {
			parts = append(parts, b.name)
		}
	}
	return strings.Join(parts, ", ")
}

// speedTraits works out Natro's hasty_guard / gifted_hasty from the move speed you entered (the
// in-game stat includes them as x1.1 / x1.15), and the base speed without them.
func speedTraits(moveSpeed float64) (base float64, guard, gifted bool) {
	both := math.Mod(moveSpeed*1000, 1265) == 0 || math.Mod(math.Round((moveSpeed+0.005)*1000), 1265) == 0
	guard = both || math.Mod(moveSpeed*1000, 1100) < 0.00001
	gifted = both || math.Mod(moveSpeed*1000, 1150) < 0.00001
	div := 1.0
	switch {
	case both:
		div = 1.265
	case guard:
		div = 1.1
	case gifted:
		div = 1.15
	}
	return moveSpeed / div, guard, gifted // Natro rounds this; keeping the decimals is closer
}

// buffedSpeed is Natro's movespeed formula.
func buffedSpeed(moveSpeed float64, s speedBuffs) float64 {
	if !s.any() {
		return moveSpeed // exactly what you entered
	}
	base, guard, gifted := speedTraits(moveSpeed)
	v := base
	if s.coconut {
		v += 10
	}
	if s.bear {
		v += 4
	}
	if guard {
		v *= 1.1
	}
	if gifted {
		v *= 1.15
	}
	v *= 1 + float64(s.haste)*0.1
	if s.plus {
		v *= 2
	}
	if s.oil {
		v *= 1.2
	}
	if s.smoothie {
		v *= 1.25
	}
	return v
}
