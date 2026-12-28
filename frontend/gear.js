// Lune Gear: manual inventory + loadout editor. Everything is entered by the user and stored by Lune.
(() => {
  const $ = (id) => document.getElementById(id);
  const UI = () => window.LuneUI;
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const S = { cat: null, items: {}, p: null, list: [], icons: {}, bundled: {}, sel: null, multi: new Set(), last: null, picking: false, order: [], view: "all", q: "", own: "all", saveT: null, ready: false, loading: false, hives: [], hive: null };

  // ---------- backend ----------
  function backend() {
    const a = window.go && window.go.main && window.go.main.App;
    if (a && a.GearCatalog) return a;
    return (window.__lunePreviewGear ||= preview());
  }
  function preview() { // browser preview only: same API, stored in localStorage, starts empty
    let db = {}, last = "";
    try { db = JSON.parse(localStorage.getItem("lune.gear") || "{}"); last = localStorage.getItem("lune.gear.last") || ""; } catch {}
    const persist = () => { try { localStorage.setItem("lune.gear", JSON.stringify(db)); localStorage.setItem("lune.gear.last", last); } catch {} };
    const ok = (f) => (...a) => new Promise((res, rej) => { try { res(f(...a)); } catch (e) { rej(e.message); } });
    const save = (p) => { p = structuredClone(p); p.id ||= "g" + Date.now().toString(36) + Math.random().toString(36).slice(2, 5); p.name = (p.name || "").trim().slice(0, 40) || "My gear"; p.owned ||= {}; p.equipped ||= {}; p.updated = new Date().toISOString(); db[p.id] = p; persist(); return structuredClone(p); };
    const need = (id) => { if (!db[id]) throw new Error("profile not found"); return structuredClone(db[id]); };
    const meta = (p) => ({ id: p.id, name: p.name, updated: p.updated, owned: Object.keys(p.owned).length, equipped: Object.keys(p.equipped).length });
    let catalog = null;
    return {
      GearCatalog: async () => (catalog ||= await (await fetch("gear/catalog.json")).json()),
      GearList: ok(() => Object.values(db).map(meta).sort((a, b) => (a.updated < b.updated ? 1 : -1))),
      GearOpen: ok((id) => { const p = need(id); last = id; persist(); return p; }),
      GearStart: ok(() => { if (db[last]) return need(last); const l = Object.values(db); if (l[0]) { last = l[0].id; persist(); return need(last); } const p = save({ name: "My gear" }); last = p.id; persist(); return p; }),
      GearSave: ok(save),
      GearNew: ok((n) => { const p = save({ name: n }); last = p.id; persist(); return p; }),
      GearRename: ok((id, n) => { const p = need(id); p.name = n; return save(p); }),
      GearDuplicate: ok((id) => { const p = need(id); delete p.id; p.name += " (copy)"; const n = save(p); last = n.id; persist(); return n; }),
      GearDelete: ok((id) => { delete db[id]; persist(); }),
      GearIcons: ok(() => ({})),
      GearOpenIconsFolder: ok(() => {}),
    };
  }
  const hiveApi = () => window.LuneHive && window.LuneHive.backend();

  // ---------- helpers ----------
  const item = (id) => S.items[id];
  const owned = (id) => S.p.owned[id];
  const icon = (id) => S.icons[id] || S.bundled[id] || null;
  const initials = (n) => n.replace(/[^A-Za-z ]/g, "").split(/\s+/).filter(Boolean).map((w) => w[0]).join("").slice(0, 2).toUpperCase();
  const tile = (id, cls = "") => {
    const it = item(id), ic = icon(id);
    return ic ? `<span class="gtile ${cls}"><img src="${esc(ic)}" alt=""></span>` : `<span class="gtile na ${cls}" title="No icon for ${esc(it.name)} yet">${initials(it.name)}</span>`;
  };
  const slotName = (sid) => sid.startsWith("amulet:") ? item(sid.slice(7)).name.replace(/ Amulet$/, "") : S.cat.slots.find((s) => s.id === sid).name;
  const slotsFor = (it) => {
    if (it.slot.startsWith("amulet:")) return [it.slot];
    if (it.slot === "guard") return [it.shoulder !== "right" && "guard_left", it.shoulder !== "left" && "guard_right"].filter(Boolean);
    if (it.slot === "bee") return [];
    return [it.slot];
  };
  const equippedIn = (id) => Object.entries(S.p.equipped).filter(([, v]) => v === id).map(([k]) => k);

  // ---------- load ----------
  async function open() {
    if (S.ready) { loadHives(); return; }
    if (S.loading) return;
    S.loading = true;
    try {
      const B = backend();
      S.cat = await B.GearCatalog();
      S.items = Object.fromEntries(S.cat.items.map((i) => [i.id, i]));
      try { const m = await (await fetch("gear/icons.json")).json(); for (const k in m) if (m[k]) S.bundled[k] = "gear/icons/" + m[k]; } catch {}
      S.icons = (await B.GearIcons()) || {};
      S.p = fix(await B.GearStart());
      S.list = await B.GearList();
      S.ready = true;
      $("gr-loading").hidden = true; $("gr-body").hidden = false;
      $("gl-loading").hidden = true; $("gl-body").hidden = false;
      renderAll();
      status("saved", S.p.updated);
      loadHives();
    } catch (e) {
      for (const id of ["gr-loading", "gl-loading"]) {
        $(id).innerHTML = `<div class="hv-err"><b>Couldn't open your gear</b><span>${esc(e)}</span><button class="btn">Try again</button></div>`;
        $(id).querySelector("button").onclick = () => { for (const k of ["gr-loading", "gl-loading"]) $(k).innerHTML = '<div class="spin"></div><span>Loading gear…</span>'; open(); };
      }
    } finally { S.loading = false; }
  }
  const fix = (p) => { p.owned ||= {}; p.equipped ||= {}; return p; };

  function status(kind, when, msg) {
    const el = $("gr-save");
    el.className = "hv-save " + kind;
    if (kind === "saving") el.textContent = "Saving…";
    else if (kind === "error") { el.innerHTML = `Not saved: ${esc(msg)} <button id="gr-save-retry">Retry</button>`; $("gr-save-retry").onclick = saveNow; }
    else el.textContent = "Saved" + (when ? " · " + new Date(when).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }) : "");
  }
  function changed() { renderAll(); status("saving"); clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 350); }
  async function saveNow() {
    clearTimeout(S.saveT); S.saveT = null;
    const id = S.p.id;
    try {
      const saved = await backend().GearSave(S.p);
      if (S.p.id === id) S.p.updated = saved.updated;
      S.list = await backend().GearList();
      renderProfiles();
      status("saved", saved.updated);
    } catch (e) { status("error", null, e); }
  }
  async function flush() { if (S.saveT) await saveNow(); }

  // ---------- edits ----------
  function setOwned(id, on) {
    const it = item(id);
    if (on) S.p.owned[id] ||= it.tiers && it.tiers.length ? { tier: it.tiers[0] } : it.cat === "beequips" ? { count: 1 } : {};
    else { delete S.p.owned[id]; for (const s of equippedIn(id)) delete S.p.equipped[s]; }
    changed();
  }
  function equip(id, slot) {
    if (!owned(id)) S.p.owned[id] = {};
    for (const s of equippedIn(id)) delete S.p.equipped[s]; // one item, one slot
    S.p.equipped[slot] = id;
    changed();
  }
  function unequip(slot) { delete S.p.equipped[slot]; changed(); }
  function patchOwned(id, patch) { Object.assign(S.p.owned[id], patch); changed(); }

  // ---------- render ----------
  function renderAll() { renderSimple(); $("gr-pickbar").hidden = !S.picking; renderCats(); renderLoadout(); renderGrid(); renderDetail(); renderProfiles(); renderMeta(); renderIconsFoot(); }

  function renderMeta() {
    $("gr-owned").textContent = Object.keys(S.p.owned).length;
    $("gr-eq").textContent = Object.keys(S.p.equipped).length;
  }
  function renderIconsFoot() {
    const n = S.cat.items.filter((i) => icon(i.id)).length;
    $("gr-art").innerHTML = `<div class="art-row"><span>Icons <b>${n}/${S.cat.items.length}</b></span><button id="gr-dir" title="Put PNGs named after items (e.g. Petal Wand.png) here">Custom folder</button><button id="gr-re">Reload</button></div>`;
    $("gr-dir").onclick = () => backend().GearOpenIconsFolder();
    $("gr-re").onclick = async () => { S.icons = (await backend().GearIcons()) || {}; renderAll(); UI().toast(`${Object.keys(S.icons).length} custom icons loaded`); };
  }

  function renderCats() {
    const total = (c) => S.cat.items.filter((i) => c === "all" || i.cat === c);
    const row = (id, name) => { const t = total(id), o = t.filter((i) => owned(i.id)).length;
      return `<button data-c="${id}" class="${S.view === id ? "on" : ""}"><span>${esc(name)}</span><em>${o}/${t.length}</em></button>`; };
    $("gr-cats").innerHTML = row("all", "All gear") + S.cat.categories.map((c) => row(c.id, c.name)).join("");
    $("gr-cats").querySelectorAll("button").forEach((b) => (b.onclick = () => { S.view = b.dataset.c; renderCats(); renderGrid(); }));
    $("gr-cats").querySelectorAll("button").forEach((b) => (b.oncontextmenu = (e) => {
      e.preventDefault();
      const ids = S.cat.items.filter((i) => b.dataset.c === "all" || i.cat === b.dataset.c).map((i) => i.id), name = b.querySelector("span").textContent;
      UI().menu(e.clientX, e.clientY, [
        { head: name },
        { label: `Mark all ${ids.length} owned`, act: () => setOwnedMany(ids, true), off: ids.every((i) => owned(i)) },
        { label: "Mark none owned", danger: true, act: () => confirmUnown(ids), off: !ids.some((i) => owned(i)) },
        { label: "Unequip all", act: () => unequipMany(ids), off: !ids.some((i) => equippedIn(i).length) },
        { sep: true },
        { label: "Select all", act: () => { S.view = b.dataset.c; renderCats(); renderGrid(); selectIds(S.order); } },
      ]);
    }));
    $("gr-own").value = S.own;
  }

  function renderLoadout() {
    const slot = (sid) => {
      const id = S.p.equipped[sid], it = id && item(id);
      return `<button class="gslot ${it ? "full" : ""} ${S.sel === id && id ? "on" : ""}" data-s="${sid}" title="${esc(slotName(sid))}: ${it ? esc(it.name) : "empty"}">
        ${it ? tile(id) : `<span class="gtile empty"></span>`}<span class="gs-t"><em>${esc(slotName(sid))}</em><b>${it ? esc(it.name) : "Empty"}</b></span></button>`;
    };
    const amulets = S.cat.items.filter((i) => i.cat === "amulets");
    $("gr-loadout").innerHTML = `<div class="gl-row">${S.cat.slots.map((s) => slot(s.id)).join("")}</div>
      <div class="gl-row am">${amulets.map((a) => slot(a.slot)).join("")}</div>`;
    $("gr-loadout").querySelectorAll(".gslot").forEach((b) => (b.oncontextmenu = (e) => {
      e.preventDefault();
      const sid = b.dataset.s, id = S.p.equipped[sid];
      const catId = sid.startsWith("amulet:") ? "amulets" : S.cat.slots.find((x) => x.id === sid).cat;
      const choices = S.cat.items.filter((i) => owned(i.id) && slotsFor(i).includes(sid) && i.id !== id);
      UI().menu(e.clientX, e.clientY, [
        id && { label: `Unequip ${item(id).name}`, act: () => unequip(sid) },
        id && { label: "Details", act: () => { S.sel = id; S.multi.clear(); renderAll(); } },
        { head: choices.length ? "Equip an owned item" : "No other owned items for this slot" },
        ...choices.slice(0, 12).map((c) => ({ label: c.name, act: () => equip(c.id, sid) })),
        { sep: true },
        { label: "Show all for this slot", act: () => { S.view = catId; renderAll(); } },
      ]);
    }));
    $("gr-loadout").querySelectorAll(".gslot").forEach((b) => (b.onclick = () => {
      const sid = b.dataset.s, id = S.p.equipped[sid];
      if (id) { S.sel = id; } else { S.view = sid.startsWith("amulet:") ? "amulets" : S.cat.slots.find((s) => s.id === sid).cat; }
      renderAll();
    }));
  }

  function renderGrid() {
    const q = S.q.trim().toLowerCase();
    const match = (i) => (S.view === "all" || i.cat === S.view) && (!q || i.name.toLowerCase().includes(q)) && (S.own === "all" || (S.own === "owned") === !!owned(i.id));
    let html = "";
    S.order = [];
    for (const c of S.cat.categories) {
      const its = S.cat.items.filter((i) => i.cat === c.id && match(i));
      if (!its.length) continue;
      const groups = c.id === "beequips" ? ["Year-round", "Beesmas"].map((g) => [g, its.filter((i) => i.group === g)]) : [[S.view === "all" ? c.name : "", its]];
      for (const [g, list] of groups) {
        if (!list.length) continue;
        if (g || S.view === "all") html += `<div class="g-h">${esc(c.id === "beequips" && S.view === "all" ? c.name + " · " + g : g || c.name)}</div>`;
        S.order.push(...list.map((i) => i.id));
        html += `<div class="g-grid">` + list.map((i) => {
          const o = owned(i.id), eq = equippedIn(i.id).length;
          return `<button class="gitem ${o ? "own" : ""} ${S.sel === i.id || S.multi.has(i.id) ? "on" : ""}" data-i="${i.id}" title="${esc(i.name)}">${tile(i.id)}
            <span class="gi-n">${esc(i.name)}</span>${eq ? '<em class="gi-eq" title="Equipped">E</em>' : o && o.count > 1 ? `<em class="gi-c">×${o.count}</em>` : ""}
            <span class="gi-chk ${o ? "on" : ""}" data-own="${i.id}" title="${o ? "Owned — click to unmark" : "Click if you own this"}"></span></button>`;
        }).join("") + "</div>";
      }
    }
    $("gr-grid").innerHTML = html || `<div class="hv-none">${S.own === "owned" ? "Nothing owned here yet. Tick the box on items you own." : S.own === "missing" ? "You own everything here." : "No items match."}</div>`;
    $("gr-grid").querySelectorAll(".gi-chk").forEach((c) => (c.onclick = (e) => {
      e.stopPropagation();
      const id = c.dataset.own, ids = S.multi.has(id) && S.multi.size > 1 ? [...S.multi] : [id];
      if (owned(id)) confirmUnown(ids); else setOwnedMany(ids, true);
    }));
    $("gr-grid").querySelectorAll(".gitem").forEach((b) => {
      b.onclick = (e) => { if (e.target.closest(".gi-chk")) return; clickItem(b.dataset.i, e); };
      b.oncontextmenu = (e) => { e.preventDefault(); itemMenu(b.dataset.i, e); };
      b.ondblclick = () => { const it = item(b.dataset.i), sl = slotsFor(it); if (sl.length) equip(it.id, sl.find((s) => !S.p.equipped[s]) || sl[0]); };
    });
  }

  function renderDetail() {
    const box = $("gr-side");
    if (S.multi.size > 1) return renderBulk(box);
    const it = S.sel && item(S.sel);
    if (!it) {
      const eq = Object.keys(S.p.equipped).length;
      box.innerHTML = `<div class="hv-sum">
        <div class="hv-k"><span>Owned</span><b>${Object.keys(S.p.owned).length}<small>/${S.cat.items.length}</small></b></div>
        <div class="hv-k"><span>Equipped</span><b>${eq}<small>/${S.cat.slots.length + S.cat.items.filter((i) => i.cat === "amulets").length}</small></b></div></div>
        <div class="label">By category</div><div class="hv-rows">${S.cat.categories.map((c) => { const t = S.cat.items.filter((i) => i.cat === c.id); return `<div><span>${esc(c.name)}</span><b>${t.filter((i) => owned(i.id)).length}/${t.length}</b></div>`; }).join("")}</div>
        <div class="label">How it works</div>
        <ol class="gd-steps"><li><b>Tick what you own.</b> Use the box on each item, or right-click a category → “Mark all owned”.</li>
        <li><b>Equip it.</b> Double-click an item, or click a slot under “Equipped” to see what fits.</li>
        <li><b>Click an item</b> to set amulet tiers, your own stats and notes, or put a beequip on a bee.</li>
        <li><b>Save setups</b> as separate profiles with the + button at the top.</li></ol>`;
      return;
    }
    const o = owned(it.id), slots = slotsFor(it), eqIn = equippedIn(it.id);
    const catName = S.cat.categories.find((c) => c.id === it.cat).name;
    let h = `<div class="hv-ih"><div class="hv-big">${tile(it.id, "big")}</div><div class="grow"><b>${esc(it.name)}</b>
      <span class="tags"><em>${esc(catName)}</em>${it.group ? `<em>${esc(it.group)}</em>` : ""}${it.shoulder ? `<em>${it.shoulder === "right" ? "Right" : "Left"} shoulder</em>` : ""}</span></div>
      <button class="winbtn" id="gd-x" title="Close (Esc)"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`;
    if (it.unverified) h += `<div class="hv-noart">${esc(it.note || "Not confirmed in the current game.")}</div>`;
    h += `<div class="hv-f"><span>Owned</span><label class="tg"><input type="checkbox" id="gd-own" ${o ? "checked" : ""}><span></span></label></div>`;
    if (o && it.cat === "beequips") h += `<div class="hv-f"><span>How many</span><div class="hv-lv"><button id="gd-cm">−</button><input type="number" id="gd-cn" min="1" max="99" value="${o.count || 1}"><button id="gd-cp">+</button></div></div>`;
    if (slots.length) {
      h += `<div class="gd-eq">` + slots.map((s) => S.p.equipped[s] === it.id
        ? `<button class="btn" data-un="${s}">Unequip${slots.length > 1 ? " (" + esc(slotName(s).replace(" guard", "")) + ")" : ""}</button>`
        : `<button class="btn primary" data-eq="${s}">Equip${slots.length > 1 ? " " + esc(slotName(s).replace(" guard", "").toLowerCase()) : ""}</button>`).join("") + `</div>`;
      const other = slots.map((s) => S.p.equipped[s]).filter((x) => x && x !== it.id);
      if (other.length && !eqIn.length) h += `<div class="gd-hint">Replaces ${other.map((x) => esc(item(x).name)).join(" / ")}</div>`;
    }
    if (o && it.tiers && it.tiers.length) h += `<div class="hv-f col"><span>Tier</span><select id="gd-tier">${it.tiers.map((t) => `<option ${t === o.tier ? "selected" : ""}>${t}</option>`).join("")}</select></div>`;
    if (it.cat === "beequips") h += `<div class="label">Worn by</div><div id="gd-bees" class="gd-bees"><span class="gd-hint">Loading hive…</span></div>`;
    h += `<div class="label">Stats${it.stats ? " · from the wiki" : ""}</div>`;
    h += it.stats ? `<ul class="gd-stats">${it.stats.map((s) => `<li>${esc(s)}</li>`).join("")}</ul>` : `<div class="gd-hint">No stats on file for this item. ${o ? "Add your own below." : ""}</div>`;
    if (o) {
      const rows = o.stats || [];
      h += `<div class="label">${it.cat === "amulets" ? "Your amulet's stats" : "Your stats"}</div><div class="gd-cs">${rows.map((r, i) =>
        `<div class="gd-r" data-r="${i}"><input type="text" class="k" placeholder="Stat" value="${esc(r.name)}"><input type="text" class="v" placeholder="Value" value="${esc(r.value)}"><button class="ib" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`).join("")}
        <button class="gd-add" id="gd-add">+ Add stat</button></div>
        <div class="label">Notes</div><textarea id="gd-notes" rows="3" maxlength="500" placeholder="Anything to remember about this item">${esc(o.notes || "")}</textarea>`;
    }
    box.innerHTML = h;
    $("gd-x").onclick = () => { S.sel = null; renderAll(); };
    $("gd-own").onchange = (e) => setOwned(it.id, e.target.checked);
    box.querySelectorAll("[data-eq]").forEach((b) => (b.onclick = () => equip(it.id, b.dataset.eq)));
    box.querySelectorAll("[data-un]").forEach((b) => (b.onclick = () => unequip(b.dataset.un)));
    if ($("gd-tier")) $("gd-tier").onchange = (e) => patchOwned(it.id, { tier: e.target.value });
    if ($("gd-cn")) {
      const setC = (v) => patchOwned(it.id, { count: Math.max(1, Math.min(99, parseInt(v, 10) || 1)) });
      $("gd-cm").onclick = () => setC((o.count || 1) - 1); $("gd-cp").onclick = () => setC((o.count || 1) + 1); $("gd-cn").onchange = (e) => setC(e.target.value);
    }
    if (o) {
      const readRows = () => [...box.querySelectorAll(".gd-r")].map((r) => ({ name: r.querySelector(".k").value, value: r.querySelector(".v").value }));
      box.querySelectorAll(".gd-r input").forEach((inp) => (inp.onchange = () => { o.stats = readRows(); status("saving"); clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 350); }));
      box.querySelectorAll(".gd-r .ib").forEach((b) => (b.onclick = () => { const rows = readRows(); rows.splice(+b.parentNode.dataset.r, 1); patchOwned(it.id, { stats: rows }); }));
      $("gd-add").onclick = () => { patchOwned(it.id, { stats: [...readRows(), { name: "", value: "" }] }); setTimeout(() => { const ks = box.querySelectorAll(".gd-r .k"); ks[ks.length - 1]?.focus(); }, 0); };
      $("gd-notes").oninput = (e) => { o.notes = e.target.value; status("saving"); clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 600); };
    }
    if (it.cat === "beequips") renderBeequipBees(it);
  }

  // ---------- beequips ↔ hive ----------
  async function loadHives() {
    const H = hiveApi();
    if (!H) return;
    try {
      if (window.LuneHive.flush) await window.LuneHive.flush();
      S.hives = await H.HiveList();
      const id = S.p.hive_id && S.hives.some((h) => h.id === S.p.hive_id) ? S.p.hive_id : S.hives[0] && S.hives[0].id;
      S.hive = id ? await H.HiveOpen(id) : null;
      if (S.sel && item(S.sel).cat === "beequips") renderDetail();
    } catch { S.hive = null; }
  }
  function renderBeequipBees(it) {
    const box = $("gd-bees");
    if (!box) return;
    if (!hiveApi() || !S.hive) { box.innerHTML = `<span class="gd-hint">Make a hive in the Hive Builder first, then assign this beequip to its bees.</span>`; return; }
    const wearers = S.hive.slots.map((s, i) => [s, i]).filter(([s]) => s.bee && s.beequip === it.name);
    const free = S.hive.slots.map((s, i) => [s, i]).filter(([s]) => s.bee && s.beequip !== it.name);
    const max = (owned(it.id) && owned(it.id).count) || 0;
    box.innerHTML = `<select id="gd-hive" title="Hive">${S.hives.map((h) => `<option value="${h.id}" ${h.id === S.hive.id ? "selected" : ""}>${esc(h.name)}</option>`).join("")}</select>
      ${wearers.map(([s, i]) => `<div class="gd-w"><span>Slot ${i + 1} · ${esc(s.bee)} Bee${s.gifted ? " ★" : ""}</span><button data-off="${i}">Remove</button></div>`).join("") || '<span class="gd-hint">No bee wears this yet.</span>'}
      ${free.length ? `<select id="gd-to"><option value="">Assign to a bee…</option>${free.map(([s, i]) => `<option value="${i}">Slot ${i + 1} · ${esc(s.bee)} Bee${s.beequip ? " (has " + esc(s.beequip) + ")" : ""}</option>`).join("")}</select>` : ""}
      ${max && wearers.length > max ? `<span class="gd-hint warn">More bees wear this than you own (${max}).</span>` : ""}`;
    $("gd-hive").onchange = async (e) => { S.p.hive_id = e.target.value; changed(); S.hive = await hiveApi().HiveOpen(e.target.value); renderDetail(); };
    box.querySelectorAll("[data-off]").forEach((b) => (b.onclick = () => setBeequip(+b.dataset.off, "")));
    if ($("gd-to")) $("gd-to").onchange = (e) => { if (e.target.value !== "") { if (!owned(it.id)) S.p.owned[it.id] = { count: 1 }; setBeequip(+e.target.value, it.name); } };
  }
  async function setBeequip(slot, name) {
    try {
      if (window.LuneHive.flush) await window.LuneHive.flush();
      const h = await hiveApi().HiveOpen(S.hive.id);
      if (!h.slots[slot].bee) throw new Error("that slot is empty now");
      if (name) h.slots[slot].beequip = name; else delete h.slots[slot].beequip;
      S.hive = await hiveApi().HiveSave(h);
      if (window.LuneHive.refresh) window.LuneHive.refresh(h.id);
      changed();
    } catch (e) { UI().toast("Couldn't update the hive: " + (e.message || e), true); }
  }

  // ---------- simple Loadout page ----------
  function renderSimple() {
    const row = (sid, label) => {
      const id = S.p.equipped[sid], it = id && item(id), o = id && owned(id);
      const sub = it ? [o && o.tier, (o && o.stats && o.stats.length) ? `${o.stats.length} stat${o.stats.length > 1 ? "s" : ""}` : ""].filter(Boolean).join(" · ") : "";
      return `<div class="gl-row ${it ? "full" : ""}" data-s="${sid}">
        ${it ? tile(id) : '<span class="gtile empty"></span>'}
        <div class="grow"><span class="gl-l">${esc(label)}</span><b>${it ? esc(it.name) : "None"}</b>${sub ? `<em>${esc(sub)}</em>` : ""}</div>
        ${it ? `<button class="gl-i" data-info="${sid}" title="Stats &amp; notes">Stats</button><button class="gl-x" data-clear="${sid}" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button>` : '<span class="gl-pick">Choose</span>'}
      </div>`;
    };
    $("gl-equip").innerHTML = S.cat.slots.map((s) => row(s.id, s.name)).join("");
    $("gl-amulets").innerHTML = S.cat.items.filter((i) => i.cat === "amulets").map((a) => row(a.slot, a.name)).join("");
    document.querySelectorAll("#gl-body .gl-row").forEach((r) => (r.onclick = (e) => {
      if (e.target.closest("[data-clear]")) return unequip(r.dataset.s);
      if (e.target.closest("[data-info]")) return infoModal(S.p.equipped[r.dataset.s]);
      slotPicker(r.dataset.s);
    }));
  }
  function slotPicker(sid) {
    const isAm = sid.startsWith("amulet:");
    const label = isAm ? item(sid.slice(7)).name : S.cat.slots.find((x) => x.id === sid).name;
    const cur = S.p.equipped[sid];
    if (isAm) {
      const am = item(sid.slice(7)), o = owned(am.id);
      const opts = am.tiers.length ? am.tiers : ["Equipped"];
      const m = UI().modal(`<b class="hv-dt">${esc(label)}</b><p>Which one do you have?</p><div class="hv-opts">
        <button data-v="">None</button>${opts.map((t) => `<button data-v="${esc(t)}" class="${cur && (o && o.tier === t || !am.tiers.length) ? "cur" : ""}">${esc(t)}</button>`).join("")}</div>`);
      m.querySelectorAll("[data-v]").forEach((b) => (b.onclick = () => {
        m.close();
        if (!b.dataset.v) return unequip(sid);
        S.p.owned[am.id] = { ...(owned(am.id) || {}), ...(am.tiers.length ? { tier: b.dataset.v } : {}) };
        equip(am.id, sid);
      }));
      return;
    }
    const its = S.cat.items.filter((i) => slotsFor(i).includes(sid));
    const m = UI().modal(`<div class="hv-pk"><div class="hv-pkh"><b>${esc(label)}</b><input type="text" id="pk-q" placeholder="Search…" autocomplete="off"></div>
      <div class="hv-pkb"><div class="hv-pkg gl-pkg"><button data-id="" class="gl-none">None</button>${its.map((i) => `<button data-id="${i.id}" class="${i.id === cur ? "cur" : ""}">${tile(i.id)}<span>${esc(i.name)}</span></button>`).join("")}</div></div></div>`, "wide");
    m.querySelector("#pk-q").oninput = (e) => m.querySelectorAll("[data-id]").forEach((b) => (b.hidden = b.dataset.id && !item(b.dataset.id).name.toLowerCase().includes(e.target.value.toLowerCase())));
    m.querySelectorAll("[data-id]").forEach((b) => (b.onclick = () => { m.close(); b.dataset.id ? equip(b.dataset.id, sid) : unequip(sid); }));
    setTimeout(() => m.querySelector("#pk-q").focus(), 30);
  }
  function infoModal(id) {
    const it = item(id), o = owned(id) || (S.p.owned[id] = {});
    const m = UI().modal(`<b class="hv-dt">${esc(it.name)}</b>
      ${it.stats ? `<div class="label">Stats from the wiki</div><ul class="gd-stats">${it.stats.map((x) => `<li>${esc(x)}</li>`).join("")}</ul>` : ""}
      <div class="label">${it.cat === "amulets" ? "Your amulet's stats" : "Your stats"}</div><div class="gd-cs" id="im-rows"></div><button class="gd-add" id="im-add">+ Add stat</button>
      <div class="label">Notes</div><textarea id="im-notes" rows="3" maxlength="500" placeholder="Optional">${esc(o.notes || "")}</textarea>
      <div class="hv-acts"><button class="btn primary" id="im-ok">Done</button></div>`, "gl-info");
    const rows = (o.stats || []).map((x) => ({ ...x }));
    const draw = () => {
      m.querySelector("#im-rows").innerHTML = rows.map((r, k) => `<div class="gd-r" data-r="${k}"><input type="text" class="k" placeholder="Stat (e.g. Capacity)" value="${esc(r.name)}"><input type="text" class="v" placeholder="Value" value="${esc(r.value)}"><button class="ib" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`).join("");
      m.querySelectorAll(".gd-r").forEach((r) => {
        const k = +r.dataset.r;
        r.querySelector(".k").oninput = (e) => (rows[k].name = e.target.value);
        r.querySelector(".v").oninput = (e) => (rows[k].value = e.target.value);
        r.querySelector(".ib").onclick = () => { rows.splice(k, 1); draw(); };
      });
    };
    draw();
    m.querySelector("#im-add").onclick = () => { rows.push({ name: "", value: "" }); draw(); const ks = m.querySelectorAll(".gd-r .k"); ks[ks.length - 1].focus(); };
    m.querySelector("#im-ok").onclick = () => { m.close(); patchOwned(id, { stats: rows.filter((r) => r.name.trim() || r.value.trim()), notes: m.querySelector("#im-notes").value }); };
  }

  // ---------- compare two loadouts ----------
  async function compare() {
    await flush();
    const others = S.list.filter((m) => m.id !== S.p.id);
    if (!others.length) return UI().toast("Make a second loadout first (the + button), then compare them.");
    const m = UI().modal(`<b class="hv-dt">Compare loadouts</b><div class="cmp-pick"><span>${esc(S.p.name)}</span><span>vs</span>
      <select id="cmp-b">${others.map((o) => `<option value="${o.id}">${esc(o.name)}</option>`).join("")}</select></div><div id="cmp-t" class="cmp-t"></div>
      <div class="hv-acts"><button class="btn" id="cmp-ok">Close</button></div>`, "wide cmp");
    const draw = async () => {
      let b;
      try { b = fix(await backend().GearOpen(m.querySelector("#cmp-b").value)); await backend().GearOpen(S.p.id); }
      catch (e) { m.querySelector("#cmp-t").innerHTML = `<div class="hv-none">Couldn't open that loadout: ${esc(e)}</div>`; return; }
      const slots = [...S.cat.slots.map((x) => x.id), ...S.cat.items.filter((i) => i.cat === "amulets").map((a) => a.slot)];
      const name = (p, sid) => { const id = p.equipped[sid]; if (!id) return '<span class="dim">—</span>'; const o = p.owned[id] || {}; return esc(item(id).name) + (o.tier ? ` <em>${esc(o.tier)}</em>` : ""); };
      let diff = 0;
      const rows = slots.map((sid) => { const same = (S.p.equipped[sid] || "") === (b.equipped[sid] || "") && ((S.p.owned[S.p.equipped[sid]] || {}).tier || "") === ((b.owned[b.equipped[sid]] || {}).tier || ""); if (!same) diff++;
        return `<tr class="${same ? "" : "diff"}"><th>${esc(slotName(sid))}</th><td>${name(S.p, sid)}</td><td>${name(b, sid)}</td></tr>`; }).join("");
      const ownA = Object.keys(S.p.owned).length, ownB = Object.keys(b.owned).length;
      m.querySelector("#cmp-t").innerHTML = `<table><thead><tr><th></th><th>${esc(S.p.name)}</th><th>${esc(b.name)}</th></tr></thead><tbody>${rows}</tbody>
        <tfoot><tr><th>Items owned</th><td>${ownA}</td><td>${ownB}</td></tr></tfoot></table><p class="cmp-sum">${diff ? `${diff} slot${diff > 1 ? "s" : ""} differ (highlighted).` : "Both loadouts are identical."}</p>`;
    };
    m.querySelector("#cmp-b").onchange = draw;
    m.querySelector("#cmp-ok").onclick = () => m.close();
    draw();
  }

  // ---------- multi-select + bulk ----------
  function clickItem(id, e) {
    if (e.ctrlKey || e.metaKey || e.shiftKey || S.picking) {
      if (S.sel && !S.multi.size) S.multi.add(S.sel);
      if (e.shiftKey && S.last && S.order.includes(S.last)) { const [a, b] = [S.order.indexOf(S.last), S.order.indexOf(id)].sort((x, y) => x - y); S.order.slice(a, b + 1).forEach((x) => S.multi.add(x)); }
      else if (S.multi.has(id)) S.multi.delete(id); else S.multi.add(id);
      S.last = id; S.sel = null;
      if (S.multi.size === 1) { S.sel = [...S.multi][0]; S.multi.clear(); }
    } else { S.multi.clear(); S.sel = id; S.last = id; }
    renderGrid(); renderLoadout(); renderDetail();
  }
  function selectIds(ids) { S.multi = new Set(ids); S.sel = null; if (S.multi.size === 1) { S.sel = ids[0]; S.multi.clear(); } renderAll(); }
  function setOwnedMany(ids, on) {
    for (const id of ids) {
      const it = item(id);
      if (on) S.p.owned[id] ||= it.tiers && it.tiers.length ? { tier: it.tiers[0] } : it.cat === "beequips" ? { count: 1 } : {};
      else { delete S.p.owned[id]; for (const s of equippedIn(id)) delete S.p.equipped[s]; }
    }
    changed();
  }
  async function confirmUnown(ids) {
    const n = ids.filter((i) => owned(i)).length;
    const withData = ids.filter((i) => owned(i) && ((owned(i).stats || []).length || owned(i).notes)).length;
    if (n > 1 || withData) {
      const ok = await UI().ask({ title: `Mark ${n} item${n > 1 ? "s" : ""} not owned?`, text: withData ? `${withData} of them have your stats or notes, which will be cleared.` : "They'll also be unequipped.", ok: "Mark not owned", danger: true });
      if (!ok) return;
    }
    setOwnedMany(ids, false);
  }
  function unequipMany(ids) { for (const id of ids) for (const s of equippedIn(id)) delete S.p.equipped[s]; changed(); }
  function setCount(ids, n) { for (const id of ids) if (item(id).cat === "beequips") { S.p.owned[id] ||= {}; S.p.owned[id].count = n; } changed(); }
  async function askCount(ids) {
    const v = await UI().ask({ title: `How many of each (${ids.length} beequip${ids.length > 1 ? "s" : ""})?`, value: "1", ok: "Set" });
    const n = parseInt(v, 10);
    if (n >= 1 && n <= 99) setCount(ids, n); else if (v) UI().toast("Enter 1–99", true);
  }
  function bulkActions(ids) {
    const n = ids.length, lbl = n > 1 ? ` (${n})` : "", bq = ids.filter((i) => item(i).cat === "beequips");
    return [
      { label: "Mark owned" + lbl, act: () => setOwnedMany(ids, true), off: ids.every((i) => owned(i)) },
      { label: "Mark not owned" + lbl, danger: true, act: () => confirmUnown(ids), off: !ids.some((i) => owned(i)) },
      { label: "Unequip" + lbl, act: () => unequipMany(ids), off: !ids.some((i) => equippedIn(i).length) },
      bq.length && { label: `Set beequip count…`, act: () => askCount(bq) },
    ].filter(Boolean);
  }
  function itemMenu(id, e) {
    if (!S.multi.has(id)) { S.multi.clear(); S.sel = id; S.last = id; renderGrid(); renderLoadout(); renderDetail(); }
    const ids = S.multi.size > 1 ? [...S.multi] : [id], it = item(id);
    const single = ids.length === 1 ? slotsFor(it).map((s) => S.p.equipped[s] === id
      ? { label: `Unequip${slotsFor(it).length > 1 ? " from " + slotName(s).toLowerCase() : ""}`, act: () => unequip(s) }
      : { label: `Equip${slotsFor(it).length > 1 ? " as " + slotName(s).toLowerCase() : ""}`, act: () => equip(id, s) }) : [];
    const cat = S.cat.categories.find((c) => c.id === it.cat);
    UI().menu(e.clientX, e.clientY, [
      ids.length > 1 ? { head: `${ids.length} items selected` } : { head: it.name },
      ...single,
      ...bulkActions(ids),
      { sep: true },
      { label: `Select all ${cat.name.toLowerCase()}`, act: () => selectIds(S.cat.items.filter((i) => i.cat === it.cat).map((i) => i.id)) },
      { label: S.picking ? "Stop selecting" : "Select multiple…", act: () => { S.picking = !S.picking; if (S.picking && S.sel) { S.multi.add(S.sel); S.sel = null; if (S.multi.size === 1) { S.sel = [...S.multi][0]; S.multi.clear(); } } renderAll(); } },
      { label: "Select all shown", act: () => selectIds(S.order) },
      { label: "Select all owned", act: () => selectIds(S.order.filter((i) => owned(i))) },
      S.multi.size > 1 && { label: "Clear selection", act: () => { S.multi.clear(); renderAll(); } },
    ]);
  }
  function renderBulk(box) {
    const ids = [...S.multi], acts = bulkActions(ids);
    const byCat = {}; ids.forEach((i) => { const c = S.cat.categories.find((x) => x.id === item(i).cat).name; byCat[c] = (byCat[c] || 0) + 1; });
    box.innerHTML = `<div class="hv-ih"><div class="grow"><b>${ids.length} items selected</b><span class="tags"><em>${Object.entries(byCat).map(([k, v]) => `${v} ${esc(k.toLowerCase())}`).join(", ")}</em></span></div>
      <button class="winbtn" id="gd-x" title="Clear (Esc)"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>
      <div class="hv-bulk">${acts.map((a, k) => `<button class="btn ${a.danger ? "danger" : ""}" data-k="${k}" ${a.off ? "disabled" : ""}>${esc(a.label.replace(/ \(\d+\)$/, ""))}</button>`).join("")}</div>
      <div class="label">Selected</div><div class="gd-sel">${ids.map((i) => `<span>${esc(item(i).name)}</span>`).join("")}</div>
      <div class="hv-tip">Ctrl+click adds or removes an item. Shift+click selects a range. Ctrl+A selects everything shown. Right-click → “Select multiple” lets you pick with plain clicks.</div>`;
    box.querySelectorAll("[data-k]").forEach((b) => (b.onclick = () => acts[+b.dataset.k].act()));
    $("gd-x").onclick = () => { S.multi.clear(); renderAll(); };
  }

  // ---------- profiles ----------
  function renderProfiles() {
    const sel = $("gr-pick");
    if (!S.list.some((m) => m.id === S.p.id)) S.list.unshift({ id: S.p.id, name: S.p.name, owned: 0 });
    $("gr-profname").textContent = S.p.name;
    sel.innerHTML = S.list.map((m) => `<option value="${m.id}" ${m.id === S.p.id ? "selected" : ""}>${esc(m.name)}</option>`).join("");
  }
  async function switchTo(fn) {
    try { await flush(); S.p = fix(await fn()); S.sel = null; S.multi.clear(); S.list = await backend().GearList(); renderAll(); status("saved", S.p.updated); loadHives(); }
    catch (e) { UI().toast("Couldn't do that: " + e, true); }
  }

  function wire() {
    $("gr-q").oninput = (e) => { S.q = e.target.value; renderGrid(); };
    $("gr-pick-done").onclick = () => { S.picking = false; renderAll(); };
    $("gl-to-hive").onclick = (e) => { e.preventDefault(); window.LuneApp.showTab("hive", "builder"); };
    $("gr-own").onchange = (e) => { S.own = e.target.value; renderGrid(); };
    $("gr-cmp").onclick = compare;
    $("gr-pick").onchange = (e) => switchTo(() => backend().GearOpen(e.target.value));
    $("gr-new").onclick = async () => { const n = await UI().ask({ title: "New gear profile", value: "New loadout", ok: "Create" }); if (n) switchTo(() => backend().GearNew(n)); };
    $("gr-ren").onclick = async () => { const n = await UI().ask({ title: "Rename profile", value: S.p.name, ok: "Rename" }); if (n) switchTo(() => backend().GearRename(S.p.id, n)); };
    $("gr-dup").onclick = async () => { await switchTo(() => backend().GearDuplicate(S.p.id)); UI().toast("Profile duplicated"); };
    $("gr-del").onclick = async () => {
      const ok = await UI().ask({ title: `Delete “${S.p.name}”?`, text: "This removes the gear profile from Lune. It can't be undone.", ok: "Delete", danger: true });
      if (!ok) return;
      clearTimeout(S.saveT); S.saveT = null;
      try { await backend().GearDelete(S.p.id); } catch (e) { return UI().toast("Couldn't delete: " + e, true); }
      const l = await backend().GearList();
      switchTo(() => (l.length ? backend().GearOpen(l[0].id) : backend().GearNew("My gear")));
    };
    document.addEventListener("keydown", (e) => {
      if (!document.querySelector('.page.on[data-tab="gear"]') || document.querySelector(".hv-modal:not(.closing)") || !S.ready) return;
      const typing = /INPUT|SELECT|TEXTAREA/.test(document.activeElement?.tagName);
      if (e.key === "Escape" && (S.sel || S.multi.size || S.picking)) { S.sel = null; S.picking = false; S.multi.clear(); renderAll(); }
      else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "a" && !typing) { e.preventDefault(); selectIds(S.order); }
    });
  }

  window.LuneGear = { open, flush, _state: S, items: () => (S.cat ? S.cat.items : []), show: (id) => { S.view = "all"; S.own = "all"; S.q = ""; S.sel = id; S.multi.clear(); if (S.ready) renderAll(); } };
  document.addEventListener("DOMContentLoaded", wire);
})();
