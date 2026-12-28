package docstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	s := Store{Dir: t.TempDir(), Prefix: "p"}
	a, err := s.Save("", " Main ", json.RawMessage(`{"x":1}`))
	if err != nil || a.Name != "Main" {
		t.Fatal(err, a.Name)
	}
	if _, err := s.Save("", "bad", json.RawMessage(`{`)); err == nil {
		t.Fatal("invalid json must fail")
	}
	time.Sleep(2 * time.Millisecond)
	b, _ := s.Duplicate(a.ID)
	time.Sleep(2 * time.Millisecond)
	s.Use(a.ID)
	l, _ := s.List()
	if len(l) != 2 || l[0].ID != a.ID || b.Name != "Main (copy)" {
		t.Fatalf("%+v", l)
	}
	os.WriteFile(filepath.Join(s.Dir, "pzzzzzzzz.json"), []byte("{oops"), 0o644)
	if l, _ = s.List(); len(l) != 2 {
		t.Fatal("damaged docs are skipped")
	}
	if _, err := s.Load("../x"); err == nil {
		t.Fatal("bad id")
	}
	if _, err := s.Load("t1234567"); err == nil {
		t.Fatal("wrong prefix")
	}
}
