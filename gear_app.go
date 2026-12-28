//go:build windows

package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"lune/internal/gear"
)

func (a *App) gears() gear.Store { return gear.Store{Dir: filepath.Join(luneDir(), "gear")} }
func gearIconsDir() string       { return filepath.Join(luneDir(), "custom-gear-icons") }

type GearCatalogData struct {
	*gear.Catalog
	IconsDir string `json:"icons_dir"`
}

func (a *App) GearCatalog() GearCatalogData                     { return GearCatalogData{gear.Load(), gearIconsDir()} }
func (a *App) GearList() ([]gear.Meta, error)                   { return a.gears().List() }
func (a *App) GearSave(p gear.Profile) (gear.Profile, error)    { return a.gears().Save(p) }
func (a *App) GearRename(id, name string) (gear.Profile, error) { return a.gears().Rename(id, name) }
func (a *App) GearDelete(id string) error                       { return a.gears().Delete(id) }

func (a *App) GearOpen(id string) (gear.Profile, error) {
	p, err := a.gears().Load(id)
	if err == nil {
		a.gears().SetLast(id)
	}
	return p, err
}

func (a *App) GearStart() (gear.Profile, error) {
	st := a.gears()
	if id := st.Last(); id != "" {
		return a.GearOpen(id)
	}
	if l, _ := st.List(); len(l) > 0 {
		return a.GearOpen(l[0].ID)
	}
	p, err := st.New("My gear")
	if err == nil {
		st.SetLast(p.ID)
	}
	return p, err
}

func (a *App) GearNew(name string) (gear.Profile, error) {
	p, err := a.gears().New(name)
	if err == nil {
		a.gears().SetLast(p.ID)
	}
	return p, err
}

func (a *App) GearDuplicate(id string) (gear.Profile, error) {
	p, err := a.gears().Duplicate(id)
	if err == nil {
		a.gears().SetLast(p.ID)
	}
	return p, err
}

// GearIcons returns custom icons from custom-gear-icons (file named by item name or id), keyed by item id.
func (a *App) GearIcons() map[string]string {
	out := map[string]string{}
	dir := gearIconsDir()
	os.MkdirAll(dir, 0o755)
	byName := map[string]string{}
	for _, it := range gear.Load().Items {
		byName[strings.ToLower(it.Name)] = it.ID
		byName[it.ID] = it.ID
	}
	mime := map[string]string{".png": "image/png", ".webp": "image/webp", ".jpg": "image/jpeg", ".jpeg": "image/jpeg"}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		m, ok := mime[ext]
		if e.IsDir() || !ok {
			continue
		}
		id, ok := byName[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))]
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || len(data) > 2<<20 {
			continue
		}
		out[id] = "data:" + m + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	return out
}

func (a *App) GearOpenIconsFolder() {
	os.MkdirAll(gearIconsDir(), 0o755)
	exec.Command("explorer", gearIconsDir()).Start()
}
