package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHoneyLifecycle(t *testing.T) {
	var h honeyTrack
	t0 := time.Date(2026, 12, 28, 19, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

	h.begin()
	if !h.note(1_472_534_518, at(0)) {
		t.Fatal("first reading not shown")
	}
	if i := h.info(); i.Total != 1_472_534_518 || i.Session != 0 || i.State != "running" || i.PerSec != 0 {
		t.Fatalf("after start: %+v", i)
	}
	for s := 3; s <= 30; s += 3 {
		h.note(1_472_534_518+int64(s)*1000, at(s))
	}
	i := h.info()
	if i.Total != 1_472_564_518 || i.Session != 30_000 {
		t.Fatalf("gathering: %+v", i)
	}
	if i.PerSec < 990 || i.PerSec > 1010 {
		t.Fatalf("rate %v, want ~1000", i.PerSec)
	}
	for s := 33; s <= 100; s += 3 {
		h.note(1_472_564_518, at(s))
	}
	if r := h.info().PerSec; r != 0 {
		t.Fatalf("no gain for a minute: rate %v", r)
	}
	h.note(1_472_624_518, at(103))
	if r := h.info().PerSec; r < 900 || r > 1100 {
		t.Fatalf("burst rate %v, want ~1000 (60k over the minute)", r)
	}
	if h.note(0, at(106)) || h.info().Total != 1_472_624_518 {
		t.Fatal("failed reading changed it")
	}
	if h.note(14_726_245_180, at(109)) || h.info().Total != 1_472_624_518 {
		t.Fatal("misread shown")
	}
	h.note(1_472_630_000, at(112))
	if h.info().Total != 1_472_630_000 {
		t.Fatal("normal read after misread")
	}
	h.setState("paused")
	if i := h.info(); i.State != "paused" || i.PerSec != 0 || i.Total != 1_472_630_000 {
		t.Fatalf("paused: %+v", i)
	}
	h.setState("running")
	h.note(1_472_630_000, at(200))
	if h.info().PerSec != 0 {
		t.Fatal("rate carried over the pause")
	}
	h.note(1_472_640_000, at(210))
	if r := h.info().PerSec; r != 1000 {
		t.Fatalf("after resume rate %v", r)
	}
	h.setState("stopped")
	if i := h.info(); i.Total != 1_472_640_000 || i.PerSec != 0 || i.State != "stopped" || i.Session != 105_482 {
		t.Fatalf("stopped: %+v", i)
	}
	h.note(1_472_641_000, at(211))
	if h.info().PerSec != 0 {
		t.Fatal("rate after stop")
	}
	h.begin()
	h.note(1_472_641_000, at(300))
	h.note(200_000_000, at(303))
	h.note(200_100_000, at(306))
	if h.info().Total != 200_100_000 {
		t.Fatalf("confirmed drop: %d", h.info().Total)
	}
	if h.info().PerSec != 0 {
		t.Fatal("spending made a rate")
	}
}

func TestHoneySaveRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "honey.json")
	var h honeyTrack
	h.begin()
	h.note(1_000_000_000, time.Now())
	h.note(1_472_534_518, time.Now())
	h.setState("stopped")
	if err := SaveHoney(path, h.info(), 1); err != nil {
		t.Fatal(err)
	}
	if err := SaveHoney(path, HoneyInfo{Total: 0}, 2); err != nil {
		t.Fatal(err)
	}
	got, ok := LoadHoney(path)
	if !ok || got.Total != 1_472_534_518 || got.Session != 472_534_518 || got.State != "stopped" || got.PerSec != 0 {
		t.Fatalf("restored %+v %v", got, ok)
	}
	var fresh honeyTrack
	fresh.restore(got)
	if i := fresh.info(); i.Total != 1_472_534_518 || i.Session != 472_534_518 || i.State != "stopped" {
		t.Fatalf("after reopen %+v", i)
	}
	fresh.begin()
	fresh.note(1_472_600_000, time.Now())
	if i := fresh.info(); i.Session != 0 || i.Total != 1_472_600_000 {
		t.Fatalf("new session %+v", i)
	}
	os.WriteFile(path, []byte("{oops"), 0o644)
	if _, ok := LoadHoney(path); ok {
		t.Fatal("broken file loaded")
	}
}

func TestHoneyIdle(t *testing.T) {
	var h honeyTrack
	now := time.Now()
	if !h.noteIdle(1_000_000, now) || h.info().Total != 1_000_000 || h.info().Session != 0 {
		t.Fatalf("first reading: %+v", h.info())
	}
	h.noteIdle(1_500_000, now)
	if i := h.info(); i.Total != 1_500_000 || i.Session != 0 || i.PerSec != 0 {
		t.Fatalf("made by hand: %+v", i)
	}
	h.begin()
	h.setState("stopped")
	h.noteIdle(1_500_100, now)
	h.setState("running")
	h.note(1_500_200, now)
	h.note(1_600_200, now)
	if i := h.info(); i.Session != 100_000 {
		t.Fatalf("session: %+v", i)
	}
	h.setState("stopped")
	h.noteIdle(1_700_200, now)
	if i := h.info(); i.Total != 1_700_200 || i.Session != 100_000 {
		t.Fatalf("after a stop: %+v", i)
	}
	if h.noteIdle(0, now) || h.noteIdle(17_002_000, now) || h.info().Session != 100_000 {
		t.Fatalf("bad readings: %+v", h.info())
	}
	h.setState("paused")
	h.note(1_800_200, now)
	if i := h.info(); i.Total != 1_800_200 || i.PerSec != 0 {
		t.Fatalf("paused: %+v", i)
	}
}
