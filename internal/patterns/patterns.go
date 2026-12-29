// Package patterns lists gather patterns: the built-in ones from Natro Macro plus custom .ahk files
// the user adds to %APPDATA%\Lune\patterns.
package patterns

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"lune/internal/ahk"
	"lune/internal/config"
	"lune/internal/natro"
)

// Info describes one pattern.
type Info struct {
	Name   string `json:"name"`
	Custom bool   `json:"custom"`
}

const maxSize = 256 << 10

func init() { config.PatternExists = Exists }

var shiftRe = regexp.MustCompile(`"PatternShift"\s*:\s*1\b`)

var digiRe = regexp.MustCompile(`(?i)\bdigistops\b`)

// HasDigiStops reports whether a pattern reads Lune's digistops option (stop over Digital Bee
// tokens), so the slot's Digi stops switch is worth showing.
func HasDigiStops(name string) bool {
	src, err := Get(name)
	return err == nil && digiRe.MatchString(src)
}

// WantsShiftLock reports whether a pattern's header asks to be gathered with Shift Lock on
// ("PatternShift":1 in its @Settings line, as Kettle does).
func WantsShiftLock(name string) bool {
	src, err := Get(name)
	if err != nil {
		return false
	}
	head := src
	if i := strings.Index(src, "**/"); i > 0 && i < 4000 {
		head = src[:i]
	} else if len(head) > 4000 {
		head = head[:4000]
	}
	return strings.Contains(head, "@Settings") && shiftRe.MatchString(head)
}

// Dir is where custom patterns live.
func Dir() string { return filepath.Join(config.Dir(), "patterns") }

func customFiles() map[string]string { // lower-case name -> path
	out := map[string]string{}
	ents, _ := os.ReadDir(Dir())
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".ahk") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if isBuiltin(name) {
			continue // a built-in name always means the built-in pattern
		}
		out[strings.ToLower(name)] = filepath.Join(Dir(), e.Name())
	}
	return out
}

func isBuiltin(name string) bool {
	return slices.ContainsFunc(natro.Patterns(), func(p string) bool { return strings.EqualFold(p, name) })
}

// List returns the built-in patterns, then custom ones, each alphabetical.
func List() []Info {
	var out []Info
	for _, p := range natro.Patterns() {
		out = append(out, Info{Name: p})
	}
	var custom []string
	for _, path := range customFiles() {
		custom = append(custom, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	}
	sort.Slice(custom, func(i, j int) bool { return strings.ToLower(custom[i]) < strings.ToLower(custom[j]) })
	for _, c := range custom {
		out = append(out, Info{Name: c, Custom: true})
	}
	return out
}

// Exists reports whether a pattern name is known (case-insensitive).
func Exists(name string) bool {
	if isBuiltin(name) {
		return true
	}
	_, ok := customFiles()[strings.ToLower(name)]
	return ok
}

// Get returns a pattern's script.
func Get(name string) (string, error) {
	if isBuiltin(name) {
		return natro.Pattern(name)
	}
	if p, ok := customFiles()[strings.ToLower(name)]; ok {
		b, err := os.ReadFile(p)
		return string(b), err
	}
	return "", fmt.Errorf("no pattern called %s", name)
}

var badName = regexp.MustCompile(`[^\p{L}\p{N} _\-]+`)

func cleanName(file string) string {
	n := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	n = strings.TrimSpace(badName.ReplaceAllString(n, ""))
	if len([]rune(n)) > 40 {
		n = string([]rune(n)[:40])
	}
	if n == "" {
		n = "Pattern"
	}
	return n
}

// ErrDuplicate means the file is the same as a pattern Lune already has.
var ErrDuplicate = errors.New("duplicate")

// Check parses a pattern and does a dry run with fake keys, so a pattern that uses something Lune
// can't run is caught on import instead of in the middle of gathering.
func Check(src string) error {
	s, err := ahk.Parse(src)
	if err != nil {
		return err
	}
	h := &dryHost{}
	vars := map[string]ahk.Value{
		"FwdKey": "sc011", "LeftKey": "sc01e", "BackKey": "sc01f", "RightKey": "sc020",
		"RotLeft": "sc033", "RotRight": "sc034", "RotUp": "sc149", "RotDown": "sc151",
		"ZoomIn": "sc017", "ZoomOut": "sc018", "SC_E": "sc012", "SC_Space": "sc039", "SC_LShift": "sc02a",
		"TCFBKey": "sc011", "AFCFBKey": "sc01f", "TCLRKey": "sc01e", "AFCLRKey": "sc020",
		"size": 1.0, "reps": 3.0, "facingcorner": 0.0, "MoveMethod": "Walk", "HiveSlot": 1.0, "HiveBees": 50.0, "digistops": 0.0,
	}
	done := make(chan error, 1)
	go func() { done <- ahk.NewRunner(h, vars).Run(s) }()
	select {
	case err := <-done:
		if errors.Is(err, errTooLong) {
			return errors.New("it never finishes (a loop with no end?)")
		}
		return err
	case <-time.After(3 * time.Second):
		return errors.New("it took too long to check (a loop with no end?)")
	}
}

var errTooLong = errors.New("too many steps")

type dryHost struct{ steps int }

func (d *dryHost) step() error {
	if d.steps++; d.steps > 200000 {
		return errTooLong
	}
	return nil
}
func (d *dryHost) Send(s string) error {
	if _, err := ahk.ParseSend(s); err != nil {
		return err
	}
	return d.step()
}
func (d *dryHost) Walk(float64) error  { return d.step() }
func (d *dryHost) Sleep(float64) error { return d.step() }
func (d *dryHost) SetKeyDelay(float64) {}
func (d *dryHost) Call(string, []ahk.Value) (ahk.Value, bool, error) {
	return nil, false, nil
}

func norm(s string) [32]byte {
	return sha256.Sum256([]byte(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))))
}

// Import checks a pattern file and copies it into the patterns folder. It returns the name it was
// saved under, or ErrDuplicate (with the existing pattern's name) when Lune already has it.
func Import(file string) (string, error) {
	st, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if st.Size() > maxSize {
		return "", errors.New("the file is too big to be a pattern")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	src := string(b)
	sum := norm(src)
	for _, p := range List() {
		if s, err := Get(p.Name); err == nil && norm(s) == sum {
			return p.Name, ErrDuplicate
		}
	}
	if err := Check(src); err != nil {
		return "", fmt.Errorf("Lune can't run it: %w", err)
	}
	name := cleanName(file)
	base := name
	for i := 2; Exists(name); i++ {
		name = fmt.Sprintf("%s %d", base, i)
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return "", err
	}
	return name, os.WriteFile(filepath.Join(Dir(), name+".ahk"), b, 0o644)
}

// Delete removes a custom pattern.
func Delete(name string) error {
	p, ok := customFiles()[strings.ToLower(name)]
	if !ok {
		return fmt.Errorf("%s isn't a custom pattern", name)
	}
	return os.Remove(p)
}
