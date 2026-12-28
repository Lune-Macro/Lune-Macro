// Package hive models the player's hive: bee catalog, bee-card parsing, snapshots and comparisons.
package hive

import (
	"strings"

	"lune/internal/gear"
)

// Kind is a bee's catalog entry (game facts: name, pollen color, rarity).
type Kind struct {
	Name   string `json:"name"`
	Color  string `json:"color"`  // red | blue | white
	Rarity string `json:"rarity"` // common | rare | epic | legendary | mythic | event
}

var Catalog = []Kind{
	{"Basic", "white", "common"},
	{"Bomber", "white", "rare"}, {"Brave", "white", "rare"}, {"Bumble", "blue", "rare"}, {"Cool", "blue", "rare"},
	{"Hasty", "white", "rare"}, {"Looker", "white", "rare"}, {"Rad", "red", "rare"}, {"Rascal", "red", "rare"},
	{"Stubborn", "white", "rare"},
	{"Bubble", "blue", "epic"}, {"Bucko", "blue", "epic"}, {"Commander", "white", "epic"}, {"Demo", "blue", "epic"},
	{"Exhausted", "white", "epic"}, {"Fire", "red", "epic"}, {"Frosty", "blue", "epic"}, {"Honey", "white", "epic"},
	{"Rage", "red", "epic"}, {"Riley", "red", "epic"}, {"Shocked", "white", "epic"},
	{"Baby", "white", "legendary"}, {"Carpenter", "white", "legendary"}, {"Demon", "red", "legendary"},
	{"Diamond", "blue", "legendary"}, {"Lion", "red", "legendary"}, {"Music", "white", "legendary"},
	{"Ninja", "blue", "legendary"}, {"Shy", "red", "legendary"},
	{"Buoyant", "blue", "mythic"}, {"Fuzzy", "white", "mythic"}, {"Precise", "red", "mythic"}, {"Spicy", "red", "mythic"},
	{"Tadpole", "blue", "mythic"}, {"Vector", "white", "mythic"},
	{"Bear", "white", "event"}, {"Cobalt", "blue", "event"}, {"Crimson", "red", "event"}, {"Digital", "white", "event"},
	{"Festive", "red", "event"}, {"Gummy", "white", "event"}, {"Photon", "white", "event"}, {"Puppy", "white", "event"},
	{"Tabby", "white", "event"}, {"Vicious", "blue", "event"}, {"Windy", "white", "event"},
}

// Lookup returns the catalog entry for a bee name ("Tabby" or "Tabby Bee"), if known.
func Lookup(name string) (Kind, bool) {
	n := strings.TrimSuffix(strings.TrimSpace(strings.ToLower(name)), " bee")
	for _, k := range Catalog {
		if strings.ToLower(k.Name) == n {
			return k, true
		}
	}
	return Kind{}, false
}

// Mutations a bee can roll (in-game, from Royal Jelly / Star Jelly mutations).
var Mutations = []string{"Attack", "Energy", "Convert Amount", "Gather Amount", "Ability Rate"}

// Beequips a bee can wear (from the gear catalog, so both features share one list).
var Beequips = gear.BeequipNames()

// RarityOrder is how bee types are grouped in the editor.
var RarityOrder = []string{"common", "rare", "epic", "legendary", "mythic", "event"}

// Hive layout: 5 columns x 10 rows = 50 slots, slot 1 at the bottom-left.
const (
	Cols  = 5
	Rows  = 10
	Slots = Cols * Rows
)
