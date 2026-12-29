package remote

import (
	"strings"
	"testing"
	"time"
)

func TestParseUsers(t *testing.T) {
	u := ParseUsers("123456789012345678, <@987654321098765432>; abc\n42")
	if len(u) != 3 || !u["123456789012345678"] || !u["987654321098765432"] || !u["42"] || u["abc"] {
		t.Fatalf("%v", u)
	}
	if len(ParseUsers("")) != 0 {
		t.Fatal("empty should allow nobody")
	}
}

func TestFormat(t *testing.T) {
	if Commas(1234567) != "1,234,567" || Commas(-1000) != "-1,000" || Commas(12) != "12" {
		t.Fatal(Commas(1234567), Commas(-1000))
	}
	if Duration(65*time.Minute+3*time.Second) != "1h 05m" || Duration(252*time.Second) != "4m 12s" {
		t.Fatal(Duration(65 * time.Minute))
	}
	h := honeyText(Status{Honey: 2514639817, Session: 39885007, PerSec: 1392576})
	for _, w := range []string{"2,514,639,817", "+39,885,007", "Per hour: 5,013,273,600"} {
		if !strings.Contains(h, w) {
			t.Errorf("missing %q in %q", w, h)
		}
	}
	e := statusEmbed(Status{State: "Running", Field: "Pine Tree", Why: "Spirit Bear quest", Since: time.Now().Add(-90 * time.Second), Honey: 5})
	if e.Title != "Lune is running" || e.Color != colGreen || len(e.Fields) != 3 || e.Fields[0].Value != "Pine Tree (Spirit Bear quest)" {
		t.Fatalf("%+v", e)
	}
	if e := statusEmbed(Status{State: "Ready", Field: "Pine Tree"}); len(e.Fields) != 1 { // only honey
		t.Fatalf("ready should not show a field: %+v", e.Fields)
	}
}

func TestStartNeedsToken(t *testing.T) {
	if _, err := Start("  ", "1", nil, func(string, string) {}); err == nil {
		t.Fatal("no token should fail")
	}
}
