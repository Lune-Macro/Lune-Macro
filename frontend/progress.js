// Lune Progress page: a staged progression guide (data/progression.js) plus your own goals.
// Everything is entered by you or read from Lune's own saved data (Collect inventory, saved hives).
// Nothing is read from the game.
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
    const u = [[1e12, "T"], [1e9, "B"], [1e6, "M"], [1e3, "K"]];
    for (const [v, s] of u) if (n >= v) return +(n / v).toFixed(n / v >= 100 ? 0 : n / v >= 10 ? 1 : 2) + s;
    return fmt(n);
  }
  function parseAmount(t) { // "15M", "1.5b", "12,400,000"
    const m = String(t || "").trim().toLowerCase().replace(/,/g, "").match(/^(\d+(?:\.\d+)?)\s*([kmbt])?$/);
    if (!m) return null;
    return Math.round(parseFloat(m[1]) * ({ k: 1e3, m: 1e6, b: 1e9, t: 1e12 }[m[2]] || 1));
  }

  // ---------- data ----------
  const prof = () => D.profiles.find((p) => p.id === D.active) || D.profiles[0];
  const blankProfile = (name) => ({ id: uid("p"), name, honey: 0, done: {}, skip: {}, notes: {}, path: "both", custom: [], stage1: [], gifted: {}, collapsed: {} });
  function fix() {
    if (!Array.isArray(D.profiles)) D.profiles = [];
    if (!D.profiles.length) D.profiles.push(blankProfile("My progress"));
    for (const p of D.profiles) {
      for (const k of ["done", "skip", "notes", "gifted", "collapsed"]) if (!p[k] || typeof p[k] !== "object") p[k] = {};
      for (const k of ["custom", "stage1"]) if (!Array.isArray(p[k])) p[k] = [];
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

  // every goal the profile can work on: guide items (by stage) + your stage-1 items + your own goals
  function guideItems() {
    const out = [];
    for (const st of G().stages) for (const [k, it] of (st.items || []).entries()) out.push({ ...it, stage: st.id, prio: k + 1, guide: true, choice: !!st.choice });
    for (const it of prof().stage1) out.push({ ...it, stage: "s1", guide: false });
    return out;
  }
  const customItems = () => prof().custom.map((it) => ({ ...it, stage: "custom", guide: false }));
  const allItems = () => [...guideItems(), ...customItems()];
  const isDone = (it) => !!(it.guide ? prof().done[it.id] : it.done);
  const isSkipped = (it) => !!(it.guide && prof().skip[it.id]);
  // the Stage 4 item you didn't pick doesn't reserve materials
  const offPath = (it) => it.choice && prof().path !== "both" && prof().path !== it.id;
  const counts = (it) => !isDone(it) && !isSkipped(it) && !offPath(it);
  const needs = (it) => ({ ...(it.mats || {}), ...(it.prep || {}) });

  // how close you are: every requirement (honey and each material) counts equally
  function closeness(it) {
    const parts = [];
    if (it.honey) parts.push(Math.min(1, prof().honey / it.honey));
    for (const [m, q] of Object.entries(it.mats || {})) parts.push(Math.min(1, have(m) / q));
    return parts.length ? parts.reduce((a, b) => a + b, 0) / parts.length : 1;
  }
  function leftCount(it) {
    let n = it.honey && prof().honey < it.honey ? 1 : 0;
    for (const [m, q] of Object.entries(it.mats || {})) if (have(m) < q) n++;
    return n;
  }

  // ---------- pieces ----------
  const icon = (src, cls = "") => src ? `<img class="pg-ic ${cls}" src="${esc(src)}" alt="" loading="lazy">` : `<span class="pg-ic na ${cls}"></span>`;
  function matChip(m, q) {
    const h = have(m), left = Math.max(0, q - h);
    return `<span class="pg-mat ${left ? "short" : "ok"}" title="${esc(iname(m))}: need ${fmt(q)}, you have ${fmt(h)}${left ? ", " + fmt(left) + " to go" : ""}">${icon(iicon(m), "sm")}<b>${fmt(q)}</b><span>${esc(iname(m))}</span>${left ? `<em>${short(left)} to go</em>` : `<i>✓</i>`}</span>`;
  }
  function honeyChip(n) {
    if (!n) return "";
    const left = Math.max(0, n - prof().honey);
    return `<span class="pg-honey ${left ? "short" : "ok"}" title="${fmt(n)} honey${left ? ", " + fmt(left) + " to go" : ""}"><b>${short(n)}</b> honey${left ? ` <em>${short(left)} to go</em>` : " <i>✓</i>"}</span>`;
  }
  function itemCard(it, opts = {}) {
    const done = isDone(it), skip = isSkipped(it), note = it.guide ? prof().notes[it.id] : it.note;
    const tag = it.guide ? "" : `<span class="pg-tag you">${it.stage === "custom" ? "Your goal" : "Added by you"}</span>`;
    const prio = it.guide && it.prio && !opts.noPrio ? `<span class="pg-prio" title="The guide's order in this stage">#${it.prio}</span>` : "";
    const mats = Object.entries(it.mats || {}).map(([m, q]) => matChip(m, q)).join("");
    const prep = it.prep ? `<div class="pg-prep"><span class="pg-sub">${esc(it.prepNote || "Also needed")}</span>${Object.entries(it.prep).map(([m, q]) => matChip(m, q)).join("")}</div>` : "";
    return `<article class="pg-item ${done ? "done" : ""} ${skip ? "skipped" : ""} ${opts.cls || ""}" data-item="${esc(it.id)}" data-stage="${esc(it.stage)}">
      <div class="pg-item-top">${icon(it.icon || (it.kind === "bee" ? "" : ""), "lg")}
        <div class="pg-item-name"><div>${prio}<b>${esc(it.name)}</b>${tag}${opts.badge || ""}</div>
          <div class="pg-costs">${honeyChip(it.honey)}${it.honey || mats ? "" : `<span class="pg-sub">No costs listed</span>`}</div></div>
      </div>
      ${mats ? `<div class="pg-mats">${mats}</div>` : ""}${prep}
      ${note ? `<p class="pg-note">${esc(note)}</p>` : ""}
      <div class="pg-acts">
        <label class="pg-check"><input type="checkbox" data-a="done" ${done ? "checked" : ""}><span>${done ? "Done" : "Mark done"}</span></label>
        ${it.guide ? `<button class="btn ghost sm" data-a="skip">${skip ? "Don't skip" : "Skip"}</button>` : `<button class="btn ghost sm" data-a="edit">Edit</button>`}
        <button class="btn ghost sm" data-a="note">${note ? "Edit note" : "Note"}</button>
        ${it.guide ? "" : `<button class="btn ghost sm danger" data-a="del">Delete</button>`}
        ${opts.reorder ? `<span class="grow"></span><button class="ib" data-a="up" title="Move up">↑</button><button class="ib" data-a="down" title="Move down">↓</button>` : ""}
      </div>
    </article>`;
  }

  function stageStats(st) {
    const its = st.id === "s1" ? prof().stage1.map((x) => ({ ...x, guide: false })) : (st.items || []).map((x) => ({ ...x, guide: true, choice: !!st.choice }));
    const rel = its.filter((it) => !offPath(it) && !isSkipped(it));
    return { total: rel.length, done: rel.filter(isDone).length };
  }

  // ---------- Guide page ----------
  function renderGuide() {
    const p = prof();
    $("pg-prof").innerHTML = D.profiles.map((x) => `<option value="${x.id}" ${x.id === D.active ? "selected" : ""}>${esc(x.name)}</option>`).join("");
    if (document.activeElement !== $("pg-honey")) $("pg-honey").value = p.honey ? fmt(p.honey) : "";
    $("pg-path").value = p.path;
    $("pg-inv").textContent = C() && C().inventoryName() ? C().inventoryName() : "—";
    const stages = G().stages.map((st) => {
      const { total, done } = stageStats(st), col = !!p.collapsed[st.id];
      const complete = total > 0 && done === total;
      let body = st.intro ? `<p class="pg-intro">${esc(st.intro)}</p>` : "";
      if (st.id === "s1") {
        body += p.stage1.length ? `<div class="pg-grid">${p.stage1.map((it) => itemCard({ ...it, stage: "s1", guide: false })).join("")}</div>` : "";
        body += `<button class="btn" data-add="s1">+ Add an item to this stage</button>`;
      } else if (st.choice) {
        const its = st.items.map((x, k) => ({ ...x, stage: st.id, prio: k + 1, guide: true, choice: true }));
        const live = its.filter((x) => !isDone(x) && !isSkipped(x));
        const best = live.length === 2 ? live.slice().sort((a, b) => closeness(b) - closeness(a))[0] : null;
        body += `<div class="pg-choice">${its.map((x) => {
          const pct = Math.round(closeness(x) * 100);
          const badge = (best && best.id === x.id ? `<span class="pg-tag close">You're closer</span>` : "") + (p.path === x.id ? `<span class="pg-tag path">Your pick</span>` : "");
          return `<div class="pg-opt ${best && best.id === x.id ? "best" : ""}">${itemCard(x, { noPrio: true, badge })}<div class="pg-meter" title="${pct}% of the requirements covered"><i style="width:${pct}%"></i></div><div class="pg-sub">${pct}% covered · ${leftCount(x)} requirement${leftCount(x) === 1 ? "" : "s"} left</div></div>`;
        }).join("")}</div>`;
      } else {
        body += `<div class="pg-grid">${(st.items || []).map((x, k) => itemCard({ ...x, stage: st.id, prio: k + 1, guide: true })).join("")}</div>`;
      }
      if (st.swaps) body += `<div class="pg-block"><div class="pg-block-h">Recommendations <span class="pg-sub">from the guide. Suggestions, not rules.</span></div><div class="pg-swaps">${st.swaps.map((w) => `<div class="pg-swap"><div class="pg-skip">${(w.skipIcons || []).map((s) => icon(s, "sm")).join("")}<span>${esc(w.skip)}</span></div><span class="pg-arrow">→</span><div class="pg-get">${(w.getIcons || []).map((s) => icon(s, "sm")).join("")}<span>${esc(w.get)}</span></div></div>`).join("")}</div></div>`;
      if (st.bees) body += `<div class="pg-block"><div class="pg-block-h">Bees to get <span class="pg-sub">and what they bring</span></div><div class="pg-bees">${st.bees.map((b) => `<div class="pg-bee">${icon(`bees/${b.name}.png`, "md")}<div><b>${esc(b.name)} Bee</b><span>${esc(b.role)}</span></div></div>`).join("")}</div></div>`;
      if (st.gifted) {
        const g = giftedStats();
        body += `<div class="pg-block"><div class="pg-block-h">Gifted types <span class="pg-sub">${g.count} of ${st.plan.total}</span></div><div class="pg-meter big"><i style="width:${Math.min(100, (g.count / st.plan.total) * 100)}%"></i></div><button class="btn ghost sm" data-go="progress/gifted">Track gifted types</button></div>`;
      }
      return `<section class="pg-stage ${col ? "collapsed" : ""} ${complete ? "complete" : ""}" data-stage="${st.id}">
        <button class="pg-stage-h" data-toggle="${st.id}" aria-expanded="${!col}">
          <span class="pg-num">${complete ? "✓" : st.num}</span>
          <span class="pg-title"><b>Stage ${st.num}: ${esc(st.title)}</b><span class="pg-sub">${total ? `${done} of ${total} done` : st.unverified ? "Add your own items" : ""}</span></span>
          ${st.unverified ? `<span class="pg-tag warn">Not in the guide yet</span>` : `<span class="pg-tag guide">Guide</span>`}
          <span class="pg-chev">▾</span>
        </button>
        <div class="pg-stage-b">${body}</div>
      </section>`;
    }).join("");
    $("pg-stages").innerHTML = stages;
    // your goals
    const cust = p.custom;
    $("pg-custom").innerHTML = cust.length ? `<div class="pg-grid">${cust.map((it) => itemCard({ ...it, stage: "custom", guide: false }, { reorder: true })).join("")}</div>`
      : `<p class="pg-sub">Nothing yet. Add anything you're saving for that isn't in the guide.</p>`;
    wireCards($("pg-view"));
    const all = allItems().filter((x) => !offPath(x) && !isSkipped(x));
    $("pg-overall").textContent = `${all.filter(isDone).length} of ${all.length} done`;
  }

  function findItem(stage, id) {
    if (stage === "custom") return prof().custom.find((x) => x.id === id);
    if (stage === "s1") return prof().stage1.find((x) => x.id === id);
    return guideItems().find((x) => x.id === id && x.guide);
  }

  function wireCards(root) {
    root.querySelectorAll("[data-toggle]").forEach((b) => (b.onclick = () => { const id = b.dataset.toggle; prof().collapsed[id] = !prof().collapsed[id]; save(); renderGuide(); }));
    root.querySelectorAll("[data-add]").forEach((b) => (b.onclick = () => editor(null, b.dataset.add)));
    root.querySelectorAll("[data-go]").forEach((b) => (b.onclick = () => { const [t, s] = b.dataset.go.split("/"); window.LuneApp.showTab(t, s); }));
    root.querySelectorAll(".pg-item").forEach((card) => {
      const stage = card.dataset.stage, id = card.dataset.item, it = findItem(stage, id);
      if (!it) return;
      const guide = stage !== "custom" && stage !== "s1";
      card.querySelectorAll("[data-a]").forEach((el) => {
        const a = el.dataset.a;
        const run = async () => {
          const p = prof();
          if (a === "done") {
            const now = el.checked;
            if (guide) { if (now) p.done[id] = true; else delete p.done[id]; } else it.done = now;
            save(); rerender();
            if (now) offerSpend({ ...it, guide });
          } else if (a === "skip") { if (p.skip[id]) delete p.skip[id]; else p.skip[id] = true; save(); rerender(); }
          else if (a === "note") {
            const cur = guide ? p.notes[id] || "" : it.note || "";
            const v = await UI().ask({ title: `Note for ${it.name}`, value: cur, ok: "Save note" });
            if (v === null) return;
            if (guide) { if (v.trim()) p.notes[id] = v.trim().slice(0, 200); else delete p.notes[id]; } else it.note = v.trim().slice(0, 200);
            save(); rerender();
          } else if (a === "edit") editor(it, stage);
          else if (a === "del") {
            if (!(await UI().ask({ title: `Delete “${it.name}”?`, ok: "Delete", danger: true }))) return;
            const list = stage === "custom" ? p.custom : p.stage1;
            list.splice(list.indexOf(it), 1); save(); rerender();
          } else if (a === "up" || a === "down") {
            const list = p.custom, k = list.indexOf(it), j = a === "up" ? k - 1 : k + 1;
            if (j < 0 || j >= list.length) return;
            [list[k], list[j]] = [list[j], list[k]]; save(); rerender();
          }
        };
        if (el.tagName === "INPUT") el.onchange = run; else el.onclick = run;
      });
    });
  }

  // after marking something done, offer to take its materials out of the Collect inventory
  function offerSpend(it) {
    const mats = Object.entries(it.mats || {}).filter(([m, q]) => have(m) > 0 && q > 0);
    const honey = it.honey && prof().honey > 0;
    if (!mats.length && !honey) return;
    const m = UI().modal(`<b class="hv-dt">${esc(it.name)} done</b><p>Take what it cost out of your numbers?</p>
      <ul class="pg-spend">${honey ? `<li>${short(it.honey)} honey</li>` : ""}${mats.map(([k, q]) => `<li>${fmt(Math.min(q, have(k)))} ${esc(iname(k))}</li>`).join("")}</ul>
      <div class="hv-acts"><button class="btn" id="sp-no">Keep my numbers</button><button class="btn primary" id="sp-ok">Take them out</button></div>`);
    m.querySelector("#sp-no").onclick = () => m.close();
    m.querySelector("#sp-ok").onclick = () => {
      for (const [k, q] of mats) C().setHave(k, Math.max(0, have(k) - q), `Spent on ${it.name}`);
      if (honey) prof().honey = Math.max(0, prof().honey - it.honey);
      save(); m.close(); rerender(); UI().toast("Updated your inventory");
    };
  }

  function editor(it, stage) {
    const isNew = !it;
    const x = it ? JSON.parse(JSON.stringify(it)) : { id: uid("u"), name: "", honey: 0, mats: {}, note: "", done: false };
    const rows = Object.entries(x.mats || {}).map(([item, qty]) => ({ item, qty }));
    const opts = (v) => B().itemCats.map((c) => `<optgroup label="${esc(c.name)}">${B().items.filter((y) => y.cat === c.id).map((y) => `<option value="${y.id}" ${y.id === v ? "selected" : ""}>${esc(y.name)}</option>`).join("")}</optgroup>`).join("");
    const m = UI().modal(`<b class="hv-dt">${isNew ? (stage === "s1" ? "Add to Stage 1" : "New goal") : "Edit " + esc(x.name)}</b>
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
      const list = stage === "s1" ? prof().stage1 : prof().custom;
      if (isNew) list.push(x); else list[list.findIndex((y) => y.id === x.id)] = x;
      save(); m.close(); rerender(); UI().toast(isNew ? "Added" : "Saved");
    };
    setTimeout(() => m.querySelector("#pe-name").focus(), 30);
  }

  // ---------- Materials page ----------
  function materialRows() {
    const need = {}; // material -> { total, by: [names] }
    for (const it of allItems()) {
      if (!counts(it)) continue;
      for (const [m, q] of Object.entries(needs(it))) {
        need[m] ||= { total: 0, by: [] };
        need[m].total += q;
        need[m].by.push(`${it.name} (${fmt(q)})`);
      }
    }
    const order = [...G().saving, ...Object.keys(need).filter((m) => !G().saving.includes(m)).sort((a, b) => iname(a).localeCompare(iname(b)))];
    return order.map((m) => ({ m, total: need[m] ? need[m].total : 0, by: need[m] ? need[m].by : [] }));
  }
  function renderMaterials() {
    const rows = materialRows();
    $("pg-inv2").textContent = C() && C().inventoryName() ? C().inventoryName() : "—";
    const honeyTotal = allItems().filter(counts).reduce((a, it) => a + (it.honey || 0), 0);
    $("pg-honey-sum").innerHTML = `<b>${short(honeyTotal)}</b> honey for everything left · you have <b>${short(prof().honey)}</b>${honeyTotal > prof().honey ? ` · <em>${short(honeyTotal - prof().honey)} to go</em>` : ""}`;
    $("pg-mats").innerHTML = `<table class="pg-table"><thead><tr><th>Material</th><th>Needed by</th><th class="n">Total needed</th><th class="n">You have</th><th class="n">Saved for these</th><th class="n">Still to get</th></tr></thead><tbody>
      ${rows.map(({ m, total, by }) => {
        const h = have(m), res = Math.min(h, total), left = Math.max(0, total - h), spare = Math.max(0, h - total);
        return `<tr class="${left ? "short" : total ? "ok" : "idle"}"><td><span class="pg-mname">${icon(iicon(m), "sm")}${esc(iname(m))}</span></td>
          <td class="by">${by.length ? by.map((b) => `<span class="pg-by">${esc(b)}</span>`).join("") : `<span class="pg-sub">Nothing left needs it</span>`}</td>
          <td class="n">${fmt(total)}</td>
          <td class="n"><input type="number" min="0" data-m="${m}" value="${h}" aria-label="${esc(iname(m))} you have"></td>
          <td class="n">${fmt(res)}${spare ? `<span class="pg-sub"> +${fmt(spare)} spare</span>` : ""}</td>
          <td class="n ${left ? "left" : ""}">${left ? fmt(left) : "✓"}</td></tr>`;
      }).join("")}</tbody></table>`;
    $("pg-mats").querySelectorAll("input[data-m]").forEach((inp) => (inp.onchange = () => {
      if (!C()) return;
      C().setHave(inp.dataset.m, Math.max(0, parseInt(inp.value, 10) || 0), "Progress page");
      renderMaterials();
    }));
  }

  // ---------- Gifted page ----------
  function bees() { // from the Hive Builder's catalog
    const list = (window.LuneHive && window.LuneHive.bees && window.LuneHive.bees()) || [];
    return list.length ? list : FALLBACK_BEES;
  }
  // used until the Hive Builder has loaded its catalog (same list as Lune's bee catalog)
  const FALLBACK_BEES = [["Basic", "common"], ...["Bomber", "Brave", "Bumble", "Cool", "Hasty", "Looker", "Rad", "Rascal", "Stubborn"].map((n) => [n, "rare"]),
    ...["Bubble", "Bucko", "Commander", "Demo", "Exhausted", "Fire", "Frosty", "Honey", "Rage", "Riley", "Shocked"].map((n) => [n, "epic"]),
    ...["Baby", "Carpenter", "Demon", "Diamond", "Lion", "Music", "Ninja", "Shy"].map((n) => [n, "legendary"]),
    ...["Buoyant", "Fuzzy", "Precise", "Spicy", "Tadpole", "Vector"].map((n) => [n, "mythic"]),
    ...["Bear", "Cobalt", "Crimson", "Digital", "Festive", "Gummy", "Photon", "Puppy", "Tabby", "Vicious", "Windy"].map((n) => [n, "event"])].map(([name, rarity]) => ({ name, rarity }));
  const LOW = ["common", "rare", "epic", "legendary"];
  function giftedStats() {
    const g = prof().gifted, list = bees();
    const low = list.filter((b) => LOW.includes(b.rarity)), myth = list.filter((b) => b.rarity === "mythic"), ev = list.filter((b) => b.rarity === "event");
    const c = (l) => l.filter((b) => g[b.name]).length;
    return { count: c(list), low: c(low), lowN: low.length, myth: c(myth), mythN: myth.length, ev: c(ev), evN: ev.length, list };
  }
  function renderGifted() {
    const st = G().stages.find((s) => s.gifted), plan = st.plan, g = giftedStats(), p = prof();
    const eggs = have("star-egg"), treats = have("star-treat");
    $("pg-gift-sum").innerHTML = `
      <div class="pg-gbig"><b>${g.count}</b><span>of ${plan.total} gifted types</span><div class="pg-meter big"><i style="width:${Math.min(100, g.count / plan.total * 100)}%"></i></div></div>
      <div class="pg-gplan">
        <div><b>${g.low} / ${plan.upToLegendary}</b><span>Common to Legendary types gifted</span></div>
        <div><b>${Math.min(eggs, plan.starEggs)} / ${plan.starEggs}</b><span>Star Eggs (for gifted Mythics) · you have ${fmt(eggs)}</span></div>
        <div><b>${Math.min(treats, plan.starTreats)} / ${plan.starTreats}</b><span>Star Treats (for event and Mythic bees) · you have ${fmt(treats)}</span></div>
        <div><b>${short(10e9)}</b><span>Honey for the Supreme Star Amulet · you have ${short(p.honey)}</span></div>
      </div>
      <p class="pg-intro">${esc(st.intro)} Star Egg and Star Treat counts come from your Collect inventory.</p>`;
    const groups = [["Common to Legendary", LOW], ["Mythic", ["mythic"]], ["Event", ["event"]]];
    $("pg-gift-grid").innerHTML = groups.map(([label, rs]) => {
      const list = g.list.filter((b) => rs.includes(b.rarity)), have_ = list.filter((b) => p.gifted[b.name]).length;
      return `<div class="pg-ggroup"><div class="pg-block-h">${label} <span class="pg-sub">${have_} of ${list.length} gifted</span></div><div class="pg-gbees">${list.map((b) => `<button class="pg-gb ${p.gifted[b.name] ? "on" : ""}" data-bee="${esc(b.name)}" title="${esc(b.name)} Bee: ${p.gifted[b.name] ? "gifted" : "not gifted yet"} (click to change)">${icon(`bees/${b.name}.png`, "md")}<span>${esc(b.name)}</span></button>`).join("")}</div></div>`;
    }).join("");
    const missing = g.list.filter((b) => !p.gifted[b.name]).map((b) => b.name);
    $("pg-gift-missing").innerHTML = missing.length ? `<b>Not gifted yet (${missing.length}):</b> ${missing.map(esc).join(", ")}` : "<b>Every type is gifted.</b>";
    $("pg-gift-grid").querySelectorAll("[data-bee]").forEach((b) => (b.onclick = () => { const n = b.dataset.bee; if (p.gifted[n]) delete p.gifted[n]; else p.gifted[n] = true; save(); renderGifted(); }));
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
    save(); renderGifted();
    UI().toast(found ? `Marked ${found} gifted type${found > 1 ? "s" : ""} from your saved hives` : "No new gifted types in your saved hives");
  }

  // ---------- profiles ----------
  function profMenu(e) {
    const r = e.currentTarget.getBoundingClientRect(), p = prof();
    UI().menu(r.left, r.bottom + 4, [
      { label: "New profile…", act: async () => { const n = await UI().ask({ title: "New progression profile", value: "Alt account", ok: "Create" }); if (n) { const x = blankProfile(n.slice(0, 40)); D.profiles.push(x); D.active = x.id; save(); rerender(); } } },
      { label: "Duplicate", act: () => { const x = JSON.parse(JSON.stringify(p)); x.id = uid("p"); x.name = (p.name + " copy").slice(0, 40); D.profiles.push(x); D.active = x.id; save(); rerender(); } },
      { label: "Rename…", act: async () => { const n = await UI().ask({ title: "Rename profile", value: p.name, ok: "Rename" }); if (n) { p.name = n.slice(0, 40); save(); rerender(); } } },
      { sep: true },
      { label: "Reset this profile…", danger: true, act: async () => { if (await UI().ask({ title: `Reset “${p.name}”?`, text: "Clears done, skipped, notes, your goals and gifted types in this profile. Your inventory isn't touched.", ok: "Reset", danger: true })) { Object.assign(p, blankProfile(p.name), { id: p.id }); save(); rerender(); } } },
      { label: "Delete profile", danger: true, off: D.profiles.length < 2, act: async () => { if (await UI().ask({ title: `Delete “${p.name}”?`, ok: "Delete", danger: true })) { D.profiles = D.profiles.filter((x) => x !== p); D.active = D.profiles[0].id; save(); rerender(); } } },
    ]);
  }

  function rerender() { if (!S.ready) return; renderGuide(); renderMaterials(); renderGifted(); }

  function wire() {
    $("pg-prof").onchange = (e) => { D.active = e.target.value; save(); rerender(); };
    $("pg-prof-more").onclick = profMenu;
    $("pg-honey").onchange = (e) => {
      const v = e.target.value.trim() ? parseAmount(e.target.value) : 0;
      if (v === null) { UI().toast("Honey should look like 1.2B, 350M or 1,000,000", true); e.target.value = prof().honey ? fmt(prof().honey) : ""; return; }
      prof().honey = v; e.target.value = v ? fmt(v) : ""; save(); rerender();
    };
    $("pg-path").onchange = (e) => { prof().path = e.target.value; save(); rerender(); };
    $("pg-expand").onclick = () => { prof().collapsed = {}; save(); renderGuide(); };
    $("pg-collapse").onclick = () => { for (const st of G().stages) prof().collapsed[st.id] = true; save(); renderGuide(); };
    $("pg-add-goal").onclick = () => editor(null, "custom");
    $("pg-gift-hives").onclick = giftedFromHives;
    $("pg-gift-clear").onclick = async () => { if (await UI().ask({ title: "Clear all gifted types?", ok: "Clear", danger: true })) { prof().gifted = {}; save(); rerender(); } };
    window.addEventListener("lune-page", (e) => { if (e.detail.tab === "progress") open(); });
    window.addEventListener("lune-inventory", () => { if (S.ready) rerender(); });
  }
  async function open() { if (!S.ready) { await load(); S.ready = true; } rerender(); }
  window.LuneProgress = { open, flush: () => (S.saveT ? saveNow() : Promise.resolve()), _data: D, parseAmount, short };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
})();
