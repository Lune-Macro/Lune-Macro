package engine

import (
	"sync"
	"time"
)

type HoneyInfo struct {
	Total   int64   `json:"total"`
	Session int64   `json:"session"`
	PerSec  float64 `json:"per_sec"`
	At      int64   `json:"at"`
	State   string  `json:"state"`
}

type honeyTrack struct {
	mu      sync.Mutex
	total   int64
	at      time.Time
	pending int64
	start   int64
	state   string
	points  []honeyPoint
}

type honeyPoint struct {
	t time.Time
	v int64
}

const rateWindow = time.Minute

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

func (t *honeyTrack) begin() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.start, t.pending, t.points, t.state = 0, 0, nil, "running"
}

func (t *honeyTrack) setState(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = s
	if s != "running" {
		t.points = nil
	}
}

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
			cut++
		}
		t.points = t.points[cut:]
		changed = true
	}
	return changed
}

func (t *honeyTrack) noteIdle(h int64, at time.Time) bool {
	t.mu.Lock()
	start, total := t.start, t.total
	t.mu.Unlock()
	if !t.note(h, at) {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if start <= 0 {
		t.start = 0
	} else {
		t.start = start + t.total - total
	}
	return true
}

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
		if dt := b.t.Sub(a.t).Seconds(); dt >= 5 && b.v > a.v {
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
