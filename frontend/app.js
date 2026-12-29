// Lune main page logic: navigation, config binding, macro state, log, search. Talks to Go via window.go.main.App.
const api = () => (window.go && window.go.main && window.go.main.App) || null;
let cfg = null, fields = [], gatherInfo = { patterns: [], custom: [], defaults: {}, digi: [] }, saveTimer = null, started = false, curTab = "overview";
const lastSub = {};

const IC = {
  grid: '<rect x="4" y="4" width="6" height="6" rx="1.5"/><rect x="14" y="4" width="6" height="6" rx="1.5"/><rect x="4" y="14" width="6" height="6" rx="1.5"/><rect x="14" y="14" width="6" height="6" rx="1.5"/>',
  list: '<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1"/><circle cx="4.5" cy="12" r="1"/><circle cx="4.5" cy="18" r="1"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  flower: '<circle cx="12" cy="12" r="2.5"/><path d="M12 9.5V4M14.5 12H20M12 14.5V20M9.5 12H4"/>',
  sliders: '<path d="M4 7h10M18 7h2M4 17h4M12 17h8"/><circle cx="16" cy="7" r="2"/><circle cx="10" cy="17" r="2"/>',
  bookmark: '<path d="M7 4h10v16l-5-3.5L7 20z"/>',
  sort: '<path d="M8 5v14M5 16l3 3 3-3M16 19V5M13 8l3-3 3 3"/>',
  target: '<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="4"/><circle cx="12" cy="12" r="1"/>',
  box: '<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9z"/><path d="M4 7.5l8 4.5 8-4.5M12 12v9"/>',
  wind: '<path d="M3 9h11a3 3 0 1 0-3-3M3 15h15a3 3 0 1 1-3 3"/>',
  pulse: '<path d="M3 12h4l3-7 4 14 3-7h4"/>',
  brush: '<path d="M14 4l6 6-8 8-6-6z"/><path d="M6 12l-3 8 8-3"/>',
  tool: '<rect x="3" y="5" width="18" height="12" rx="2"/><path d="M8 21h8M12 17v4"/>',
};
const svg = (k) => `<svg viewBox="0 0 24 24">${IC[k] || IC.grid}</svg>`;
const TAB_TITLES = { overview: "Home", hive: "Hive & Gear", macro: "Macro", kill: "Kill", collect: "Collect", progress: "Progress", settings: "Settings" };
// pages moved in v0.6.2: old "tab/sub" names (saved last page, links) map to where they live now
const MOVED = { "gear/loadout": "hive/loadout", "gear/collection": "hive/collection", "gather/fields": "macro/gather", "gather/options": "macro/gather",
  "quests/bears": "macro/quests", "quests/order": "macro/quests", "bugs/bugs": "kill/mobs", "collect/collect": "collect/auto", "collect/shrine": "collect/auto", "macro/bugs": "kill/mobs", "macro/collect": "collect/auto",
  "settings/themes": "settings/appearance", "settings/hotkeys": "settings/general", "settings/about": "settings/data" };
const OLD_TABS = { gear: "hive/loadout", gather: "macro/gather", quests: "macro/quests", bugs: "kill/mobs", misc: "settings/general" };
function resolvePage(tab, sub) {
  const to = MOVED[tab + "/" + sub] || (!TAB_TITLES[tab] && OLD_TABS[tab]);
  if (to) return to.split("/");
  return TAB_TITLES[tab] ? [tab, sub] : ["overview", undefined];
}
const $id = (id) => document.getElementById(id);
const escH = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
const toast = (t, bad) => window.LuneUI && window.LuneUI.toast(t, bad);

// ---------- log (kept in memory, capped, searchable) ----------
const LOG = { lines: [], errors: 0 };
const logMatch = (l) => {
  const lv = $id("log-lvl").value, q = $id("log-q").value.trim().toLowerCase();
  if (lv === "warn" && l.kind !== "warn" && l.kind !== "error") return false;
  if (lv && lv !== "warn" && l.kind !== lv) return false;
  return !q || l.text.toLowerCase().includes(q) || l.time.includes(q);
};
function logRow(l) {
  const d = document.createElement("div");
  d.className = l.kind;
  d.innerHTML = `<span class="t">${l.time}</span>`;
  d.appendChild(document.createTextNode(l.text));
  return d;
}
function renderLog() {
  const box = $id("log"), shown = LOG.lines.filter(logMatch);
  box.replaceChildren(...shown.map(logRow));
  if (!shown.length) box.innerHTML = `<div class="log-empty">${LOG.lines.length ? "No lines match." : "Nothing logged yet. Messages from Lune and the macro show up here."}</div>`;
  $id("log-count").textContent = LOG.lines.length ? `${shown.length} of ${LOG.lines.length}` : "";
  box.scrollTop = box.scrollHeight;
}
function renderErrors() {
  const el = $id("sp-errors");
  if (!el) return;
  const last = [...LOG.lines].reverse().find((l) => l.kind === "error");
  el.hidden = !LOG.errors;
  if (LOG.errors) el.innerHTML = `<b>${LOG.errors} error${LOG.errors > 1 ? "s" : ""} this session.</b> Latest: ${escH(last ? last.text : "")} <a href="#" data-go="overview/log">Open log</a>`;
}
// Status icons, drawn in Lune's icon style (24 grid, 1.8 stroke); designed in Figma
// ("Lune macro status icons"). Running reuses Lune's pulse icon.
const STATE_IC = {
  running: '<path d="M3 12h4l3-7 4 14 3-7h4"/>',
  paused: '<circle cx="12" cy="12" r="8"/><path d="M10 9.5v5M14 9.5v5"/>',
  stopped: '<path d="M19 14.5A7.5 7.5 0 0 1 9.5 5a7.5 7.5 0 1 0 9.5 9.5z"/>', // shown as "Ready"
  starting: '<path d="M20 12a8 8 0 1 1-5.6-7.6"/>',
  stopping: '<circle cx="12" cy="12" r="8"/><rect x="9.5" y="9.5" width="5" height="5" rx="1"/>',
  error: '<path d="M12 4.5l8.5 15h-17z"/><path d="M12 10v4M12 17h.01"/>',
};
const app = {
  log(kind, time, text) {
    const l = { kind: ["info", "warn", "error", "done"].includes(kind) ? kind : "info", time, text: String(text) };
    LOG.lines.push(l);
    document.dispatchEvent(new CustomEvent("lune-log", { detail: l }));
    const cap = (cfg && cfg.settings.log_limit) || 1000;
    let trimmed = false;
    while (LOG.lines.length > cap) { LOG.lines.shift(); trimmed = true; }
    if (l.kind === "error") { LOG.errors++; renderErrors(); }
    const box = $id("log");
    if (trimmed || box.querySelector(".log-empty")) return renderLog();
    if (logMatch(l)) {
      const stick = box.scrollTop + box.clientHeight >= box.scrollHeight - 30;
      box.appendChild(logRow(l));
      if (stick) box.scrollTop = box.scrollHeight;
      $id("log-count").textContent = `${box.children.length} of ${LOG.lines.length}`;
    }
  },
  state: "stopped",
  why: "",
  // The engine's real state (engine.State): starting, running, paused, stopping, stopped, error.
  // The status bar at the bottom shows it from here.
  setState(s, why) {
    const known = ["stopped", "starting", "running", "paused", "stopping", "error"];
    if (!known.includes(s)) s = "stopped";
    const prevState = app.state;
    app.state = s; app.why = s === "error" ? String(why || "The macro stopped on an error.") : "";
    timer(s === "starting" ? "stopped" : s === "stopping" || s === "error" ? "stopped" : s);
    const names = { stopped: "Ready", starting: "Starting…", running: "Running", paused: "Paused", stopping: "Stopping…", error: "Error" };
    const hk = cfg ? cfg.hotkeys : { start: "F1", pause: "F2", stop: "F3" };
    $id("dot").className = "dot " + s;
    const ic = $id("st-ic");
    ic.className = "st-ic " + s;
    ic.innerHTML = `<svg viewBox="0 0 24 24">${STATE_IC[s]}</svg>`;
    const tip = {
      running: `Running. ${hk.pause} pauses, ${hk.stop} stops.`,
      paused: `Paused. ${hk.pause} resumes, ${hk.stop} stops.`,
      starting: "Finding Roblox and getting ready…",
      stopping: "Letting go of keys and saving your honey…",
      error: app.why + " (click to open the log)",
      stopped: `Ready. Press Start or ${hk.start} with Bee Swarm open.`,
    }[s];
    const stx = $id("state-text");
    stx.textContent = names[s];
    stx.parentElement.title = tip;
    stx.parentElement.classList.toggle("err", s === "error");
    if (s === "error" && prevState !== "error") toast(app.why, true);
    // one button per action: Start (F1) only starts, Pause (F2) pauses and resumes, Stop (F3) stops
    const idle = s === "stopped" || s === "error";
    $id("b-start").disabled = !idle;
    $id("b-start").querySelector("span").textContent = s === "error" ? "Start again" : "Start";
    $id("b-pause").disabled = !(s === "running" || s === "paused");
    $id("b-pause").querySelector("span").textContent = s === "paused" ? "Resume" : "Pause";
    $id("b-stop").disabled = idle || s === "stopping";
    document.dispatchEvent(new CustomEvent("lune-state", { detail: { state: s, why: app.why } }));
  },
};
window.arc = app;

let runMs = 0, runFrom = 0, tick = null;
function fmt(ms) { const t = Math.floor(ms / 1000), h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, x = t % 60; return [h, m, x].map((v) => String(v).padStart(2, "0")).join(":"); }
const short = (n) => window.LuneFmt.short(n);
// The honey card shows the engine's one honey record (engine.HoneyInfo): every number is a reading
// of the in-game counter. Stopped or paused, the last reading stays and the rate shows 0/s.
let honeyRec = null, honeyFlash = null;
function rateText(r) { return r > 0 ? (r < 10 ? (+r.toFixed(1)) : short(Math.round(r))) + "/s" : "0/s"; }
function whenText(ms) {
  if (!ms) return "Not read yet";
  const d = new Date(ms), today = new Date().toDateString() === d.toDateString();
  return "Read " + (today ? "" : d.toLocaleDateString() + " ") + d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}
function setHoney(h) {
  if (!h || typeof h !== "object") return;
  const prev = honeyRec;
  honeyRec = h;
  const el = $id("m-honey");
  if (!el) return; // the dashboard no longer shows a honey card; the record is kept for other uses
  if (h.total > 0) {
    el.textContent = short(h.total);
    el.title = window.LuneFmt.full(h.total) + " honey";
    if (prev && prev.total !== h.total) { // a subtle flash when a new reading changes it
      el.classList.remove("hn-up"); void el.offsetWidth; el.classList.add("hn-up");
      clearTimeout(honeyFlash); honeyFlash = setTimeout(() => el.classList.remove("hn-up"), 900);
    }
  }
  const live = h.state === "running";
  $id("m-hwhen").textContent = live ? "Live, read every few seconds" : (h.state === "paused" ? "Paused · " : "") + whenText(h.at);
  const st = $id("m-hstate");
  st.textContent = h.state || "stopped"; st.className = "hn-state " + (h.state || "stopped");
  const earned = $id("m-earned");
  if (h.total > 0 && (h.session || live)) {
    earned.textContent = (h.session > 0 ? "+" : h.session < 0 ? "−" : "") + short(Math.abs(h.session));
    earned.title = (h.session >= 0 ? "+" : "−") + window.LuneFmt.full(Math.abs(h.session)) + " honey";
    $id("m-earned-sub").textContent = live ? "since you pressed Start" : "last session";
  } else { earned.textContent = "—"; $id("m-earned-sub").innerHTML = "&nbsp;"; }
  $id("m-rate").textContent = rateText(live ? h.per_sec : 0);
  $id("m-rate").title = live && h.per_sec > 0 ? short(Math.round(h.per_sec * 3600)) + " per hour" : "";
  $id("m-rate-sub").textContent = live ? "over the last minute" : "while running";
  $id("m-hrefresh").hidden = live;
}
window.LuneHoney = { get: () => honeyRec };
function timer(s) {
  const el = $id("timer");
  const show = () => { el.textContent = fmt(runMs + (runFrom ? Date.now() - runFrom : 0)); const ms = $id("m-session"); if (ms) ms.textContent = el.textContent; };
  if (s === "running") { if (!runFrom) runFrom = Date.now(); clearInterval(tick); tick = setInterval(show, 1000); show(); }
  else if (s === "paused") { if (runFrom) runMs += Date.now() - runFrom; runFrom = 0; clearInterval(tick); show(); }
  else { runMs = 0; runFrom = 0; clearInterval(tick); show(); }
}

// ---------- interface size ----------
// The whole UI is zoomed as one unit (text, spacing, icons, hive). Layout heights that use 100vh are divided
// by the zoom in CSS (--ui), and pages read --ui / body classes for width-based layout.
const UI_SIZES = [90, 100, 110, 125, 140, 150, 175];
function uiZoom() { return parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--ui")) || 1; }
window.uiZoom = uiZoom;
function applyScale(pct) {
  pct = Math.min(175, Math.max(90, parseInt(pct, 10) || 100)); // below 90% text gets too small to read
  document.documentElement.style.setProperty("--ui", pct / 100);
  const sel = $id("ui-scale");
  if (sel) sel.value = String(pct);
  layoutClasses();
  window.dispatchEvent(new Event("lune-resize"));
  return pct;
}
function stepScale(dir) {
  const cur = Math.round(uiZoom() * 100);
  const i = UI_SIZES.findIndex((v) => v >= cur);
  const next = dir === 0 ? 100 : UI_SIZES[Math.min(UI_SIZES.length - 1, Math.max(0, (i < 0 ? UI_SIZES.length - 1 : i) + dir))];
  if (cfg) { cfg.settings.ui_scale = applyScale(next); save(); } else applyScale(next);
}
// width classes in CSS px after zoom (media queries ignore CSS zoom, so this is done here)
function layoutClasses() {
  const w = window.innerWidth / uiZoom();
  document.body.classList.toggle("w-narrow", w < 1080);
  document.body.classList.toggle("w-tiny", w < 1000);
}
let resizeT = null;
window.addEventListener("resize", () => { clearTimeout(resizeT); resizeT = setTimeout(() => { layoutClasses(); window.dispatchEvent(new Event("lune-resize")); }, 60); });
document.addEventListener("keydown", (e) => {
  if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
  if (e.key === "=" || e.key === "+") { e.preventDefault(); stepScale(1); }
  else if (e.key === "-" || e.key === "_") { e.preventDefault(); stepScale(-1); }
  else if (e.key === "0") { e.preventDefault(); stepScale(0); }
  else if (e.key.toLowerCase() === "k") { e.preventDefault(); openSearch(); }
});
window.addEventListener("wheel", (e) => { if (e.ctrlKey && !e.target.closest(".hv-comb")) e.preventDefault(); }, { passive: false }); // no accidental browser zoom

// ---------- config binding ----------
function get(o, p) { return p.split(".").reduce((x, k) => (x == null ? x : x[k]), o); }
function set(o, p, v) { const ks = p.split("."), last = ks.pop(); ks.reduce((x, k) => x[k], o)[last] = v; }
async function saveNow() {
  clearTimeout(saveTimer); saveTimer = null;
  if (!api() || !cfg) return;
  try { await api().SaveConfig(cfg); } catch (e) { toast("Couldn't save settings: " + e, true); }
}
function save() { clearTimeout(saveTimer); saveTimer = setTimeout(saveNow, 300); summary(); pinState(); }
function pinState() { const b = $id("w-pin"), on = !!(cfg && cfg.settings.stay_on_top); if (b) { b.classList.toggle("on", on); b.title = on ? "Always on top: on (click to turn off)" : "Always on top: off (click to turn on)"; } }
window.LuneApp = { save, saveNow, get cfg() { return cfg; }, set cfg(v) { cfg = v; }, refreshBound, applyHotkeyLabels, showTab, log: app.log };

function bind(root) {
  root.querySelectorAll("[data-path]").forEach((el) => {
    if (el.dataset.bound) return;
    el.dataset.bound = 1;
    const p = el.dataset.path;
    el.addEventListener(el.type === "text" || el.type === "number" ? "input" : "change", () => {
      let val = el.type === "checkbox" ? el.checked : el.value;
      if (el.dataset.type === "int") val = parseInt(val, 10) || 0;
      if (el.dataset.type === "num") val = parseFloat(val) || 0;
      if (p.startsWith("hotkeys.")) { // keep the three hotkeys different
        const other = Object.entries(cfg.hotkeys).find(([k, v]) => v === val && "hotkeys." + k !== p);
        if (other) { cfg.hotkeys[other[0]] = cfg.hotkeys[p.split(".")[1]]; toast(`Swapped with ${other[0]} (${val} was in use)`); }
      }
      set(cfg, p, val);
      if (p === "settings.ui_scale") applyScale(val);
      if (p === "settings.log_limit") { while (LOG.lines.length > val) LOG.lines.shift(); renderLog(); }
      if (p.startsWith("gather.slots")) renderSlots();
      if (p.startsWith("hotkeys.")) { refreshBound(); applyHotkeyLabels(); }
      save();
    });
  });
  refreshBound(root);
}
// pushes cfg values into bound controls (after loading a profile, reset, import...)
function refreshBound(root = document) {
  root.querySelectorAll("[data-path]").forEach((el) => {
    const v = get(cfg, el.dataset.path);
    if (el.type === "checkbox") el.checked = !!v; else if (document.activeElement !== el) el.value = v ?? "";
  });
  if (root === document) { renderSlots(); summary(); }
}
function applyHotkeyLabels() {
  document.querySelectorAll("[data-hk]").forEach((k) => (k.textContent = cfg.hotkeys[k.dataset.hk]));
  $id("b-start").title = `Start (${cfg.hotkeys.start})`; $id("b-pause").title = `Pause / resume (${cfg.hotkeys.pause})`; $id("b-stop").title = `Stop (${cfg.hotkeys.stop})`;
  app.setState(app.state);
}

const slotMore = new Set();
const SPOTS = [["center", "Center"], ["upper", "Top"], ["lower", "Bottom"], ["left", "Left"], ["right", "Right"], ["upper left", "Top left"], ["upper right", "Top right"], ["lower left", "Bottom left"], ["lower right", "Bottom right"]];
const dflt = (v) => `<option value="0">Field default${v ? " (" + v + ")" : ""}</option>`;
const onOff = (v) => `<option value="default">Field default${v == null ? "" : v ? " (on)" : " (off)"}</option><option value="on">On</option><option value="off">Off</option>`;
const sprOpts = (d) => `<option value="default">${cfg.gather.sprinkler !== "default" ? "Gather setting" : "Field default"}${d && cfg.gather.sprinkler === "default" ? " (" + escH(d.sprinkler) + ")" : ""}</option>` + SPOTS.map(([v, l]) => `<option value="${v}">${l}</option>`).join("");

async function copySlot(i) {
  const a = api();
  if (!a || !a.CopySlotSettings) { toast("Copying works in the Lune app", true); return; }
  await flushAll();
  try { await a.CopySlotSettings(i); toast(`Slot ${i + 1} settings copied`); } catch (e) { toast(String(e), true); }
}

async function pasteSlot(i) {
  const a = api();
  if (!a || !a.PasteSlotSettings) { toast("Pasting works in the Lune app", true); return; }
  await flushAll();
  let str = "";
  try { str = (await a.ClipboardText()) || ""; } catch (e) { /* treated as empty */ }
  if (!str.includes("{")) { toast("Copy a settings string first, like {\"Name\":\"Pine Tree\",...}", true); return; }
  try {
    const r = await a.PasteSlotSettings(i, str);
    cfg = r.config;
    renderSlots(); refreshBound($id("slots")); summary();
    if (r.notes.length) { r.notes.forEach((n) => app.log("warn", new Date().toTimeString().slice(0, 8), n)); toast(r.notes[0], true); }
    else toast(`Slot ${i + 1}: ${cfg.gather.slots[i].field} settings applied`);
  } catch (e) { toast(String(e).replace(/^Error: /, ""), true); }
}

function renderSlots() {
  const box = $id("slots");
  const opts = ["None", ...fields].map((f) => `<option>${f}</option>`).join("");
  const sizes = ["XS", "S", "M", "L", "XL"];
  box.innerHTML = cfg.gather.slots.map((s, i) => {
    const d = gatherInfo.defaults[s.field] || null;
    const pat = s.pattern === "default" ? (d ? d.pattern : "Field default") : s.pattern;
    const size = s.size === "default" ? (d ? d.size : "M") : s.size;
    const po = (p) => `<option value="${escH(p)}">${escH(p)}</option>`;
    const custom = gatherInfo.custom || [];
    const pOpts = `<option value="default">Field default${d ? " (" + escH(d.pattern) + ")" : ""}</option>` +
      (custom.length ? `<optgroup label="Built in">${gatherInfo.patterns.map(po).join("")}</optgroup><optgroup label="Your patterns">${custom.map(po).join("")}</optgroup>` : gatherInfo.patterns.map(po).join(""));
    const sOpts = `<option value="default">Field default${d ? " (" + d.size + ")" : ""}</option>` + sizes.map((z) => `<option>${z}</option>`).join("");
    return `
    <div class="slot ${s.field === "None" ? "off" : ""}">
      <div class="row">${svg("flower")}<div class="grow"><b>Slot ${i + 1}</b><span>${s.field === "None" ? "Not used" : `${escH(s.field)} · ${escH(pat)} ${size} · ${s.minutes} min or ${s.backpack}% bag`}</span></div>
        <select data-path="gather.slots.${i}.field">${opts}</select></div>
      <div class="slot-grid">
        <label>Pattern<select data-path="gather.slots.${i}.pattern">${pOpts}</select></label>
        <label>Size<select data-path="gather.slots.${i}.size">${sOpts}</select></label>
        <label>Minutes<input type="number" min="1" max="240" data-path="gather.slots.${i}.minutes" data-type="int"></label>
        <label>Bag %<input type="number" min="5" max="100" data-path="gather.slots.${i}.backpack" data-type="int"></label>
        ${(gatherInfo.digi || []).some((n) => n.toLowerCase() === String(pat).toLowerCase()) ? `<label class="slot-chk" title="This pattern can pause over Digital Bee tokens so they get collected (Kettle's digi stops). Slightly shorter walks."><span>Digi stops</span><span class="chk-row"><input type="checkbox" data-path="gather.slots.${i}.digi_stops"> Stop over Digital Bee tokens</span></label>` : ""}
        <label class="slot-chk" title="After each pattern loop, walk back towards the Supreme Saturator's blue so you don't drift off the field. Needs the Supreme Saturator."><span>Field drift</span><span class="chk-row"><input type="checkbox" data-path="gather.slots.${i}.field_drift"> Walk back to the saturator</span></label>
      </div>
      <div class="slot-bar">
        <button class="btn ghost sm" data-more="${i}" aria-expanded="${slotMore.has(i)}">${slotMore.has(i) ? "Fewer options" : "More options"}</button>
        <span class="grow"></span>
        <button class="btn ghost sm" data-copy="${i}" title="Copy this slot as a Natro-style settings string">Copy settings</button>
        <button class="btn ghost sm" data-paste="${i}" title="Paste the settings string you last copied into this slot">Paste settings</button>
      </div>
      <div class="slot-grid slot-more" ${slotMore.has(i) ? "" : "hidden"}>
        <label>Width (reps)<select data-path="gather.slots.${i}.reps" data-type="int">${dflt(d && d.width)}${[1,2,3,4,5,6,7,8,9].map((n) => `<option value="${n}">${n}</option>`).join("")}</select></label>
        <label>Turn camera<select data-path="gather.slots.${i}.camera"><option value="default">Field default${d ? " (" + (d.turns && d.camera !== "None" ? escH(d.camera) : "none") + ")" : ""}</option><option value="none">Don't turn</option><option value="left">Left</option><option value="right">Right</option></select></label>
        <label>Turns<select data-path="gather.slots.${i}.turns" data-type="int">${dflt(d && d.turns)}${[1,2,3,4].map((n) => `<option value="${n}">${n} (${n * 45}°)</option>`).join("")}</select></label>
        <label>Sprinkler spot<select data-path="gather.slots.${i}.sprinkler">${sprOpts(d)}</select></label>
        <label>Distance<select data-path="gather.slots.${i}.sprinkler_dist" data-type="int">${dflt(d && d.distance)}${[1,2,3,4,5,6,7,8,9,10].map((n) => `<option value="${n}">${n}</option>`).join("")}</select></label>
        <label>Flip forward/back<select data-path="gather.slots.${i}.invert_fb">${onOff(d && d.invertFB)}</select></label>
        <label>Flip left/right<select data-path="gather.slots.${i}.invert_lr">${onOff(d && d.invertLR)}</select></label>
        <label title="Natro's Gather w/ Shift-Lock. Some patterns, like Kettle, are made for it. Turn on Shift Lock Switch in Roblox's settings first.">Shift Lock<select data-path="gather.slots.${i}.shift_lock"><option value="default">Default${d && d.shiftlock ? " (on)" : " (off, or what the pattern asks for)"}</option><option value="on">On while gathering</option><option value="off">Off</option></select></label>
        <label>Return<select data-path="gather.slots.${i}.return"><option value="default">Gather setting (${cfg.gather.return === "reset" ? "Reset" : "Walk"})</option><option value="walk">Walk</option><option value="reset">Reset</option></select></label>
      </div>
    </div>`;
  }).join("");
  bind(box);
  box.querySelectorAll("[data-more]").forEach((b) => (b.onclick = () => { const i = +b.dataset.more; slotMore.has(i) ? slotMore.delete(i) : slotMore.add(i); renderSlots(); refreshBound(box); }));
  box.querySelectorAll("[data-copy]").forEach((b) => (b.onclick = () => copySlot(+b.dataset.copy)));
  box.querySelectorAll("[data-paste]").forEach((b) => (b.onclick = () => pasteSlot(+b.dataset.paste)));
}

function renderPatterns() {
  const box = $id("pat-custom");
  if (!box) return;
  const list = gatherInfo.custom || [];
  box.innerHTML = list.length ? list.map((p) => `<div class="row sub">${svg("flower")}<div class="grow"><b>${escH(p)}</b><span>Your pattern</span></div><button class="ib" data-del="${escH(p)}" title="Remove ${escH(p)}">${svg("trash")}</button></div>`).join("")
    : `<div class="row sub"><div class="grow"><span>No patterns of your own yet. The built-in ones are always available.</span></div></div>`;
  box.querySelectorAll("[data-del]").forEach((b) => (b.onclick = async () => {
    const name = b.dataset.del, a = api();
    const used = cfg.gather.slots.filter((s) => s.pattern.toLowerCase() === name.toLowerCase()).length;
    if (!(await window.LuneUI.ask({ title: `Remove “${name}”?`, text: used ? `${used} gather slot${used > 1 ? "s use" : " uses"} it and will go back to the field default.` : "The file is deleted from your patterns folder.", ok: "Remove", danger: true }))) return;
    try { if (a) await a.DeletePattern(name); } catch (e) { toast(String(e), true); return; }
    await reloadPatterns();
    toast(`Removed ${name}`);
  }));
}

async function reloadPatterns() {
  const a = api();
  if (a && a.GetGatherInfo) gatherInfo = await a.GetGatherInfo();
  if (a) cfg = await a.GetConfig(); // a removed pattern resets slots that used it
  renderSlots(); refreshBound($id("slots")); renderPatterns(); summary();
}

async function importPatterns() {
  const a = api();
  if (!a || !a.ImportPatterns) { toast("Importing works in the Lune app, not this preview", true); return; }
  await flushAll();
  const r = await a.ImportPatterns();
  if (r.cancelled) return;
  await reloadPatterns();
  const parts = [];
  if (r.imported.length) parts.push(`Added ${r.imported.join(", ")}`);
  if (r.duplicates.length) parts.push(`${r.duplicates.length} already in Lune`);
  if (r.failed.length) parts.push(`${r.failed.length} couldn't be used (see log)`);
  toast(parts.join(" · ") || "Nothing imported", !r.imported.length && r.failed.length > 0);
}

const GIVER = { spirit: "Spirit Bear", polar: "Polar Bear", black: "Black Bear", brown: "Brown Bear", riley: "Riley Bee", bucko: "Bucko Bee", honey: "Honey Bee" };
function renderQuests(list) {
  const box = $id("q-progress");
  if (!box || !list) return;
  if (!list.length) return;
  const st = { complete: ["Done", "ok"], incomplete: ["To do", "todo"], unknown: ["?", "unk"] };
  box.innerHTML = list.map((q) => {
    const head = `<div class="row"><div class="grow"><b>${escH(GIVER[q.giver] || q.giver)}</b><span>${q.found ? escH(q.name || "Quest") : "No quest in your log"}</span></div></div>`;
    const goals = (q.goals || []).map((g) => {
      const [label, cls] = st[g.state] || st.unknown;
      const who = g.kind === "collect" ? `Lune · ${escH(g.where)}` : "You";
      return `<div class="row sub q-goal"><span class="q-st ${cls}">${label}</span><div class="grow"><span>${escH(g.text)}</span></div><span class="q-who">${who}</span></div>`;
    }).join("");
    return head + goals;
  }).join("");
  const t = list.map((q) => q.read).filter(Boolean).sort().pop();
  if (t) $id("q-read").textContent = "· read " + new Date(t).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
}

function summary() {
  if (!cfg) return;
  const s = cfg.gather.slots.find((x) => x.field !== "None");
  $id("st-field").textContent = s ? s.field : "None";
  const d = s && gatherInfo.defaults[s.field];
  $id("st-mode").textContent = s ? (s.pattern === "default" ? (d ? d.pattern : "Field default") : s.pattern) + " pattern" : "—";
  const q = Object.entries(cfg.quests).filter(([, v]) => v === true).map(([k]) => k[0].toUpperCase() + k.slice(1));
  $id("st-quests").textContent = q.length ? q.join(", ") : "Off";
  document.dispatchEvent(new CustomEvent("lune-config"));
}

// ---------- navigation ----------
function showTab(tab, sub) {
  [tab, sub] = resolvePage(tab, sub);
  const pages = [...document.querySelectorAll(`.page[data-tab="${tab}"]`)];
  if (!pages.some((p) => p.dataset.sub === sub)) sub = lastSub[tab] || pages[0].dataset.sub;
  curTab = tab;
  lastSub[tab] = sub;
  document.querySelectorAll("#tabs button").forEach((b) => b.classList.toggle("on", b.dataset.tab === tab));
  $id("tab-title").textContent = TAB_TITLES[tab];
  $id("subnav").innerHTML = pages.map((p) => `<button data-sub="${p.dataset.sub}" class="${p.dataset.sub === sub ? "on" : ""}">${p.dataset.label}</button>`).join("");
  document.querySelectorAll("#subnav button").forEach((b) => (b.onclick = () => showTab(tab, b.dataset.sub)));
  const onBtn = $id("subnav").querySelector(".on");
  if (onBtn) onBtn.scrollIntoView({ inline: "nearest", block: "nearest" });
  document.querySelectorAll(".page").forEach((p) => p.classList.toggle("on", p.dataset.tab === tab && p.dataset.sub === sub));
  $id("content").scrollTop = 0;
  document.body.classList.toggle("tab-hive", tab === "hive");
  if (tab === "hive") { if (window.LuneHive) window.LuneHive.open(); if (window.LuneGear) window.LuneGear.open(); }
  if (tab === "overview" && sub === "log") renderLog();
  window.dispatchEvent(new CustomEvent("lune-page", { detail: { tab, sub } }));
  if (cfg && cfg.settings.last_tab !== tab + "/" + sub) { cfg.settings.last_tab = tab + "/" + sub; save(); }
}
// external links open in the normal browser (inside the app window they would do nothing)
document.addEventListener("click", (e) => {
  const l = e.target.closest('a[href^="http"]');
  if (!l) return;
  e.preventDefault();
  if (window.runtime && window.runtime.BrowserOpenURL) window.runtime.BrowserOpenURL(l.href); else window.open(l.href, "_blank");
});
document.addEventListener("click", (e) => {
  const a = e.target.closest("[data-go]");
  if (!a) return;
  e.preventDefault();
  const [t, s] = a.dataset.go.split("/");
  showTab(t, s);
});

// ---------- global search (Ctrl+K) ----------
function searchIndex() {
  const out = [];
  document.querySelectorAll(".page").forEach((p) => {
    const tab = p.dataset.tab, sub = p.dataset.sub, where = TAB_TITLES[tab] + (document.querySelectorAll(`.page[data-tab="${tab}"]`).length > 1 ? " › " + p.dataset.label : "");
    out.push({ kind: "Page", title: where, sub: "", go: () => showTab(tab, sub) });
    p.querySelectorAll(".row").forEach((r) => {
      const b = r.querySelector(".grow > b");
      if (!b) return;
      const d = r.querySelector(".grow > span");
      out.push({ kind: "Setting", title: b.textContent, sub: where + (d ? " — " + d.textContent : ""), go: () => { showTab(tab, sub); setTimeout(() => { r.scrollIntoView({ block: "center" }); r.classList.add("flash"); setTimeout(() => r.classList.remove("flash"), 1400); }, 30); } });
    });
  });
  if (window.LuneHive) for (const b of window.LuneHive.bees()) out.push({ kind: "Bee", title: b.name + " Bee", sub: "Hive & Gear › Hive", go: () => { showTab("hive", "builder"); setTimeout(() => window.LuneHive.findBee(b.name), 60); } });
  if (window.LuneGear) for (const i of window.LuneGear.items()) out.push({ kind: "Gear", title: i.name, sub: "Hive & Gear › Collection", go: () => { showTab("hive", "collection"); setTimeout(() => window.LuneGear.show(i.id), 60); } });
  return out;
}
function openSearch() {
  if (!window.LuneUI || document.querySelector(".gs-dlg")) return;
  if (window.LuneHive) window.LuneHive.open();
  if (window.LuneGear) window.LuneGear.open();
  const idx = searchIndex();
  const m = window.LuneUI.modal(`<div class="gs"><input type="text" id="gs-q" placeholder="Search pages, settings, bees and gear…" autocomplete="off"><div class="gs-r" id="gs-r"></div></div>`, "gs-dlg");
  let sel = 0, hits = [];
  const draw = () => {
    const q = m.querySelector("#gs-q").value.trim().toLowerCase();
    const score = (it) => { const t = it.title.toLowerCase(); if (!q) return it.kind === "Page" ? 1 : 0; if (t.startsWith(q)) return 3; if (t.includes(q)) return 2; return (it.sub || "").toLowerCase().includes(q) ? 1 : 0; };
    hits = idx.map((it) => [score(it), it]).filter(([s]) => s > 0).sort((a, b) => b[0] - a[0]).slice(0, 40).map(([, it]) => it);
    sel = Math.min(sel, Math.max(0, hits.length - 1));
    m.querySelector("#gs-r").innerHTML = hits.length ? hits.map((h, i) => `<button class="${i === sel ? "on" : ""}" data-i="${i}"><em>${h.kind}</em><b>${escH(h.title)}</b><span>${escH(h.sub)}</span></button>`).join("") : `<div class="hv-none">Nothing found.</div>`;
    m.querySelectorAll("#gs-r button").forEach((b) => (b.onclick = () => pick(+b.dataset.i)));
  };
  const pick = (i) => { const h = hits[i]; if (!h) return; m.close(); h.go(); };
  const q = m.querySelector("#gs-q");
  q.oninput = () => { sel = 0; draw(); };
  q.onkeydown = (e) => {
    if (e.key === "ArrowDown") { e.preventDefault(); sel = Math.min(hits.length - 1, sel + 1); draw(); m.querySelector("#gs-r .on")?.scrollIntoView({ block: "nearest" }); }
    else if (e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(0, sel - 1); draw(); m.querySelector("#gs-r .on")?.scrollIntoView({ block: "nearest" }); }
    else if (e.key === "Enter") pick(sel);
  };
  draw();
  setTimeout(() => q.focus(), 30);
}

// ---------- saving everything before closing ----------
async function flushAll() {
  const jobs = [saveNow()];
  if (window.LuneHive && window.LuneHive.flush) jobs.push(window.LuneHive.flush());
  if (window.LuneGear && window.LuneGear.flush) jobs.push(window.LuneGear.flush());
  for (const m of [window.LuneKill, window.LuneCollect, window.LuneProgress, window.LuneHome]) if (m && m.flush) jobs.push(m.flush());
  await Promise.allSettled(jobs);
}
window.LuneApp.flushAll = flushAll;

function previewConfig() { // browser preview only (no Go backend); same shape as config.Defaults()
  const slot = { field: "None", mode: "pattern", pattern: "default", size: "default", minutes: 10, backpack: 95, reps: 0, camera: "default", turns: 0, sprinkler: "default", sprinkler_dist: 0, invert_fb: "default", invert_lr: "default", return: "default", shift_lock: "default", digi_stops: false, field_drift: false };
  return { version: 1, gather: { slots: [{ ...slot, field: "Pine Tree" }, { ...slot }, { ...slot }], return: "walk", sprinkler: "default", sprinkler_type: "basic", travel: "walk", hive_bees: 50 }, quests: { spirit: false, polar: false, black: false, brown: false, riley: false, bucko: false, honey: false, order: "spirit_first" }, collect: { clock: true, wealth_shrine: false, dispensers: true, ant_pass: false, boosters: false, shrine_item: "Treat", shrine_amount: 15000 }, kill: { ladybugs: false, rhinos: false, spider: false, mantis: false, scorpions: false, werewolf: false }, webhook: { url: "", every_min: 5, screenshots: true, ping_user: "", quest_pings: true, name: "", avatar: "" }, settings: { hive_slot: 1, move_speed: 28, key_delay_ms: 20, accent: "#F7A52F", ui_scale: 100, hive_orient: "vertical", last_tab: "", log_limit: 1000, auto_backup: true, profile: "", reopen_last: true, window_size: "compact", stay_on_top: false }, hotkeys: { start: "F1", pause: "F2", stop: "F3" } };
}
window.LuneApp.previewConfig = previewConfig;

async function init() {
  if (started) return;
  started = true;
  const a = api();
  if (a) {
    cfg = await a.GetConfig();
    fields = await a.GetFields();
    if (a.GetGatherInfo) gatherInfo = await a.GetGatherInfo();
    const info = await a.UIReady();
    $id("ver").textContent = "v" + info.version;
    if (info.honey) setHoney(info.honey); // the honey saved when Lune last closed
    if (window.LuneHome) await window.LuneHome.init();
    if (info.name) { document.title = info.name; document.querySelectorAll(".appname").forEach((e) => (e.textContent = info.name)); }
    if (!info.ocr) app.log("warn", new Date().toTimeString().slice(0, 8), "Windows OCR isn't available, so honey and quest reading are off.");
  } else { // plain browser preview: empty defaults, nothing fake
    cfg = previewConfig();
    setTimeout(() => window.LuneHome && window.LuneHome.init(), 0);
    fields = ["Sunflower", "Dandelion", "Mushroom", "Blue Flower", "Clover", "Strawberry", "Spider", "Bamboo", "Pineapple", "Stump", "Cactus", "Pumpkin", "Pine Tree", "Rose", "Mountain Top", "Pepper", "Coconut"];
    gatherInfo = { patterns: ["Auryn", "CornerXSnake", "Diamonds", "Fork", "Lines", "Slimline", "Snake", "Squares", "Stationary", "SuperCat", "XSnake", "e_lol"], defaults: {} };
  }
  cfg.hotkeys ||= { start: "F1", pause: "F2", stop: "F3" };
  cfg.theme = window.LuneTheme.apply(cfg.theme && cfg.theme.colors ? cfg.theme : migrateAccent(cfg));
  cfg.settings.ui_scale = applyScale(cfg.settings.ui_scale || 100);
  pinState();
  cfg.settings.hive_orient ||= "auto";
  document.querySelectorAll("#tabs button").forEach((b) => (b.onclick = () => showTab(b.dataset.tab)));
  renderSlots();
  renderPatterns();
  if (api() && api().GetQuests) api().GetQuests().then(renderQuests).catch(() => {});
  $id("pat-import").onclick = importPatterns;
  $id("pat-folder").onclick = () => { const a = api(); if (a && a.OpenPatternsFolder) a.OpenPatternsFolder(); else toast("Opens in the Lune app", true); };
  bind($id("content"));
  summary();
  applyHotkeyLabels();
  app.setState("stopped");
  renderLog();
  const [lt, ls] = (cfg.settings.reopen_last && cfg.settings.last_tab ? cfg.settings.last_tab : "overview/dashboard").split("/");
  showTab(lt, ls);
  $id("b-start").onclick = () => api() && api().Start();
  $id("b-pause").onclick = () => api() && api().Pause();
  $id("b-stop").onclick = () => api() && api().Stop();
  $id("w-pin").onclick = () => { if (!cfg) return; cfg.settings.stay_on_top = !cfg.settings.stay_on_top; save(); refreshBound(); toast(cfg.settings.stay_on_top ? "Lune stays on top" : "Lune no longer stays on top"); };
  $id("w-min").onclick = () => api() && api().WinMinimize();
  $id("w-close").onclick = async () => { await flushAll(); if (api()) api().WinClose(); };
  $id("gs-open").onclick = openSearch;
  $id("log-q").oninput = renderLog;
  $id("log-lvl").onchange = renderLog;
  const logText = () => LOG.lines.filter(logMatch).map((l) => `${l.time} [${l.kind.toUpperCase()}] ${l.text}`).join("\r\n");
  $id("log-copy").onclick = async () => {
    const t = logText();
    if (!t) return toast("Nothing to copy");
    try { await navigator.clipboard.writeText(t); toast("Copied " + t.split("\r\n").length + " lines"); }
    catch { if (window.runtime && window.runtime.ClipboardSetText) { await window.runtime.ClipboardSetText(t); toast("Copied"); } else toast("Couldn't copy", true); }
  };
  $id("log-export").onclick = async () => {
    const t = logText();
    if (!t) return toast("Nothing to export");
    if (!api()) return toast("Export works in the Lune app", true);
    try { const p = await api().SaveTextFile("lune-log-" + new Date().toISOString().slice(0, 10) + ".txt", t, "Text file", "*.txt"); if (p) toast("Saved log to " + p); }
    catch (e) { toast("Couldn't save: " + e, true); }
  };
  $id("clear").onclick = async () => {
    if (!LOG.lines.length) return;
    const ok = await window.LuneUI.ask({ title: "Clear the log?", text: `Removes all ${LOG.lines.length} lines. Export first if you need them.`, ok: "Clear", danger: true });
    if (ok) { LOG.lines = []; LOG.errors = 0; renderLog(); renderErrors(); }
  };
  const toolName = (t) => t.replace(/(^|_)([a-z])/g, (_, __, c) => c.toUpperCase()); // tool_read_honey -> ToolReadHoney
  document.querySelectorAll("[data-tool]").forEach((b) => (b.onclick = async () => {
    if (!api()) return toast("Tools work in the Lune app", true);
    b.disabled = true;
    try { await api()[toolName(b.dataset.tool)](); } finally { setTimeout(() => (b.disabled = false), 600); }
    if (curTab !== "overview") toast("Done — see the log for the result");
  }));
  if (window.runtime) {
    window.runtime.EventsOn("log", (kind, time, text) => app.log(kind, time, text));
    window.runtime.EventsOn("state", (s, why) => app.setState(s, why));
    window.runtime.EventsOn("field", (f, why) => document.dispatchEvent(new CustomEvent("lune-field", { detail: { field: f, why } })));
    window.runtime.EventsOn("honey", (h) => setHoney(h));
    window.runtime.EventsOn("quests", (list) => renderQuests(list));
    window.runtime.EventsOn("flush", flushAll);
  }
  window.__luneReady = true;
  window.dispatchEvent(new Event("lune-ready"));
}
// older configs only had an accent color
function migrateAccent(c) {
  const t = window.LuneTheme.fromBuiltin("lune");
  const acc = window.LuneTheme.hex(c.settings && c.settings.accent);
  if (acc && acc !== "#f7a52f") { t.colors.accent = acc; t.colors.hl = acc; t.name = "Default Lune (custom accent)"; }
  return t;
}

// Wails injects window.go / window.runtime before the page scripts finish; poll briefly, then fall back to preview mode
(function waitForWails(tries) {
  if (api() && window.runtime) return init();
  if (tries <= 0) return init();
  setTimeout(() => waitForWails(tries - 1), 50);
})(40);
