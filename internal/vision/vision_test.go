package vision

import (
	"image"
	"image/color"
	"testing"

	"lune/internal/natro"
)

func paste(dst *image.RGBA, src *image.NRGBA, at image.Point, bg color.RGBA) {
	for y := 0; y < src.Bounds().Dy(); y++ {
		for x := 0; x < src.Bounds().Dx(); x++ {
			c := src.NRGBAAt(x, y)
			if c.A == 0 {
				dst.SetRGBA(at.X+x, at.Y+y, bg)
				continue
			}
			dst.SetRGBA(at.X+x, at.Y+y, color.RGBA{c.R, c.G, c.B, 255})
		}
	}
}

func TestFindNatroImages(t *testing.T) {
	for _, name := range []string{"makehoney", "e_button", "colhey", "redcannon", "collectpollen", "toppollen"} {
		img, err := natro.Image(name)
		if err != nil {
			t.Fatal(err)
		}
		h := image.NewRGBA(image.Rect(0, 0, 400, 200))
		bg := color.RGBA{40, 90, 30, 255}
		for i := range h.Pix {
			h.Pix[i] = []uint8{bg.R, bg.G, bg.B, 255}[i%4]
		}
		at := image.Pt(123, 77)
		paste(h, img, at, bg)
		p, ok := Find(h, MustLoad(name), image.Rectangle{}, 2)
		if !ok || p != at {
			t.Errorf("%s: found=%v at %v, want %v", name, ok, p, at)
		}
		if Has(h, MustLoad(name), image.Rect(0, 0, 100, 60), 2) {
			t.Errorf("%s: found outside the region", name)
		}
	}
}

func TestCountHiveColor(t *testing.T) {
	h := image.NewRGBA(image.Rect(0, 0, 100, 40))
	for y := 10; y < 20; y++ {
		for x := 0; x < 50; x++ {
			h.SetRGBA(x, y, color.RGBA{0xd2, 0x8f, 0x0c, 255})
		}
	}
	n := MustLoad("hive.day")
	got := Count(h, n, image.Rectangle{}, 4, 0)
	want := (50 - 22 + 1) * (10 - 4 + 1)
	if got != want {
		t.Fatalf("count = %d, want %d", got, want)
	}
	if Count(h, n, image.Rectangle{}, 4, 10) != 10 {
		t.Fatal("limit ignored")
	}
}

func TestBackpack(t *testing.T) {
	cases := []struct {
		c    uint32
		want int
	}{
		{0x41FF86 - 0x000006, 0}, // empty bar colour area
		{0xF70017, 100},
		{0x6A_C6_6E, 50},
		{0xD0_40_35, 90},
	}
	for _, c := range cases {
		got := BackpackPercent(uint8(c.c>>16), uint8(c.c>>8), uint8(c.c))
		if got != c.want {
			t.Errorf("%06X: %d, want %d", c.c, got, c.want)
		}
	}
	var f Filter
	for _, v := range []int{90, 90, 90, 0, 90, 90} {
		f.Add(v)
	}
	if got := f.Add(90); got != 75 && got != 90 {
		t.Fatalf("filter = %d", got)
	}
}
