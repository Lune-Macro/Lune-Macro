// Package natro holds the field paths, gather patterns, field defaults and screen images
// that Lune reuses from Natro Macro (https://github.com/NatroTeam/NatroMacro, GPL-3.0).
// The files in data/ are Natro's, unchanged; see data/UPSTREAM.txt for the version.
package natro

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"path"
	"sort"
	"strings"
)

//go:embed data
var data embed.FS

// FieldDefault is Natro's recommended setup for one field.
type FieldDefault struct {
	Pattern   string  `json:"pattern"`
	Size      string  `json:"size"`
	Width     float64 `json:"width"`  // pattern repetitions
	Camera    string  `json:"camera"` // None | Left | Right
	Turns     float64 `json:"turns"`
	Sprinkler string  `json:"sprinkler"` // Center, Upper Left, Right...
	Distance  float64 `json:"distance"`  // 1-10
	Percent   float64 `json:"percent"`
	Minutes   float64 `json:"gathertime"`
	Convert   string  `json:"convert"` // Walk | Rejoin...
	ShiftLock float64 `json:"shiftlock"`
	InvertFB  float64 `json:"invertFB"`
	InvertLR  float64 `json:"invertLR"`
}

var defaults map[string]FieldDefault

func init() {
	b, err := data.ReadFile("data/fielddefaults.json")
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, &defaults); err != nil {
		panic(err)
	}
}

// Fields lists every field that has paths, in Natro's order of names.
func Fields() []string {
	out := make([]string, 0, len(defaults))
	for k := range defaults {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Default returns Natro's defaults for a field (case-insensitive).
func Default(field string) (FieldDefault, bool) {
	for k, v := range defaults {
		if strings.EqualFold(k, field) {
			return v, true
		}
	}
	return FieldDefault{}, false
}

func key(field string) string { return strings.ToLower(strings.ReplaceAll(field, " ", "")) }

// Path returns a path script: kind "gtf" (hive → field) or "wf" (field → hive).
func Path(kind, field string) (string, error) {
	b, err := data.ReadFile("data/paths/" + kind + "-" + key(field) + ".ahk")
	if err != nil {
		return "", fmt.Errorf("no %s path for %s", kind, field)
	}
	return strings.TrimPrefix(string(b), "\ufeff"), nil
}

// Patterns lists the gather pattern names.
func Patterns() []string {
	ents, _ := data.ReadDir("data/patterns")
	var out []string
	for _, e := range ents {
		out = append(out, strings.TrimSuffix(e.Name(), ".ahk"))
	}
	return out
}

// Pattern returns a gather pattern script (case-insensitive name).
func Pattern(name string) (string, error) {
	for _, p := range Patterns() {
		if strings.EqualFold(p, name) {
			b, err := data.ReadFile("data/patterns/" + p + ".ahk")
			return string(b), err
		}
	}
	return "", fmt.Errorf("no pattern called %s", name)
}

// Image decodes one of Natro's screen images (for example "makehoney" or "hive.day").
func Image(name string) (*image.NRGBA, error) {
	b, err := data.ReadFile(path.Join("data/img", name+".png"))
	if err != nil {
		return nil, fmt.Errorf("no image %s", name)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out, nil
}

// Images lists image names starting with prefix (for example "hive." for all hive colors).
func Images(prefix string) []string {
	ents, _ := data.ReadDir("data/img")
	var out []string
	for _, e := range ents {
		n := strings.TrimSuffix(e.Name(), ".png")
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	return out
}
