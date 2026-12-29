// Package vision finds Natro's reference images on screenshots and reads simple game UI,
// the same way Natro's Gdip_ImageSearch does: every opaque needle pixel must be within
// `variation` of the screen pixel on each color channel; transparent needle pixels are skipped.
package vision

import (
	"image"
	"math"
	"sync"

	"lune/internal/natro"
)

// Needle is a reference image prepared for searching.
type Needle struct {
	Name string
	W, H int
	px   []px // opaque pixels only
}

type px struct {
	x, y    int
	r, g, b uint8
}

var (
	cacheMu sync.Mutex
	cache   = map[string]*Needle{}
)

// Load returns a cached needle from Natro's images.
func Load(name string) (*Needle, error) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if n, ok := cache[name]; ok {
		return n, nil
	}
	img, err := natro.Image(name)
	if err != nil {
		return nil, err
	}
	n := FromImage(name, img)
	cache[name] = n
	return n, nil
}

// MustLoad panics on a missing image (images are embedded, so this is a programming error).
func MustLoad(name string) *Needle {
	n, err := Load(name)
	if err != nil {
		panic(err)
	}
	return n
}

// FromImage builds a needle; pixels with alpha 0 are ignored when matching.
func FromImage(name string, img *image.NRGBA) *Needle {
	b := img.Bounds()
	n := &Needle{Name: name, W: b.Dx(), H: b.Dy()}
	for y := 0; y < n.H; y++ {
		for x := 0; x < n.W; x++ {
			i := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			if img.Pix[i+3] == 0 {
				continue
			}
			n.px = append(n.px, px{x, y, img.Pix[i], img.Pix[i+1], img.Pix[i+2]})
		}
	}
	return n
}

func within(a, b uint8, v int) bool {
	d := int(a) - int(b)
	return d <= v && d >= -v
}

func (n *Needle) matchAt(h *image.RGBA, ox, oy, v int) bool {
	for _, p := range n.px {
		i := (oy+p.y)*h.Stride + (ox+p.x)*4
		if !within(h.Pix[i], p.r, v) || !within(h.Pix[i+1], p.g, v) || !within(h.Pix[i+2], p.b, v) {
			return false
		}
	}
	return true
}

// Find searches the haystack (optionally limited to region, relative to the haystack's origin)
// top-to-bottom, left-to-right and returns the first match's top-left corner.
func Find(h *image.RGBA, n *Needle, region image.Rectangle, variation int) (image.Point, bool) {
	r := clip(h, n, region)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if n.matchAt(h, x, y, variation) {
				return image.Pt(x, y), true
			}
		}
	}
	return image.Point{}, false
}

// FindFromBottom is Find scanning bottom-to-top (Natro's search direction 2).
func FindFromBottom(h *image.RGBA, n *Needle, region image.Rectangle, variation int) (image.Point, bool) {
	r := clip(h, n, region)
	for y := r.Max.Y - 1; y >= r.Min.Y; y-- {
		for x := r.Min.X; x < r.Max.X; x++ {
			if n.matchAt(h, x, y, variation) {
				return image.Pt(x, y), true
			}
		}
	}
	return image.Point{}, false
}

// Has reports whether the needle appears anywhere (in region).
func Has(h *image.RGBA, n *Needle, region image.Rectangle, variation int) bool {
	_, ok := Find(h, n, region, variation)
	return ok
}

// Count counts matching positions (overlaps allowed), stopping at limit (0 = no limit).
func Count(h *image.RGBA, n *Needle, region image.Rectangle, variation, limit int) int {
	r := clip(h, n, region)
	c := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if n.matchAt(h, x, y, variation) {
				c++
				if limit > 0 && c >= limit {
					return c
				}
			}
		}
	}
	return c
}

// clip turns a region (empty = whole image) into the range of valid top-left positions.
func clip(h *image.RGBA, n *Needle, region image.Rectangle) image.Rectangle {
	b := image.Rect(0, 0, h.Bounds().Dx(), h.Bounds().Dy())
	if !region.Empty() {
		b = b.Intersect(region)
	}
	b.Max.X -= n.W - 1
	b.Max.Y -= n.H - 1
	if b.Max.X < b.Min.X {
		b.Max.X = b.Min.X
	}
	if b.Max.Y < b.Min.Y {
		b.Max.Y = b.Min.Y
	}
	return b
}

// Pixel returns the RGB at (x, y) of the haystack, or zeros outside it.
func Pixel(h *image.RGBA, x, y int) (r, g, b uint8) {
	if x < 0 || y < 0 || x >= h.Bounds().Dx() || y >= h.Bounds().Dy() {
		return 0, 0, 0
	}
	i := y*h.Stride + x*4
	return h.Pix[i], h.Pix[i+1], h.Pix[i+2]
}

// BackpackPercent converts the colour at the start of the backpack bar into a fill level
// in steps of 5, exactly like Natro's nm_backpackPercent (0 also means "couldn't tell").
func BackpackPercent(r, g, b uint8) int {
	c := uint32(r)<<16 | uint32(g)<<8 | uint32(b)
	R := c & 0xFF0000
	GB := c & 0x00FFFF
	switch {
	case R <= 0x690000: // <= 50%
		if R <= 0x4B0000 { // <= 25%
			if R <= 0x420000 { // <= 10%
				if R <= 0x410000 && GB <= 0x00FF80 && GB > 0x00FF86 {
					return 0
				} else if R > 0x410000 && GB <= 0x00FF80 && GB > 0x00FC85 {
					return 5
				}
				return 0
			}
			if R <= 0x470000 {
				if R <= 0x440000 && GB <= 0x00FE85 && GB > 0x00F984 {
					return 10
				} else if R > 0x440000 && GB <= 0x00FB84 && GB > 0x00F582 {
					return 15
				}
				return 0
			} else if R > 0x470000 && GB <= 0x00F782 && GB > 0x00F080 {
				return 20
			}
			return 0
		}
		if R <= 0x5B0000 { // <= 40%
			if R <= 0x4F0000 && GB <= 0x00F280 && GB > 0x00EA7D {
				return 25
			}
			if R <= 0x550000 && GB <= 0x00EC7D && GB > 0x00E37A {
				return 30
			} else if R > 0x550000 && GB <= 0x00E57A && GB > 0x00DA76 {
				return 35
			}
			return 0
		}
		if R <= 0x620000 && GB <= 0x00DC76 && GB > 0x00D072 {
			return 40
		} else if R > 0x620000 && GB <= 0x00D272 && GB > 0x00C66D {
			return 45
		}
		return 0
	default: // > 50%
		if R <= 0x9C0000 { // <= 75%
			if R <= 0x850000 {
				if R <= 0x7B0000 {
					if R <= 0x720000 && GB <= 0x00C86D && GB > 0x00BA68 {
						return 50
					} else if R > 0x720000 && GB <= 0x00BC68 && GB > 0x00AD62 {
						return 55
					}
					return 0
				} else if R > 0x7B0000 && GB <= 0x00AF62 && GB > 0x009E5C {
					return 60
				}
				return 0
			}
			if R <= 0x900000 && GB <= 0x00A05C && GB > 0x008F55 {
				return 65
			} else if R > 0x900000 && GB <= 0x009155 && GB > 0x007E4E {
				return 70
			}
			return 0
		}
		if R <= 0xC40000 { // <= 90%
			if R <= 0xA90000 && GB <= 0x00804E && GB > 0x006C46 {
				return 75
			}
			if R <= 0xB60000 && GB <= 0x006E46 && GB > 0x005A3F {
				return 80
			} else if R > 0xB60000 && GB <= 0x005D3F && GB > 0x004637 {
				return 85
			}
			return 0
		}
		if R <= 0xD30000 && GB <= 0x004A37 && GB > 0x00322E {
			return 90
		}
		if c == 0xF70017 || (R >= 0xE00000 && GB <= 0x002427 && GB > 0x001000) {
			return 100
		} else if GB <= 0x00342E {
			return 95
		}
		return 0
	}
}

// Filter smooths backpack readings like Natro's background script: the rounded average of
// the last 6 readings (taken once a second), so one odd frame doesn't end a gather early.
type Filter struct{ samples []int }

// Add feeds a new reading and returns the filtered value.
func (f *Filter) Add(v int) int {
	f.samples = append(f.samples, v)
	if len(f.samples) > 6 {
		f.samples = f.samples[1:]
	}
	sum := 0
	for _, s := range f.samples {
		sum += s
	}
	return int(math.Round(float64(sum) / float64(len(f.samples))))
}

// Reset forgets the history.
func (f *Filter) Reset() { f.samples = nil }

// NeedlePixel is one opaque pixel of a needle.
type NeedlePixel struct {
	X, Y    int
	R, G, B uint8
}

// Pixels lists the needle's opaque pixels (for tests that draw a needle onto a picture).
func (n *Needle) Pixels() []NeedlePixel {
	out := make([]NeedlePixel, len(n.px))
	for i, p := range n.px {
		out[i] = NeedlePixel{p.x, p.y, p.r, p.g, p.b}
	}
	return out
}
