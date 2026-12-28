package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, "config.json"), []byte(`{"v":1}`), 0o644)
	os.MkdirAll(filepath.Join(data, "hives"), 0o755)
	os.WriteFile(filepath.Join(data, "hives", "h1.json"), []byte(`{}`), 0o644)
	os.WriteFile(filepath.Join(data, "unrelated.txt"), []byte(`x`), 0o644)
	bdir := filepath.Join(data, "backups")
	z := filepath.Join(bdir, NewName("manual"))
	if err := Create(data, z); err != nil {
		t.Fatal(err)
	}
	// change things, then restore
	os.WriteFile(filepath.Join(data, "config.json"), []byte(`{"v":2}`), 0o644)
	os.WriteFile(filepath.Join(data, "hives", "h2.json"), []byte(`{}`), 0o644)
	if err := Restore(z, data); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(data, "config.json"))
	if string(b) != `{"v":1}` {
		t.Fatal("config not restored")
	}
	if _, err := os.Stat(filepath.Join(data, "hives", "h2.json")); err == nil {
		t.Fatal("hives folder should match the backup")
	}
	if _, err := os.Stat(filepath.Join(data, "unrelated.txt")); err != nil {
		t.Fatal("restore must not touch other files")
	}
	if len(List(bdir)) != 1 || AutoDue(bdir) != true {
		t.Fatal("list/autodue")
	}
}

func TestRejectsBadZips(t *testing.T) {
	d := t.TempDir()
	bad := filepath.Join(d, "evil.zip")
	f, _ := os.Create(bad)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	w.Write([]byte("x"))
	zw.Close()
	f.Close()
	if err := Restore(bad, d); err == nil {
		t.Fatal("path traversal must be rejected")
	}
	other := filepath.Join(d, "other.zip")
	f, _ = os.Create(other)
	zw = zip.NewWriter(f)
	w, _ = zw.Create("readme.txt")
	w.Write([]byte("x"))
	zw.Close()
	f.Close()
	if err := Restore(other, d); err == nil {
		t.Fatal("non-Lune zip must be rejected")
	}
	if err := Create(t.TempDir(), filepath.Join(d, "x.zip")); err == nil {
		t.Fatal("empty backup must fail")
	}
}
