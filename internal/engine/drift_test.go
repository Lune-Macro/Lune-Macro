package engine

import (
	"image"
	"image/color"
	"testing"
)

func paint(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func TestLocateSaturatorPicksTheMiddleOne(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1100, 660))
	paint(img, img.Bounds(), color.RGBA{60, 140, 50, 255})
	blue := color.RGBA{10, 220, 250, 255}            // within 50 of #01d8ff
	paint(img, image.Rect(30, 30, 45, 46), blue)     // far corner
	paint(img, image.Rect(600, 350, 615, 366), blue) // near the middle
	p, ok := locateSaturator(img)
	if !ok || p.X < 590 || p.X > 610 || p.Y < 340 || p.Y > 360 {
		t.Fatalf("got %v %v, want the one near the middle", p, ok)
	}
	paint(img, image.Rect(600, 350, 615, 366), color.RGBA{60, 140, 50, 255})
	if p, ok = locateSaturator(img); !ok || p.X > 40 {
		t.Fatalf("got %v %v, want the corner one", p, ok)
	}
	paint(img, image.Rect(30, 30, 45, 46), color.RGBA{60, 140, 50, 255})
	if _, ok = locateSaturator(img); ok {
		t.Fatal("found a saturator in an empty field")
	}
}

func TestDriftDir(t *testing.T) {
	box := driftBox(2140, 2140) // 1000..1138
	for _, c := range []struct{ x, y, dx, dy int }{
		{1050, 1050, 0, 0}, {500, 1050, -1, 0}, {1500, 1050, 1, 0}, {1050, 100, 0, -1}, {1050, 2000, 0, 1}, {10, 10, -1, -1},
	} {
		if dx, dy := driftDir(c.x, c.y, box); dx != c.dx || dy != c.dy {
			t.Errorf("(%d,%d): got %d,%d want %d,%d", c.x, c.y, dx, dy, c.dx, c.dy)
		}
	}
}
