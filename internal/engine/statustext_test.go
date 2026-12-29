package engine

import (
	"testing"
	"time"

	"lune/internal/quests"
)

func TestStatusText(t *testing.T) {
	if clock(116*time.Second) != "01:56" || clock(10*time.Minute) != "10:00" || clock(29*time.Second) != "00:29" || clock(3725*time.Second) != "1:02:05" {
		t.Error("clock", clock(116*time.Second), clock(3725*time.Second))
	}
	if endReason("backpack 95%") != "Bag Limit" || endReason("time limit") != "Time Limit" {
		t.Error("endReason")
	}
	if sizeName(1) != "M" || sizeName(0.5) != "S" {
		t.Error("sizeName")
	}
	if title("walk") != "Walk" || title("upper left") != "Upper left" {
		t.Error("title")
	}
	g := goalLines(quests.Quest{Goals: []quests.Goal{{Text: "Collect 1,000 pollen.", State: quests.Complete}, {Text: "Defeat 5 spiders.", State: quests.Incomplete}}})
	if g != "✅ Collect 1,000 pollen.\n▫️ Defeat 5 spiders." {
		t.Errorf("goalLines %q", g)
	}
}
