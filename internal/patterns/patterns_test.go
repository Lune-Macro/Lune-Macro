package patterns

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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
