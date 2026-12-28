// Bee Swarm Simulator reference data for the Kill and Collect pages.
// Edit here to add mobs, items or recipes; the pages read everything from this file.
// Mobs and respawn times: BSS Wiki "Mobs" page. Recipes: see `source` on each recipe.
window.BSS = (() => {
  const m = (id, name, cat, where, respawn, extra = {}) => ({ id, name, cat, where, respawn, ...extra });
  // respawn: minutes, or null when it doesn't respawn on a timer (summoned, challenge, event)
  const mobs = [
    m("ladybug", "Ladybug", "regular", "Mushroom, Clover and Strawberry fields", 5, { macro: "ladybugs" }),
    m("rhino-beetle", "Rhino Beetle", "regular", "Blue Flower, Clover, Bamboo and Pineapple fields", 5, { macro: "rhinos" }),
    m("spider", "Spider", "regular", "Spider field", 30, { macro: "spider" }),
    m("mantis", "Mantis", "regular", "Pineapple Patch and Pine Tree Forest", 20, { macro: "mantis" }),
    m("scorpion", "Scorpion", "regular", "Rose field", 20, { macro: "scorpions" }),
    m("werewolf", "Werewolf", "regular", "Cactus, Pumpkin and Pine Tree fields", 60, { macro: "werewolf" }),
    m("stump-snail", "Stump Snail", "boss", "Stump field", 4 * 1440, { mini: true, levels: true }),
    m("rogue-vicious-bee", "Rogue Vicious Bee", "boss", "Clover, Spider, Cactus, Rose, Mountain Top and Pepper fields", null, { mini: true, levels: true, respawnText: "Every 10–30 min" }),
    m("wild-windy-bee", "Wild Windy Bee", "boss", "Most fields (not Stump or Ant)", null, { mini: true, levels: true, respawnText: "Every 2 day/night cycles, or a Wind Shrine offering" }),
    m("commando-chick", "Commando Chick", "boss", "Commando Chick's Hideout", 30, { mini: true, levels: true }),
    m("snowbear", "Snowbear", "boss", "Spider field (summoned)", 90, { mini: true, respawnText: "Summoned; 1 h 30 min cooldown" }),
    m("king-beetle", "King Beetle", "boss", "King Beetle's Lair", 1440, { levels: true }),
    m("tunnel-bear", "Tunnel Bear", "boss", "White Tunnel", 2 * 1440, { levels: true }),
    m("mondo-chick", "Mondo Chick", "boss", "Mountain Top field", 60),
    m("coconut-crab", "Coconut Crab", "boss", "Coconut field", 1440 + 720, { levels: true }),
    m("stick-bug", "Stick Bug", "boss", "Several fields during the Stick Bug Challenge", null, { respawnText: "Stick Bug Challenge" }),
    m("aphid", "Aphid", "special", "Most fields (not Ant or Stump)", null, { respawnText: "Not on a timer" }),
    m("army-ant", "Army Ant", "special", "Ant field (Ant Challenge)", null, { respawnText: "Ant Challenge" }),
    m("fire-ant", "Fire Ant", "special", "Ant field (Ant Challenge)", null, { respawnText: "Ant Challenge" }),
    m("flying-ant", "Flying Ant", "special", "Ant field (Ant Challenge)", null, { respawnText: "Ant Challenge" }),
    m("giant-ant", "Giant Ant", "special", "Ant field (Ant Challenge)", null, { respawnText: "Ant Challenge" }),
    m("bean-bug", "Bean Bug", "special", "Random fields (not Ant)", null, { respawnText: "Random" }),
    m("cave-monster", "Cave Monster", "special", "Werewolf's Cave", null, { respawnText: "In the cave" }),
    m("firefly", "Firefly", "special", "Strawberry, Spider, Bamboo, Pineapple, Cactus and Rose fields at night", null, { respawnText: "At night" }),
    m("frog", "Frog", "special", "Any field (Tadpole Bee, Box-O-Frogs)", null, { respawnText: "Spawned" }),
    m("puffshroom", "Puffshroom", "special", "Most fields", null, { respawnText: "Planters / naturally" }),
    m("cogmower", "Cogmower", "special", "Robo Bear Challenge", null, { respawnText: "Robo Bear Challenge", robo: true }),
    m("golden-cogmower", "Golden Cogmower", "special", "Robo Bear Challenge", null, { respawnText: "Robo Bear Challenge", robo: true }),
    m("cogturret", "Cogturret", "special", "Robo Bear Challenge", null, { respawnText: "Robo Bear Challenge", robo: true }),
    m("mechsquito", "Mechsquito", "special", "Robo Bear Challenge", null, { respawnText: "Robo Bear Challenge", robo: true }),
    m("mega-mechsquito", "Mega Mechsquito", "special", "Robo Bear Challenge", null, { respawnText: "Robo Bear Challenge", robo: true }),
  ];
  const mobCats = [{ id: "regular", name: "Regular mobs" }, { id: "boss", name: "Bosses" }, { id: "special", name: "Special & challenge" }];

  const i = (id, name, cat) => ({ id, name, cat });
  const items = [
    // fruits & treats
    i("treat", "Treat", "food"), i("sunflower-seed", "Sunflower Seed", "food"), i("strawberry", "Strawberry", "food"), i("blueberry", "Blueberry", "food"),
    i("pineapple", "Pineapple", "food"), i("moon-charm", "Moon Charm", "food"), i("bitterberry", "Bitterberry", "food"), i("neonberry", "Neonberry", "food"),
    i("coconut", "Coconut", "food"), i("gumdrops", "Gumdrops", "food"), i("atomic-treat", "Atomic Treat", "food"), i("star-treat", "Star Treat", "food"),
    // blender materials
    i("red-extract", "Red Extract", "craft"), i("blue-extract", "Blue Extract", "craft"), i("enzymes", "Enzymes", "craft"), i("oil", "Oil", "craft"),
    i("glue", "Glue", "craft"), i("glitter", "Glitter", "craft"), i("tropical-drink", "Tropical Drink", "craft"), i("purple-potion", "Purple Potion", "craft"),
    i("super-smoothie", "Super Smoothie", "craft"),
    // jelly & eggs
    i("royal-jelly", "Royal Jelly", "jelly"), i("star-jelly", "Star Jelly", "jelly"), i("basic-egg", "Basic Egg", "jelly"), i("silver-egg", "Silver Egg", "jelly"),
    i("gold-egg", "Gold Egg", "jelly"), i("diamond-egg", "Diamond Egg", "jelly"), i("mythic-egg", "Mythic Egg", "jelly"), i("star-egg", "Star Egg", "jelly"),
    i("spirit-petal", "Spirit Petal", "jelly"),
    // waxes
    i("soft-wax", "Soft Wax", "wax"), i("hard-wax", "Hard Wax", "wax"), i("swirled-wax", "Swirled Wax", "wax"), i("caustic-wax", "Caustic Wax", "wax"), i("turpentine", "Turpentine", "wax"),
    // battle & boosts
    i("stinger", "Stinger", "boost"), i("field-dice", "Field Dice", "boost"), i("smooth-dice", "Smooth Dice", "boost"), i("loaded-dice", "Loaded Dice", "boost"),
    i("jelly-beans", "Jelly Beans", "boost"), i("magic-bean", "Magic Bean", "boost"), i("micro-converter", "Micro-Converter", "boost"), i("honeysuckle", "Honeysuckle", "boost"),
    i("whirligig", "Whirligig", "boost"), i("cloud-vial", "Cloud Vial", "boost"), i("night-bell", "Night Bell", "boost"), i("box-o-frogs", "Box-O-Frogs", "boost"),
    // vials
    i("comforting-vial", "Comforting Vial", "vial"), i("invigorating-vial", "Invigorating Vial", "vial"), i("motivating-vial", "Motivating Vial", "vial"),
    i("refreshing-vial", "Refreshing Vial", "vial"), i("satisfying-vial", "Satisfying Vial", "vial"),
    // tickets & passes
    i("ticket", "Ticket", "pass"), i("ant-pass", "Ant Pass", "pass"), i("robo-pass", "Robo Pass", "pass"),
  ];
  const itemCats = [
    { id: "food", name: "Fruits & treats" }, { id: "craft", name: "Blender materials" }, { id: "jelly", name: "Jelly, eggs & petals" },
    { id: "wax", name: "Waxes" }, { id: "boost", name: "Battle & boosts" }, { id: "vial", name: "Vials" }, { id: "pass", name: "Tickets & passes" },
  ];

  // Blender recipes. Only recipes confirmed by a source are listed; items with no confirmed recipe are marked.
  const r = (out, ins, source) => ({ out, ins, source });
  const recipes = [
    r("red-extract", { "royal-jelly": 10, strawberry: 50 }, "BSS Wiki (Blender)"),
    r("blue-extract", { "royal-jelly": 10, blueberry: 50 }, "BSS Wiki (Blender)"),
    r("enzymes", { pineapple: 50, "royal-jelly": 10 }, "BSS Wiki (Enzymes)"),
    r("oil", { "royal-jelly": 10, "sunflower-seed": 50 }, "Blender guides (techwiser, ginx)"),
    r("glue", { gumdrops: 50, "royal-jelly": 10 }, "bloxodes materials guide"),
    r("glitter", { "moon-charm": 25, "magic-bean": 1 }, "BSS Wiki (Glitter)"),
    r("purple-potion", { neonberry: 3, "red-extract": 3, "blue-extract": 3, glue: 3 }, "Blender guides (techwiser, The Nerd Stash)"),
    r("super-smoothie", { neonberry: 3, "star-jelly": 3, "purple-potion": 3, "tropical-drink": 6 }, "BSS Wiki (Purple Potion) + techwiser"),
    r("smooth-dice", { "field-dice": 3, "soft-wax": 3, whirligig: 3, oil: 3 }, "BSS Wiki (Blender)"),
    r("loaded-dice", { "smooth-dice": 3, "hard-wax": 3, oil: 3, glue: 1 }, "BSS Wiki (Blender)"),
  ];
  const unverifiedRecipes = ["tropical-drink"]; // craftable in game, recipe not confirmed by a source yet

  return { mobs, mobCats, items, itemCats, recipes, unverifiedRecipes };
})();
