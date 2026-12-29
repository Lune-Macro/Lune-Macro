package engine

import (
	"testing"
	"time"
)

func TestHoneyTrack(t *testing.T) {
	var h honeyTrack
	t0 := time.Date(2026, 12, 28, 19, 0, 0, 0, time.UTC)
	h.reset(1_000_000_000, t0)
	if cur, _, ch := h.note(1_000_000_000, t0); cur != 1_000_000_000 || !ch {
		t.Fatal("first read")
	}
	// an hour later, +100M: shown, rate 100M/hr
	if cur, rate, ch := h.note(1_100_000_000, t0.Add(time.Hour)); cur != 1_100_000_000 || rate != 100_000_000 || !ch {
		t.Fatalf("normal read: %d %d %v", cur, rate, ch)
	}
	// OCR adds a digit (11B): held back
	if cur, _, ch := h.note(11_000_000_000, t0.Add(time.Hour+10*time.Second)); cur != 1_100_000_000 || ch {
		t.Fatalf("misread shown: %d", cur)
	}
	// next read is normal again: shown, the misread is forgotten
	if cur, _, _ := h.note(1_100_500_000, t0.Add(time.Hour+20*time.Second)); cur != 1_100_500_000 {
		t.Fatalf("back to normal: %d", cur)
	}
	// a real big drop (spent on gear) read twice: accepted on the second
	h.note(200_000_000, t0.Add(2*time.Hour))
	if cur, _, _ := h.note(200_100_000, t0.Add(2*time.Hour+10*time.Second)); cur != 200_100_000 {
		t.Fatalf("confirmed drop: %d", cur)
	}
	// unreadable: keeps the last number
	if cur, _, ch := h.note(0, t0.Add(3*time.Hour)); cur != 200_100_000 || ch {
		t.Fatal("unreadable changed it")
	}
	// start unknown: counts from the first good read
	var g honeyTrack
	g.reset(0, t0)
	g.note(500, t0)
	if _, rate, _ := g.note(1500, t0.Add(time.Hour)); rate != 1000 {
		t.Fatalf("rate from first read: %d", rate)
	}
}
