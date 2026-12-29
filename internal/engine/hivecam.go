package engine

import (
	"fmt"
	"image"
	"strings"

	"lune/internal/vision"
)

// hiveFacing works out which of 8 views (view i = i presses of rotate-right from the start) faces
// the hive. It returns that view, a log line, and whether it is sure.
func hiveFacing(views []*image.RGBA, offY int) (face int, info string, ok bool) {
	n := len(views)
	pressed := make([]float64, n) // bottom quarter in hive orange: camera pressed into the hive
	comb := make([]float64, n)    // lit honeycomb in the middle: looking at the hive
	for i, v := range views {
		r := v.Bounds()
		w, h := r.Dx(), r.Dy()
		pressed[i] = vision.HiveOrangeShare(v, image.Rect(r.Min.X, r.Min.Y+3*h/4, r.Max.X, r.Max.Y), 3)
		comb[i] = vision.AmberShare(v, image.Rect(r.Min.X+w/3, r.Min.Y+min(offY+130, h/5), r.Min.X+2*w/3, r.Min.Y+3*h/4), 3)
	}
	pct := func(l []float64) string {
		s := make([]string, len(l))
		for i, x := range l {
			s[i] = fmt.Sprintf("%.0f", x*100)
		}
		return strings.Join(s, " ")
	}
	info = fmt.Sprintf("Hive camera: pressed-into-hive %% per view [%s], honeycomb %% [%s]", pct(pressed), pct(comb))
	at := func(l []float64, i int) float64 { return l[((i%n)+n)%n] }

	// 1) the view pressed into the hive; the hive is straight behind it
	best := 0
	for i := range pressed {
		if pressed[i] > pressed[best] {
			best = i
		}
	}
	rival := 0.0 // strongest view that isn't the best or right next to it
	for i := range pressed {
		if d := (i - best + n) % n; d > 1 && d < n-1 {
			rival = max(rival, pressed[i])
		}
	}
	if pressed[best] >= 0.25 && pressed[best] >= 2.5*rival+0.05 {
		face = (best + n/2) % n
		return face, info + fmt.Sprintf(". Pressed into the hive at view %d, so the hive is at view %d", best, face), true
	}

	// 2) camera too far out to touch the hive: face the view with the most honeycomb
	smooth := func(i int) float64 { return at(comb, i-1) + 2*at(comb, i) + at(comb, i+1) }
	best = 0
	for i := range comb {
		if smooth(i) > smooth(best) {
			best = i
		}
	}
	if comb[best] >= 0.02 && smooth(best) >= 2*smooth(best+n/2)+0.02 {
		return best, info + fmt.Sprintf(". Most honeycomb at view %d, facing it", best), true
	}
	return 0, info, false
}

