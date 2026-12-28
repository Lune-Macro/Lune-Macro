//go:build windows

package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"lune/internal/hive"
)

// HiveCatalogData is everything the Hive Builder needs to draw its menus.
type HiveCatalogData struct {
	Bees      []hive.Kind `json:"bees"`
	Rarities  []string    `json:"rarities"`
	Mutations []string    `json:"mutations"`
	Beequips  []string    `json:"beequips"`
	Slots     int         `json:"slots"`
	Cols      int         `json:"cols"`
	IconsDir  string      `json:"icons_dir"`
}

func luneDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "Lune")
}

func (a *App) hives() hive.Store { return hive.Store{Dir: filepath.Join(luneDir(), "hives")} }

// Optional overrides; the bundled icons live in frontend/bees.
func iconsDir() string { return filepath.Join(luneDir(), "custom-bee-icons") }

func (a *App) HiveCatalog() HiveCatalogData {
	return HiveCatalogData{hive.Catalog, hive.RarityOrder, hive.Mutations, hive.Beequips, hive.Slots, hive.Cols, iconsDir()}
}

func (a *App) HiveList() ([]hive.Meta, error) { return a.hives().List() }

// HiveOpen loads a hive and remembers it as the one to reopen next launch.
func (a *App) HiveOpen(id string) (hive.Hive, error) {
	h, err := a.hives().Load(id)
	if err == nil {
		a.hives().SetLast(id)
	}
	return h, err
}

// HiveStart returns the hive to show at launch: the last opened one, else the newest, else a new empty one.
func (a *App) HiveStart() (hive.Hive, error) {
	st := a.hives()
	if id := st.Last(); id != "" {
		return a.HiveOpen(id)
	}
	if list, _ := st.List(); len(list) > 0 {
		return a.HiveOpen(list[0].ID)
	}
	h, err := st.New("My hive")
	if err == nil {
		st.SetLast(h.ID)
	}
	return h, err
}

func (a *App) HiveSave(h hive.Hive) (hive.Hive, error) { return a.hives().Save(h) }

func (a *App) HiveNew(name string) (hive.Hive, error) {
	h, err := a.hives().New(name)
	if err == nil {
		a.hives().SetLast(h.ID)
	}
	return h, err
}

func (a *App) HiveRename(id, name string) (hive.Hive, error) { return a.hives().Rename(id, name) }

func (a *App) HiveDuplicate(id string) (hive.Hive, error) {
	h, err := a.hives().Duplicate(id)
	if err == nil {
		a.hives().SetLast(h.ID)
	}
	return h, err
}

func (a *App) HiveDelete(id string) error { return a.hives().Delete(id) }

// HiveIcons returns custom override icons (custom-bee-icons\<Bee name>.png/.webp/.jpg) as data URLs.
func (a *App) HiveIcons() map[string]string {
	out := map[string]string{}
	dir := iconsDir()
	os.MkdirAll(dir, 0o755)
	entries, _ := os.ReadDir(dir)
	mime := map[string]string{".png": "image/png", ".webp": "image/webp", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		m, ok := mime[ext]
		if e.IsDir() || !ok {
			continue
		}
		k, ok := hive.Lookup(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || len(data) > 2<<20 {
			continue
		}
		out[k.Name] = "data:" + m + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	return out
}

func (a *App) HiveOpenIconsFolder() {
	os.MkdirAll(iconsDir(), 0o755)
	exec.Command("explorer", iconsDir()).Start()
}
