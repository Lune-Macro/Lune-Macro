package engine

import (
	"image"
	"image/color"
	"sync"

	"lune/internal/vision"
)

// Field drift compensation: Natro's nm_fieldDriftCompensation. Gathering patterns slowly push you
// off the field; after each pattern loop Lune looks for the Supreme Saturator's neon blue and walks
// back until it's near the middle of the screen. Like Natro's, it needs the Supreme Saturator: other
// sprinklers don't have that colour.

// driftTop is how far below the top offset the search starts (Natro skips the top 75 pixels: the
// buff bar and honey counter).
const driftTop = 75

var (
	satOnce sync.Once
	nSat    *vision.Needle // 11x13 of #01d8ff, matched within 50
)

func saturatorNeedle() *vision.Needle {
	satOnce.Do(func() { nSat = solidNeedle("saturator", 11, 13, color.NRGBA{0x01, 0xd8, 0xff, 0xff}) })
	return nSat
}

// locateSaturator finds the saturator closest to the middle of img (the client area below
// driftTop), searching outwards from the centre in an 11x11 grid like Natro. The point is the
// match's top-left corner in img.
func locateSaturator(img *image.RGBA) (image.Point, bool) {
	n := saturatorNeedle()
	const d = 11
	W, H := img.Bounds().Dx(), img.Bounds().Dy()
	w, h := W/d, H/d
	if w < n.W || h < n.H {
		return vision.Find(img, n, image.Rectangle{}, 50)
	}
	m := d / 2
	for ring := 0; ring <= m; ring++ {
		for cy := m - ring; cy <= m+ring; cy++ {
			for cx := m - ring; cx <= m+ring; cx++ {
				if cx != m-ring && cx != m+ring && cy != m-ring && cy != m+ring {
					continue // inside the ring: already searched
				}
				r := image.Rect(cx*w, cy*h, (cx+1)*w+n.W-1, (cy+1)*h+n.H-1) // matches starting in this cell
				if p, ok := vision.Find(img, n, r, 50); ok {
					return p, true
				}
			}
		}
	}
	return image.Point{}, false
}

// driftBox is the middle of the screen the saturator should be in (Natro's numbers), in client
// coordinates.
func driftBox(W, H int) image.Rectangle {
	return image.Rect(int(float64(W)/2.14), int(float64(H)/2.14), int(float64(W)/1.88), int(float64(H)/1.88))
}

// driftDir says which way to walk for a saturator at (x, y): dx -1 = left, 1 = right; dy -1 =
// forward (it's above the box), 1 = back; 0 where that axis is fine.
func driftDir(x, y int, box image.Rectangle) (dx, dy int) {
	switch {
	case x < box.Min.X:
		dx = -1
	case x > box.Max.X:
		dx = 1
	}
	switch {
	case y < box.Min.Y:
		dy = -1
	case y > box.Max.Y:
		dy = 1
	}
	return
}
