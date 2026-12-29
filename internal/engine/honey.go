package engine

import (
	"sync"
	"time"
)

// honeyTrack holds the latest honey reading for the dashboard. A reading that jumps to more than
// 3× or under a third of the last one is held until a second read agrees (within 1%), so an OCR
// slip (a missed or extra digit) never shows.
type honeyTrack struct {
	mu      sync.Mutex
	now     int64     // latest honey on record (kept after a stop)
	pending int64     // a big jump waiting for a second read
	start   int64     // honey when the run started (or the first good read)
	from    time.Time // when the run started
}

func (t *honeyTrack) reset(start int64, from time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now, t.pending, t.start, t.from = 0, 0, start, from
}

// note records a reading (0 = couldn't read). It returns the honey on record, the honey per hour
// since the start, and whether the record changed.
func (t *honeyTrack) note(h int64, at time.Time) (cur, rate int64, changed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if h > 0 {
		last := t.now
		jump := last > 0 && (h > last*3 || h < last/3)
		if jump && !(t.pending > 0 && abs64(h-t.pending)*100 <= t.pending) {
			t.pending = h
		} else {
			t.now, t.pending, changed = h, 0, true
			if t.start <= 0 {
				t.start = h
			}
		}
	}
	if hrs := at.Sub(t.from).Hours(); t.start > 0 && hrs > 0.01 && t.now >= t.start {
		rate = int64(float64(t.now-t.start) / hrs)
	}
	return t.now, rate, changed
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
