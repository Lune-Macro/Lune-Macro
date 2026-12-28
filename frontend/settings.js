// Lune Settings: themes, appearance, macro profiles, resets, data & backups, about.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const A = () => (window.go && window.go.main && window.go.main.App) || null;
  const L = () => window.LuneApp;
  const T = () => window.LuneTheme;
  const UI = () => window.LuneUI;
  const cfg = () => L().cfg;
  const PROFILE_KEYS = ["gather", "quests", "collect", "kill"]; // what a macro profile holds

  // ---------- theme state ----------
  let customs = [], themeSaveT = null;
  function setTheme(t, { quiet } = {}) {
    cfg().theme = T().apply(t);
    clearTimeout(themeSaveT);
    themeSaveT = setTimeout(() => L().save(), 250);
    renderThemeControls();
    if (!quiet) renderThemes();
  }
  const editTheme = (patch) => setTheme({ ...cfg().theme, ...patch, modified: true }, { quiet: true });

  function preview(colors) {
    const c = colors;
    return `<span class="th-pv" style="background:${c.bg}"><i style="background:${c.rail}"></i><b style="background:${c.panel};border-color:${c.line}"><u style="background:${c.text}"></u><u style="background:${c.muted};width:40%"></u><s style="background:${c.accent}"></s></b></span>`;
  }
  async function loadCustoms() {
    if (!A()) return (customs = []);
    try {
      const list = await A().DocList("theme");
      customs = await Promise.all(list.map(async (m) => {
        try { const d = await A().DocLoad("theme", m.id); return { ...m, theme: typeof d.data === "string" ? JSON.parse(d.data) : d.data }; }
        catch { return { ...m, theme: null }; } // damaged theme file: skipped
      }));
    } catch (e) { customs = []; UI().toast("Couldn't read your themes: " + e, true); }
  }

  function renderThemes() {
    const cur = cfg().theme;
    const card = (key, name, colors, extra = "", logo = "lune") => `<button class="th-card ${extra}" data-k="${key}">${preview(colors)}<span><img src="logos/${logo}.png" alt="">${esc(name)}</span></button>`;
    const B = T().BUILTIN;
    let html = Object.entries(B).map(([k, b]) => card("b:" + k, b.name, b.colors, cur.base === k && !cur.custom && !cur.modified ? "on" : "", k)).join("");
    html += customs.filter((c) => c.theme).map((c) => card("c:" + c.id, c.name, T().normalize(c.theme).colors, cur.custom === c.id && !cur.modified ? "on custom" : "custom", T().normalize(c.theme).logo)).join("");
    $("th-grid").innerHTML = html;
    $("th-grid").querySelectorAll(".th-card").forEach((b) => {
      b.onclick = () => pickTheme(b.dataset.k);
      b.oncontextmenu = (e) => { e.preventDefault(); if (b.dataset.k.startsWith("c:")) customMenu(b.dataset.k.slice(2), e); };
    });
    $("th-logos").innerHTML = T().LOGOS.map((id) => `<button data-logo-id="${id}" class="${cur.logo === id ? "on" : ""}" title="${esc(T().BUILTIN[id].name)} logo"><img src="logos/${id}.png" alt=""></button>`).join("");
    $("th-logos").querySelectorAll("button").forEach((b) => (b.onclick = () => { editTheme({ logo: b.dataset.logoId }); renderThemes(); }));
    $("th-cur-name").textContent = cur.name;
    $("th-mod").hidden = !cur.modified;
    const up = $("th-update");
    const mine = cur.custom && customs.find((c) => c.id === cur.custom);
    up.hidden = !(mine && cur.modified);
    if (mine) up.querySelector("span").textContent = mine.name;
  }
  function pickTheme(key) {
    const cur = cfg().theme, keep = { radius: cur.radius, font: cur.font, fontSize: cur.fontSize, density: cur.density, anim: cur.anim, bgImage: cur.bgImage, bgDim: cur.bgDim };
    if (key.startsWith("b:")) {
      const id = key.slice(2), b = T().BUILTIN[id];
      setTheme({ ...keep, base: id, logo: id, name: b.name, colors: { ...b.colors } }); // colors + logo change, your appearance choices stay
    } else {
      const c = customs.find((x) => x.id === key.slice(2));
      if (c && c.theme) setTheme({ ...T().normalize(c.theme), custom: c.id, name: c.name, modified: false });
    }
  }
  function customMenu(id, e) {
    const c = customs.find((x) => x.id === id);
    UI().menu(e.clientX, e.clientY, [
      { head: c.name },
      { label: "Use", act: () => pickTheme("c:" + id) },
      { label: "Rename…", act: async () => { const n = await UI().ask({ title: "Rename theme", value: c.name, ok: "Rename" }); if (n) { await A().DocRename("theme", id, n); if (cfg().theme.custom === id) cfg().theme.name = n; await refreshThemes(); } } },
      { label: "Duplicate", act: async () => { await A().DocDuplicate("theme", id); await refreshThemes(); UI().toast("Theme duplicated"); } },
      { label: "Export…", act: () => exportTheme({ ...c.theme, name: c.name }) },
      { sep: true },
      { label: "Delete", danger: true, act: async () => { if (await UI().ask({ title: `Delete “${c.name}”?`, text: "This theme will be removed from Lune.", ok: "Delete", danger: true })) { await A().DocDelete("theme", id); if (cfg().theme.custom === id) { delete cfg().theme.custom; cfg().theme.modified = true; } await refreshThemes(); UI().toast("Theme deleted"); } } },
    ]);
  }
  async function refreshThemes() { await loadCustoms(); renderThemes(); }

  const COLOR_INFO = {
    bg: ["Background", "Behind everything"], panel: ["Panels", "Cards, lists and side panels"], rail: ["Sidebar", "The navigation bar on the left"],
    line: ["Borders", "Lines between rows and around panels"], text: ["Text", "Main text"], muted: ["Secondary text", "Descriptions and labels"],
    accent: ["Accent", "Main buttons, toggles, links"], accent2: ["Secondary accent", "Links and smaller highlights"],
    hl: ["Highlight", "Selected items, tabs and hive cells"], btn: ["Buttons", "Normal (non-accent) buttons"],
  };
  function renderThemeControls() {
    const t = cfg().theme;
    const box = $("th-colors");
    if (!box.dataset.built) {
      box.dataset.built = 1;
      box.innerHTML = T().COLOR_KEYS.map((k) => `<div class="row"><div class="grow"><b>${COLOR_INFO[k][0]}</b><span>${COLOR_INFO[k][1]}</span></div>
        <div class="clr"><input type="text" class="hex" data-c="${k}" maxlength="7" spellcheck="false"><input type="color" data-c="${k}"></div></div>`).join("");
      box.querySelectorAll("[data-c]").forEach((inp) => {
        const k = inp.dataset.c;
        inp.addEventListener("input", () => {
          const v = T().hex(inp.value);
          inp.classList.toggle("bad", inp.type === "text" && !v);
          if (!v) return;
          box.querySelectorAll(`[data-c="${k}"]`).forEach((o) => { if (o !== inp) o.value = v; });
          editTheme({ colors: { ...cfg().theme.colors, [k]: v } });
          renderThemes();
        });
        if (inp.type === "text") inp.addEventListener("blur", () => { inp.value = cfg().theme.colors[k]; inp.classList.remove("bad"); });
      });
    }
    box.querySelectorAll("[data-c]").forEach((inp) => { if (document.activeElement !== inp) inp.value = t.colors[inp.dataset.c]; });
    // contrast warning
    const low = T().contrast(t.colors.text, t.colors.panel) < 4.5 || T().contrast(t.colors.muted, t.colors.panel) < 2.5;
    box.classList.toggle("lowc", low);
    let warn = box.querySelector(".th-warn");
    if (low && !warn) { warn = document.createElement("div"); warn.className = "th-warn"; warn.textContent = "Text may be hard to read on these panels. Try a lighter text color or darker panels."; box.prepend(warn); }
    if (!low && warn) warn.remove();
    document.querySelectorAll("[data-theme]").forEach((el) => { if (document.activeElement !== el) el.value = t[el.dataset.theme]; });
    $("rad-v").textContent = t.radius + "px";
    $("dim-v").textContent = (100 - t.bgDim) + "%";
    $("bg-clear").disabled = !t.bgImage;
    $("bg-dim-row").classList.toggle("off", !t.bgImage);
  }

  function exportTheme(t) {
    const out = T().normalize(t);
    delete out.custom; delete out.modified;
    const json = JSON.stringify({ lune_theme: 1, ...out }, null, 2);
    if (!A()) return UI().toast("Export works in the Lune app", true);
    A().SaveTextFile((out.name || "theme").replace(/[^\w\- ]+/g, "").trim() + ".lune-theme.json", json, "Lune theme", "*.json")
      .then((p) => p && UI().toast("Theme exported")).catch((e) => UI().toast("Couldn't export: " + e, true));
  }
  async function importTheme() {
    if (!A()) return UI().toast("Import works in the Lune app", true);
    let txt;
    try { txt = await A().OpenTextFile("Lune theme", "*.json"); } catch (e) { return UI().toast("Couldn't open: " + e, true); }
    if (!txt) return;
    let t;
    try { t = JSON.parse(txt); } catch { return UI().toast("That file isn't a theme (not valid JSON)", true); }
    if (!t || typeof t !== "object" || !t.colors) return UI().toast("That file isn't a Lune theme", true);
    t = T().normalize(t);
    delete t.custom; delete t.modified;
    try {
      const d = await A().DocSave("theme", "", t.name || "Imported theme", JSON.stringify(t));
      await refreshThemes();
      pickTheme("c:" + d.id);
      UI().toast(`Imported “${d.name}”`);
    } catch (e) { UI().toast("Couldn't save the theme: " + e, true); }
  }

  // ---------- macro profiles ----------
  let profiles = [];
  async function loadProfiles() {
    if (!A()) { profiles = []; return renderProfiles(); }
    try { profiles = await A().DocList("profile"); } catch (e) { profiles = []; UI().toast("Couldn't read profiles: " + e, true); }
    renderProfiles();
  }
  const snapshot = () => JSON.stringify(Object.fromEntries(PROFILE_KEYS.map((k) => [k, cfg()[k]])));
  function renderProfiles() {
    const cur = cfg().settings.profile;
    const ago = (t) => { const d = (Date.now() - new Date(t)) / 60000; return d < 1 ? "just now" : d < 60 ? Math.round(d) + " min ago" : d < 1440 ? Math.round(d / 60) + " h ago" : Math.round(d / 1440) + " d ago"; };
    $("pf-list").innerHTML = profiles.length ? profiles.map((p) => `<div class="row pf-row ${p.name === cur ? "cur" : ""}" data-id="${p.id}">
        <div class="grow"><b>${esc(p.name)}${p.name === cur ? ' <em class="chip ok">Loaded</em>' : ""}</b><span>${p.used && new Date(p.used).getFullYear() > 2000 ? "Used " + ago(p.used) : "Saved " + ago(p.updated)}</span></div>
        <button class="btn" data-a="load">Load</button><button class="ib" data-a="more" title="More"><svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/></svg></button></div>`).join("")
      : `<div class="row"><div class="grow"><span>No profiles yet. Set up Gather, Quests, Bugs and Collect, then save them as a profile.</span></div></div>`;
    $("pf-list").querySelectorAll(".pf-row").forEach((r) => {
      const p = profiles.find((x) => x.id === r.dataset.id);
      r.querySelector('[data-a="load"]').onclick = () => loadProfile(p);
      const more = (e) => UI().menu(e.clientX, e.clientY, [
        { head: p.name },
        { label: "Update with current setup", act: async () => { await A().DocSave("profile", p.id, p.name, snapshot()); cfg().settings.profile = p.name; L().save(); await loadProfiles(); UI().toast(`Updated “${p.name}”`); } },
        { label: "Rename…", act: async () => { const n = await UI().ask({ title: "Rename profile", value: p.name, ok: "Rename" }); if (n) { const d = await A().DocRename("profile", p.id, n); if (cfg().settings.profile === p.name) { cfg().settings.profile = d.name; L().save(); } await loadProfiles(); } } },
        { label: "Duplicate", act: async () => { await A().DocDuplicate("profile", p.id); await loadProfiles(); UI().toast("Profile duplicated"); } },
        { sep: true },
        { label: "Delete", danger: true, act: async () => { if (await UI().ask({ title: `Delete “${p.name}”?`, text: "Your current settings stay as they are.", ok: "Delete", danger: true })) { await A().DocDelete("profile", p.id); if (cfg().settings.profile === p.name) { cfg().settings.profile = ""; L().save(); } await loadProfiles(); } } },
      ]);
      r.querySelector('[data-a="more"]').onclick = more;
      r.oncontextmenu = (e) => { e.preventDefault(); more(e); };
    });
    // quick switch on the dashboard
    const q = $("pf-quick");
    q.innerHTML = `<option value="">${cur ? "—" : "No profile"}</option>` + profiles.map((p) => `<option value="${p.id}" ${p.name === cur ? "selected" : ""}>${esc(p.name)}</option>`).join("");
    q.disabled = !profiles.length;
    q.title = profiles.length ? "Switch macro profile" : "Save a profile in Settings → Macro first";
  }
  async function loadProfile(p) {
    try {
      const d = await A().DocUse("profile", p.id);
      const data = typeof d.data === "string" ? JSON.parse(d.data) : d.data;
      for (const k of PROFILE_KEYS) if (data[k]) cfg()[k] = data[k];
      cfg().settings.profile = d.name;
      await L().saveNow();
      L().cfg = await A().GetConfig(); // sanitized copy from Go
      L().refreshBound();
      await loadProfiles();
      UI().toast(`Loaded “${d.name}”`);
    } catch (e) { UI().toast("Couldn't load that profile: " + e, true); }
  }

  // ---------- data & backups ----------
  async function renderData() {
    if (!A()) { $("bk-list").innerHTML = `<div class="row"><div class="grow"><span>Backups work in the Lune app.</span></div></div>`; $("data-dir").textContent = "%APPDATA%\\Lune"; return; }
    let info;
    try { info = await A().DataInfo(); } catch (e) { $("bk-list").innerHTML = `<div class="row"><div class="grow"><span class="err">Couldn't read backups: ${esc(e)}</span></div></div>`; return; }
    $("data-dir").textContent = info.dir;
    $("ab-build").textContent = `${info.version} · ${info.go} · ${info.os}`;
    const kind = (n) => (n.includes("-auto-") ? "Automatic" : n.includes("-before-") ? "Safety copy" : n.includes("-export-") ? "Export" : "Manual");
    const size = (b) => (b > 1 << 20 ? (b / (1 << 20)).toFixed(1) + " MB" : Math.max(1, Math.round(b / 1024)) + " KB");
    $("bk-list").innerHTML = info.backups.length ? info.backups.map((b) => `<div class="row" data-n="${esc(b.name)}"><div class="grow"><b>${new Date(b.created).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })}</b><span>${kind(b.name)} · ${size(b.size)}</span></div><button class="btn" data-r>Restore</button></div>`).join("")
      : `<div class="row"><div class="grow"><span>No backups yet.</span></div></div>`;
    $("bk-list").querySelectorAll("[data-r]").forEach((b) => (b.onclick = () => restore(b.closest(".row").dataset.n)));
  }
  async function restore(name) {
    const ok = await UI().ask({ title: name ? "Restore this backup?" : "Restore from a file?", text: "Your current settings, hives, gear, profiles and themes are replaced. A safety copy of them is saved first, so you can undo this from the list.", ok: "Restore", danger: true });
    if (!ok) return;
    try {
      await L().flushAll();
      const safety = await A().BackupRestore(name || "");
      if (!safety && !name) return; // cancelled file picker
      UI().toast("Restored. Reloading…");
      setTimeout(() => A().ReloadApp(), 700);
    } catch (e) { UI().toast("Restore failed: " + e, true); }
  }

  // ---------- resets ----------
  const RESET = {
    game: (d) => { for (const k of ["hive_slot", "move_speed", "key_delay_ms"]) cfg().settings[k] = d.settings[k]; cfg().gather.sprinkler_type = d.gather.sprinkler_type; },
    webhook: (d) => { cfg().webhook = d.webhook; },
    hotkeys: (d) => { cfg().hotkeys = d.hotkeys; },
  };
  async function defaults() { return A() ? A().GetDefaults() : L().previewConfig(); }

  // ---------- wiring ----------
  function wire() {
    document.querySelectorAll("[data-theme]").forEach((el) => {
      const k = el.dataset.theme;
      el.addEventListener(el.type === "range" ? "input" : "change", () => {
        const v = el.type === "range" || k === "fontSize" ? Number(el.value) : el.value;
        editTheme({ [k]: v });
        if (k === "fontSize" || k === "density") window.dispatchEvent(new Event("lune-resize"));
      });
    });
    $("bg-pick").onclick = async () => {
      if (!A()) return UI().toast("Background images work in the Lune app", true);
      try { const url = await A().PickImage(); if (url) { editTheme({ bgImage: url }); UI().toast("Background set"); } } catch (e) { UI().toast(String(e), true); }
    };
    $("bg-clear").onclick = () => editTheme({ bgImage: "" });
    $("appear-reset").onclick = () => { editTheme({ ...T().DEFAULTS }); cfg().settings.ui_scale = 100; window.LuneApp.refreshBound(); document.getElementById("ui-scale").dispatchEvent(new Event("change")); UI().toast("Appearance reset"); };
    $("th-reset").onclick = async () => { if (await UI().ask({ title: "Reset to Default Lune?", text: "Colors, font, roundness and background go back to Lune's defaults. Saved custom themes are kept.", ok: "Reset" })) { setTheme(T().fromBuiltin("lune")); UI().toast("Theme reset"); } };
    $("th-save").onclick = async () => {
      if (!A()) return UI().toast("Saving themes works in the Lune app", true);
      const n = await UI().ask({ title: "Save theme", value: cfg().theme.modified ? cfg().theme.name.replace(/ \(edited\)$/, "") + " (custom)" : cfg().theme.name + " (copy)", ok: "Save" });
      if (!n) return;
      const t = { ...cfg().theme, name: n }; delete t.custom; delete t.modified;
      try { const d = await A().DocSave("theme", "", n, JSON.stringify(t)); await loadCustoms(); setTheme({ ...t, custom: d.id, name: d.name, modified: false }); UI().toast(`Saved “${d.name}”`); }
      catch (e) { UI().toast("Couldn't save: " + e, true); }
    };
    $("th-update").onclick = async () => {
      const t = { ...cfg().theme }, id = t.custom, name = customs.find((c) => c.id === id).name; delete t.custom; delete t.modified;
      try { await A().DocSave("theme", id, name, JSON.stringify({ ...t, name })); await loadCustoms(); setTheme({ ...t, custom: id, name, modified: false }); UI().toast(`Updated “${name}”`); }
      catch (e) { UI().toast("Couldn't save: " + e, true); }
    };
    $("th-export").onclick = () => exportTheme(cfg().theme);
    $("th-import").onclick = importTheme;

    $("pf-new").onclick = async () => {
      if (!A()) return UI().toast("Profiles work in the Lune app", true);
      const n = await UI().ask({ title: "Save setup as profile", value: cfg().settings.profile || "My setup", ok: "Save" });
      if (!n) return;
      try { const d = await A().DocSave("profile", "", n, snapshot()); cfg().settings.profile = d.name; L().save(); await loadProfiles(); UI().toast(`Saved profile “${d.name}”`); }
      catch (e) { UI().toast("Couldn't save: " + e, true); }
    };
    $("pf-quick").onchange = (e) => { const p = profiles.find((x) => x.id === e.target.value); if (p) loadProfile(p); };
    document.querySelectorAll("[data-reset]").forEach((b) => (b.onclick = async () => {
      const d = await defaults();
      RESET[b.dataset.reset](d);
      L().refreshBound(); L().applyHotkeyLabels(); L().save();
      UI().toast("Reset to defaults");
    }));
    $("reset-all").onclick = async () => {
      const ok = await UI().ask({ title: "Reset all settings?", text: "Every setting goes back to default (theme included). Hives, gear loadouts, profiles and saved themes are kept, and a backup is made first.", ok: "Reset everything", danger: true });
      if (!ok) return;
      try {
        L().cfg = A() ? await A().ResetAll() : L().previewConfig();
        L().cfg.theme = T().apply(T().fromBuiltin("lune"));
        await L().saveNow();
        L().refreshBound(); L().applyHotkeyLabels();
        document.getElementById("ui-scale").dispatchEvent(new Event("change"));
        renderThemes(); renderThemeControls(); loadProfiles();
        UI().toast("All settings reset");
      } catch (e) { UI().toast("Couldn't reset: " + e, true); }
    };
    $("bk-now").onclick = async () => {
      if (!A()) return UI().toast("Backups work in the Lune app", true);
      const b = $("bk-now"); b.disabled = true;
      try { await L().flushAll(); await A().BackupCreate(); UI().toast("Backup created"); renderData(); }
      catch (e) { UI().toast("Backup failed: " + e, true); } finally { b.disabled = false; }
    };
    $("bk-export").onclick = async () => { if (!A()) return; try { await L().flushAll(); const p = await A().BackupExport(); if (p) UI().toast("Saved to " + p); } catch (e) { UI().toast("Export failed: " + e, true); } };
    $("bk-import").onclick = () => A() ? restore("") : UI().toast("Restore works in the Lune app", true);
    $("bk-folder").onclick = () => A() && A().OpenBackupsFolder();
    $("data-open").onclick = () => A() && A().OpenDataFolder();
    $("cfg-export").onclick = async () => {
      if (!A()) return;
      await L().saveNow();
      const c = { ...cfg() }; delete c.window;
      try { const p = await A().SaveTextFile("lune-settings.json", JSON.stringify({ lune_settings: 1, ...c }, null, 2), "Lune settings", "*.json"); if (p) UI().toast("Settings exported"); } catch (e) { UI().toast(String(e), true); }
    };
    $("cfg-import").onclick = async () => {
      if (!A()) return;
      let txt; try { txt = await A().OpenTextFile("Lune settings", "*.json"); } catch (e) { return UI().toast(String(e), true); }
      if (!txt) return;
      let c; try { c = JSON.parse(txt); } catch { return UI().toast("That file isn't valid settings (JSON)", true); }
      if (!c || !c.gather || !c.settings) return UI().toast("That file isn't a Lune settings file", true);
      if (!(await UI().ask({ title: "Import these settings?", text: "Your current settings are replaced. Hives, gear and profiles aren't touched.", ok: "Import" }))) return;
      try {
        await A().SaveConfig(c);
        L().cfg = await A().GetConfig();
        L().cfg.theme = T().apply(L().cfg.theme && L().cfg.theme.colors ? L().cfg.theme : T().fromBuiltin("lune"));
        L().refreshBound(); L().applyHotkeyLabels(); renderThemes(); renderThemeControls();
        document.getElementById("ui-scale").dispatchEvent(new Event("change"));
        UI().toast("Settings imported");
      } catch (e) { UI().toast("Import failed: " + e, true); }
    };
    $("ab-ver").textContent = $("ver").textContent;

    window.addEventListener("lune-page", (e) => {
      const { tab, sub } = e.detail;
      if (tab !== "settings" && !(tab === "overview" && sub === "dashboard")) return;
      if (sub === "appearance") refreshThemes();
      if (sub === "data") renderData();
      if (sub === "profiles" || sub === "dashboard") loadProfiles();
      $("ab-ver").textContent = $("ver").textContent;
    });
  }

  async function start() {
    wire();
    renderThemeControls();
    renderThemes();
    await Promise.all([loadCustoms().then(renderThemes), loadProfiles()]);
  }
  // app.js may finish starting before this file loads, so check both ways
  if (window.__luneReady) start(); else window.addEventListener("lune-ready", start, { once: true });
})();
