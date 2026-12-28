// TEST ONLY: in-memory stand-in for the Go bindings, injected by Playwright. Not part of Lune.
(() => {
  const clone = (x) => JSON.parse(JSON.stringify(x));
  const slot = { field: "None", mode: "pattern", pattern: "default", size: "default", minutes: 10, backpack: 95, reps: 0, camera: "default", turns: 0, sprinkler: "default", sprinkler_dist: 0, invert_fb: "default", invert_lr: "default", return: "default" };
  const defaults = () => ({ version: 1, gather: { slots: [{ ...slot, field: "Pine Tree" }, { ...slot }, { ...slot }], return: "walk", sprinkler: "default", sprinkler_type: "basic", travel: "walk", hive_bees: 50 }, quests: { spirit: false, polar: false, black: false, brown: false, riley: false, bucko: false, honey: false, order: "spirit_first" }, collect: { clock: true, wealth_shrine: false, dispensers: true, ant_pass: false, boosters: false, shrine_item: "Treat", shrine_amount: 15000 }, kill: { ladybugs: false, rhinos: false, spider: false, mantis: false, scorpions: false, werewolf: false }, webhook: { url: "", every_min: 5, screenshots: true, ping_user: "", quest_pings: true, name: "", avatar: "" }, settings: { hive_slot: 1, move_speed: 28, key_delay_ms: 20, accent: "#F7A52F", ui_scale: 100, hive_orient: "vertical", last_tab: "", log_limit: 1000, auto_backup: true, profile: "", reopen_last: true, window_size: "compact", stay_on_top: false }, hotkeys: { start: "F1", pause: "F2", stop: "F3" }, window: {} });
  const S = JSON.parse(sessionStorage.getItem("mock") || "null") || { cfg: defaults(), docs: { profile: {}, theme: {} }, data: {}, backups: [], saved: [], calls: [] };
  const persist = () => sessionStorage.setItem("mock", JSON.stringify(S));
  window.__mock = S; window.__mockNextOpen = null;
  const call = (n) => { S.calls.push(n); persist(); };
  let n = 0;
  const id = (k) => (k === "profile" ? "p" : "t") + (Date.now().toString(36) + (n++).toString(36)).padEnd(8, "0");
  const list = (k) => Object.values(S.docs[k]).map((d) => ({ id: d.id, name: d.name, updated: d.updated, used: d.used || "0001-01-01T00:00:00Z" })).sort((a, b) => ((b.used > b.updated ? b.used : b.updated) > (a.used > a.updated ? a.used : a.updated) ? 1 : -1));
  const P = (v) => Promise.resolve(clone(v));
  window.go = { main: { App: {
    GetConfig: () => P(S.cfg), GetFields: () => P(["Sunflower", "Pine Tree", "Rose"]), ImportPatterns: () => { S.custom = ["Kettle"]; return P({ imported: ["Kettle"], duplicates: ["Snake.ahk (same as Snake)"], failed: [], cancelled: false }); },
    DeletePattern: (n) => { S.custom = (S.custom || []).filter((x) => x !== n); S.cfg.gather.slots.forEach((s) => { if (s.pattern === n) s.pattern = "default"; }); return P(null); }, OpenPatternsFolder: () => P(null), ToolCheckQuests: () => P(null),
    HiveList: () => P([{ id: "h1", name: "My hive" }]), HiveOpen: () => P({ id: "h1", name: "My hive", slots: [{ bee: "Basic", gifted: true, level: 5 }, { bee: "Tabby", gifted: true, level: 9 }, { bee: "Cool", gifted: false, level: 3 }] }),
    GetQuests: () => P([{ giver: "spirit", name: "13 goals", found: true, read: "2026-12-28T15:00:00Z", goals: [{ text: "Collect 2.5M Pollen from the Pine Tree Forest", kind: "collect", where: "Pine Tree", state: "incomplete" }, { text: "Defeat 3 Ladybugs", kind: "kill", where: "Ladybugs", state: "incomplete" }, { text: "Use the Wealth Clock", kind: "clock", where: "Clock", state: "complete" }] }, { giver: "polar", name: "", found: false, goals: [] }]),
    CopySlotSettings: (i) => { S.copied = i; return P('{"Name":"Pine Tree"}'); }, ClipboardText: () => P('{"Name":"Pine Tree","Pattern":"Snake","PatternSize":"L","RotateDirection":"Right","RotateTimes":4,"SprinklerLoc":"Upper Left","SprinklerDist":7,"UntilMins":12,"UntilPack":90,"DriftCheck":1}'),
    PasteSlotSettings: (i, str) => { const o = JSON.parse(str); Object.assign(S.cfg.gather.slots[i], { field: o.Name, pattern: o.Pattern, size: o.PatternSize, camera: "right", turns: 4, sprinkler: "upper left", sprinkler_dist: 7, minutes: 12, backpack: 90 }); return P({ config: S.cfg, notes: ["Drift check isn't in Lune yet, so it's skipped."] }); },
    GetGatherInfo: () => P({"custom": S.custom || [], "patterns": ["Auryn", "CornerXSnake", "Diamonds", "Fork", "Lines", "Slimline", "Snake", "Squares", "Stationary", "SuperCat", "XSnake", "e_lol"], "defaults": {"Sunflower": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Dandelion": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Mushroom": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Blue Flower": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Center"}, "Clover": {"pattern": "Stationary", "size": "S", "sprinkler": "Center"}, "Spider": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Strawberry": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Right"}, "Bamboo": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Pineapple": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Stump": {"pattern": "Stationary", "size": "S", "sprinkler": "Center"}, "Cactus": {"pattern": "Stationary", "size": "S", "sprinkler": "Center"}, "Pumpkin": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Right"}, "Pine Tree": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Left"}, "Rose": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Lower Right"}, "Mountain Top": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Lower Left"}, "Coconut": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Right"}, "Pepper": {"pattern": "CornerXSnake", "size": "M", "sprinkler": "Upper Right"}}}), UIReady: () => P({ name: "Lune", version: "0.6.0", ocr: true }),
    SaveConfig: (c) => { const w = S.cfg.window; S.cfg = clone(c); S.cfg.window = w; persist(); call("SaveConfig"); return P(null); },
    GetDefaults: () => P(defaults()), Start: () => call("Start"), Pause: () => call("Pause"), Stop: () => call("Stop"),
    WinMinimize: () => call("WinMinimize"), WinToggleMax: () => call("WinToggleMax"), WinClose: () => { call("WinClose"); return P(null); }, ReloadApp: () => { call("ReloadApp"); location.reload(); },
    SaveTextFile: (name, content) => { S.saved.push({ name, content }); persist(); return P("C:\\Users\\test\\" + name); },
    OpenTextFile: () => P(window.__mockNextOpen || ""), PickImage: () => P("data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="),
    DocList: (k) => P(list(k)), DocLoad: (k, i) => S.docs[k][i] ? P(S.docs[k][i]) : Promise.reject("not found"),
    DocUse: (k, i) => { const d = S.docs[k][i]; if (!d) return Promise.reject("not found"); d.used = new Date().toISOString(); persist(); return P(d); },
    DocSave: (k, i, name, data) => { const d = { id: i || id(k), name: (name || "").trim().slice(0, 40) || "Untitled", updated: new Date().toISOString(), data: JSON.parse(data) }; if (i && S.docs[k][i]) d.used = S.docs[k][i].used; S.docs[k][d.id] = d; persist(); return P(d); },
    DocRename: (k, i, name) => { S.docs[k][i].name = name; persist(); return P(S.docs[k][i]); },
    DocDuplicate: (k, i) => { const o = S.docs[k][i], d = { ...clone(o), id: id(k), name: o.name + " (copy)", used: undefined }; S.docs[k][d.id] = d; persist(); return P(d); },
    DocDelete: (k, i) => { delete S.docs[k][i]; persist(); return P(null); },
    DataLoad: (k) => P((S.data || {})[k] || "{}"), DataSave: (k, d) => { JSON.parse(d); (S.data ||= {})[k] = d; persist(); call("DataSave:" + k); return P(null); },
    DataInfo: () => P({ dir: "C:\\Users\\test\\AppData\\Roaming\\Lune", backups: S.backups, version: "0.6.0", go: "go1.24", os: "windows/amd64" }),
    BackupCreate: () => { const b = { name: "lune-manual-x.zip", path: "x", created: new Date().toISOString(), size: 20480 }; S.backups.unshift(b); persist(); return P(b); },
    BackupExport: () => P("C:\\Users\\test\\lune-export.zip"), BackupRestore: (nm) => { call("BackupRestore:" + nm); return P("lune-before-restore.zip"); },
    OpenBackupsFolder: () => call("OpenBackupsFolder"), OpenDataFolder: () => call("OpenDataFolder"),
    ResetAll: () => { const w = S.cfg.window; S.cfg = defaults(); S.cfg.window = w; persist(); call("ResetAll"); return P(S.cfg); },
    ToolFindRoblox: () => { window.__emit("log", "error", "12:00:00", "Roblox not found. Is Bee Swarm open (not minimized)?"); return P(null); },
    ToolReadHoney: () => P(null), ToolTestKeys: () => P(null), ToolScreenshot: () => P(null), ToolTestWebhook: () => P(null),
  } } };
  const handlers = {};
  window.runtime = { EventsOn: (e, f) => { (handlers[e] ||= []).push(f); }, ClipboardSetText: (t) => { window.__clip = t; return P(true); } };
  window.__emit = (e, ...a) => (handlers[e] || []).forEach((f) => f(...a));
})();
