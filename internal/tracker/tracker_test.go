package tracker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if v, err := s.Load("kill"); err != nil || v != "{}" {
		t.Fatal(v, err)
	}
	if err := s.Save("kill", `{"a":1}`); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Load("kill"); v != `{"a":1}` {
		t.Fatal(v)
	}
	if s.Save("nope", "{}") == nil || s.Save("kill", "{") == nil {
		t.Fatal("bad name / bad json must fail")
	}
	os.WriteFile(filepath.Join(s.Dir, "collect.json"), []byte("{oops"), 0o644)
	v, err := s.Load("collect")
	if err == nil || v != "{}" {
		t.Fatal("damaged file must return {} and an error")
	}
	if m, _ := filepath.Glob(filepath.Join(s.Dir, "collect.corrupt-*.json")); len(m) != 1 {
		t.Fatal("damaged file must be kept")
	}
}
