package ahk

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHost records actions instead of pressing keys.
type fakeHost struct {
	log   []string
	tiles float64
	ms    float64
	held  map[string]bool
	calls map[string]int
}

func newFake() *fakeHost { return &fakeHost{held: map[string]bool{}, calls: map[string]int{}} }

func (f *fakeHost) Send(s string) error {
	evs, err := ParseSend(s)
	if err != nil {
		return err
	}
	for _, e := range evs {
		switch e.Action {
		case "down":
			f.held[e.Key] = true
		case "up":
			delete(f.held, e.Key)
		}
		f.log = append(f.log, fmt.Sprintf("%s:%s:%d", e.Key, e.Action, e.Count))
	}
	return nil
}
func (f *fakeHost) Walk(t float64) error {
	f.tiles += t
	f.log = append(f.log, fmt.Sprintf("walk %.2f", t))
	return nil
}
func (f *fakeHost) Sleep(ms float64) error { f.ms += ms; return nil }
func (f *fakeHost) SetKeyDelay(float64)    {}
func (f *fakeHost) Call(name string, args []Value) (Value, bool, error) {
	switch name {
	case "nm_gotoramp", "nm_gotocannon":
		f.calls[name]++
		return "", true, nil
	}
	return nil, false, nil
}

func natroVars(extra map[string]Value) map[string]Value {
	v := map[string]Value{
		"FwdKey": "sc011", "LeftKey": "sc01e", "BackKey": "sc01f", "RightKey": "sc020",
		"RotLeft": "sc033", "RotRight": "sc034", "RotUp": "sc149", "RotDown": "sc151",
		"ZoomIn": "sc017", "ZoomOut": "sc018", "SC_E": "sc012", "SC_Space": "sc039", "SC_LShift": "sc02a",
		"TCFBKey": "sc011", "AFCFBKey": "sc01f", "TCLRKey": "sc01e", "AFCLRKey": "sc020",
		"MoveMethod": "Cannon", "HiveSlot": 3.0, "HiveBees": 50.0,
		"size": 1.0, "reps": 2.0, "facingcorner": 0.0,
	}
	for k, x := range extra {
		v[k] = x
	}
	return v
}

func runFile(t *testing.T, path string, vars map[string]Value) *fakeHost {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(string(src))
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	h := newFake()
	if err := NewRunner(h, vars).Run(s); err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	if len(h.held) != 0 {
		t.Errorf("%s: keys still held at the end: %v", filepath.Base(path), h.held)
	}
	return h
}

// Every Natro gather pattern and field path must parse and run, for every hive slot and move method.
func TestNatroFiles(t *testing.T) {
	root := "../natro/data"
	pats, _ := filepath.Glob(root + "/patterns/*.ahk")
	gtf, _ := filepath.Glob(root + "/paths/gtf-*.ahk")
	wf, _ := filepath.Glob(root + "/paths/wf-*.ahk")
	gtq, _ := filepath.Glob(root + "/paths/gtq-*.ahk")
	paths := append(append(gtf, wf...), gtq...) // field and quest-giver paths; collect paths come with later features
	if len(pats) < 10 || len(paths) != 34+7 {
		t.Fatalf("missing Natro files: %d patterns, %d paths", len(pats), len(paths))
	}
	for _, p := range pats {
		for _, size := range []float64{0.25, 1, 2} {
			h := runFile(t, p, natroVars(map[string]Value{"size": size}))
			if !strings.Contains(filepath.Base(p), "Stationary") && h.tiles <= 0 {
				t.Errorf("%s: pattern never walks", filepath.Base(p))
			}
		}
	}
	for _, p := range paths {
		for _, mm := range []string{"Walk", "Cannon"} {
			for slot := 1.0; slot <= 6; slot++ {
				for _, bees := range []float64{10, 50} {
					runFile(t, p, natroVars(map[string]Value{"MoveMethod": mm, "HiveSlot": slot, "HiveBees": bees}))
				}
			}
		}
	}
}

func TestSunflowerPath(t *testing.T) {
	h := runFile(t, "../natro/data/paths/gtf-sunflower.ahk", natroVars(nil))
	if h.calls["nm_gotoramp"] != 1 {
		t.Fatal("expected one ramp walk")
	}
	want := 9 + 6.75 + 29.0
	if h.tiles != want {
		t.Fatalf("tiles = %v, want %v", h.tiles, want)
	}
	joined := strings.Join(h.log, " ")
	if !strings.Contains(joined, "sc034:tap:2") {
		t.Fatalf("expected camera turn right x2, got %s", joined)
	}
}

func TestBranches(t *testing.T) {
	src := `
x := 0
if (MoveMethod = "cannon") {
	x := 1
} else if (HiveBees < 25)
	x := 2
else {
	x := 3
}
switch HiveSlot
{
case 1, 2:
	y := "low"
case 3:
	y := "three"
default:
	y := "high"
}
loop 3
	z := A_Index * 2
loop 2 {
	send "{" FwdKey " down}"
	Walk(5 * size + A_Index)
	send "{" FwdKey " up}"
}
`
	s, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	h := newFake()
	r := NewRunner(h, natroVars(nil))
	if err := r.Run(s); err != nil {
		t.Fatal(err)
	}
	if r.Vars["x"] != 1.0 || r.Vars["y"] != "three" || r.Vars["z"] != 6.0 {
		t.Fatalf("vars: x=%v y=%v z=%v", r.Vars["x"], r.Vars["y"], r.Vars["z"])
	}
	if h.tiles != 6+7 {
		t.Fatalf("tiles = %v", h.tiles)
	}
}

func TestParseSend(t *testing.T) {
	evs, err := ParseSend("{sc033 4}{e down}{e up}{space}a}")
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(evs)
	want := "[{sc033 tap 4} {e down 1} {e up 1} {space tap 1} {a tap 1}]"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if _, err := ParseSend("^{F7}"); err == nil {
		t.Fatal("modifiers should be rejected")
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{"global x", "foo(", "Walk(nope)", "if (x {"} {
		s, err := Parse(src)
		if err == nil {
			err = NewRunner(newFake(), nil).Run(s)
		}
		if err == nil {
			t.Errorf("%q: expected an error", src)
		}
	}
}
