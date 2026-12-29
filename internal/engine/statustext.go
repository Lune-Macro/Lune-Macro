package engine

import (
	"fmt"
	"strings"
	"time"

	"lune/internal/config"
	"lune/internal/quests"
)

// ---------- text helpers ----------

// clock is Natro's mm:ss (or h:mm:ss) for a duration.
func clock(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func sizeName(v float64) string {
	for k, x := range config.PatternSizes {
		if x == v {
			return k
		}
	}
	return fmt.Sprint(v)
}

// endReason turns Lune's stop reason into Natro's words ("Bag Limit", "Time Limit").
func endReason(r string) string {
	switch {
	case strings.HasPrefix(r, "backpack"):
		return "Bag Limit"
	case strings.HasPrefix(r, "time"):
		return "Time Limit"
	case r == "":
		return "Ended"
	}
	return strings.ToUpper(r[:1]) + r[1:]
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// goalLines lists a quest's goals for a Discord message.
func goalLines(q quests.Quest) string {
	var l []string
	for _, g := range q.Goals {
		mark := "▫️"
		if g.State == quests.Complete {
			mark = "✅"
		}
		l = append(l, mark+" "+g.Text)
	}
	return strings.Join(l, "\n")
}
