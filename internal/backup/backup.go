// Package backup zips Lune's data folder (settings, hives, gear, profiles, themes, custom icons)
// and restores it. Restores always take a safety backup of the current data first.
package backup

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// What gets backed up (relative to the data folder).
var Include = []string{"config.json", "hives", "gear", "profiles", "themes", "tracker", "custom-bee-icons", "custom-gear-icons"}

const Keep = 15 // automatic + manual backups kept in the backups folder

type Info struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
}

// Create writes a zip of the data folder to dest (a file path).
func Create(dataDir, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	files := 0
	for _, inc := range Include {
		root := filepath.Join(dataDir, inc)
		filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
			if err != nil || fi.IsDir() || strings.HasSuffix(p, ".tmp") || fi.Size() > 20<<20 {
				return nil
			}
			rel, _ := filepath.Rel(dataDir, p)
			w, err := zw.Create(filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			src, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer src.Close()
			_, err = io.Copy(w, src)
			if err == nil {
				files++
			}
			return err
		})
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	f.Close()
	if files == 0 {
		os.Remove(tmp)
		return errors.New("there's nothing to back up yet")
	}
	return os.Rename(tmp, dest)
}

// NewName gives a timestamped backup file name.
func NewName(kind string) string {
	return fmt.Sprintf("lune-%s-%s.zip", kind, time.Now().Format("2006-01-02_15-04-05"))
}

// List returns backups in dir, newest first.
func List(dir string) []Info {
	es, _ := os.ReadDir(dir)
	out := []Info{}
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Info{e.Name(), filepath.Join(dir, e.Name()), fi.ModTime(), fi.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out
}

// Prune keeps the newest Keep backups.
func Prune(dir string) {
	for i, b := range List(dir) {
		if i >= Keep {
			os.Remove(b.Path)
		}
	}
}

// AutoDue reports whether the newest automatic backup is older than a day.
func AutoDue(dir string) bool {
	for _, b := range List(dir) {
		if strings.HasPrefix(b.Name, "lune-auto-") {
			return time.Since(b.Created) > 24*time.Hour
		}
	}
	return true
}

// Restore replaces the backed-up parts of dataDir with the zip's contents.
// The zip is checked first; nothing is touched if it isn't a Lune backup.
func Restore(zipPath, dataDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("that file isn't a readable backup (zip)")
	}
	defer zr.Close()
	ok := false
	for _, f := range zr.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(name, "../") || filepath.IsAbs(f.Name) || strings.Contains(name, ":") {
			return errors.New("backup contains unsafe paths")
		}
		if allowed(name) {
			ok = true
		}
	}
	if !ok {
		return errors.New("that zip doesn't contain Lune data")
	}
	for _, inc := range Include { // clear what the backup replaces, so deleted hives don't linger
		if has(zr.File, inc) {
			os.RemoveAll(filepath.Join(dataDir, inc))
		}
	}
	for _, f := range zr.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if f.FileInfo().IsDir() || !allowed(name) {
			continue
		}
		dst := filepath.Join(dataDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dst)
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(src, 50<<20))
		src.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func allowed(name string) bool {
	for _, inc := range Include {
		if name == inc || strings.HasPrefix(name, inc+"/") {
			return true
		}
	}
	return false
}

func has(fs []*zip.File, inc string) bool {
	for _, f := range fs {
		n := filepath.ToSlash(filepath.Clean(f.Name))
		if n == inc || strings.HasPrefix(n, inc+"/") {
			return true
		}
	}
	return false
}
