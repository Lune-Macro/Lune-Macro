// The progression guide on the Progress page.
//
// Source: a Bee Swarm Simulator progression guide video (about 18 minutes) Jaxman provided, Dec 2026.
// Every line says where it came from:
//   "slide"  - written on screen in the video's summary slides (exact text; costs copied as shown)
//   "game"   - shown in the game during the video (shop panels, prompts)
//   "voice"  - said in the narration. The audio was transcribed roughly, so these are short
//              paraphrases kept only where the screen backs them up; the timestamp says where to check.
// The video has no Stage 7 slide (it goes from Stage 6 to Stage 8), so there is no Stage 7 here.
//
// "name" is Lune's short label for the stage list (two slides are both titled "What to buy");
// "title" is the slide's own heading.
//
// Material ids are item ids from data/bss.js. Icons: icons/progress (gear), icons/items (materials), bees/.
window.LUNE_GUIDE = (() => {
  const K = 1e3, M = 1e6, B = 1e9, T = 1e12;
  const ic = (id) => `icons/progress/${id}.png`;
  const gear = (id, name, honey, mats = {}, extra = {}) => ({ id, name, honey, mats, icon: ic(id), src: "slide", ...extra });
  return {
    title: "BSS progression guide",
    stages: [
      {
        id: "s1", name: "Starter gear", num: 1, title: "What to buy", time: "0:30",
        short: "The very start: buy a few cheap upgrades and grow your hive. You don't need every item in the shop.",
        objectives: [
          { id: "s1-25", text: "Get to 25 bees", req: true, src: "voice", time: "0:40" },
          { id: "s1-few", text: "Only buy the items on this list, not everything in the shop", req: false, src: "voice", time: "0:45" },
        ],
        buy: [
          gear("backpack", "Backpack", 5.5 * K, {}, { tier: "Start" }),
          gear("canister", "Canister", 22 * K, {}, { tier: "Start" }),
          gear("vacuum", "Vacuum", 14 * K, {}, { tier: "Start" }),
          gear("pulsar", "Pulsar", 125 * K, {}, { tier: "10 bees" }),
          gear("compressor", "Compressor", 160 * K, {}, { tier: "10 bees" }),
          gear("port-o-hive", "Port-O-Hive", 1.25 * M, {}, { tier: "15 bees" }),
          gear("propeller-hat", "Propeller Hat", 2.5 * M, {}, { tier: "20 bees", matsText: "+ materials (not listed in the video)" }),
          gear("bubble-wand", "Bubble Wand", 3.5 * M, {}, { tier: "20 bees", why: "No extra materials needed.", whySrc: "voice" }),
        ],
        tips: [
          { text: "Buy more bees with eggs as you go. Basic Eggs get more expensive with each bee; the shop in the video shows 10,000,000 honey.", src: "game", time: "2:14" },
          { text: "The list goes Compressor → Port-O-Hive and leaves out the Elite Barrel (650,000 in the shop).", src: "slide", time: "2:02" },
        ],
      },
      {
        id: "s2", name: "Pro gear & 35 bees", num: 2, title: "What to buy", time: "3:47",
        short: "Mid-early game: Pro Shop-tier gear, more hive slots and the support bees that make your hive work.",
        objectives: [
          { id: "s2-35", text: "Buy hive slots up to 35 bees", req: true, src: "slide", time: "4:16", honey: 692 * M, note: "About 692M in total" },
          { id: "s2-bees", text: "Get Shy, Frosty, Music and Ninja Bee", req: true, src: "slide", time: "5:36" },
          { id: "s2-event", text: "Save tickets for event bees (the video buys a Tabby Bee Egg)", req: false, src: "game", time: "4:40" },
        ],
        buy: [
          gear("beekeepers-boots", "Beekeeper's Boots", 15 * M, { oil: 5, "red-extract": 3, "blue-extract": 3 }, { order: 1 }),
          gear("mondo-belt-bag", "Mondo Belt Bag", 12.4 * M, { "soft-wax": 1, pineapple: 150, "sunflower-seed": 150, stinger: 10 }, { order: 2 }),
          gear("elite-blue-guard", "Elite Blue Guard", 5 * M, { "royal-jelly": 5 }, { order: 3, matsText: "Per guard: 3 extracts, 50 fruit, 5 royal jelly + a bit more", partial: true }),
          gear("elite-red-guard", "Elite Red Guard", 5 * M, { "royal-jelly": 5 }, { order: 3, matsText: "Per guard: 3 extracts, 50 fruit, 5 royal jelly + a bit more", partial: true }),
          gear("porcelain-dipper", "Porcelain Dipper", 150 * M, {}, { order: 4 }),
          gear("porcelain-port-o-hive", "Porcelain Port-O-Hive", 250 * M, { glitter: 3, "soft-wax": 3, "moon-charm": 10 }, { order: 5 }),
        ],
        swaps: [
          { skip: "Pro Shop guards", get: "Elite Blue + Elite Red Guard", getIcons: [ic("elite-blue-guard"), ic("elite-red-guard")] },
          { skip: "Spark Staff", skipNote: "60M", skipIcons: [ic("spark-staff")], get: "Porcelain Dipper", getNote: "150M", getIcons: [ic("porcelain-dipper")] },
          { skip: "Petal Wand first", skipIcons: [ic("petal-wand")], get: "Petal Belt first", getIcons: [ic("petal-belt")] },
          { skip: "Photon + Crimson Bee", skipIcons: ["bees/Photon.png", "bees/Crimson.png"], get: "Tabby, Cobalt, Festive Bee", getIcons: ["bees/Tabby.png", "bees/Cobalt.png", "bees/Festive.png"] },
        ],
        hive: [
          { bee: "Shy", role: "Red Boost", src: "slide" }, { bee: "Frosty", role: "Blue Boost", src: "slide" },
          { bee: "Music", role: "Focus", src: "slide" }, { bee: "Ninja", role: "Haste", src: "slide" },
        ],
        tips: [
          { text: "Event bees can't be hatched from normal eggs; you buy their eggs with tickets. In the video: Tabby Bee Egg 500 tickets, Silver Egg 50 tickets.", src: "game", time: "4:40" },
          { text: "Going from 25 to 35 bees costs around 690M honey in hive slots, cheap next to what comes later.", src: "voice", time: "5:00" },
        ],
        warnings: [
          { text: "Don't spend tickets on Diamond Eggs early. You'll want 5 for the Diamond Mask (Stage 4); the ticket shop shows 400 tickets each.", src: "game", time: "2:24" },
        ],
      },
      {
        id: "s3", name: "Masks & guards", num: 3, title: "What to get", time: "6:00",
        short: "Around 35 bees: Spirit Bear unlocks, and you work toward the first big masks and guards.",
        objectives: [
          { id: "s3-spirit", text: "Start Spirit Bear's quests at 35 bees", req: true, src: "slide", time: "6:32" },
          { id: "s3-save", text: "Save the materials on the list below instead of spending them", req: true, src: "slide", time: "7:52" },
        ],
        buy: [
          gear("bubble-mask", "Bubble Mask", 100 * M, { "blue-extract": 50, blueberry: 500, oil: 25, glitter: 15 }, { order: 1 }),
          gear("cobalt-guard", "Cobalt Guard", 200 * M, { "blue-extract": 100, stinger: 100, enzymes: 50, glitter: 25 }, { order: 2 }),
          { id: "vicious-bee", name: "Vicious Bee", honey: 0, mats: { stinger: 250 }, icon: "bees/Vicious.png", kind: "bee", src: "slide", order: 3 },
          gear("crimson-guard", "Crimson Guard", 200 * M, { "red-extract": 100, stinger: 100, oil: 50, glitter: 25 }, { order: 4 }),
        ],
        saveList: true,
        tips: [
          { text: "Moon Charms come from fireflies at night and from memory matches. Glitter needs 25 Moon Charms and a Magic Bean.", src: "voice", time: "8:00" },
          { text: "The Moon Amulet generator costs 100 Moon Charms. The video says it's usually not worth it while you still need Glitter.", src: "game", time: "8:32" },
        ],
        warnings: [
          { text: "Don't feed fruit to a bee just to try to make it gifted. The game warns it isn't guaranteed and can use all your treats, and you need those berries for extracts.", src: "game", time: "7:00" },
        ],
      },
      {
        id: "s4", name: "Petal Belt or Diamond Mask", num: 4, title: "Whichever you're closer to", time: "8:48", choice: true,
        short: "The first expensive upgrade. Go for the one you're closer to; you'll want both eventually.",
        objectives: [
          { id: "s4-petal", text: "Collect a Spirit Petal from Spirit Bear's quests (one every 10 quests)", req: false, src: "voice", time: "9:05" },
        ],
        buy: [
          gear("petal-belt", "Petal Belt", 15 * B, { "spirit-petal": 1, "star-jelly": 25, glitter: 50, glue: 100 }),
          gear("diamond-mask", "Diamond Mask", 5 * B, { "diamond-egg": 5, "blue-extract": 250, oil: 150, glitter: 100, "comforting-vial": 1 }),
        ],
        tips: [
          { text: "The Petal Wand costs 1.5B, ten times less than the Petal Belt, which is why many players get the wand first. The guide recommends the belt first.", src: "game", time: "9:26" },
        ],
        unclear: ["Around 10:00–11:30 the video also covers planters, nectar and other quest lines (Polar Bear and more). The audio wasn't clear enough to copy."],
      },
      {
        id: "s5", name: "Coconut gear", num: 5, title: "Coconut gear", time: "12:50",
        short: "Coconut Crab gear. It drops the coconuts and tropical drinks these need.",
        objectives: [
          { id: "s5-crab", text: "Beat Coconut Crab for coconuts and tropical drinks", req: false, src: "voice", time: "13:00" },
        ],
        buy: [
          gear("coconut-canister", "Coconut Canister", 25 * B, { coconut: 250, "tropical-drink": 150, "red-extract": 150, "blue-extract": 150, "refreshing-vial": 2 }),
          gear("coconut-clogs", "Coconut Clogs", 10 * B, { coconut: 150, "tropical-drink": 50, glue: 100, oil: 100, "refreshing-vial": 1 }),
        ],
        tips: [
          { text: "Coconut Crab respawns every 36 hours. Stay in the field while you fight it: the video says it heals if you leave.", src: "voice", time: "13:30" },
        ],
      },
      {
        id: "s6", name: "40 gifted types", num: 6, title: "40 gifted types", time: "13:50", gifted: true,
        short: "Discover 40 gifted bee types for the Supreme Star Amulet.",
        objectives: [
          { id: "s6-29", text: "Gift every bee type up to Legendary (29)", req: true, src: "slide", time: "13:52" },
          { id: "s6-eggs", text: "Use 2 Star Eggs for gifted Mythics", req: true, src: "slide", time: "13:52" },
          { id: "s6-treats", text: "Use 9 Star Treats on event and Mythic bees", req: true, src: "slide", time: "13:52" },
          { id: "s6-ssa", text: "Generate the Supreme Star Amulet (10B honey)", req: true, src: "slide", time: "13:57", honey: 10 * B },
        ],
        buy: [
          gear("supreme-star-amulet", "Supreme Star Amulet", 10 * B, {}, { prep: { "star-egg": 2, "star-treat": 9 }, prepText: "Star Eggs and Star Treats are for gifting bees, not paid to the amulet." }),
        ],
        plan: { upToLegendary: 29, starEggs: 2, starTreats: 9, total: 40 },
        warnings: [
          { text: "Leaning red or white this early is the expensive mistake the video warns about; blue is the cheapest way to build up. It says to stick with blue up to 45–50 bees.", src: "voice", time: "12:00" },
        ],
      },
      {
        id: "s8", name: "50 slots & mythics", num: 8, title: "Slots and mythics first", time: "15:36",
        short: "Late early-game: fill every hive slot and get Mythics before levelling bees.",
        noStage7: true,
        objectives: [
          { id: "s8-50", text: "Unlock all 50 hive slots", req: true, src: "slide", time: "15:40", note: "Slots 46 to 50 cost 3.38T in total", honey: 3.38 * T },
          { id: "s8-myth", text: "Get Mythics: Buoyant Bee and Tadpole Bee for blue", req: true, src: "slide", time: "15:40" },
          { id: "s8-lvl", text: "Then level your bees", req: true, src: "slide", time: "15:40", note: "Slots and mythics make you more honey" },
        ],
        buy: [],
        hive: [{ bee: "Buoyant", role: "Mythic (blue)", src: "slide" }, { bee: "Tadpole", role: "Mythic (blue)", src: "slide" }],
        unlocks: [
          { text: "250 Bucko Bee quests unlock the Tide Popper", icon: ic("tide-popper"), src: "slide", time: "15:44" },
          { text: "Free Mythic Egg: Black Bear's 75th quest", icon: "icons/items/mythic-egg.png", src: "slide", time: "16:04" },
          { text: "Free Mythic Egg: Dapper Bear's 15th quest", icon: "icons/items/mythic-egg.png", src: "slide", time: "16:04" },
          { text: "Free Mythic Eggs: Brown Bear's 100th and 200th quests", icon: "icons/items/mythic-egg.png", src: "slide", time: "16:04" },
        ],
      },
    ],
    // the video's "save these" list (7:52): amount and what it's for, exactly as shown
    saveList: [
      { id: "diamond-egg", n: 5, for: "Diamond Mask" },
      { id: "star-egg", n: 2, for: "2 gifted mythics" },
      { id: "blue-extract", n: 550, for: "Both masks, Cobalt Guard, Coconut Canister" },
      { id: "red-extract", n: 250, for: "Crimson Guard, Coconut Canister" },
      { id: "oil", n: 325, for: "Both masks, Crimson Guard, Coconut Clogs" },
      { id: "glitter", n: 215, for: "Both masks, both guards, Petal Belt" },
      { id: "star-jelly", n: 25, for: "Petal Belt" },
      { id: "stinger", n: 450, for: "Both guards, Vicious Bee" },
      { id: "glue", n: 200, for: "Petal Belt, Coconut Clogs" },
    ],
  };
})();
