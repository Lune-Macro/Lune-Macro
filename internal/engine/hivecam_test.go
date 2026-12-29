package engine

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func loadRGBA(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(im.Bounds())
	draw.Draw(out, out.Bounds(), im, im.Bounds().Min, draw.Src)
	return out
}

// Real 8-view sweeps from a player's PC (Lune's hive-camera debug montages). In each, one view is
// pressed into the hive (solid orange) and the opposite view looks straight at the honeycomb.
func TestHiveFacingRealSweeps(t *testing.T) {
	want := map[string]int{ // view that faces the hive, checked by eye
		"153616": 0, // view 4 pressed into the hive
		"154857": 4, // view 0 pressed into the hive
		"170550": 0,
		"172338": 0,
		"172401": 0,
	}
	for name, face := range want {
		views := make([]*image.RGBA, 8)
		for i := range views {
			views[i] = loadRGBA(t, fmt.Sprintf("testdata/hivecam/%s-%d.png", name, i))
		}
		got, info, ok := hiveFacing(views, 0)
		t.Log(name, info)
		if !ok || got != face {
			t.Errorf("%s: faced view %d (ok=%v), want %d", name, got, ok, face)
		}
		// starting from any other camera angle gives the same hive direction
		for start := 1; start < 8; start++ {
			rot := append(append([]*image.RGBA{}, views[start:]...), views[:start]...)
			g, _, ok := hiveFacing(rot, 0)
			if !ok || (g+start)%8 != face {
				t.Errorf("%s from view %d: faced %d, want %d", name, start, (g+start)%8, face)
			}
		}
	}
}

// No hive anywhere (plain field views): it must not guess.
func TestHiveFacingUnsure(t *testing.T) {
	views := make([]*image.RGBA, 8)
	for i := range views {
		im := image.NewRGBA(image.Rect(0, 0, 200, 110))
		draw.Draw(im, im.Bounds(), &image.Uniform{C: image.White}, image.Point{}, draw.Src)
		views[i] = im
	}
	if _, _, ok := hiveFacing(views, 0); ok {
		t.Fatal("claimed to find the hive in blank views")
	}
}
