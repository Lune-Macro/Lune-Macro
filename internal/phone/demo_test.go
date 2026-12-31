package phone

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type demoMacro struct {
	mu    sync.Mutex
	state string
	since time.Time
	honey int64
	start int64
	log   []string
	h     *Host
}

func (d *demoMacro) PhoneState() State {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := State{Name: "Lune", Kind: "lune", Version: "0.19.2", State: d.state, Honey: d.honey, Gained: d.honey - d.start, Can: []string{"start", "pause", "stop", "shot", "quests", "log"}}
	if d.state == "Running" || d.state == "Paused" {
		s.Field, s.Why, s.Since = "Mountain Top", "for Black Bear's quest", d.since.UnixMilli()
	}
	if d.state == "Running" {
		d.honey += 24_000
		s.PerSec = 11_700
	}
	if d.state == "Error" {
		s.Error = "Roblox isn't open. Open Bee Swarm Simulator and press Start again."
	}
	return s
}

func (d *demoMacro) say(text string) {
	d.log = append(d.log, time.Now().Format("[15:04:05] ")+text)
	if len(d.log) > 100 {
		d.log = d.log[len(d.log)-100:]
	}
}

func (d *demoMacro) PhoneDo(cmd, _ string) Reply {
	time.Sleep(250 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	switch cmd {
	case "start":
		d.state, d.since, d.start = "Running", time.Now(), d.honey
	case "pause":
		if d.state == "Paused" {
			d.state = "Running"
		} else {
			d.state = "Paused"
		}
	case "stop":
		d.state = "Ready"
	case "shot":
		return Reply{Text: "Screenshot", Image: demoPic(1280, 720)}
	case "quests":
		return Reply{Text: "Black Bear: Sunny Days, 1/3 goals done\n✅ Collect 150,000,000 Pollen from the Dandelion Field.\n⬜ Collect 1,000,000,000 Pollen from the Mountain Top Field. 867,120,400/1,000,000,000\n❔ Defeat 5 Spiders.\nPolar Bear: Candied Beetles, 0/2 goals done\n⬜ Defeat 10 Rhino Beetles. 4/10\n⬜ Collect 25 Strawberries. 21/25\nBrown Bear: no quest"}
	case "log":
		t := ""
		for _, l := range d.log {
			t += l + "\n"
		}
		return Reply{Text: t}
	default:
		return Reply{Err: errors.New("Lune doesn't know that command. It may need an update")}
	}
	d.say("Phone: " + cmd)
	return Reply{Text: "Done"}
}

func demoPic(w, h int) image.Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{110, uint8(170 + 40*((x/64+y/64)%2)), 90, 255}
			if y < h/2 {
				c = color.RGBA{120, 190, uint8(230 - y*60/h), 255}
			}
			m.Set(x, y, c)
		}
	}
	return m
}

func demoBar() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 294, 71))
	for y := 0; y < 71; y++ {
		for x := 0; x < 294; x++ {
			c := color.RGBA{235, 180, 60, 255}
			if y >= 36 {
				c = color.RGBA{70, 150, 90, 255}
				if x > 190 {
					c = color.RGBA{40, 70, 50, 255}
				}
			}
			m.Set(x, y, c)
		}
	}
	return m
}

func TestDemo(t *testing.T) {
	dir := os.Getenv("LUNE_DEMO")
	if dir == "" {
		t.Skip("only runs when asked")
	}
	d := &demoMacro{state: "Running", since: time.Now().Add(-134 * time.Minute), honey: 1_472_534_518, start: 1_388_310_118}
	h, err := Open(filepath.Join(dir, "phone.json"), d, func(k, s string) {})
	if err != nil {
		t.Fatal(err)
	}
	d.h = h
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.Run(ctx)
	for on := false; !on; on, _, _ = h.Info() {
		time.Sleep(50 * time.Millisecond)
	}
	at := time.Now().Add(-134 * time.Minute)
	honey := d.start
	put := func(m float64, col int, img image.Image, imp bool, f string, a ...any) {
		at = at.Add(time.Duration(m * float64(time.Minute)))
		s := fmt.Sprintf(f, a...)
		h.feedNow(at.UnixMilli(), at.Format("[15:04:05] ")+s, col, img, imp)
		d.mu.Lock()
		d.log = append(d.log, at.Format("[15:04:05] ")+firstLine(s))
		d.mu.Unlock()
	}
	put(0, 5814783, demoBar(), false, "Begin: Macro\nHoney: %s", commas(honey))
	fields := []string{"Pine Tree", "Dandelion", "Mountain Top", "Rose", "Mountain Top", "Pine Tree", "Dandelion", "Mountain Top"}
	for i, f := range fields {
		put(0.4, 3223350, nil, false, "Traveling: %s", f)
		put(0.8, 9755247, nil, false, "Gathering: %s\nLimit 10:00 - Return: Walk", f)
		if i == 2 {
			put(4, 15158332, demoPic(640, 360), true, "Error: Lost connection to the game\nRejoining the server")
			put(2.5, 3223350, nil, false, "Starting: Rejoined")
			put(0.6, 9755247, nil, false, "Gathering: %s\nLimit 10:00 - Return: Walk", f)
		}
		put(9.4, 3223350, nil, false, "Gathering: Ended\nTime 09:24 - Bag Limit - Return: Walk")
		put(0.5, 15844367, nil, false, "Converting: Backpack")
		put(3.1, 3223350, nil, false, "Converting: Backpack Emptied\nTime: 03:06")
		honey += 9_700_000 + int64(i%3)*900_000
		put(0.2, 5814783, demoBar(), false, "Reporting: Honey\nHoney: %s (+%s in %d min)", commas(honey), commas(honey-d.start), (i+1)*14)
		if i == 1 || i == 5 {
			put(0.1, 5763719, nil, true, "Completed: Black Bear Quest: Sunny Days\nHanded in")
		}
	}
	put(0.5, 9755247, nil, false, "Gathering: Mountain Top\nLimit 10:00 - Return: Walk")
	d.mu.Lock()
	d.honey = honey + 1_900_000
	d.mu.Unlock()
	d.say("Couldn't read the pollen counter, trying again")
	d.say("Warning: Lune is covering the honey counter")
	d.say("Gathering: Mountain Top")
	if err := os.WriteFile(filepath.Join(dir, "link"), []byte(h.Link()), 0o600); err != nil {
		t.Fatal(err)
	}
	for n := 0; ; n++ {
		time.Sleep(time.Second)
		h.Live(demoBar())
		if n%6 == 5 {
			d.mu.Lock()
			d.say(fmt.Sprintf("Honey reads as %s", commas(d.honey)))
			d.mu.Unlock()
		}
		b, err := os.ReadFile(filepath.Join(dir, "do"))
		if err != nil {
			continue
		}
		os.Remove(filepath.Join(dir, "do"))
		switch string(b) {
		case "error":
			d.mu.Lock()
			d.state = "Error"
			d.mu.Unlock()
			h.Feed(time.Now().Format("[15:04:05] ")+"Error: Roblox isn't open", 15158332, nil, true)
		case "burst":
			for i := 0; i < 40; i++ {
				h.Feed(time.Now().Format("[15:04:05] ")+fmt.Sprintf("Traveling: Stop %d", i), 3223350, nil, false)
			}
		case "one":
			h.Feed(time.Now().Format("[15:04:05] ")+"Traveling: Hive", 3223350, nil, false)
		case "quit":
			return
		}
	}
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}

func commas(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
