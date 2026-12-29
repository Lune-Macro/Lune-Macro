package engine

import (
	"sync"
	"time"
)

// HoneyInfo is the one record of your honey that the dashboard (and anything else) shows. Every
// number in it comes from a reading of the in-game honey counter; nothing is estimated.
type HoneyInfo struct {
	Total   int64   `json:"total"`   // honey on the last good reading (0 = never read)
	Session int64   `json:"session"` // honey made since the session started (can be negative after spending)
	PerSec  float64 `json:"per_sec"` // over the last minute of readings while running; 0 when paused or stopped
	At      int64   `json:"at"`      // when Total was read (unix ms), 0 if never
	State   string  `json:"state"`   // running | paused | stopped
}

// honeyTrack holds HoneyInfo and turns readings into it. A reading that jumps to more than 3× or
// under a third of the last one is held until a second read agrees (within 1%), so an OCR slip (a
// missed or extra digit) never shows. A failed reading (0) never replaces a good one.
type honeyTrack struct {
	mu      sync.Mutex
	total   int64
	at      time.Time
	pending int64
	start   int64 // honey at the start of the session (first good reading)
	state   string
	points  []honeyPoint // accepted readings while running, for the rate
}

type honeyPoint struct {
	t time.Time
	v int64
}

// rateWindow is how far back honey per second looks. Honey arrives in bursts (converting at the
// hive), so a minute keeps one delayed reading from making a spike.
const rateWindow = time.Minute

// restore puts back what was saved when Lune last closed. The session gain is kept for display
// until a new session starts.
func (t *honeyTrack) restore(i HoneyInfo) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i.Total <= 0 {
		return
	}
	t.total, t.at = i.Total, time.UnixMilli(i.At)
	t.start = i.Total - i.Session
	t.state = "stopped"
}

// begin starts a new session: the rate and session gain start over from the next good reading.
func (t *honeyTrack) begin() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.start, t.pending, t.points, t.state = 0, 0, nil, "running"
}

// setState records running / paused / stopped. Pausing or stopping clears the rate window, so the
// rate starts fresh from real readings after a resume.
func (t *honeyTrack) setState(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = s
	if s != "running" {
		t.points = nil
	}
}

// note records a reading (0 = couldn't read) and reports whether the shown record changed.
func (t *honeyTrack) note(h int64, at time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if h <= 0 {
		return false
	}
	if last := t.total; last > 0 && (h > last*3 || h < last/3) {
		if !(t.pending > 0 && abs64(h-t.pending)*100 <= t.pending) {
			t.pending = h
			return false
		}
	}
	changed := h != t.total
	t.total, t.at, t.pending = h, at, 0
	if t.start <= 0 {
		t.start, changed = h, true
	}
	if t.state == "running" {
		t.points = append(t.points, honeyPoint{at, h})
		cut := 0
		for cut < len(t.points)-2 && at.Sub(t.points[cut+1].t) >= rateWindow {
			cut++ // keep one point at or before the window's start
		}
		t.points = t.points[cut:]
		changed = true // the rate moves even when honey doesn't
	}
	return changed
}

// info is the current record.
func (t *honeyTrack) info() HoneyInfo {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := HoneyInfo{Total: t.total, State: t.state}
	if i.State == "" {
		i.State = "stopped"
	}
	if !t.at.IsZero() && t.total > 0 {
		i.At = t.at.UnixMilli()
	}
	if t.start > 0 && t.total > 0 {
		i.Session = t.total - t.start
	}
	if t.state == "running" && len(t.points) >= 2 {
		a, b := t.points[0], t.points[len(t.points)-1]
		if dt := b.t.Sub(a.t).Seconds(); dt >= 5 && b.v > a.v { // too short a span says nothing; spending isn't negative income
			i.PerSec = float64(b.v-a.v) / dt
		}
	}
	return i
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
