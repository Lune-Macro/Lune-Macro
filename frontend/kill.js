// Lune Kill planner: mobs, bosses, Robo Bear, kill stats. Everything here is entered by the user,
// except the "Include" switch of the six mobs that have a macro setting (cfg.kill.*); mob hunting itself isn't in the macro yet.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const UI = () => window.LuneUI, L = () => window.LuneApp, A = () => (window.go && window.go.main && window.go.main.App) || null;
  const B = () => window.BSS;
  const PRI = { low: "Low", normal: "Normal", high: "High", top: "Top" };
  const D = { mobs: {}, history: [], robo: { rounds: [], notes: "" } };
  const S = { ready: false, sel: null, q: "", cat: "all", show: "all", saveT: null, sessionStart: Date.now() };
  const mob = (id) => B().mobs.find((m) => m.id === id);
  const st = (id) => (D.mobs[id] ||= { priority: "normal", target: 0, kills: 0, include: false, notes: "" });

  // ---------- storage ----------
  async function load() {
    if (!A()) { try { Object.assign(D, JSON.parse(localStorage.getItem("lune.kill") || "{}")); } catch {} return; }
    try { Object.assign(D, JSON.parse(await A().DataLoad("kill"))); }
    catch (e) { UI().toast(String(e), true); L().log("error", new Date().toTimeString().slice(0, 8), String(e)); }
    D.mobs ||= {}; D.history ||= []; D.robo ||= { rounds: [], notes: "" }; D.robo.rounds ||= [];
  }
  function save() { clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 350); }
  async function saveNow() {
    clearTimeout(S.saveT); S.saveT = null;
    const json = JSON.stringify(D);
    if (!A()) { try { localStorage.setItem("lune.kill", json); } catch {} return; }
    try { await A().DataSave("kill", json); } catch (e) { UI().toast("Couldn't save kill data: " + e, true); }
  }

  // "Include" for macro mobs is the macro's own setting (cfg.kill.*); for the rest it's a planning flag
  const included = (m) => (m.macro ? !!(L().cfg.kill && L().cfg.kill[m.macro]) : !!st(m.id).include);
  function setIncluded(m, on) {
    if (m.macro) { L().cfg.kill[m.macro] = on; L().save(); L().refreshBound(); }
    else { st(m.id).include = on; save(); }
  }

  // ---------- respawn ----------
  function respawnMin(m) { const c = st(m.id).cooldown; return c > 0 ? c : m.respawn; }
  function fmtMin(min) { if (min < 60) return Math.round(min) + " min"; if (min < 1440) return (min / 60).toFixed(min % 60 ? 1 : 0).replace(/\.0$/, "") + " h"; const d = Math.floor(min / 1440), h = Math.round((min % 1440) / 60); return d + " d" + (h ? " " + h + " h" : ""); }
  function respawnState(m) {
    const s = st(m.id), r = respawnMin(m);
    if (!r) return { text: m.respawnText || "Not on a timer", cls: "" };
    if (!s.lastKilled) return { text: "Respawn " + fmtMin(r), cls: "" };
    const left = r - (Date.now() - new Date(s.lastKilled)) / 60000;
    return left <= 0 ? { text: "Ready", cls: "ok" } : { text: "Back in " + fmtMin(Math.max(1, left)), cls: "wait" };
  }

  // ---------- kills ----------
  function addKills(id, n) {
    const s = st(id);
    const before = s.kills || 0;
    s.kills = Math.max(0, before + n);
    const d = s.kills - before;
    if (d) {
      D.history.push({ t: new Date().toISOString(), mob: id, n: d, src: "manual" });
      if (D.history.length > 500) D.history.splice(0, D.history.length - 500);
      if (d > 0) s.lastKilled = new Date().toISOString();
      if (s.target > 0 && before < s.target && s.kills >= s.target) { UI().toast(`Target reached: ${s.kills} ${mob(id).name} kills`); L().log("done", new Date().toTimeString().slice(0, 8), `Kill target reached: ${mob(id).name} (${s.kills}/${s.target}, entered by you)`); }
    }
    save();
    renderAll();
  }

  // ---------- render: mobs ----------
  // mobs have no real in-game icons (the wiki only has player screenshots), so no tile unless one is bundled
  const tile = (name, cls = "", id = (B().mobs.find((m) => m.name === name) || {}).id) => (window.BSS_ICONS && BSS_ICONS.mobs.includes(id)) ? `<img class="ptile img ${cls}" src="icons/mobs/${id}.png" alt="" draggable="false">` : "";
  function visible() {
    const q = S.q.trim().toLowerCase();
    return B().mobs.filter((m) => (S.cat === "all" || m.cat === S.cat) && (!q || m.name.toLowerCase().includes(q) || m.where.toLowerCase().includes(q))
      && (S.show === "all" || (S.show === "on") === included(m)));
  }
  function renderList() {
    const vis = visible();
    let html = "";
    for (const c of B().mobCats) {
      const ms = vis.filter((m) => m.cat === c.id);
      if (!ms.length) continue;
      html += `<div class="pl-h">${esc(c.name)}<em>${ms.filter(included).length}/${ms.length} on</em></div>`;
      html += ms.map((m) => {
        const s = st(m.id), r = respawnState(m), on = included(m);
        return `<div class="pl-row ${S.sel === m.id ? "on" : ""} ${on ? "" : "off"}" data-id="${m.id}">${tile(m.name)}
          <div class="pl-main"><b>${esc(m.name)}${m.mini ? ' <em class="tag">mini-boss</em>' : ""}${m.macro ? ' <em class="tag macro" title="Has a macro setting. Mob hunting isn\'t in the macro yet.">macro</em>' : ""}</b><span>${esc(m.where)}</span></div>
          <span class="pl-meta"><span class="pri p-${s.priority}">${PRI[s.priority]}</span><span class="rs ${r.cls}">${esc(r.text)}</span>${s.target ? `<span class="tg-p">${s.kills || 0}/${s.target}</span>` : ""}</span>
          <label class="tg" title="${on ? "Included" : "Not included"} in farming"><input type="checkbox" data-inc="${m.id}" ${on ? "checked" : ""}><span></span></label></div>`;
      }).join("");
    }
    $("k-list").innerHTML = html || `<div class="hv-none">No mobs match.</div>`;
    $("k-list").querySelectorAll(".pl-row").forEach((r) => (r.onclick = (e) => { if (e.target.closest(".tg")) return; S.sel = r.dataset.id; renderList(); renderSide(); }));
    $("k-list").querySelectorAll("[data-inc]").forEach((c) => (c.onchange = () => { setIncluded(mob(c.dataset.inc), c.checked); renderList(); renderSide(); }));
    $("k-count").textContent = `${B().mobs.filter(included).length} of ${B().mobs.length} included`;
  }
  function renderSide() {
    const box = $("k-side"), m = S.sel && mob(S.sel);
    if (!m) {
      const t = B().mobs.map((x) => st(x.id));
      box.innerHTML = `<div class="hv-sum"><div class="hv-k"><span>Included</span><b>${B().mobs.filter(included).length}</b></div><div class="hv-k"><span>Kills (entered)</span><b>${t.reduce((a, x) => a + (x.kills || 0), 0)}</b></div></div>
        <div class="hv-tip">Click a mob to set its priority, kill target, respawn timer and notes. The switch on each row includes it in farming.<br><br>
        <b>macro</b> mobs have a macro setting: their switch is the one the macro will use. Mob hunting isn't in the macro yet, so for now every switch here is for planning.</div>`;
      return;
    }
    const s = st(m.id), r = respawnState(m), on = included(m);
    box.innerHTML = `<div class="hv-ih">${tile(m.name, "big")}<div class="grow"><b>${esc(m.name)}</b><span class="tags"><em>${esc(B().mobCats.find((c) => c.id === m.cat).name)}${m.mini ? " · mini-boss" : ""}</em></span></div>
        <button class="winbtn" id="k-x" title="Close (Esc)"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>
      <div class="pd-where">${esc(m.where)}</div>
      <div class="hv-f"><span>Include in farming</span><label class="tg"><input type="checkbox" id="k-inc" ${on ? "checked" : ""}><span></span></label></div>
      <div class="pd-note">${m.macro ? "This is the macro's own setting. Mob hunting isn't in the macro yet, so it takes effect once that ships." : "Planning only: the macro has no setting for this mob."}</div>
      <div class="hv-f"><span>Priority</span><select id="k-pri">${Object.entries(PRI).map(([k, v]) => `<option value="${k}" ${s.priority === k ? "selected" : ""}>${v}</option>`).join("")}</select></div>
      <div class="label">Kills <em class="src">entered by you</em></div>
      <div class="pd-kills"><button class="btn" id="k-m1">−1</button><b id="k-n">${s.kills || 0}</b><button class="btn" id="k-p1">+1</button><button class="btn" id="k-p5">+5</button></div>
      <div class="hv-f"><span>Kill target</span><input type="number" id="k-target" min="0" max="100000" value="${s.target || 0}" title="0 = no target"></div>
      ${s.target ? `<div class="pbar"><i style="width:${Math.min(100, (100 * (s.kills || 0)) / s.target)}%"></i></div><div class="pd-note">${(s.kills || 0) >= s.target ? "Target reached." : `${s.target - (s.kills || 0)} more to go.`}</div>` : ""}
      ${m.levels ? `<div class="hv-f"><span>Best level beaten</span><input type="number" id="k-best" min="0" max="100" value="${s.best || 0}"></div>` : ""}
      <div class="label">Respawn</div>
      <div class="hv-f"><span>${esc(r.text)}</span><button class="btn" id="k-now" ${respawnMin(m) ? "" : "disabled"}>Killed just now</button></div>
      <div class="hv-f"><span>Respawn time</span><span class="pd-rt">${m.respawn ? "Wiki: " + fmtMin(m.respawn) : esc(m.respawnText || "—")}</span></div>
      <div class="hv-f"><span>My cooldown (min)</span><input type="number" id="k-cd" min="0" max="100000" value="${s.cooldown || 0}" title="0 = use the wiki time"></div>
      <div class="label">Notes</div><textarea id="k-notes" rows="3" maxlength="500" placeholder="Anything to remember">${esc(s.notes || "")}</textarea>
      <div class="hv-acts"><button class="btn danger" id="k-reset">Reset this mob</button></div>`;
    $("k-x").onclick = () => { S.sel = null; renderAll(); };
    $("k-inc").onchange = (e) => { setIncluded(m, e.target.checked); renderList(); renderSide(); };
    $("k-pri").onchange = (e) => { s.priority = e.target.value; save(); renderList(); };
    $("k-m1").onclick = () => addKills(m.id, -1);
    $("k-p1").onclick = () => addKills(m.id, 1);
    $("k-p5").onclick = () => addKills(m.id, 5);
    $("k-target").onchange = (e) => { s.target = Math.max(0, parseInt(e.target.value, 10) || 0); save(); renderAll(); };
    if ($("k-best")) $("k-best").onchange = (e) => { s.best = Math.max(0, parseInt(e.target.value, 10) || 0); save(); };
    $("k-now").onclick = () => { s.lastKilled = new Date().toISOString(); save(); renderAll(); UI().toast(`${m.name}: respawn timer started`); };
    $("k-cd").onchange = (e) => { s.cooldown = Math.max(0, parseInt(e.target.value, 10) || 0); save(); renderAll(); };
    $("k-notes").oninput = (e) => { s.notes = e.target.value; save(); };
    $("k-reset").onclick = async () => {
      if (!(await UI().ask({ title: `Reset ${m.name}?`, text: "Clears its kills, target, timer, priority and notes. History lines stay.", ok: "Reset", danger: true }))) return;
      const inc = s.include; D.mobs[m.id] = { priority: "normal", target: 0, kills: 0, include: inc, notes: "" }; save(); renderAll();
    };
  }

  // ---------- render: Robo Bear ----------
  function renderRobo() {
    const R = D.robo, best = R.rounds.reduce((a, x) => Math.max(a, x.round || 0), 0);
    $("rb-best").textContent = best || "—";
    $("rb-runs").textContent = R.rounds.length;
    $("rb-last").textContent = R.rounds.length ? new Date(R.rounds[R.rounds.length - 1].t).toLocaleDateString() : "—";
    $("rb-list").innerHTML = R.rounds.length ? `<table class="ptable"><thead><tr><th>Date</th><th>Round reached</th><th>Rewards</th><th>Notes</th><th></th></tr></thead><tbody>${
      [...R.rounds].reverse().map((x) => `<tr><td>${new Date(x.t).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })}</td><td><b>${x.round}</b>${x.round === best ? ' <em class="tag">best</em>' : ""}</td><td class="wrap">${esc(x.rewards || "—")}</td><td class="wrap">${esc(x.notes || "")}</td><td><button class="ib" data-del="${x.id}" title="Delete"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></td></tr>`).join("")}</tbody></table>`
      : `<div class="hv-none">No runs recorded yet. Add your first one above.</div>`;
    $("rb-list").querySelectorAll("[data-del]").forEach((b) => (b.onclick = async () => {
      if (!(await UI().ask({ title: "Delete this run?", ok: "Delete", danger: true }))) return;
      R.rounds = R.rounds.filter((x) => x.id !== b.dataset.del); save(); renderRobo();
    }));
    if (document.activeElement !== $("rb-notes")) $("rb-notes").value = R.notes || "";
  }

  // ---------- render: stats ----------
  function renderStats() {
    const rows = B().mobs.map((m) => ({ m, s: st(m.id) }));
    const total = rows.reduce((a, x) => a + (x.s.kills || 0), 0);
    const withT = rows.filter((x) => x.s.target > 0), done = withT.filter((x) => (x.s.kills || 0) >= x.s.target);
    $("ks-total").textContent = total; $("ks-done").textContent = done.length; $("ks-active").textContent = withT.length - done.length;
    const sess = D.history.filter((h) => new Date(h.t) >= S.sessionStart).reduce((a, h) => a + h.n, 0);
    $("ks-session").textContent = (sess > 0 ? "+" : "") + sess;
    const max = Math.max(1, ...rows.map((x) => x.s.kills || 0));
    const list = rows.filter((x) => x.s.kills || x.s.target).sort((a, b) => (b.s.kills || 0) - (a.s.kills || 0));
    $("ks-mobs").innerHTML = list.length ? list.map(({ m, s }) => `<div class="ks-row"><span>${esc(m.name)}</span><div class="ks-bar"><i style="width:${(100 * (s.kills || 0)) / max}%"></i></div><b>${s.kills || 0}</b><em>${s.target ? ((s.kills || 0) >= s.target ? "target done" : `target ${s.target}`) : ""}</em></div>`).join("")
      : `<div class="hv-none">No kills entered yet. Add kills on the Mobs page.</div>`;
    const showAll = $("ks-all").checked;
    const hist = D.history.filter((h) => showAll || new Date(h.t) >= S.sessionStart).slice(-200).reverse();
    $("ks-hist").innerHTML = hist.length ? hist.map((h) => `<div class="ks-h"><span>${new Date(h.t).toLocaleString([], { dateStyle: showAll ? "short" : undefined, timeStyle: "short" })}</span><b>${h.n > 0 ? "+" : ""}${h.n} ${esc((mob(h.mob) || { name: h.mob }).name)}</b><em class="src">${h.src === "macro" ? "recorded by Lune" : "entered by you"}</em></div>`).join("")
      : `<div class="hv-none">${showAll ? "No history yet." : "Nothing this session yet."}</div>`;
    const rec = D.history.filter((h) => h.src === "macro");
    $("ks-rec").innerHTML = rec.length ? `${rec.reduce((a, h) => a + h.n, 0)} kills recorded by Lune.` : "Lune's macro doesn't fight mobs yet, so it hasn't recorded any kills. When it does, those kills will show up here, kept separate from the numbers you enter.";
  }

  function renderAll() { if (!S.ready) return; renderList(); renderSide(); renderRobo(); renderStats(); }

  // ---------- wiring ----------
  function wire() {
    $("k-q").oninput = (e) => { S.q = e.target.value; renderList(); };
    $("k-cat").innerHTML = `<option value="all">All mobs</option>` + B().mobCats.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("");
    $("k-cat").onchange = (e) => { S.cat = e.target.value; renderList(); };
    $("k-show").onchange = (e) => { S.show = e.target.value; renderList(); };
    const setVisible = (on) => { const vis = visible(); for (const m of vis) if (m.macro) L().cfg.kill[m.macro] = on; else st(m.id).include = on; L().save(); L().refreshBound(); save(); renderAll(); UI().toast(`${on ? "Included" : "Removed"} ${vis.length} mob${vis.length === 1 ? "" : "s"}`); };
    $("k-all").onclick = () => setVisible(true);
    $("k-none").onclick = () => setVisible(false);
    $("rb-add").onclick = () => {
      const round = parseInt($("rb-round").value, 10);
      if (!(round > 0)) return UI().toast("Enter the round you reached", true);
      D.robo.rounds.push({ id: "r" + Date.now().toString(36), t: new Date().toISOString(), round, rewards: $("rb-rewards").value.trim(), notes: $("rb-rnotes").value.trim() });
      $("rb-round").value = ""; $("rb-rewards").value = ""; $("rb-rnotes").value = "";
      save(); renderRobo(); UI().toast("Run saved");
    };
    $("rb-notes").oninput = (e) => { D.robo.notes = e.target.value; save(); };
    $("ks-all").onchange = renderStats;
    $("ks-clear").onclick = async () => {
      if (!D.history.length) return;
      if (!(await UI().ask({ title: "Clear kill history?", text: "Removes the history list. Kill counts per mob stay.", ok: "Clear", danger: true }))) return;
      D.history = []; save(); renderStats();
    };
    document.addEventListener("keydown", (e) => { if (e.key === "Escape" && S.sel && document.querySelector('.page.on[data-tab="kill"]') && !document.querySelector(".hv-modal:not(.closing)")) { S.sel = null; renderAll(); } });
    setInterval(() => { if (S.ready && document.querySelector('.page.on[data-tab="kill"][data-sub="mobs"]') && !document.activeElement.closest("#k-side")) { renderList(); } }, 30000); // respawn timers
    window.addEventListener("lune-page", (e) => { if (e.detail.tab === "kill") open(); });
  }
  async function open() {
    if (!S.ready) { await load(); S.ready = true; }
    renderAll();
  }
  window.LuneKill = { open, flush: () => (S.saveT ? saveNow() : Promise.resolve()), _data: D };
  const start = () => wire();
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start); else start();
})();
