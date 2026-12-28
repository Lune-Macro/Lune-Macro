// The progression guide shown on the Progress page.
//
// Source: a Bee Swarm Simulator progression guide video Jaxman provided (Dec 2026). Costs and
// materials are copied as the video shows them; don't change them without a source. Stage 1 isn't
// readable in the video, so it ships empty and players add their own items.
//
// To update the guide: edit the stages below. Material ids are the item ids in data/bss.js; icons
// are in icons/progress (gear) or icons/items (materials) or bees/ (bees).
window.LUNE_GUIDE = (() => {
  const gear = (id, name, honey, mats, extra = {}) => ({ id, name, honey, mats, icon: `icons/progress/${id}.png`, kind: "gear", ...extra });
  const bee = (id, name, mats, extra = {}) => ({ id, name, honey: 0, mats, icon: `bees/${name.replace(/ Bee$/, "")}.png`, kind: "bee", ...extra });
  const B = 1e9, M = 1e6;
  return {
    source: "BSS progression guide video",
    stages: [
      { id: "s1", num: 1, title: "Getting started", unverified: true,
        intro: "The guide's first stage isn't readable enough to copy, so nothing is listed here yet. Add the items you're working on." },
      { id: "s2", num: 2, title: "What to buy",
        items: [
          gear("beekeepers-boots", "Beekeeper's Boots", 15 * M, { oil: 5, "red-extract": 3, "blue-extract": 3 }),
          gear("mondo-belt-bag", "Mondo Belt Bag", 12.4 * M, { "soft-wax": 1, pineapple: 150, "sunflower-seed": 150, stinger: 10 }),
        ],
        swaps: [
          { skip: "Pro Shop guards", get: "Elite Blue Guard + Elite Red Guard", getIcons: ["icons/progress/elite-blue-guard.png", "icons/progress/elite-red-guard.png"] },
          { skip: "Spark Staff", skipIcons: ["icons/progress/spark-staff.png"], get: "Porcelain Dipper", getIcons: ["icons/progress/porcelain-dipper.png"] },
          { skip: "Petal Wand first", skipIcons: ["icons/progress/petal-wand.png"], get: "Petal Belt first", getIcons: ["icons/progress/petal-belt.png"] },
          { skip: "Photon + Crimson Bee", skipIcons: ["bees/Photon.png", "bees/Crimson.png"], get: "Tabby, Cobalt, Festive Bee", getIcons: ["bees/Tabby.png", "bees/Cobalt.png", "bees/Festive.png"] },
        ] },
      { id: "s3", num: 3, title: "What to get",
        items: [
          gear("bubble-mask", "Bubble Mask", 100 * M, { "blue-extract": 50, blueberry: 500, oil: 25, glitter: 15 }),
          gear("cobalt-guard", "Cobalt Guard", 200 * M, { "blue-extract": 100, stinger: 100, enzymes: 50, glitter: 25 }),
          bee("vicious-bee", "Vicious Bee", { stinger: 250 }),
        ],
        bees: [
          { name: "Shy", role: "Red Boost" }, { name: "Frosty", role: "Blue Boost" },
          { name: "Music", role: "Focus" }, { name: "Ninja", role: "Haste" },
        ] },
      { id: "s4", num: 4, title: "Whichever you're closer to", choice: true,
        intro: "Pick one to go for first. Lune shows which one you're closer to from your inventory.",
        items: [
          gear("petal-belt", "Petal Belt", 15 * B, { "spirit-petal": 1, "star-jelly": 25, glitter: 50, glue: 100 }),
          gear("diamond-mask", "Diamond Mask", 5 * B, { "diamond-egg": 5, "blue-extract": 250, oil: 150, glitter: 100, "comforting-vial": 1 }),
        ] },
      { id: "s5", num: 5, title: "Coconut gear",
        items: [
          gear("coconut-canister", "Coconut Canister", 25 * B, { coconut: 250, "tropical-drink": 150, "red-extract": 150, "blue-extract": 150, "refreshing-vial": 2 }),
          gear("coconut-clogs", "Coconut Clogs", 10 * B, { coconut: 150, "tropical-drink": 50, glue: 100, oil: 100, "refreshing-vial": 1 }),
        ] },
      { id: "s6", num: 6, title: "40 gifted types", gifted: true,
        intro: "The Supreme Star Amulet needs 40 gifted bee types. The guide's plan: gift the 29 types up to Legendary, use 2 Star Eggs for gifted Mythics, and 9 Star Treats for event and Mythic bees.",
        plan: { upToLegendary: 29, starEggs: 2, starTreats: 9, total: 40 },
        items: [
          gear("supreme-star-amulet", "Supreme Star Amulet", 10 * B, {}, { prep: { "star-egg": 2, "star-treat": 9 }, prepNote: "Star Eggs and Star Treats are for gifting bees, not paid to the amulet." }),
        ] },
    ],
    // materials shown in the "save these" table, in this order
    saving: ["diamond-egg", "star-egg", "blue-extract", "red-extract", "oil", "glitter", "star-jelly", "stinger", "glue"],
  };
})();
