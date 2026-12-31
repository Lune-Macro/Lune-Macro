const test = require("node:test"), eq = require("node:assert").deepStrictEqual, D = require(process.env.DATA);
const M = 60e3, at = (m, text) => ({ t: m * M, text });
test("updates from Lune and Natro", () => {
  eq(D.update("[15:04:05] Gathering: Pine Tree\nLimit 10:00 - Return: Walk"), { title: "Gathering: Pine Tree", more: "Limit 10:00 - Return: Walk", verb: "Gathering", what: "Pine Tree" });
  eq(D.update("[12/30][15:09:14] Gathering: Pine Tree - Limit 10:00 - Kettle").what, "Pine Tree");
  eq(D.update("just text").verb, "");
});
test("timeline", () => {
  const items = [at(0, "[1:0] Begin: Macro"), at(1, "Traveling: Pine Tree"), at(2, "Gathering: Pine Tree"), at(5, "Reporting: Honey"), at(12, "Gathering: Ended\nTime"), at(13, "Converting: Backpack"), at(15, "Converting: Backpack Emptied"), at(16, "Gathering: Rose"), at(20, "End: Macro"), at(90, "Begin: Macro"), at(91, "Gathering: Clover")];
  const s = D.timeline(items, 0, 95 * M, true);
  eq(s.filter((x) => x.k === "gather").map((x) => [x.name, x.a / M, x.b / M]), [["Pine Tree", 2, 12], ["Rose", 16, 20], ["Clover", 91, 95]]);
  eq(D.totals(s), { gather: 18 * M, honey: 2 * M, other: (2 + 1 + 1 + 1) * M });
  eq(D.timeline(items, 0, 95 * M, false).at(-1).name, "Begin");
  eq(D.timeline([at(0, "Gathering: Rose"), at(60, "Gathering: Rose")], 0, 60 * M, false), []);
  eq(D.timeline(items, 5 * M, 95 * M, true)[0].a, 5 * M);
});
test("honey points", () => {
  const p = [];
  for (let s = 0; s <= 120; s += 3) D.addPoint(p, s * 1000, 1000 + s);
  eq(p.length <= 9 && p.at(-1), [120000, 1120]);
  eq([D.addPoint(p, 5, 1), D.addPoint(p, 2e5, 0)], [false, false]);
  eq(D.reported([{ t: 1, text: "[15:04:05] Begin: Macro\nHoney: 1,472,534,518" }, { t: 2, text: "[1] Reporting: Honey\nHoney: couldn't read" }, { t: 3, text: "[1] Reporting: Honey\nHoney: 1,500,000,000 (+5 in 3 min)" }]), [[1, 1472534518], [3, 1500000000]]);
  eq(D.merge([[5000, 2], [9000, 3]], [[1000, 1], [5200, 2]]), [[1000, 1], [5000, 2], [9000, 3]]);
  const big = Array.from({ length: 1900 }, (_, i) => [i, i === 700 ? 9e9 : i]), t = D.thin(big, 200);
  eq([t.length <= 210, t.some((x) => x[1] === 9e9), t.at(-1)[0]], [true, true, 1899]);
});
test("quests", () => {
  const q = D.quests("Black Bear: Sunny Journey, 1/3 goals done\n✅ Collect 1,000 Pollen\n⬜ Collect 1,000,000,000 Pollen from the Mountain Top Field. 867,120,000/1,000,000,000\n❔ Defeat 5 Spiders\nPolar Bear: no quest");
  eq([q.length, q[0].giver, q[0].name, q[0].done, q[0].of, q[1].name], [2, "Black Bear", "Sunny Journey", 1, 3, ""]);
  eq(q[0].goals[1], { text: "Collect 1,000,000,000 Pollen from the Mountain Top Field.", state: "todo", have: 867120000, need: 1e9, part: 0.86712 });
  eq([q[0].goals[0].part, q[0].goals[2].state], [1, "unknown"]);
});
test("log", () => {
  eq(D.logLine("[12/30][15:09:14] Gathering: Pine Tree"), { stamp: "15:09:14", text: "Gathering: Pine Tree", level: "" });
  eq([D.logLine("[15:09:14] Couldn't read honey").level, D.logLine("[1:00:00] Warning: x").level, D.logLine("plain").stamp], ["err", "warn", ""]);
  eq(D.newLines(["a", "b", "c", "d"], ["c", "x", "b", "c", "d", "e", "f"]), ["e", "f"]);
  eq([D.newLines(["a"], ["a"]), D.newLines(["a", "b"], ["x"])], [[], null]);
});
test("numbers and commands", () => {
  eq([D.short(1472534518), D.short(84200000), D.short(-1500), D.short(999), D.short(5e15)], ["1.47B", "84.2M", "-1.5K", "999", "5Qd"]);
  eq([D.span(8045e3), D.span(65e3), D.span(4e3), D.mins(72 * M)], ["2h 14m", "1m 05s", "4s", "1h 12m"]);
  eq([D.risky("Restart")[2], D.risky("rejoin 30")[1], D.risky("timers")], ["Restart PC", "Roblox leaves and rejoins, after 30 seconds.", null]);
});
