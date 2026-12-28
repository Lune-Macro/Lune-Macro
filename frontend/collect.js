// Lune Collect planner: manual inventory (with profiles), targets, goals, checklists, crafting planner.
// Nothing here is read from the game; every number is entered by the user.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const UI = () => window.LuneUI, L = () => window.LuneApp, A = () => (window.go && window.go.main && window.go.main.App) || null;
  const B = () => window.BSS;
  const uid = (p) => p + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);
  const D = { profiles: [], active: "", favorites: [], targets: {}, goals: [], lists: [], history: [] };
  const S = { ready: false, q: "", cat: "all", filter: "all", saveT: null, recipe: "", craftN: 1, deep: false };
  const item = (id) => B().items.find((x) => x.id === id);
  const iname = (id) => (item(id) || { name: id }).name;
  const prof = () => D.profiles.find((p) => p.id === D.active) || D.profiles[0];
  const have = (id) => (prof().items[id] || 0);
  const fmt = (n) => Number(n || 0).toLocaleString();
  const now = () => new Date().toTimeString().slice(0, 8);

  // ---------- storage ----------
  async function load() {
    let raw = "{}";
    if (!A()) { try { raw = localStorage.getItem("lune.collect") || "{}"; } catch {} }
    else { try { raw = await A().DataLoad("collect"); } catch (e) { UI().toast(String(e), true); L().log("error", now(), String(e)); } }
    try { Object.assign(D, JSON.parse(raw)); } catch {}
    fix();
  }
  function fix() {
    for (const k of ["profiles", "favorites", "goals", "lists", "history"]) if (!Array.isArray(D[k])) D[k] = [];
    if (!D.targets || typeof D.targets !== "object") D.targets = {};
    if (!D.profiles.length) D.profiles.push({ id: uid("i"), name: "My inventory", items: {} });
    for (const p of D.profiles) { p.items ||= {}; for (const k in p.items) if (!item(k) || !(p.items[k] >= 0)) delete p.items[k]; }
    if (!D.profiles.some((p) => p.id === D.active)) D.active = D.profiles[0].id;
  }
  function save() { clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 350); }
  async function saveNow() {
    clearTimeout(S.saveT); S.saveT = null;
    const json = JSON.stringify(D);
    if (!A()) { try { localStorage.setItem("lune.collect", json); } catch {} return; }
    try { await A().DataSave("collect", json); } catch (e) { UI().toast("Couldn't save collect data: " + e, true); }
  }

  // ---------- quantities ----------
  function setQty(id, qty, why) {
    qty = Math.max(0, Math.min(1e12, Math.round(Number(qty) || 0)));
    const before = have(id);
    if (qty === before) return;
    if (qty) prof().items[id] = qty; else delete prof().items[id];
    D.history.push({ t: new Date().toISOString(), item: id, d: qty - before, qty, profile: prof().name, why: why || "" });
    if (D.history.length > 400) D.history.splice(0, D.history.length - 400);
    checkGoals();
    save();
    window.dispatchEvent(new CustomEvent("lune-inventory"));
  }
  const goalNeed = (g) => g.items.reduce((a, x) => a + x.qty, 0);
  const goalHave = (g) => g.items.reduce((a, x) => a + Math.min(have(x.item), x.qty), 0);
  function checkGoals() { // completion notifications (once per completion)
    for (const g of D.goals) {
      const done = g.items.length && goalHave(g) >= goalNeed(g);
      if (done && !g.done) { g.done = true; UI().toast(`Goal complete: ${g.name}`); L().log("done", now(), `Collection goal complete: ${g.name} (from your inventory numbers)`); }
      if (!done && g.done) g.done = false;
    }
  }

  // ---------- inventory ----------
  const tile = (id, cls = "") => { const n = iname(id); if (window.BSS_ICONS && BSS_ICONS.items.includes(id)) return `<img class="ptile img ${cls}" src="icons/items/${id}.png" alt="" draggable="false">`; return `<span class="ptile ${cls}" title="${esc(n)}">${esc(n.replace(/[^A-Za-z ]/g, " ").trim().split(/\s+/).map((w) => w[0]).join("").slice(0, 2).toUpperCase())}</span>`; };
  const star = (on) => `<svg viewBox="0 0 24 24" class="${on ? "on" : ""}"><path d="M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8L3.5 9.7l5.9-.9z"/></svg>`;
  function renderInventory() {
    const q = S.q.trim().toLowerCase(), favs = new Set(D.favorites);
    const vis = B().items.filter((x) => (S.cat === "all" || x.cat === S.cat) && (!q || x.name.toLowerCase().includes(q))
      && (S.filter === "all" || (S.filter === "fav" && favs.has(x.id)) || (S.filter === "have" && have(x.id) > 0) || (S.filter === "target" && D.targets[x.id] > 0) || (S.filter === "need" && D.targets[x.id] > have(x.id))));
    let html = "";
    for (const c of B().itemCats) {
      const its = vis.filter((x) => x.cat === c.id);
      if (!its.length) continue;
      html += `<tr class="grp"><td colspan="6">${esc(c.name)}</td></tr>` + its.map((x) => {
        const h = have(x.id), t = D.targets[x.id] || 0, need = Math.max(0, t - h);
        return `<tr data-id="${x.id}"><td class="fav"><button class="ib star" title="${favs.has(x.id) ? "Unfavorite" : "Favorite"}">${star(favs.has(x.id))}</button></td>
          <td class="nm">${tile(x.id)}<span>${esc(x.name)}</span></td>
          <td class="qty"><div class="stepper"><button data-s="-1" title="−1 (Shift: −10)">−</button><input type="number" min="0" value="${h}" data-q><button data-s="1" title="+1 (Shift: +10)">+</button></div></td>
          <td class="tgt"><input type="number" min="0" value="${t || ""}" placeholder="—" data-t></td>
          <td class="need ${t ? (need ? "short" : "met") : ""}">${t ? (need ? fmt(need) + " more" : "Done") : ""}</td>
          <td class="bar">${t ? `<div class="pbar"><i style="width:${Math.min(100, (100 * h) / t)}%"></i></div>` : ""}</td></tr>`;
      }).join("");
    }
    $("c-table").innerHTML = html ? `<table class="ptable inv"><thead><tr><th></th><th>Item</th><th>You have</th><th>Target</th><th>Still need</th><th></th></tr></thead><tbody>${html}</tbody></table>` : `<div class="hv-none">No items match.</div>`;
    $("c-table").querySelectorAll("tr[data-id]").forEach((tr) => {
      const id = tr.dataset.id;
      tr.querySelector(".star").onclick = () => { const i = D.favorites.indexOf(id); if (i >= 0) D.favorites.splice(i, 1); else D.favorites.push(id); save(); renderInventory(); };
      tr.querySelectorAll("[data-s]").forEach((b) => (b.onclick = (e) => { setQty(id, have(id) + Number(b.dataset.s) * (e.shiftKey ? 10 : 1)); renderInventory(); renderSideInfo(); }));
      tr.querySelector("[data-q]").onchange = (e) => { setQty(id, e.target.value); renderInventory(); renderSideInfo(); };
      tr.querySelector("[data-t]").onchange = (e) => { const v = Math.max(0, parseInt(e.target.value, 10) || 0); if (v) D.targets[id] = v; else delete D.targets[id]; save(); renderInventory(); renderSideInfo(); };
    });
    renderSideInfo();
  }
  function renderSideInfo() {
    const p = prof(), kinds = Object.keys(p.items).length, total = Object.values(p.items).reduce((a, b) => a + b, 0);
    const tg = Object.keys(D.targets), met = tg.filter((id) => have(id) >= D.targets[id]).length;
    $("c-stats").innerHTML = `<div class="hv-k"><span>Item types</span><b>${kinds}</b></div><div class="hv-k"><span>Total items</span><b>${fmt(total)}</b></div><div class="hv-k"><span>Targets met</span><b>${met}<small>/${tg.length}</small></b></div><div class="hv-k"><span>Goals done</span><b>${D.goals.filter((g) => g.done).length}<small>/${D.goals.length}</small></b></div>`;
    const h = [...D.history].reverse().slice(0, 40);
    $("c-hist").innerHTML = h.length ? h.map((x) => `<div class="ks-h"><span>${new Date(x.t).toLocaleString([], { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" })}</span><b>${x.d > 0 ? "+" : ""}${fmt(x.d)} ${esc(iname(x.item))}</b><em>${esc(x.why || x.profile)}</em></div>`).join("") : `<div class="hv-none">Changes you make show up here.</div>`;
    const sel = $("c-prof");
    sel.innerHTML = D.profiles.map((x) => `<option value="${x.id}" ${x.id === D.active ? "selected" : ""}>${esc(x.name)}</option>`).join("");
  }

  // ---------- goals & checklists ----------
  function goalEditor(g) {
    const isNew = !g;
    g = g ? JSON.parse(JSON.stringify(g)) : { id: uid("g"), name: "", items: [{ item: "stinger", qty: 100 }], created: new Date().toISOString() };
    const opts = (v) => B().itemCats.map((c) => `<optgroup label="${esc(c.name)}">${B().items.filter((x) => x.cat === c.id).map((x) => `<option value="${x.id}" ${x.id === v ? "selected" : ""}>${esc(x.name)}</option>`).join("")}</optgroup>`).join("");
    const m = UI().modal(`<b class="hv-dt">${isNew ? "New goal" : "Edit goal"}</b>
      <input type="text" id="ge-name" maxlength="60" placeholder="Goal name, e.g. Diamond Mask materials" value="${esc(g.name)}">
      <div class="label">Items</div><div id="ge-rows" class="ge-rows"></div><button class="gd-add" id="ge-add">+ Add item</button>
      <div class="hv-acts"><button class="btn" id="ge-no">Cancel</button><button class="btn primary" id="ge-ok">${isNew ? "Create goal" : "Save"}</button></div>`, "ge");
    const draw = () => {
      m.querySelector("#ge-rows").innerHTML = g.items.map((x, k) => `<div class="ge-row" data-k="${k}"><select>${opts(x.item)}</select><input type="number" min="1" value="${x.qty}"><button class="ib" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`).join("");
      m.querySelectorAll(".ge-row").forEach((r) => {
        const k = +r.dataset.k;
        r.querySelector("select").onchange = (e) => (g.items[k].item = e.target.value);
        r.querySelector("input").onchange = (e) => (g.items[k].qty = Math.max(1, parseInt(e.target.value, 10) || 1));
        r.querySelector(".ib").onclick = () => { g.items.splice(k, 1); draw(); };
      });
    };
    draw();
    m.querySelector("#ge-add").onclick = () => { g.items.push({ item: B().items[0].id, qty: 1 }); draw(); };
    m.querySelector("#ge-no").onclick = () => m.close();
    m.querySelector("#ge-ok").onclick = () => {
      g.name = m.querySelector("#ge-name").value.trim() || (g.items[0] ? `${fmt(g.items[0].qty)} ${iname(g.items[0].item)}` : "Goal");
      const merged = {}; for (const x of g.items) merged[x.item] = (merged[x.item] || 0) + x.qty; // same item twice → one line
      g.items = Object.entries(merged).map(([item, qty]) => ({ item, qty }));
      if (!g.items.length) return UI().toast("Add at least one item", true);
      if (isNew) D.goals.push(g); else D.goals[D.goals.findIndex((x) => x.id === g.id)] = g;
      g.done = false; checkGoals(); save(); m.close(); renderGoals(); UI().toast(isNew ? "Goal created" : "Goal saved");
    };
    setTimeout(() => m.querySelector("#ge-name").focus(), 30);
  }
  function renderGoals() {
    $("g-list").innerHTML = D.goals.length ? D.goals.map((g) => {
      const need = goalNeed(g), h = goalHave(g), pct = need ? Math.min(100, (100 * h) / need) : 0;
      return `<div class="goal ${g.done ? "done" : ""}" data-id="${g.id}"><div class="goal-h"><b>${esc(g.name)}</b><span>${g.done ? "Complete" : Math.floor(pct) + "%"}</span>
        <button class="ib" data-a="more" title="More"><svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="19" cy="12" r="1.3"/></svg></button></div>
        <div class="pbar"><i style="width:${pct}%"></i></div>
        <div class="goal-items">${g.items.map((x) => { const hv = have(x.item), left = Math.max(0, x.qty - hv); return `<div class="gq"><span class="gq-name">${esc(iname(x.item))}</span><span class="gq-n">${fmt(Math.min(hv, x.qty))} / ${fmt(x.qty)}</span><span class="gq-left ${left ? "" : "met"}">${left ? fmt(left) + " more" : "Done"}</span></div>`; }).join("")}</div></div>`;
    }).join("") : `<div class="hv-none">No goals yet. A goal is a list of items and amounts, e.g. 500 Stingers. Progress comes from your inventory numbers.</div>`;
    $("g-list").querySelectorAll(".goal").forEach((el) => {
      const g = D.goals.find((x) => x.id === el.dataset.id);
      const menu = (e) => UI().menu(e.clientX, e.clientY, [
        { head: g.name },
        { label: "Edit…", act: () => goalEditor(g) },
        { label: "Duplicate", act: () => { D.goals.push({ ...JSON.parse(JSON.stringify(g)), id: uid("g"), name: g.name + " (copy)", done: false }); checkGoals(); save(); renderGoals(); } },
        { label: "Set these as inventory targets", act: () => { for (const x of g.items) D.targets[x.item] = Math.max(D.targets[x.item] || 0, x.qty); save(); UI().toast("Targets set"); } },
        { sep: true },
        { label: "Delete", danger: true, act: async () => { if (await UI().ask({ title: `Delete “${g.name}”?`, ok: "Delete", danger: true })) { D.goals = D.goals.filter((x) => x.id !== g.id); save(); renderGoals(); } } },
      ]);
      el.querySelector('[data-a="more"]').onclick = menu;
      el.oncontextmenu = (e) => { e.preventDefault(); menu(e); };
    });
    renderLists();
  }
  function renderLists() {
    $("l-list").innerHTML = D.lists.length ? D.lists.map((l) => `<div class="clist" data-id="${l.id}"><div class="goal-h"><b>${esc(l.name)}</b><span>${l.entries.filter((x) => x.checked).length}/${l.entries.length}</span>
        <button class="ib" data-a="del" title="Delete list"><svg viewBox="0 0 24 24"><path d="M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13"/></svg></button></div>
        ${l.entries.map((x) => `<label class="ce ${x.checked ? "on" : ""}"><input type="checkbox" data-e="${x.id}" ${x.checked ? "checked" : ""}><span>${esc(x.text)}</span><button class="ib" data-x="${x.id}" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></label>`).join("")}
        <div class="ce-add"><input type="text" placeholder="Add an entry, e.g. 3 Glitter for Diamond Mask" maxlength="120"><button class="btn">Add</button></div>
        ${l.entries.some((x) => x.checked) ? '<button class="gd-add" data-a="uncheck">Uncheck all</button>' : ""}</div>`).join("") : `<div class="hv-none">No checklists yet.</div>`;
    $("l-list").querySelectorAll(".clist").forEach((el) => {
      const l = D.lists.find((x) => x.id === el.dataset.id);
      el.querySelector('[data-a="del"]').onclick = async () => { if (await UI().ask({ title: `Delete “${l.name}”?`, ok: "Delete", danger: true })) { D.lists = D.lists.filter((x) => x !== l); save(); renderLists(); } };
      el.querySelectorAll("[data-e]").forEach((c) => (c.onchange = () => { l.entries.find((x) => x.id === c.dataset.e).checked = c.checked; save(); renderLists(); }));
      el.querySelectorAll("[data-x]").forEach((b) => (b.onclick = (e) => { e.preventDefault(); l.entries = l.entries.filter((x) => x.id !== b.dataset.x); save(); renderLists(); }));
      const inp = el.querySelector(".ce-add input"), add = () => { const t = inp.value.trim(); if (!t) return; l.entries.push({ id: uid("e"), text: t, checked: false }); save(); renderLists(); setTimeout(() => $("l-list").querySelector(`.clist[data-id="${l.id}"] .ce-add input`).focus(), 0); };
      el.querySelector(".ce-add button").onclick = add;
      inp.onkeydown = (e) => e.key === "Enter" && add();
      const un = el.querySelector('[data-a="uncheck"]'); if (un) un.onclick = () => { l.entries.forEach((x) => (x.checked = false)); save(); renderLists(); };
    });
  }

  // ---------- crafting planner ----------
  const recipe = (id) => B().recipes.find((r) => r.out === id);
  function needFor(id, n, deep, acc = {}, depth = 0) { // materials for n × id; deep = break craftable ingredients down
    const r = recipe(id);
    for (const [ing, q] of Object.entries(r.ins)) {
      const total = q * n;
      if (deep && recipe(ing) && depth < 6) {
        const short = Math.max(0, total - Math.max(0, have(ing) - (acc["__used_" + ing] || 0)));
        acc["__used_" + ing] = (acc["__used_" + ing] || 0) + (total - short);
        if (short) needFor(ing, short, deep, acc, depth + 1);
        acc[ing] = (acc[ing] || 0) + (total - short);
      } else acc[ing] = (acc[ing] || 0) + total;
    }
    return acc;
  }
  function renderCraft() {
    const rs = B().recipes;
    if (!S.recipe) S.recipe = rs[0].out;
    $("cr-list").innerHTML = rs.map((r) => `<button class="${r.out === S.recipe ? "on" : ""}" data-r="${r.out}">${tile(r.out)}<span>${esc(iname(r.out))}</span><em>${fmt(have(r.out))}</em></button>`).join("")
      + B().unverifiedRecipes.map((id) => `<div class="cr-unv">${tile(id)}<span>${esc(iname(id))}</span><em>recipe not verified yet</em></div>`).join("");
    $("cr-list").querySelectorAll("[data-r]").forEach((b) => (b.onclick = () => { S.recipe = b.dataset.r; S.craftN = 1; renderCraft(); }));
    const r = recipe(S.recipe), need = needFor(S.recipe, S.craftN, S.deep);
    const rows = Object.entries(need).filter(([k, v]) => !k.startsWith("__") && v > 0);
    let missing = 0;
    const tbl = rows.map(([id, q]) => { const h = have(id), miss = Math.max(0, q - h); missing += miss ? 1 : 0;
      return `<tr><td class="nm">${tile(id)}<span>${esc(iname(id))}${recipe(id) && !S.deep ? ' <em class="tag">craftable</em>' : ""}</span></td><td>${fmt(q)}</td><td>${fmt(h)}</td><td class="need ${miss ? "short" : "met"}">${miss ? fmt(miss) + " missing" : "Enough"}</td></tr>`; }).join("");
    const can = rows.length && !missing;
    $("cr-detail").innerHTML = `<div class="cr-head">${tile(S.recipe, "big")}<div class="grow"><b>${esc(iname(S.recipe))}</b><span>Recipe source: ${esc(r.source)} · you have ${fmt(have(S.recipe))}</span></div>
        <div class="stepper"><button data-n="-1">−</button><input type="number" min="1" max="9999" value="${S.craftN}" id="cr-n"><button data-n="1">+</button></div></div>
      <label class="cr-deep"><span class="tg"><input type="checkbox" id="cr-deep" ${S.deep ? "checked" : ""}><span></span></span>Break craftable ingredients down into base materials</label>
      <table class="ptable"><thead><tr><th>Ingredient</th><th>Needed</th><th>You have</th><th></th></tr></thead><tbody>${tbl}</tbody></table>
      <div class="cr-sum ${can ? "ok" : ""}">${can ? `You have everything for ${fmt(S.craftN)} × ${esc(iname(S.recipe))}.` : `${missing} ingredient${missing === 1 ? "" : "s"} short. Numbers come from your “${esc(prof().name)}” inventory.`}</div>
      <div class="hv-acts"><button class="btn" id="cr-goal" ${missing ? "" : "disabled"}>Add missing to a goal</button><button class="btn primary" id="cr-made" ${can ? "" : "disabled"} title="Takes the ingredients out of your inventory and adds the result">I crafted ${fmt(S.craftN)}</button></div>`;
    const setN = (v) => { S.craftN = Math.max(1, Math.min(9999, parseInt(v, 10) || 1)); renderCraft(); };
    $("cr-detail").querySelectorAll("[data-n]").forEach((b) => (b.onclick = () => setN(S.craftN + Number(b.dataset.n))));
    $("cr-n").onchange = (e) => setN(e.target.value);
    $("cr-deep").onchange = (e) => { S.deep = e.target.checked; renderCraft(); };
    $("cr-goal").onclick = () => {
      const items = rows.map(([id, q]) => ({ item: id, qty: q })).filter((x) => x.qty > have(x.item));
      D.goals.push({ id: uid("g"), name: `Craft ${S.craftN} × ${iname(S.recipe)}`, items, created: new Date().toISOString(), done: false });
      checkGoals(); save(); UI().toast("Goal added — see Goals");
    };
    $("cr-made").onclick = () => {
      const why = `crafted ${S.craftN} × ${iname(S.recipe)}`;
      for (const [id, q] of rows) setQty(id, have(id) - q, why);
      setQty(S.recipe, have(S.recipe) + S.craftN, why);
      renderCraft(); UI().toast("Inventory updated");
    };
  }

  // ---------- profiles, import / export ----------
  async function profMenu(e) {
    const p = prof();
    UI().menu(e.clientX, e.clientY, [
      { head: p.name },
      { label: "New empty inventory…", act: async () => { const n = await UI().ask({ title: "New inventory", value: "New inventory", ok: "Create" }); if (n) { const x = { id: uid("i"), name: n.slice(0, 40), items: {} }; D.profiles.push(x); D.active = x.id; save(); renderAll(); } } },
      { label: "Duplicate", act: () => { const x = { id: uid("i"), name: (p.name + " (copy)").slice(0, 40), items: { ...p.items } }; D.profiles.push(x); D.active = x.id; save(); renderAll(); UI().toast("Inventory duplicated"); } },
      { label: "Rename…", act: async () => { const n = await UI().ask({ title: "Rename inventory", value: p.name, ok: "Rename" }); if (n) { p.name = n.slice(0, 40); save(); renderAll(); } } },
      { label: "Export…", act: exportInv },
      { label: "Import…", act: importInv },
      { sep: true },
      { label: "Clear all quantities", danger: true, off: !Object.keys(p.items).length, act: async () => { if (await UI().ask({ title: `Clear “${p.name}”?`, text: "Sets every quantity to 0. Targets and goals stay.", ok: "Clear", danger: true })) { for (const id of Object.keys(p.items)) setQty(id, 0, "cleared"); renderAll(); } } },
      { label: "Delete inventory", danger: true, off: D.profiles.length < 2, act: async () => { if (await UI().ask({ title: `Delete “${p.name}”?`, ok: "Delete", danger: true })) { D.profiles = D.profiles.filter((x) => x !== p); D.active = D.profiles[0].id; checkGoals(); save(); renderAll(); } } },
    ]);
  }
  async function exportInv() {
    const p = prof(), json = JSON.stringify({ lune_inventory: 1, name: p.name, items: p.items, targets: D.targets, goals: D.goals, lists: D.lists }, null, 2);
    if (!A()) return UI().toast("Export works in the Lune app", true);
    try { const path = await A().SaveTextFile(p.name.replace(/[^\w\- ]+/g, "").trim() + ".lune-inventory.json", json, "Lune inventory", "*.json"); if (path) UI().toast("Inventory exported"); } catch (e) { UI().toast(String(e), true); }
  }
  async function importInv() {
    if (!A()) return UI().toast("Import works in the Lune app", true);
    let txt; try { txt = await A().OpenTextFile("Lune inventory", "*.json"); } catch (e) { return UI().toast(String(e), true); }
    if (!txt) return;
    let d; try { d = JSON.parse(txt); } catch { return UI().toast("That file isn't valid JSON", true); }
    if (!d || !d.items || typeof d.items !== "object") return UI().toast("That file isn't a Lune inventory", true);
    const items = {}; let skipped = 0;
    for (const [k, v] of Object.entries(d.items)) { if (item(k) && v >= 0) items[k] = Math.round(v); else skipped++; }
    const x = { id: uid("i"), name: String(d.name || "Imported").slice(0, 40), items };
    D.profiles.push(x); D.active = x.id;
    if (d.targets && typeof d.targets === "object") for (const [k, v] of Object.entries(d.targets)) if (item(k) && v > 0) D.targets[k] = Math.round(v);
    if (Array.isArray(d.goals)) for (const g of d.goals) if (g && g.name && Array.isArray(g.items)) D.goals.push({ id: uid("g"), name: String(g.name).slice(0, 60), items: g.items.filter((y) => item(y.item) && y.qty > 0).map((y) => ({ item: y.item, qty: Math.round(y.qty) })), created: new Date().toISOString(), done: false });
    checkGoals(); save(); renderAll();
    UI().toast(`Imported “${x.name}”${skipped ? ` (${skipped} unknown item${skipped > 1 ? "s" : ""} skipped)` : ""}`);
  }

  function renderAll() { if (!S.ready) return; renderInventory(); renderGoals(); renderCraft(); }

  function wire() {
    $("c-cat").innerHTML = `<option value="all">All items</option>` + B().itemCats.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("");
    $("c-cat").onchange = (e) => { S.cat = e.target.value; renderInventory(); };
    $("c-q").oninput = (e) => { S.q = e.target.value; renderInventory(); };
    $("c-filter").onchange = (e) => { S.filter = e.target.value; renderInventory(); };
    $("c-prof").onchange = (e) => { D.active = e.target.value; checkGoals(); save(); renderAll(); window.dispatchEvent(new CustomEvent("lune-inventory")); };
    $("c-prof-more").onclick = profMenu;
    $("c-hist-clear").onclick = async () => { if (D.history.length && (await UI().ask({ title: "Clear change history?", ok: "Clear", danger: true }))) { D.history = []; save(); renderSideInfo(); } };
    $("g-new").onclick = () => goalEditor(null);
    $("l-new").onclick = async () => { const n = await UI().ask({ title: "New checklist", value: "Materials checklist", ok: "Create" }); if (n) { D.lists.push({ id: uid("l"), name: n.slice(0, 60), entries: [] }); save(); renderLists(); } };
    window.addEventListener("lune-page", (e) => { if (e.detail.tab === "collect") open(); });
  }
  async function open() { if (!S.ready) { await load(); S.ready = true; checkGoals(); } renderAll(); }
  // shared inventory for other pages (Progress): same numbers, entered once
  async function ensure() { if (!S.ready) { await load(); S.ready = true; checkGoals(); } }
  window.LuneCollect = {
    open, flush: () => (S.saveT ? saveNow() : Promise.resolve()), _data: D, ensure,
    have: (id) => (S.ready ? have(id) : 0),
    setHave: (id, n, why) => { if (!S.ready || !item(id)) return; setQty(id, n, why); renderAll(); window.dispatchEvent(new CustomEvent("lune-inventory")); },
    inventoryName: () => (S.ready ? prof().name : ""),
  };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
})();
