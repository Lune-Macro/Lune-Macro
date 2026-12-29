package vision

import (
	"embed"
	"image"
	"image/draw"
	"image/png"
	"io"
	"sync"
)

// Shapes match on-screen text by its shape (which pixels are text and which aren't) instead of exact
// colours, so they keep working when Roblox renders text or lighting a little differently. The
// templates in screens/ are cut from real Bee Swarm screenshots taken by Lune.

//go:embed screens/*.png
var screenFS embed.FS

// Kind says what counts as "text" for a shape.
type Kind int

const (
	DarkText  Kind = iota // dark text on a light background (the honey/pollen bar labels)
	LightText             // white text on a coloured banner (the hive prompts)
)

// classify returns 1 for text, 0 for background, -1 for anti-aliased edges that shouldn't count.
func (k Kind) classify(r, g, b uint8) int8 {
	switch k {
	case DarkText:
		m := max(r, g, b)
		if m < 90 {
			return 1
		}
		if m > 150 {
			return 0
		}
	case LightText:
		m := min(r, g, b)
		if m > 205 {
			return 1
		}
		if m < 165 {
			return 0
		}
	}
	return -1
}

// Shape is a text template.
type Shape struct {
	Name string
	W, H int
	Kind Kind
	on   []int8
	n    int // counted pixels
}

var (
	shapeMu    sync.Mutex
	shapeCache = map[string]*Shape{}
)

// LoadShape loads an embedded shape template by name (screens/<name>.png).
func LoadShape(name string, kind Kind) *Shape {
	shapeMu.Lock()
	defer shapeMu.Unlock()
	if s, ok := shapeCache[name]; ok {
		return s
	}
	f, err := screenFS.Open("screens/" + name + ".png")
	if err != nil {
		panic("vision: missing shape " + name)
	}
	defer f.Close()
	src, err := decodePNG(f)
	if err != nil {
		panic("vision: bad shape " + name)
	}
	s := ShapeFromImage(name, src, kind)
	shapeCache[name] = s
	return s
}

func decodePNG(r io.Reader) (*image.RGBA, error) {
	src, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return img, nil
}

// ShapeFromImage builds a shape from a screenshot crop.
func ShapeFromImage(name string, img *image.RGBA, kind Kind) *Shape {
	b := img.Bounds()
	s := &Shape{Name: name, W: b.Dx(), H: b.Dy(), Kind: kind, on: make([]int8, b.Dx()*b.Dy())}
	for y := 0; y < s.H; y++ {
		for x := 0; x < s.W; x++ {
			i := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			c := kind.classify(img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			s.on[y*s.W+x] = c
			if c >= 0 {
				s.n++
			}
		}
	}
	return s
}

// FindShape slides the shape over h and returns the best spot and its score (0-1: the share of
// template pixels whose text/background class matches). ok is score >= minScore.
func FindShape(h *image.RGBA, s *Shape, minScore float64) (pt image.Point, score float64, ok bool) {
	b := h.Bounds()
	if s.n == 0 || b.Dx() < s.W || b.Dy() < s.H {
		return image.Point{}, 0, false
	}
	// classify the haystack once
	cls := make([]int8, b.Dx()*b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			i := h.PixOffset(b.Min.X+x, b.Min.Y+y)
			cls[y*b.Dx()+x] = s.Kind.classify(h.Pix[i], h.Pix[i+1], h.Pix[i+2])
		}
	}
	var tn, bn int // text and background pixels in the template
	for _, t := range s.on {
		if t == 1 {
			tn++
		} else if t == 0 {
			bn++
		}
	}
	if tn == 0 || bn == 0 {
		return image.Point{}, 0, false
	}
	maxTextBad, maxBgBad := tn*2/5, bn*2/5 // give up on a spot past 40% wrong
	best := -1.0
	for oy := 0; oy+s.H <= b.Dy(); oy++ {
		for ox := 0; ox+s.W <= b.Dx(); ox++ {
			tGood, tBad, bGood, bBad := 0, 0, 0, 0
			for y := 0; y < s.H && tBad <= maxTextBad && bBad <= maxBgBad; y++ {
				row := (oy+y)*b.Dx() + ox
				for x := 0; x < s.W; x++ {
					t := s.on[y*s.W+x]
					if t < 0 {
						continue
					}
					c := cls[row+x]
					switch {
					case t == 1 && c == 1:
						tGood++
					case t == 1:
						tBad++
					case c != 1: // background, or an edge pixel next to text
						bGood++
					default:
						bBad++
					}
				}
			}
			if tBad > maxTextBad || bBad > maxBgBad {
				continue
			}
			// both the text and the gaps between letters have to line up
			sc := min(float64(tGood)/float64(tn), float64(bGood)/float64(bn))
			if sc > best {
				best, pt = sc, image.Pt(b.Min.X+ox, b.Min.Y+oy)
			}
		}
	}
	score = max(best, 0)
	return pt, score, score >= minScore
}

// Amber reports whether a pixel looks like the lit honeycomb frame of a hive: very bright
// orange-yellow with almost no blue. The yellow walls between hives are darker (red under ~210),
// so they don't count.
func Amber(r, g, b uint8) bool {
	R, G, B := int(r), int(g), int(b)
	return R >= 235 && B <= 30 && G*100 >= R*66 && G*100 <= R*88
}

// HiveOrange is the deep orange of a hive's frame seen up close (Natro's hive colours D28F0C,
// C08200 and their darker alt-UI versions, with room for lighting): no blue, green 60-76% of red.
// It is what fills the screen when the camera is pressed against your hive.
func HiveOrange(r, g, b uint8) bool {
	R, G, B := int(r), int(g), int(b)
	return R >= 120 && B*100 <= R*15 && G*100 >= R*60 && G*100 <= R*76
}

// HiveOrangeShare is the share of sampled pixels in region that are HiveOrange.
func HiveOrangeShare(h *image.RGBA, region image.Rectangle, step int) float64 {
	region = region.Intersect(h.Bounds())
	if region.Empty() {
		return 0
	}
	step = max(step, 1)
	n, hit := 0, 0
	for y := region.Min.Y; y < region.Max.Y; y += step {
		for x := region.Min.X; x < region.Max.X; x += step {
			i := h.PixOffset(x, y)
			n++
			if HiveOrange(h.Pix[i], h.Pix[i+1], h.Pix[i+2]) {
				hit++
			}
		}
	}
	return float64(hit) / float64(n)
}

// AmberShare is the share of sampled pixels in region that are honeycomb-coloured (step skips pixels for speed).
func AmberShare(h *image.RGBA, region image.Rectangle, step int) float64 {
	region = region.Intersect(h.Bounds())
	if region.Empty() {
		return 0
	}
	step = max(step, 1)
	n, hit := 0, 0
	for y := region.Min.Y; y < region.Max.Y; y += step {
		for x := region.Min.X; x < region.Max.X; x += step {
			i := h.PixOffset(x, y)
			n++
			if Amber(h.Pix[i], h.Pix[i+1], h.Pix[i+2]) {
				hit++
			}
		}
	}
	return float64(hit) / float64(n)
}

// Diff is the mean absolute difference (0-255) between two same-size images, sampled every step pixels.
func Diff(a, b *image.RGBA, step int) float64 {
	r := a.Bounds().Intersect(b.Bounds())
	if r.Empty() {
		return 0
	}
	step = max(step, 1)
	sum, n := 0, 0
	for y := r.Min.Y; y < r.Max.Y; y += step {
		for x := r.Min.X; x < r.Max.X; x += step {
			i, j := a.PixOffset(x, y), b.PixOffset(x, y)
			for c := 0; c < 3; c++ {
				d := int(a.Pix[i+c]) - int(b.Pix[j+c])
				if d < 0 {
					d = -d
				}
				sum += d
			}
			n += 3
		}
	}
	return float64(sum) / float64(n)
}

// Banner measures a region for an E-prompt banner: the share of banner-blue pixels and of white
// (text) pixels. A prompt is a wide blue box with white writing on it.
func Banner(h *image.RGBA, region image.Rectangle) (blue, white float64) {
	region = region.Intersect(h.Bounds())
	if region.Empty() {
		return 0, 0
	}
	n, bl, wh := 0, 0, 0
	for y := region.Min.Y; y < region.Max.Y; y += 2 {
		for x := region.Min.X; x < region.Max.X; x += 2 {
			i := h.PixOffset(x, y)
			r, g, b := int(h.Pix[i]), int(h.Pix[i+1]), int(h.Pix[i+2])
			n++
			if b >= 180 && r <= 140 && g >= 90 && g <= 200 && b-r >= 70 {
				bl++
			} else if min(r, g, b) > 205 {
				wh++
			}
		}
	}
	return float64(bl) / float64(n), float64(wh) / float64(n)
}

// HasBanner reports whether region shows an E-prompt banner.
func HasBanner(h *image.RGBA, region image.Rectangle) bool {
	blue, white := Banner(h, region)
	return blue >= 0.45 && white >= 0.04 && white <= 0.45
}

// HoneyText reports whether a pixel is the yellow digit colour of the honey counter.
func HoneyText(r, g, b uint8) bool {
	return r >= 200 && g >= 170 && b >= 70 && b <= 175 && int(r)-int(b) >= 60
}

// Ink returns a black-on-white copy of img where only pixels that pass keep are black. Text
// readers do much better on that than on coloured, outlined text over a busy background.
func Ink(img *image.RGBA, keep func(r, g, b uint8) bool) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			i := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			v := uint8(255)
			if keep(img.Pix[i], img.Pix[i+1], img.Pix[i+2]) {
				v = 0
			}
			j := out.PixOffset(x, y)
			out.Pix[j], out.Pix[j+1], out.Pix[j+2], out.Pix[j+3] = v, v, v, 255
		}
	}
	return out
}
