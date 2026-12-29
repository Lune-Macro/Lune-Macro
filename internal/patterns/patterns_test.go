package patterns

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"lune/internal/ahk"
	"lune/internal/natro"
)

func TestImport(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(src), 0o644)
		return p
	}
	// a copy of a built-in pattern is a duplicate
	snake, _ := natro.Pattern("Snake")
	if name, err := Import(write("MySnake.ahk", snake)); !errors.Is(err, ErrDuplicate) || name != "Snake" {
		t.Fatalf("duplicate not caught: %s %v", name, err)
	}
	// a new pattern imports and shows up
	src := "loop reps {\n\tsend \"{\" TCFBKey \" down}\"\n\tWalk(5 * size)\n\tsend \"{\" TCFBKey \" up}\"\n}\n"
	name, err := Import(write("Zig Zag!.ahk", src))
	if err != nil || name != "Zig Zag" || !Exists("zig zag") {
		t.Fatalf("import: %q %v", name, err)
	}
	if got, _ := Get("Zig Zag"); got != src {
		t.Fatal("script changed on import")
	}
	if l := List(); !l[len(l)-1].Custom || l[len(l)-1].Name != "Zig Zag" {
		t.Fatalf("list: %+v", l[len(l)-1])
	}
	// importing it again is a duplicate of the custom one
	if n, err := Import(write("again.ahk", src)); !errors.Is(err, ErrDuplicate) || n != "Zig Zag" {
		t.Fatalf("custom duplicate: %s %v", n, err)
	}
	// unsupported scripts and endless loops are refused
	if _, err := Import(write("bad.ahk", "MsgBox \"hi\"\n")); err == nil {
		t.Fatal("unknown command accepted")
	}
	if _, err := Import(write("forever.ahk", "loop {\n\tWalk(1)\n}\n")); err == nil {
		t.Fatal("endless loop accepted")
	}
	if err := Delete("Zig Zag"); err != nil || Exists("Zig Zag") {
		t.Fatal("delete failed")
	}
	if Delete("Snake") == nil {
		t.Fatal("deleted a built-in")
	}
}

func TestWantsShiftLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	os.MkdirAll(Dir(), 0o755)
	os.WriteFile(filepath.Join(Dir(), "Kettle.ahk"), []byte("/**\n *  @Settings {\"Name\":\"Pine Tree\",\"Pattern\":\"Kettle\",\"PatternShift\":1,\"PatternSize\":\"M\"}\n**/\nnm_Walk(1, FwdKey)\n"), 0o644)
	os.WriteFile(filepath.Join(Dir(), "Plain.ahk"), []byte("nm_Walk(1, FwdKey) ; \"PatternShift\":1 in a comment far from a header\n"), 0o644)
	if !WantsShiftLock("Kettle") || !WantsShiftLock("kettle") {
		t.Error("Kettle asks for Shift Lock")
	}
	if WantsShiftLock("Plain") || WantsShiftLock("Snake") || WantsShiftLock("nope") {
		t.Error("only patterns with an @Settings header asking for it")
	}
}

type recHost struct{ sends []string }

func (r *recHost) Send(s string) error                               { r.sends = append(r.sends, s); return nil }
func (r *recHost) Walk(float64) error                                { return nil }
func (r *recHost) Sleep(float64) error                               { return nil }
func (r *recHost) SetKeyDelay(float64)                               {}
func (r *recHost) Call(string, []ahk.Value) (ahk.Value, bool, error) { return nil, false, nil }

// Lune's Kettle: digi stops off makes no extra zoom-outs; on makes the original's 4 stops (2 per loop
// pair: diamond-mask and corner stops on loop 1, honey-bee and last stop on loop 2).
func TestKettleDigiStops(t *testing.T) {
	src, err := os.ReadFile("testdata/Kettle.ahk")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ahk.Parse(string(src))
	if err != nil {
		t.Fatal(err)
	}
	count := func(on float64) int {
		h := &recHost{}
		vars := map[string]ahk.Value{"FwdKey": "w", "LeftKey": "a", "BackKey": "s", "RightKey": "d", "RotLeft": ",", "RotRight": ".",
			"RotUp": "pgup", "RotDown": "pgdn", "ZoomOut": "o", "ZoomIn": "i", "digistops": on}
		if err := ahk.NewRunner(h, vars).Run(s); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range h.sends {
			if x == "{o 5}" {
				n++
			}
		}
		return n
	}
	if off, on := count(0), count(1); off != 0 || on != 4 {
		t.Fatalf("zoom-out stops: off=%d on=%d, want 0 and 4", off, on)
	}
}
