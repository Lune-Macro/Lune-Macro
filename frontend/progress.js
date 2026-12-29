// Lune Progress page: a staged progression companion built from data/progression.js, plus your own
// goals. Everything is entered by you or read from Lune's own saved data (Collect inventory, saved
// hives). Nothing is read from the game.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const UI = () => window.LuneUI, A = () => (window.go && window.go.main && window.go.main.App) || null;
  const G = () => window.LUNE_GUIDE, B = () => window.BSS, C = () => window.LuneCollect;
  const uid = (p) => p + Date.now().toString(36) + Math.random().toString(36).slice(2, 5);
  const D = { profiles: [], active: "" };
  const S = { ready: false, saveT: null };

  // ---------- numbers ----------
  const fmt = (n) => Number(n || 0).toLocaleString();
  function short(n) {
    n = Number(n || 0);
    for (const [v, s] of [[1e12, "T"], [1e9, "B"], [1e6, "M"], [1e3, "K"]]) if (n >= v) return +(n / v).toFixed(n / v >= 100 ? 0 : n / v >= 10 ? 1 : 2) + s;
    return fmt(n);
  }
  function parseAmount(t) { // "15M", "1.5b", "12,400,000"
    const m = String(t || "").trim().toLowerCase().replace(/,/g, "").match(/^(\d+(?:\.\d+)?)\s*([kmbt])?$/);
    return m ? Math.round(parseFloat(m[1]) * ({ k: 1e3, m: 1e6, b: 1e9, t: 1e12 }[m[2]] || 1)) : null;
  }

  // ---------- saved data ----------
  const prof = () => D.profiles.find((p) => p.id === D.active) || D.profiles[0];
  const blank = (name) => ({ id: uid("p"), name, honey: 0, owned: {}, obj: {}, skip: {}, notes: {}, path: "both", custom: [], gifted: {}, open: {}, sel: "" });
  function fix() {
    if (!Array.isArray(D.profiles)) D.profiles = [];
    if (!D.profiles.length) D.profiles.push(blank("My progress"));
    for (const p of D.profiles) {
      // older saves: "done" became "owned", Stage 1 items became your goals
      if (p.done && typeof p.done === "object") { p.owned = { ...(p.owned || {}), ...p.done }; delete p.done; }
      if (Array.isArray(p.stage1) && p.stage1.length) { p.custom = [...(p.custom || []), ...p.stage1]; }
      delete p.stage1; delete p.collapsed;
      for (const k of ["owned", "obj", "skip", "notes", "gifted", "open"]) if (!p[k] || typeof p[k] !== "object") p[k] = {};
      if (!Array.isArray(p.custom)) p.custom = [];
      if (!["both", "petal-belt", "diamond-mask"].includes(p.path)) p.path = "both";
      p.honey = Math.max(0, Number(p.honey) || 0);
    }
    if (!D.profiles.some((p) => p.id === D.active)) D.active = D.profiles[0].id;
  }
  async function load() {
    let raw = "{}";
    if (!A()) { try { raw = localStorage.getItem("lune.progress") || "{}"; } catch {} }
    else { try { raw = await A().DataLoad("progress"); } catch (e) { UI().toast(String(e), true); } }
    try { Object.assign(D, JSON.parse(raw)); } catch {}
    fix();
    if (C()) await C().ensure();
  }
  function save() { clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 300); }
  async function saveNow() {
    clearTimeout(S.saveT); S.saveT = null;
    const json = JSON.stringify(D);
    if (!A()) { try { localStorage.setItem("lune.progress", json); } catch {} return; }
    try { await A().DataSave("progress", json); } catch (e) { UI().toast("Couldn't save progress: " + e, true); }
  }

  const item = (id) => B().items.find((x) => x.id === id);
  const iname = (id) => (item(id) || { name: id }).name;
  const iicon = (id) => ((window.BSS_ICONS && window.BSS_ICONS.items.includes(id)) ? `icons/items/${id}.png` : "");
  const have = (id) => (C() ? C().have(id) : 0);
  const stages = () => G().stages;
  const stageOf = (id) => stages().find((s) => s.id === id);

  // ---------- progress maths ----------
  const owned = (it) => !!prof().owned[it.id];
  const skipped = (it) => !!prof().skip[it.id];
  const offPath = (st, it) => st.choice && prof().path !== "both" && prof().path !== it.id;
  const needsOf = (it) => ({ ...(it.mats || {}), ...(it.prep || {}) });
  // what a stage asks for: required objectives and its equipment (Stage 4 needs only one of the two)
  function stageCount(st) {
    let total = 0, done = 0;
    for (const o of st.objectives || []) if (o.req) { total++; if (prof().obj[o.id]) done++; }
    const items = (st.buy || []).filter((it) => !skipped(it));
    if (st.choice) { if (items.length) { total++; if (items.some(owned)) done++; } }
    else for (const it of items) { total++; if (owned(it)) done++; }
    return { total, done, complete: total > 0 && done === total };
  }
  const currentStage = () => stages().find((st) => !stageCount(st).complete) || stages()[stages().length - 1];
  // every guide item still worth saving for, in guide order
  function openItems() {
    const out = [];
    for (const st of stages()) for (const it of st.buy || []) if (!owned(it) && !skipped(it) && !offPath(st, it)) out.push({ ...it, stage: st });
    for (const it of prof().custom) if (!it.done) out.push({ ...it, stage: null, mine: true });
    return out;
  }
  function closeness(it) {
    const parts = [];
    if (it.honey) parts.push(Math.min(1, prof().honey / it.honey));
    for (const [m, q] of Object.entries(it.mats || {})) parts.push(Math.min(1, have(m) / q));
    return parts.length ? parts.reduce((a, b) => a + b, 0) / parts.length : 1;
  }
  const leftReqs = (it) => (it.honey && prof().honey < it.honey ? 1 : 0) + Object.entries(it.mats || {}).filter(([m, q]) => have(m) < q).length;

  // ---------- small pieces ----------
  const icon = (src, cls = "") => src ? `<img class="pg-ic ${cls}" src="${esc(src)}" alt="" loading="lazy">` : `<span class="pg-ic na ${cls}"></span>`;
  const SRC = { slide: ["Slide", "Written on screen in the video"], game: ["In game", "Shown in the game during the video"], voice: ["Narration", "Said in the video's narration (paraphrased; check the video)"] };
  const src = (s, time) => s && SRC[s] ? `<span class="pg-src ${s}" title="${esc(SRC[s][1])}${time ? " at " + esc(time) : ""}">${SRC[s][0]}${time ? ` · ${esc(time)}` : ""}</span>` : "";
  function matChip(m, q) {
    const h = have(m), left = Math.max(0, q - h);
    return `<span class="pg-mat ${left ? "short" : "ok"}" title="${esc(iname(m))}: need ${fmt(q)}, you have ${fmt(h)}${left ? `, ${fmt(left)} to go` : ""}">${icon(iicon(m), "xs")}<b>${fmt(q)}</b>${esc(iname(m))}${left ? `<em>−${short(left)}</em>` : `<i>✓</i>`}</span>`;
  }
  function honeyChip(n) {
    if (!n) return `<span class="pg-honey none">—</span>`;
    const left = Math.max(0, n - prof().honey);
    return `<span class="pg-honey ${left ? "short" : "ok"}" title="${fmt(n)} honey${left ? `, ${fmt(left)} to go` : ""}"><b>${short(n)}</b>${left ? `<em>−${short(left)}</em>` : `<i>✓</i>`}</span>`;
  }
  const bar = (done, total) => `<span class="pg-bar" title="${done} of ${total}"><i style="width:${total ? Math.round(done / total * 100) : 0}%"></i></span>`;

  // collapsible section: open by default unless closed before
  function section(stId, key, title, body, extra = "") {
    if (!body) return "";
    const open = prof().open[`${stId}:${key}`] !== false;
    return `<section class="pg-sec ${open ? "" : "shut"}"><button class="pg-sec-h" data-sec="${stId}:${key}" aria-expanded="${open}"><span class="pg-caret">▾</span><b>${title}</b>${extra}</button><div class="pg-sec-b">${body}</div></section>`;
  }

  // ---------- rail ----------
  function renderRail() {
    const p = prof(), cur = currentStage(), sel = p.sel || cur.id;
    $("pg-steps").innerHTML = stages().map((st) => {
      const c = stageCount(st), isCur = st.id === cur.id;
      const state = c.complete ? "Done" : isCur ? "You're here" : c.done ? "Started" : "";
      return `<li><button class="pg-step ${st.id === sel ? "sel" : ""} ${isCur ? "cur" : ""} ${c.complete ? "done" : ""}" data-step="${st.id}" title="Stage ${st.num}: ${esc(st.name)}. ${c.done} of ${c.total} steps done${isCur ? ". This is the first stage you haven't finished" : ""}">
        <span class="pg-n">${c.complete ? "✓" : st.num}</span><span class="pg-st"><b>${esc(st.name)}</b><span class="pg-stx">${state ? `<em class="pg-state ${c.complete ? "ok" : isCur ? "cur" : ""}">${state}</em>` : ""}<span>${c.done} of ${c.total}</span></span></span>${bar(c.done, c.total)}</button></li>`;
    }).join("") + `<li><button class="pg-step mine ${sel === "mine" ? "sel" : ""}" data-step="mine" title="Things you're saving for that the guide doesn't cover"><span class="pg-n">+</span><span class="pg-st"><b>Your goals</b><span class="pg-stx"><span>${p.custom.length ? `${p.custom.filter((x) => x.done).length} of ${p.custom.length}` : "none yet"}</span></span></span></button></li>`;
    requestAnimationFrame(() => { const el = $("pg-steps").querySelector(".pg-step.sel"); if (el && $("pg-steps").scrollWidth > $("pg-steps").clientWidth) el.scrollIntoView({ block: "nearest", inline: "nearest" }); stripArrows(); });
    const next = openItems().filter((x) => !x.mine).slice(0, 5);
    $("pg-next").innerHTML = `<div class="pg-side-h">Up next</div>` + (next.length ? next.map((it) => `<button class="pg-up" data-step="${it.stage.id}" title="Stage ${it.stage.num}: ${esc(it.stage.name)}">${icon(it.icon, "sm")}<span><b>${esc(it.name)}</b><span>${it.honey ? short(it.honey) + " · " : ""}${leftReqs(it) ? `${leftReqs(it)} thing${leftReqs(it) > 1 ? "s" : ""} missing` : "you can afford it"}</span></span></button>`).join("") : `<p class="pg-dim">Everything in the guide is done.</p>`);
    $("pg-save").innerHTML = `<div class="pg-side-h">Save these <span class="pg-dim">from the video</span></div>` + G().saveList.map((x) => {
      const h = have(x.id), pct = Math.min(100, Math.round(h / x.n * 100));
      return `<div class="pg-sv" title="${esc(iname(x.id))}: ${esc(x.for)}. You have ${fmt(h)} of ${fmt(x.n)}">${icon(iicon(x.id), "xs")}<span>${esc(iname(x.id))}</span><b>${short(h)}/${short(x.n)}</b><span class="pg-bar sm"><i style="width:${pct}%"></i></span></div>`;
    }).join("");
  }

  // ---------- stage detail ----------
  function equipRow(st, it) {
    const o = owned(it), sk = skipped(it), note = prof().notes[it.id];
    const mats = Object.entries(it.mats || {}).map(([m, q]) => matChip(m, q)).join("");
    return `<div class="pg-eq ${o ? "own" : ""} ${sk ? "skip" : ""}" data-item="${esc(it.id)}">
      <label class="pg-ck" title="${o ? "You have it" : "Mark as owned"}"><input type="checkbox" data-a="own" ${o ? "checked" : ""}></label>
      ${icon(it.icon, "md")}
      <div class="pg-eq-name"><b>${esc(it.name)}</b><span>${it.tier ? `<span class="pg-tier">${/bees/.test(it.tier) ? "At " + esc(it.tier) : esc(it.tier)}</span>` : it.order ? `<span class="pg-tier">Buy ${["", "1st", "2nd", "3rd", "4th", "5th", "6th"][it.order] || "#" + it.order}</span>` : ""}${sk ? `<span class="pg-tier">Skipped</span>` : ""}${it.why ? `<span class="pg-why">${esc(it.why)}</span>` : ""}</span>${note ? `<span class="pg-note">${esc(note)}</span>` : ""}</div>
      <div class="pg-eq-cost">${honeyChip(it.honey)}</div>
      <div class="pg-eq-mats">${mats}${it.matsText ? `<span class="pg-mtext">${esc(it.matsText)}</span>` : ""}${!mats && !it.matsText ? `<span class="pg-dim">No materials</span>` : ""}</div>
      <button class="ib pg-more" data-a="more" title="More">⋯</button>
    </div>`;
  }
  function choiceCard(st, it, best) {
    const pct = Math.round(closeness(it) * 100), o = owned(it);
    return `<div class="pg-opt ${best ? "best" : ""} ${o ? "own" : ""}" data-item="${esc(it.id)}">
      <div class="pg-opt-top">${icon(it.icon, "lg")}<div class="pg-opt-name"><b>${esc(it.name)}</b><span>${honeyChip(it.honey)}${best ? `<span class="pg-tag close">Closer</span>` : ""}${prof().path === it.id ? `<span class="pg-tag">Your pick</span>` : ""}</span></div>
        <label class="pg-ck" title="Mark as owned"><input type="checkbox" data-a="own" ${o ? "checked" : ""}></label></div>
      <div class="pg-eq-mats">${Object.entries(it.mats).map(([m, q]) => matChip(m, q)).join("")}</div>
      <div class="pg-opt-foot">${bar(pct, 100)}<span class="pg-dim">${pct}% covered${leftReqs(it) ? ` · ${leftReqs(it)} missing` : ""}</span><button class="ib pg-more" data-a="more" title="More">⋯</button></div>
    </div>`;
  }
  function stageMaterials(st) {
    const need = {};
    for (const it of st.buy || []) if (!owned(it) && !skipped(it) && !offPath(st, it)) for (const [m, q] of Object.entries(needsOf(it))) need[m] = (need[m] || 0) + q;
    const rows = Object.entries(need);
    if (!rows.length) return "";
    return `<div class="pg-mgrid">${rows.map(([m, q]) => {
      const h = have(m), left = Math.max(0, q - h);
      return `<div class="pg-mrow ${left ? "short" : "ok"}">${icon(iicon(m), "xs")}<span>${esc(iname(m))}</span><span class="pg-num">${fmt(Math.min(h, q))}/${fmt(q)}</span>${bar(Math.min(h, q), q)}<span class="pg-left">${left ? short(left) + " to go" : "✓"}</span></div>`;
    }).join("")}</div>`;
  }
  function renderDetail() {
    const p = prof(), sel = p.sel || currentStage().id;
    if (sel === "mine") return renderMine();
    const st = stageOf(sel) || currentStage(), c = stageCount(st), cur = currentStage().id === st.id;
    let h = `<header class="pg-head"><div class="pg-head-l"><div class="pg-kick">Stage ${st.num} of the guide${cur ? ` <span class="pg-tag cur">You're here</span>` : ""}${c.complete ? ` <span class="pg-tag ok">Done</span>` : ""}</div><h2>${esc(st.name)}</h2><p>${esc(st.short)}</p>${st.time ? `<p class="pg-slide">Video slide “${esc(st.title)}”, from ${esc(st.time)}</p>` : ""}</div>
      <div class="pg-head-r"><span class="pg-big">${c.done}<span> of ${c.total}</span></span><span class="pg-dim">steps done</span>${bar(c.done, c.total)}</div></header>`;
    if (st.noStage7) h += `<p class="pg-info">The video has no Stage 7 slide; it goes from Stage 6 straight to Stage 8.</p>`;
    const objs = (st.objectives || []).map((o) => `<label class="pg-obj ${p.obj[o.id] ? "done" : ""}"><input type="checkbox" data-obj="${o.id}" ${p.obj[o.id] ? "checked" : ""}><span class="pg-obj-t">${esc(o.text)}${o.note ? `<span class="pg-dim"> · ${esc(o.note)}</span>` : ""}</span>${o.honey ? honeyChip(o.honey) : ""}<span class="pg-req ${o.req ? "req" : "opt"}">${o.req ? "Required" : "Optional"}</span>${src(o.src, o.time)}</label>`).join("");
    h += section(st.id, "obj", "Checklist", objs, `<span class="pg-dim">${(st.objectives || []).filter((o) => p.obj[o.id]).length} of ${(st.objectives || []).length} ticked</span>`);
    if (st.choice) {
      const live = st.buy.filter((x) => !owned(x) && !skipped(x));
      const best = live.length === 2 ? live.slice().sort((a, b) => closeness(b) - closeness(a))[0] : null;
      h += section(st.id, "eq", "Pick one of these two", `<div class="pg-choice">${st.buy.map((it) => choiceCard(st, it, best && best.id === it.id)).join("")}</div><p class="pg-dim pg-pad">"Closer" is the one your honey and inventory cover more of. ${src("slide", st.time)}</p>`);
    } else if ((st.buy || []).length) {
      h += section(st.id, "eq", "Equipment", `<div class="pg-eqs"><div class="pg-eq pg-eqh"><span></span><span></span><span>Item</span><span>Honey</span><span>Materials <em>· orange −n is how many you still need</em></span><span></span></div>${st.buy.map((it) => equipRow(st, it)).join("")}</div>`, `<span class="pg-dim">${st.buy.filter(owned).length} of ${st.buy.length} owned · tick what you have</span>${src("slide", st.time)}`);
    }
    h += section(st.id, "mats", "Materials still needed", stageMaterials(st), `<span class="pg-dim">for this stage, against your inventory</span>`);
    if (st.saveList) h += section(st.id, "save", "Save these instead of spending", `<div class="pg-mgrid">${G().saveList.map((x) => { const hv = have(x.id), left = Math.max(0, x.n - hv); return `<div class="pg-mrow wide ${left ? "short" : "ok"}">${icon(iicon(x.id), "xs")}<span>${esc(iname(x.id))}</span><span class="pg-num">${fmt(Math.min(hv, x.n))}/${fmt(x.n)}</span><span class="pg-for">${esc(x.for)}</span><span class="pg-left">${left ? short(left) + " to go" : "✓"}</span></div>`; }).join("")}</div>`, `<span class="pg-dim">for every upgrade up to Stage 6</span>${src("slide", "7:52")}`);
    if (st.hive) h += section(st.id, "hive", "Hive", `<div class="pg-bees">${st.hive.map((b) => `<div class="pg-bee">${icon(`bees/${b.bee}.png`, "sm")}<span><b>${esc(b.bee)} Bee</b><span>${esc(b.role)}</span></span></div>`).join("")}</div>`, src(st.hive[0].src));
    if (st.gifted) {
      const g = giftedStats();
      h += section(st.id, "gift", "Gifted types", `<div class="pg-gline"><span class="pg-big">${g.count}<span>/40</span></span>${bar(g.count, 40)}<span class="pg-dim">${g.low}/29 up to Legendary · Star Eggs ${fmt(have("star-egg"))}/2 · Star Treats ${fmt(have("star-treat"))}/9</span><button class="btn ghost sm" data-go="progress/gifted">Track gifted types</button></div>`);
    }
    if (st.swaps) h += section(st.id, "swap", "Skip this, get that", `<div class="pg-swaps">${st.swaps.map((w) => `<div class="pg-swap"><span class="pg-skipw">${(w.skipIcons || []).map((s) => icon(s, "xs")).join("")}<s>${esc(w.skip)}</s>${w.skipNote ? `<span class="pg-dim">${esc(w.skipNote)}</span>` : ""}</span><span class="pg-arrow">→</span><span class="pg-getw">${(w.getIcons || []).map((s) => icon(s, "xs")).join("")}<b>${esc(w.get)}</b>${w.getNote ? `<span class="pg-dim">${esc(w.getNote)}</span>` : ""}</span></div>`).join("")}</div>`, `<span class="pg-dim">recommendations, not rules</span>${src("slide", "3:52")}`);
    if (st.unlocks) h += section(st.id, "unl", "Quests and unlocks", `<div class="pg-list">${st.unlocks.map((u) => `<div class="pg-li">${icon(u.icon, "xs")}<span>${esc(u.text)}</span>${src(u.src, u.time)}</div>`).join("")}</div>`);
    const notes = [...(st.warnings || []).map((t) => ({ ...t, warn: true })), ...(st.tips || [])];
    if (notes.length) h += section(st.id, "tips", "Tips and warnings", `<div class="pg-list">${notes.map((t) => `<div class="pg-li ${t.warn ? "warn" : "tip"}"><span class="pg-dot">${t.warn ? "!" : "i"}</span><span>${esc(t.text)}</span>${src(t.src, t.time)}</div>`).join("")}</div>`);
    if (st.unclear) h += section(st.id, "unc", "Not covered here", `<div class="pg-list">${st.unclear.map((t) => `<div class="pg-li"><span class="pg-dot">?</span><span>${esc(t)}</span></div>`).join("")}</div>`);
    $("pg-detail").innerHTML = h;
    wireDetail(st);
  }

  function renderMine() {
    const p = prof();
    const rows = p.custom.map((it, k) => {
      const mats = Object.entries(it.mats || {}).map(([m, q]) => matChip(m, q)).join("");
      return `<div class="pg-eq ${it.done ? "own" : ""}" data-mine="${esc(it.id)}">
        <label class="pg-ck"><input type="checkbox" data-a="done" ${it.done ? "checked" : ""}></label>${icon("", "md")}
        <div class="pg-eq-name"><b>${esc(it.name)}</b><span><span class="pg-tag you">Your goal</span></span>${it.note ? `<span class="pg-note">${esc(it.note)}</span>` : ""}</div>
        <div class="pg-eq-cost">${honeyChip(it.honey)}</div><div class="pg-eq-mats">${mats || `<span class="pg-dim">No materials</span>`}</div>
        <span class="pg-ord"><button class="ib" data-a="up" title="Move up" ${k ? "" : "disabled"}>↑</button><button class="ib" data-a="down" title="Move down" ${k < p.custom.length - 1 ? "" : "disabled"}>↓</button></span>
        <button class="ib pg-more" data-a="more" title="More">⋯</button></div>`;
    }).join("");
    $("pg-detail").innerHTML = `<header class="pg-head"><div class="pg-head-l"><div class="pg-kick">Not from the guide</div><h2>Your goals</h2><p>Anything you're saving for that the guide doesn't cover. These count on the Materials page too.</p></div><div class="pg-head-r"><button class="btn sm" id="pg-add-goal">+ Add goal</button></div></header>
      ${rows ? `<div class="pg-eqs mine">${rows}</div>` : `<p class="pg-dim pg-pad">No goals yet.</p>`}`;
    $("pg-add-goal").onclick = () => editor(null);
    $("pg-detail").querySelectorAll("[data-mine]").forEach((row) => {
      const it = p.custom.find((x) => x.id === row.dataset.mine);
      row.querySelector('[data-a="done"]').onchange = (e) => { it.done = e.target.checked; save(); rerender(); if (it.done) offerSpend(it); };
      row.querySelector('[data-a="up"]').onclick = () => move(it, -1);
      row.querySelector('[data-a="down"]').onclick = () => move(it, 1);
      row.querySelector('[data-a="more"]').onclick = (e) => { const r = e.currentTarget.getBoundingClientRect(); UI().menu(r.left - 120, r.bottom + 4, [
        { label: "Edit…", act: () => editor(it) },
        { label: it.note ? "Edit note…" : "Add note…", act: () => noteFor(it.name, it.note || "", (v) => (it.note = v)) },
        { sep: true }, { label: "Delete", danger: true, act: async () => { if (await UI().ask({ title: `Delete “${it.name}”?`, ok: "Delete", danger: true })) { p.custom.splice(p.custom.indexOf(it), 1); save(); rerender(); } } },
      ]); };
    });
  }
  function move(it, d) { const l = prof().custom, k = l.indexOf(it), j = k + d; if (j < 0 || j >= l.length) return; [l[k], l[j]] = [l[j], l[k]]; save(); rerender(); }

  async function noteFor(name, cur, set) {
    const v = await UI().ask({ title: `Note for ${name}`, value: cur, ok: "Save note" });
    if (v === null) return;
    set(v.trim().slice(0, 200)); save(); rerender();
  }

  function wireDetail(st) {
    const root = $("pg-detail"), p = prof();
    root.querySelectorAll("[data-sec]").forEach((b) => (b.onclick = () => { const k = b.dataset.sec; p.open[k] = p.open[k] === false; save(); renderDetail(); }));
    root.querySelectorAll("[data-obj]").forEach((cb) => (cb.onchange = () => { if (cb.checked) p.obj[cb.dataset.obj] = true; else delete p.obj[cb.dataset.obj]; save(); rerender(); }));
    root.querySelectorAll("[data-go]").forEach((b) => (b.onclick = () => { const [t, s] = b.dataset.go.split("/"); window.LuneApp.showTab(t, s); }));
    root.querySelectorAll("[data-item]").forEach((row) => {
      const it = (st.buy || []).find((x) => x.id === row.dataset.item);
      if (!it) return;
      const own = row.querySelector('[data-a="own"]');
      if (own) own.onchange = () => { if (own.checked) p.owned[it.id] = true; else delete p.owned[it.id]; save(); rerender(); if (own.checked) offerSpend(it); };
      const more = row.querySelector('[data-a="more"]');
      if (more) more.onclick = (e) => { const r = e.currentTarget.getBoundingClientRect(); UI().menu(r.left - 120, r.bottom + 4, [
        { label: p.skip[it.id] ? "Don't skip" : "Skip (not for me)", act: () => { if (p.skip[it.id]) delete p.skip[it.id]; else p.skip[it.id] = true; save(); rerender(); } },
        { label: p.notes[it.id] ? "Edit note…" : "Add note…", act: () => noteFor(it.name, p.notes[it.id] || "", (v) => { if (v) p.notes[it.id] = v; else delete p.notes[it.id]; }) },
        st.choice ? { label: p.path === it.id ? "Keep both open" : `Go for ${it.name} first`, act: () => { p.path = p.path === it.id ? "both" : it.id; save(); rerender(); } } : null,
      ]); };
    });
  }

  // after marking something owned, offer to take what it cost out of your numbers
  function offerSpend(it) {
    const mats = Object.entries(it.mats || {}).filter(([m, q]) => have(m) > 0 && q > 0);
    const honey = it.honey && prof().honey > 0;
    if (!C() || (!mats.length && !honey)) return;
    const m = UI().modal(`<b class="hv-dt">${esc(it.name)}</b><p>Take what it cost out of your numbers?</p>
      <ul class="pg-spend">${honey ? `<li>${short(Math.min(it.honey, prof().honey))} honey</li>` : ""}${mats.map(([k, q]) => `<li>${fmt(Math.min(q, have(k)))} ${esc(iname(k))}</li>`).join("")}</ul>
      <div class="hv-acts"><button class="btn" id="sp-no">Keep my numbers</button><button class="btn primary" id="sp-ok">Take them out</button></div>`);
    m.querySelector("#sp-no").onclick = () => m.close();
    m.querySelector("#sp-ok").onclick = () => {
      for (const [k, q] of mats) C().setHave(k, Math.max(0, have(k) - q), `Spent on ${it.name}`);
      if (honey) prof().honey = Math.max(0, prof().honey - it.honey);
      save(); m.close(); rerender(); UI().toast("Updated your inventory");
    };
  }

  function editor(it) {
    const isNew = !it;
    const x = it ? JSON.parse(JSON.stringify(it)) : { id: uid("u"), name: "", honey: 0, mats: {}, note: "", done: false };
    const rows = Object.entries(x.mats || {}).map(([item, qty]) => ({ item, qty }));
    const opts = (v) => B().itemCats.map((c) => `<optgroup label="${esc(c.name)}">${B().items.filter((y) => y.cat === c.id).map((y) => `<option value="${y.id}" ${y.id === v ? "selected" : ""}>${esc(y.name)}</option>`).join("")}</optgroup>`).join("");
    const m = UI().modal(`<b class="hv-dt">${isNew ? "New goal" : "Edit " + esc(x.name)}</b>
      <input type="text" id="pe-name" maxlength="60" placeholder="Name, e.g. Gummy Mask" value="${esc(x.name)}">
      <label class="pe-l">Honey <input type="text" id="pe-honey" placeholder="e.g. 15M or 2.5B" value="${x.honey ? short(x.honey) : ""}"></label>
      <div class="label">Materials</div><div id="pe-rows" class="ge-rows"></div><button class="gd-add" id="pe-add">+ Add material</button>
      <label class="pe-l">Note <input type="text" id="pe-note" maxlength="200" value="${esc(x.note || "")}"></label>
      <div class="hv-acts"><button class="btn" id="pe-no">Cancel</button><button class="btn primary" id="pe-ok">${isNew ? "Add" : "Save"}</button></div>`, "ge");
    const draw = () => {
      m.querySelector("#pe-rows").innerHTML = rows.map((r, k) => `<div class="ge-row" data-k="${k}"><select>${opts(r.item)}</select><input type="number" min="1" value="${r.qty}"><button class="ib" title="Remove"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`).join("");
      m.querySelectorAll(".ge-row").forEach((el) => {
        const k = +el.dataset.k;
        el.querySelector("select").onchange = (e) => (rows[k].item = e.target.value);
        el.querySelector("input").onchange = (e) => (rows[k].qty = Math.max(1, parseInt(e.target.value, 10) || 1));
        el.querySelector(".ib").onclick = () => { rows.splice(k, 1); draw(); };
      });
    };
    draw();
    m.querySelector("#pe-add").onclick = () => { rows.push({ item: "glitter", qty: 1 }); draw(); };
    m.querySelector("#pe-no").onclick = () => m.close();
    m.querySelector("#pe-ok").onclick = () => {
      const name = m.querySelector("#pe-name").value.trim();
      if (!name) return UI().toast("Give it a name", true);
      const ht = m.querySelector("#pe-honey").value.trim(), honey = ht ? parseAmount(ht) : 0;
      if (honey === null) return UI().toast("Honey should look like 15M, 2.5B or 1,000,000", true);
      const mats = {}; for (const r of rows) mats[r.item] = (mats[r.item] || 0) + r.qty;
      Object.assign(x, { name: name.slice(0, 60), honey, mats, note: m.querySelector("#pe-note").value.trim().slice(0, 200) });
      if (isNew) prof().custom.push(x); else prof().custom[prof().custom.findIndex((y) => y.id === x.id)] = x;
      save(); m.close(); rerender(); UI().toast(isNew ? "Added" : "Saved");
    };
    setTimeout(() => m.querySelector("#pe-name").focus(), 30);
  }

  // ---------- Materials page ----------
  function renderMaterials() {
    const need = {};
    for (const it of openItems()) for (const [m, q] of Object.entries(needsOf(it))) {
      need[m] ||= { total: 0, by: [] };
      need[m].total += q; need[m].by.push(`${it.name} (${fmt(q)})`);
    }
    const guideN = Object.fromEntries(G().saveList.map((x) => [x.id, x]));
    const order = [...G().saveList.map((x) => x.id), ...Object.keys(need).filter((m) => !guideN[m]).sort((a, b) => iname(a).localeCompare(iname(b)))];
    const honeyTotal = openItems().reduce((a, it) => a + (it.honey || 0), 0);
    $("pg-inv2").textContent = C() && C().inventoryName() ? C().inventoryName() : "—";
    $("pg-honey-sum").innerHTML = `<b>${short(honeyTotal)}</b> honey for everything left · you have <b>${short(prof().honey)}</b>${honeyTotal > prof().honey ? ` · <em>${short(honeyTotal - prof().honey)} to go</em>` : ""}`;
    $("pg-mats").innerHTML = `<table class="pg-table"><thead><tr><th>Material</th><th>Still needed by</th><th class="n" title="The video's 'save these' amount">Video says</th><th class="n">Needed now</th><th class="n">You have</th><th class="n">Still to get</th></tr></thead><tbody>
      ${order.map((m) => {
        const n = need[m] || { total: 0, by: [] }, h = have(m), left = Math.max(0, n.total - h), spare = Math.max(0, h - n.total);
        return `<tr class="${left ? "short" : n.total ? "ok" : "idle"}"><td><span class="pg-mname">${icon(iicon(m), "xs")}${esc(iname(m))}</span></td>
          <td class="by"><div class="pg-bys">${n.by.length ? n.by.map((b) => `<span class="pg-by">${esc(b)}</span>`).join("") : `<span class="pg-dim">Nothing left needs it</span>`}</div></td>
          <td class="n">${guideN[m] ? fmt(guideN[m].n) : "—"}</td><td class="n">${fmt(n.total)}</td>
          <td class="n"><input type="number" min="0" data-m="${m}" value="${h}" aria-label="${esc(iname(m))} you have"></td>
          <td class="n ${left ? "left" : ""}">${left ? fmt(left) : "✓"}${spare && n.total ? `<span class="pg-dim"> +${short(spare)}</span>` : ""}</td></tr>`;
      }).join("")}</tbody></table>`;
    $("pg-mats").querySelectorAll("input[data-m]").forEach((inp) => (inp.onchange = () => { if (C()) C().setHave(inp.dataset.m, Math.max(0, parseInt(inp.value, 10) || 0), "Progress page"); }));
  }

  // ---------- Gifted page ----------
  const FALLBACK_BEES = [["Basic", "common"], ...["Bomber", "Brave", "Bumble", "Cool", "Hasty", "Looker", "Rad", "Rascal", "Stubborn"].map((n) => [n, "rare"]),
    ...["Bubble", "Bucko", "Commander", "Demo", "Exhausted", "Fire", "Frosty", "Honey", "Rage", "Riley", "Shocked"].map((n) => [n, "epic"]),
    ...["Baby", "Carpenter", "Demon", "Diamond", "Lion", "Music", "Ninja", "Shy"].map((n) => [n, "legendary"]),
    ...["Buoyant", "Fuzzy", "Precise", "Spicy", "Tadpole", "Vector"].map((n) => [n, "mythic"]),
    ...["Bear", "Cobalt", "Crimson", "Digital", "Festive", "Gummy", "Photon", "Puppy", "Tabby", "Vicious", "Windy"].map((n) => [n, "event"])].map(([name, rarity]) => ({ name, rarity }));
  const bees = () => { const l = (window.LuneHive && window.LuneHive.bees && window.LuneHive.bees()) || []; return l.length ? l : FALLBACK_BEES; };
  const LOW = ["common", "rare", "epic", "legendary"];
  function giftedStats() {
    const g = prof().gifted, list = bees(), c = (l) => l.filter((b) => g[b.name]).length;
    return { count: c(list), low: c(list.filter((b) => LOW.includes(b.rarity))), list };
  }
  function renderGifted() {
    const st = stages().find((s) => s.gifted), plan = st.plan, g = giftedStats(), p = prof();
    const eggs = have("star-egg"), treats = have("star-treat");
    $("pg-gift-sum").innerHTML = `<div class="pg-gbig"><span class="pg-big">${g.count}<span>/${plan.total}</span></span>${bar(g.count, plan.total)}<span class="pg-dim">gifted types</span></div>
      <div class="pg-gplan"><div><b>${g.low}/${plan.upToLegendary}</b><span>Common to Legendary gifted</span></div><div><b>${fmt(eggs)}/${plan.starEggs}</b><span>Star Eggs (gifted Mythics)</span></div><div><b>${fmt(treats)}/${plan.starTreats}</b><span>Star Treats (event + Mythic bees)</span></div><div><b>${short(p.honey)}/10B</b><span>Honey for the amulet</span></div></div>
      <p class="pg-dim pg-gnote">The video's plan: 29 + 2 + 9 = 40 gifted types for the Supreme Star Amulet, which also costs 10B honey. ${src("slide", "13:52")} Star Eggs and Treats come from your Collect inventory.</p>`;
    const groups = [["Common to Legendary", LOW], ["Mythic", ["mythic"]], ["Event", ["event"]]];
    $("pg-gift-grid").innerHTML = groups.map(([label, rs]) => {
      const list = g.list.filter((b) => rs.includes(b.rarity)), n = list.filter((b) => p.gifted[b.name]).length;
      return `<div class="pg-ggroup"><div class="pg-side-h">${label} <span class="pg-dim">${n}/${list.length}</span></div><div class="pg-gbees">${list.map((b) => `<button class="pg-gb ${p.gifted[b.name] ? "on" : ""}" data-bee="${esc(b.name)}" title="${esc(b.name)} Bee: ${p.gifted[b.name] ? "gifted" : "not gifted yet"}">${icon(`bees/${b.name}.png`, "sm")}<span>${esc(b.name)}</span></button>`).join("")}</div></div>`;
    }).join("");
    const missing = g.list.filter((b) => !p.gifted[b.name]).map((b) => b.name);
    $("pg-gift-missing").innerHTML = missing.length ? `<b>Not gifted yet (${missing.length}):</b> ${missing.map(esc).join(", ")}` : "<b>Every type is gifted.</b>";
    $("pg-gift-grid").querySelectorAll("[data-bee]").forEach((b) => (b.onclick = () => { const n = b.dataset.bee; if (p.gifted[n]) delete p.gifted[n]; else p.gifted[n] = true; save(); rerender(); }));
  }
  async function giftedFromHives() {
    const a = A();
    if (!a || !a.HiveList) return UI().toast("This works in the Lune app", true);
    let found = 0;
    try {
      for (const meta of (await a.HiveList()) || []) {
        const h = await a.HiveOpen(meta.id);
        for (const s of (h && h.slots) || []) if (s && s.bee && s.gifted && !prof().gifted[s.bee]) { prof().gifted[s.bee] = true; found++; }
      }
    } catch (e) { return UI().toast(String(e), true); }
    save(); rerender();
    UI().toast(found ? `Marked ${found} gifted type${found > 1 ? "s" : ""} from your saved hives` : "No new gifted types in your saved hives");
  }

  // ---------- top bar ----------
  function renderTop() {
    const p = prof();
    $("pg-prof").innerHTML = D.profiles.map((x) => `<option value="${x.id}" ${x.id === D.active ? "selected" : ""}>${esc(x.name)}</option>`).join("");
    if (document.activeElement !== $("pg-honey")) $("pg-honey").value = p.honey ? fmt(p.honey) : "";
    $("pg-path").value = p.path;
    const all = stages().map(stageCount), done = all.reduce((a, c) => a + c.done, 0), total = all.reduce((a, c) => a + c.total, 0);
    $("pg-overall").innerHTML = `${bar(done, total)}<span>${all.filter((c) => c.complete).length} of ${all.length} stages done · ${done} of ${total} steps</span>`;
    $("pg-inv").textContent = C() && C().inventoryName() ? C().inventoryName() : "—";
  }
  function profMenu(e) {
    const r = e.currentTarget.getBoundingClientRect(), p = prof();
    UI().menu(r.left, r.bottom + 4, [
      { label: "New profile…", act: async () => { const n = await UI().ask({ title: "New progression profile", value: "Alt account", ok: "Create" }); if (n) { const x = blank(n.slice(0, 40)); D.profiles.push(x); D.active = x.id; save(); rerender(); } } },
      { label: "Duplicate", act: () => { const x = JSON.parse(JSON.stringify(p)); x.id = uid("p"); x.name = (p.name + " copy").slice(0, 40); D.profiles.push(x); D.active = x.id; save(); rerender(); } },
      { label: "Rename…", act: async () => { const n = await UI().ask({ title: "Rename profile", value: p.name, ok: "Rename" }); if (n) { p.name = n.slice(0, 40); save(); rerender(); } } },
      { sep: true },
      { label: "Reset this profile…", danger: true, act: async () => { if (await UI().ask({ title: `Reset “${p.name}”?`, text: "Clears owned items, checklist, skips, notes, your goals and gifted types in this profile. Your inventory isn't touched.", ok: "Reset", danger: true })) { Object.assign(p, blank(p.name), { id: p.id }); save(); rerender(); } } },
      { label: "Delete profile", danger: true, off: D.profiles.length < 2, act: async () => { if (await UI().ask({ title: `Delete “${p.name}”?`, ok: "Delete", danger: true })) { D.profiles = D.profiles.filter((x) => x !== p); D.active = D.profiles[0].id; save(); rerender(); } } },
    ]);
  }

  // stage strip (narrow windows): wheel scrolls sideways, arrows show when there's more
  function stripArrows() {
    const el = $("pg-steps"), wrap = el && el.parentElement;
    if (!wrap || !wrap.classList.contains("pg-strip")) return;
    const more = el.scrollWidth > el.clientWidth + 2;
    const l = more && el.scrollLeft > 2, r = more && el.scrollLeft < el.scrollWidth - el.clientWidth - 2;
    wrap.classList.toggle("can-l", l); wrap.classList.toggle("can-r", r);
    $("pg-strip-l").disabled = !l; $("pg-strip-r").disabled = !r;
  }
  function wireStrip() {
    const el = $("pg-steps");
    el.addEventListener("wheel", (e) => {
      if (el.scrollWidth <= el.clientWidth || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      e.preventDefault(); el.scrollBy({ left: e.deltaY, behavior: "auto" });
    }, { passive: false });
    el.addEventListener("scroll", stripArrows, { passive: true });
    window.addEventListener("resize", stripArrows);
    $("pg-strip-l").onclick = () => el.scrollBy({ left: -el.clientWidth * 0.7, behavior: "smooth" });
    $("pg-strip-r").onclick = () => el.scrollBy({ left: el.clientWidth * 0.7, behavior: "smooth" });
  }

  function rerender() { if (!S.ready) return; renderTop(); renderRail(); renderDetail(); renderMaterials(); renderGifted(); }

  function wire() {
    $("pg-prof").onchange = (e) => { D.active = e.target.value; save(); rerender(); };
    $("pg-prof-more").onclick = profMenu;
    $("pg-honey").onchange = (e) => {
      const v = e.target.value.trim() ? parseAmount(e.target.value) : 0;
      if (v === null) { UI().toast("Honey should look like 1.2B, 350M or 1,000,000", true); e.target.value = prof().honey ? fmt(prof().honey) : ""; return; }
      prof().honey = v; e.target.value = v ? fmt(v) : ""; save(); rerender();
    };
    $("pg-path").onchange = (e) => { prof().path = e.target.value; save(); rerender(); };
    $("pg-rail").addEventListener("click", (e) => { const b = e.target.closest("[data-step]"); if (!b) return; prof().sel = b.dataset.step; save(); renderRail(); renderDetail(); });
    wireStrip();
    $("pg-gift-hives").onclick = giftedFromHives;
    $("pg-gift-clear").onclick = async () => { if (await UI().ask({ title: "Clear all gifted types?", ok: "Clear", danger: true })) { prof().gifted = {}; save(); rerender(); } };
    window.addEventListener("lune-page", (e) => { if (e.detail.tab === "progress") open(); });
    window.addEventListener("lune-inventory", () => { if (S.ready) rerender(); });
  }
  async function open() { if (!S.ready) { await load(); S.ready = true; } rerender(); }
  window.LuneProgress = { open, flush: () => (S.saveT ? saveNow() : Promise.resolve()), _data: D, parseAmount, short };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
})();
