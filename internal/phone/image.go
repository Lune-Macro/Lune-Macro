package phone

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

const maxImage = 450_000

func dataURL(img image.Image) string {
	if img == nil {
		return ""
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return ""
	}
	if b.Dx() <= 420 && b.Dy() <= 200 {
		var buf bytes.Buffer
		if png.Encode(&buf, img) == nil && buf.Len() <= maxImage {
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		}
	}
	for _, side := range []int{1280, 960, 640} {
		w, h := b.Dx(), b.Dy()
		if m := max(w, h); m > side {
			w, h = max(1, w*side/m), max(1, h*side/m)
		}
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, draw.Src, nil)
		for _, q := range []int{80, 60} {
			var buf bytes.Buffer
			if jpeg.Encode(&buf, out, &jpeg.Options{Quality: q}) == nil && buf.Len() <= maxImage {
				return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
			}
		}
	}
	return ""
}

func stdB64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
