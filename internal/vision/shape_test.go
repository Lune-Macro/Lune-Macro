package vision

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

// The templates are real screenshot crops, so a template pasted onto another background must be
// found at the right spot, and an empty background must not match.
func TestShapesFindThemselves(t *testing.T) {
	for _, c := range []struct {
		name string
		kind Kind
		bg   color.RGBA
	}{{"pollenlabel", DarkText, color.RGBA{240, 240, 235, 255}}, {"collectpollen", LightText, color.RGBA{100, 150, 250, 255}},
		{"tomakehoney", LightText, color.RGBA{100, 150, 250, 255}}, {"flowerfields", LightText, color.RGBA{100, 150, 250, 255}}} {
		f, _ := screenFS.Open("screens/" + c.name + ".png")
		src, err := decodePNG(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		hay := image.NewRGBA(image.Rect(0, 0, 400, 140))
		draw.Draw(hay, hay.Bounds(), &image.Uniform{c.bg}, image.Point{}, draw.Src)
		if _, sc, ok := FindShape(hay, LoadShape(c.name, c.kind), 0.85); ok {
			t.Fatalf("%s matched an empty background (%.2f)", c.name, sc)
		}
		draw.Draw(hay, src.Bounds().Add(image.Pt(57, 41)), src, src.Bounds().Min, draw.Src)
		p, sc, ok := FindShape(hay, LoadShape(c.name, c.kind), 0.85)
		if !ok || p != image.Pt(57, 41) {
			t.Fatalf("%s: found %v score %.2f", c.name, p, sc)
		}
	}
}

func TestBannerAndAmber(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 40))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{101, 150, 250, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(10, 15, 80, 22), &image.Uniform{color.RGBA{240, 245, 245, 255}}, image.Point{}, draw.Src)
	if !HasBanner(img, img.Bounds()) {
		t.Fatal("banner not seen")
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{248, 200, 0, 255}}, image.Point{}, draw.Src)
	if HasBanner(img, img.Bounds()) || AmberShare(img, img.Bounds(), 1) != 1 {
		t.Fatal("honeycomb colour misread")
	}
	if !Amber(252, 192, 0) || Amber(204, 132, 0) { // lit honeycomb counts, the darker wall beside a hive doesn't
		t.Fatal("honeycomb vs wall")
	}
	if Amber(170, 140, 30) { // the yellow hive-bay walls aren't honeycomb
		t.Fatal("wall counted as honeycomb")
	}
}
