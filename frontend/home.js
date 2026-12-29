// Lune Home page: movable and pinnable sections, a customizable status bar, notification history
// and an editable welcome message. Saved with Lune's data store ("home" and "notifications" in
// %APPDATA%\Lune\tracker), so everything comes back after a restart.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const A = () => (window.go && window.go.main && window.go.main.App) || null;
  const UI = () => window.LuneUI;
  const SECTIONS = ["status", "setup", "notes", "welcome"];
  const SI = ["state", "field", "profile", "mode", "runtime", "quests"];
  const SI_NAMES = { state: "Macro status", field: "Current field", profile: "Active profile", mode: "Macro mode", runtime: "Session runtime", quests: "Quest selection" };
  const DEFAULT_WELCOME = "**Gathering and quests are here.** Lune resets to your hive, follows your quests, gathers in your fields with Natro Macro's paths and patterns, and makes honey, sending Discord updates as it goes. AI token chasing comes next.\nNew to it? Check your setup under [Tools](lune:overview/tools) and the [Gather](lune:macro/gather) page first.";
  const defaults = () => ({
    v: 1, cols: 1, order: [...SECTIONS], pinned: [], wide: { status: true }, hidden: [],
    status: { items: SI.map((id) => ({ id, on: ["state", "field", "runtime"].includes(id) })), mode: "expanded" },
    welcome: { text: null },
  });
  let H = defaults();
  let N = { v: 1, items: [], filter: "all" };
  const S = { ready: false, saveH: null, saveN: null, field: "", fieldWhy: "" };

  // ---------- storage ----------
  async function loadDoc(name) {
    if (A()) { try { return JSON.parse(await A().DataLoad(name)); } catch { return {}; } }
    try { return JSON.parse(localStorage.getItem("lune." + name) || "{}"); } catch { return {}; }
  }
  async function saveDoc(name, obj) {
    const json = JSON.stringify(obj);
    if (!A()) { try { localStorage.setItem("lune." + name, json); } catch {} return; }
    try { await A().DataSave(name, json); } catch (e) { UI() && UI().toast("Couldn't save the Home page: " + e, true); }
  }
  const saveHome = () => { clearTimeout(S.saveH); S.saveH = setTimeout(() => { S.saveH = null; saveDoc("home", H); }, 250); };
  const saveNotes = () => { clearTimeout(S.saveN); S.saveN = setTimeout(() => { S.saveN = null; saveDoc("notifications", N); }, 400); };
  async function flush() {
    const j = [];
    if (S.saveH) { clearTimeout(S.saveH); S.saveH = null; j.push(saveDoc("home", H)); }
    if (S.saveN) { clearTimeout(S.saveN); S.saveN = null; j.push(saveDoc("notifications", N)); }
    await Promise.all(j);
  }
  // keep only known ids, each once, and add any new sections at the end
  function fixHome(h) {
    const d = defaults(), out = { ...d, ...h };
    // each list keeps known ids once; order always holds every section (pinned ones too, so
    // unpinning has somewhere to put them back)
    const clean = (l) => { const seen = new Set(); return (Array.isArray(l) ? l : []).filter((id) => SECTIONS.includes(id) && !seen.has(id) && seen.add(id)); };
    out.pinned = clean(h.pinned);
    out.order = clean(h.order);
    for (const id of SECTIONS) if (!out.order.includes(id)) out.order.push(id);
    out.hidden = (Array.isArray(h.hidden) ? h.hidden : []).filter((id) => SECTIONS.includes(id));
    out.cols = h.cols === 2 ? 2 : 1;
    out.wide = h.wide && typeof h.wide === "object" ? h.wide : d.wide;
    const st = h.status && typeof h.status === "object" ? h.status : d.status;
    const items = (Array.isArray(st.items) ? st.items : []).filter((x) => x && SI.includes(x.id));
    for (const id of SI) if (!items.some((x) => x.id === id)) items.push({ id, on: false });
    out.status = { items: items.filter((x, i, a) => a.findIndex((y) => y.id === x.id) === i).map((x) => ({ id: x.id, on: !!x.on })), mode: st.mode === "compact" ? "compact" : "expanded" };
    out.welcome = { text: h.welcome && typeof h.welcome.text === "string" ? h.welcome.text.slice(0, 2000) : null };
    return out;
  }

  // ---------- sections: headers, layout ----------
  const secEl = (id) => document.querySelector(`.hsec[data-hs="${id}"]`);
  function buildHeaders() {
    document.querySelectorAll(".hsec").forEach((sec) => {
      if (sec.querySelector(":scope > .hsec-h")) return;
      const h = document.createElement("div");
      h.className = "hsec-h";
      h.innerHTML = `<button class="hs-grip" type="button" title="Drag to move" aria-label="Move ${esc(sec.dataset.title)}"><svg viewBox="0 0 24 24"><circle cx="9" cy="6" r="1.3"/><circle cx="15" cy="6" r="1.3"/><circle cx="9" cy="12" r="1.3"/><circle cx="15" cy="12" r="1.3"/><circle cx="9" cy="18" r="1.3"/><circle cx="15" cy="18" r="1.3"/></svg></button>
        <b class="hs-title">${esc(sec.dataset.title)}</b><span class="hs-pinned-tag">Pinned</span><span class="grow"></span>`;
      const tools = sec.querySelector(":scope > .hsec-tools");
      if (tools) h.appendChild(tools);
      h.insertAdjacentHTML("beforeend", `<button class="ib hs-pin" type="button" title="Pin to the top"><svg viewBox="0 0 24 24"><path d="M9 4h6l-1 6 3 3H7l3-3zM12 13v7"/></svg></button><button class="ib hs-more" type="button" title="More"><svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/></svg></button>`);
      sec.prepend(h);
      h.querySelector(".hs-pin").onclick = () => togglePin(sec.dataset.hs);
      h.querySelector(".hs-more").onclick = (e) => secMenu(sec.dataset.hs, e.currentTarget);
      h.querySelector(".hs-grip").addEventListener("pointerdown", (e) => startDrag(e, sec));
      h.querySelector(".hs-grip").addEventListener("keydown", (e) => keyMove(e, sec.dataset.hs));
    });
  }
  function layout() {
    const grid = $("home-grid"), pins = $("home-pinned");
    for (const id of H.pinned) { const el = secEl(id); if (el) pins.appendChild(el); }
    for (const id of H.order) { const el = secEl(id); if (el && !H.pinned.includes(id)) grid.appendChild(el); }
    $("home-pins").hidden = !H.pinned.some((id) => !H.hidden.includes(id));
    for (const g of [grid, pins]) g.classList.toggle("two", H.cols === 2);
    document.querySelectorAll(".hsec").forEach((sec) => {
      const id = sec.dataset.hs, pinned = H.pinned.includes(id);
      sec.hidden = H.hidden.includes(id);
      sec.classList.toggle("pinned", pinned);
      sec.classList.toggle("wide", H.cols === 1 || !!H.wide[id]);
      const pb = sec.querySelector(".hs-pin");
      if (pb) { pb.classList.toggle("on", pinned); pb.title = pinned ? "Unpin" : "Pin to the top"; pb.setAttribute("aria-pressed", pinned); }
    });
    const hid = H.hidden.map((id) => secEl(id)).filter(Boolean);
    $("home-hidden").innerHTML = hid.length ? `Hidden: ${hid.map((s) => `<button class="link-btn" data-show="${s.dataset.hs}" title="Show it again">${esc(s.dataset.title)}</button>`).join(", ")}` : "";
    $("home-hidden").querySelectorAll("[data-show]").forEach((b) => (b.onclick = () => { H.hidden = H.hidden.filter((x) => x !== b.dataset.show); saveHome(); layout(); }));
  }
  function togglePin(id) {
    if (H.pinned.includes(id)) H.pinned = H.pinned.filter((x) => x !== id);
    else H.pinned.push(id);
    saveHome(); layout();
  }
  function secMenu(id, btn) {
    const r = btn.getBoundingClientRect(), pinned = H.pinned.includes(id), list = pinned ? H.pinned : H.order.filter((x) => !H.pinned.includes(x));
    const i = list.indexOf(id);
    UI().menu(r.right - 180, r.bottom + 4, [
      { label: pinned ? "Unpin" : "Pin to the top", act: () => togglePin(id) },
      { label: "Move up", off: i <= 0, act: () => moveBy(id, -1) },
      { label: "Move down", off: i < 0 || i >= list.length - 1, act: () => moveBy(id, 1) },
      H.cols === 2 ? { label: H.wide[id] ? "Half width" : "Full width", act: () => { H.wide[id] = !H.wide[id]; saveHome(); layout(); } } : null,
      { sep: true },
      { label: "Hide this section", act: () => { H.hidden.push(id); saveHome(); layout(); UI().toast(`Hidden. Show it again from the top of Home.`); } },
    ]);
  }
  function moveBy(id, d) {
    const pinned = H.pinned.includes(id);
    const list = pinned ? H.pinned : H.order.filter((x) => !H.pinned.includes(x));
    const i = list.indexOf(id), j = i + d;
    if (i < 0 || j < 0 || j >= list.length) return;
    [list[i], list[j]] = [list[j], list[i]];
    if (pinned) H.pinned = list; else H.order = [...list, ...H.order.filter((x) => H.pinned.includes(x))];
    saveHome(); layout();
    secEl(id).querySelector(".hs-grip").focus();
  }
  function keyMove(e, id) {
    if (e.key === "ArrowUp" || e.key === "ArrowLeft") { e.preventDefault(); moveBy(id, -1); }
    if (e.key === "ArrowDown" || e.key === "ArrowRight") { e.preventDefault(); moveBy(id, 1); }
  }

  // ---------- drag and drop ----------
  // The section follows the pointer; a dashed placeholder shows where it will land. Dropping it in
  // the Pinned area pins it, dropping it below unpins it. Sections never overlap: the grid flows.
  let D = null;
  function startDrag(e, sec) {
    if (e.button !== 0) return;
    e.preventDefault();
    const r = sec.getBoundingClientRect(), zoom = (window.uiZoom && window.uiZoom()) || 1;
    const ph = document.createElement("div");
    ph.className = "hsec-ph" + (sec.classList.contains("wide") ? " wide" : "");
    ph.style.height = r.height / zoom + "px";
    sec.after(ph);
    $("home-pins").hidden = false;
    document.body.classList.add("home-dragging");
    sec.classList.add("dragging");
    Object.assign(sec.style, { width: r.width / zoom + "px", left: r.left / zoom + "px", top: r.top / zoom + "px" });
    D = { sec, ph, dx: e.clientX - r.left, dy: e.clientY - r.top, zoom, moved: false, x0: e.clientX, y0: e.clientY };
    const grip = sec.querySelector(".hs-grip");
    grip.setPointerCapture(e.pointerId);
    grip.onpointermove = onDrag;
    grip.onpointerup = grip.onpointercancel = endDrag;
  }
  function onDrag(e) {
    if (!D) return;
    if (Math.abs(e.clientX - D.x0) + Math.abs(e.clientY - D.y0) > 3) D.moved = true;
    D.sec.style.left = (e.clientX - D.dx) / D.zoom + "px";
    D.sec.style.top = (e.clientY - D.dy) / D.zoom + "px";
    // which container: the pinned zone if the pointer is over it, else the main grid
    const pinsBox = $("home-pins").getBoundingClientRect();
    const target = e.clientY <= pinsBox.bottom + 6 && e.clientY >= pinsBox.top - 20 ? $("home-pinned") : $("home-grid");
    const kids = [...target.children].filter((c) => c !== D.sec && c !== D.ph && !c.hidden);
    let before = null;
    const two = target.classList.contains("two") && getComputedStyle(target).gridTemplateColumns.split(" ").length > 1;
    for (const c of kids) {
      const b = c.getBoundingClientRect();
      const half = two && !c.classList.contains("wide");
      if (half && e.clientY >= b.top && e.clientY <= b.bottom) { // side by side: left or right half decides
        if (e.clientX < b.left + b.width / 2) { before = c; break; }
        continue;
      }
      if (e.clientY < b.top + b.height / 2) { before = c; break; } // stacked: upper or lower half decides
    }
    if (before) { if (D.ph.nextSibling !== before || D.ph.parentNode !== target) target.insertBefore(D.ph, before); }
    else if (D.ph.parentNode !== target || D.ph.nextSibling) target.appendChild(D.ph);
    $("home-pins").classList.toggle("drop", target.id === "home-pinned");
    // keep the page scrolling when dragging near the edges
    const main = document.querySelector("main"), mb = main.getBoundingClientRect();
    if (e.clientY < mb.top + 40) main.scrollTop -= 12; else if (e.clientY > mb.bottom - 40) main.scrollTop += 12;
  }
  function endDrag() {
    if (!D) return;
    const { sec, ph } = D;
    const grip = sec.querySelector(".hs-grip");
    grip.onpointermove = grip.onpointerup = grip.onpointercancel = null;
    ph.replaceWith(sec);
    sec.classList.remove("dragging");
    sec.style.cssText = "";
    document.body.classList.remove("home-dragging");
    $("home-pins").classList.remove("drop");
    D = null;
    // read the new arrangement back from the page
    H.pinned = [...$("home-pinned").children].map((c) => c.dataset.hs).filter(Boolean);
    const main = [...$("home-grid").children].map((c) => c.dataset.hs).filter(Boolean);
    H.order = [...main, ...H.pinned];
    saveHome(); layout();
  }

  // ---------- customize menu ----------
  function customize(btn) {
    const r = btn.getBoundingClientRect();
    UI().menu(r.right - 220, r.bottom + 4, [
      { head: "Layout" },
      { label: (H.cols === 1 ? "✓ " : "") + "One column", act: () => { H.cols = 1; saveHome(); layout(); } },
      { label: (H.cols === 2 ? "✓ " : "") + "Two columns", act: () => { H.cols = 2; saveHome(); layout(); } },
      ...H.hidden.map((id) => ({ label: "Show " + secEl(id).dataset.title, act: () => { H.hidden = H.hidden.filter((x) => x !== id); saveHome(); layout(); } })),
      { sep: true },
      { label: "Status bar…", act: statusDialog },
      { label: "Reset Home layout", danger: true, act: async () => {
        if (!(await UI().ask({ title: "Reset the Home layout?", text: "Puts every section back in its first place, unpins and shows them all. The status bar and welcome message aren't changed.", ok: "Reset" }))) return;
        const d = defaults(); Object.assign(H, { cols: d.cols, order: d.order, pinned: [], wide: d.wide, hidden: [] }); saveHome(); layout();
      } },
    ]);
  }

  // ---------- status bar ----------
  function siValues() {
    const c = window.LuneApp.cfg;
    const st = (window.arc && window.arc.state) || "stopped";
    const slot = c && c.gather.slots.find((x) => x.field !== "None");
    const gi = typeof gatherInfo !== "undefined" ? gatherInfo : { defaults: {} };
    const live = S.field && (st === "running" || st === "paused");
    const field = live ? S.field : slot ? slot.field : "None";
    const d = slot && gi.defaults[slot.field];
    const pat = slot ? (slot.pattern === "default" ? (d ? d.pattern : "default") : slot.pattern) : "";
    const qs = c ? Object.entries(c.quests).filter(([, v]) => v === true).map(([k]) => k[0].toUpperCase() + k.slice(1)) : [];
    return {
      field: { text: field === "None" ? "No field" : field, title: live ? `Gathering in ${field}${S.fieldWhy ? " for the " + S.fieldWhy : ""}` : slot ? `${field} is your first gather field` : "No gather field set" },
      profile: { text: (c && c.settings.profile) || "No profile", title: (c && c.settings.profile) ? "Active macro profile" : "No macro profile loaded" },
      mode: { text: slot ? `${pat}${slot.size && slot.size !== "default" ? " " + slot.size : ""}` : "—", title: "Gather pattern" },
      quests: { text: qs.length ? qs.join(", ") : "Off", title: qs.length ? "Quest givers Lune follows" : "No quests turned on" },
    };
  }
  function renderStatus(bar = $("sbar"), conf = H.status) {
    const v = siValues();
    for (const k of ["field", "profile", "mode", "quests"]) {
      const b = bar.querySelector(`[data-si="${k}"] b`);
      if (b) { b.textContent = v[k].text; b.parentElement.title = SI_NAMES[k] + ": " + v[k].title; }
    }
    bar.classList.toggle("compact", conf.mode === "compact");
    const edit = bar.querySelector(".sbar-edit");
    for (const it of conf.items) {
      const el = bar.querySelector(`[data-si="${it.id}"]`);
      if (!el) continue;
      el.hidden = !it.on;
      bar.insertBefore(el, edit);
    }
  }
  function statusDialog() {
    let draft = JSON.parse(JSON.stringify(H.status));
    const m = UI().modal(`<b class="hv-dt">Status bar</b>
      <p class="sb-hint">Pick what the bar at the bottom shows and drag to reorder. The preview updates as you go; nothing changes until you apply.</p>
      <div class="sb-list" id="sb-list"></div>
      <div class="sb-mode"><span>Display</span><span class="seg" id="sb-mode"><button data-m="expanded">Expanded</button><button data-m="compact">Compact</button></span></div>
      <div class="label">Preview</div>
      <div class="sb-prev" id="sb-prev"></div>
      <div class="hv-acts"><button class="btn ghost" id="sb-reset">Reset</button><span class="grow"></span><button class="btn" id="sb-no">Cancel</button><button class="btn primary" id="sb-ok">Apply</button></div>`, "sb-dlg");
    const prev = m.querySelector("#sb-prev");
    prev.appendChild($("sbar").cloneNode(true));
    const pbar = prev.firstElementChild;
    pbar.removeAttribute("id"); pbar.querySelectorAll("[id]").forEach((x) => x.removeAttribute("id"));
    pbar.querySelector(".sbar-edit").remove();
    pbar.insertAdjacentHTML("beforeend", '<span class="sbar-edit" hidden></span>');
    const draw = () => {
      const list = m.querySelector("#sb-list");
      list.innerHTML = draft.items.map((it, i) => `<div class="sb-row" data-i="${i}" draggable="true">
        <span class="sb-grip" title="Drag to reorder">⋮⋮</span>
        <label><input type="checkbox" ${it.on ? "checked" : ""} ${it.id === "state" ? 'title="Recommended"' : ""}> ${SI_NAMES[it.id]}</label>
        <span class="grow"></span>
        <button class="ib" data-up title="Move up" ${i ? "" : "disabled"}>↑</button><button class="ib" data-down title="Move down" ${i < draft.items.length - 1 ? "" : "disabled"}>↓</button></div>`).join("");
      list.querySelectorAll(".sb-row").forEach((row) => {
        const i = +row.dataset.i;
        row.querySelector("input").onchange = (e) => { draft.items[i].on = e.target.checked; draw(); };
        row.querySelector("[data-up]").onclick = () => { [draft.items[i - 1], draft.items[i]] = [draft.items[i], draft.items[i - 1]]; draw(); };
        row.querySelector("[data-down]").onclick = () => { [draft.items[i + 1], draft.items[i]] = [draft.items[i], draft.items[i + 1]]; draw(); };
        row.ondragstart = (e) => { e.dataTransfer.setData("text/plain", String(i)); row.classList.add("dragging"); };
        row.ondragend = () => row.classList.remove("dragging");
        row.ondragover = (e) => { e.preventDefault(); row.classList.add("over"); };
        row.ondragleave = () => row.classList.remove("over");
        row.ondrop = (e) => { e.preventDefault(); const from = +e.dataTransfer.getData("text/plain"); const [x] = draft.items.splice(from, 1); draft.items.splice(i, 0, x); draw(); };
      });
      m.querySelectorAll("#sb-mode button").forEach((b) => b.classList.toggle("on", b.dataset.m === draft.mode));
      // the preview mirrors the live bar, so its values are the real ones
      const live = $("sbar");
      for (const id of SI) { const src = live.querySelector(`[data-si="${id}"]`), dst = pbar.querySelector(`[data-si="${id}"]`); if (src && dst) dst.innerHTML = src.innerHTML.replace(/ id="[^"]*"/g, ""); }
      renderStatus(pbar, draft);
      m.querySelector("#sb-ok").disabled = !draft.items.some((x) => x.on);
    };
    m.querySelectorAll("#sb-mode button").forEach((b) => (b.onclick = () => { draft.mode = b.dataset.m; draw(); }));
    m.querySelector("#sb-reset").onclick = () => { draft = defaults().status; draw(); };
    m.querySelector("#sb-no").onclick = () => m.close();
    m.querySelector("#sb-ok").onclick = () => { H.status = draft; saveHome(); renderStatus(); m.close(); UI().toast("Status bar updated"); };
    draw();
  }

  // ---------- notifications ----------
  // Warnings, errors and finished steps ("done") from Lune's log become notifications. The same
  // message again (numbers aside) bumps the existing one instead of adding a copy.
  const KIND = { error: "error", warn: "warn", done: "info" };
  const LIMIT = 150, MAX_AGE = 14 * 864e5;
  const norm = (t) => String(t).toLowerCase().replace(/\d+([.,:]\d+)*/g, "#").replace(/\s+/g, " ").trim().slice(0, 160);
  function destFor(text) {
    const t = text.toLowerCase();
    if (/quest/.test(t)) return { tab: "macro", sub: "quests", label: "Quests" };
    if (/roblox (isn't open|not found|closed)|ocr|find roblox/.test(t)) return { tab: "overview", sub: "tools", label: "Tools" };
    if (/webhook|discord/.test(t)) return { tab: "settings", sub: "notify", label: "Notifications settings" };
    if (/pattern|sprinkler|gather field|no gather field/.test(t)) return { tab: "macro", sub: "gather", label: "Gather" };
    if (/backup/.test(t)) return { tab: "settings", sub: "data", label: "Data" };
    if (/honey/.test(t)) return { tab: "overview", sub: "dashboard", label: "Dashboard" };
    return { tab: "overview", sub: "log", label: "Log" };
  }
  function addNote(kind, text, time) {
    const k = KIND[kind];
    if (!k || !text || !S.ready) return; // before the saved history loads, init() replays these
    text = String(text).split("\n")[0].slice(0, 300); // stack traces stay in the log
    const key = k + "|" + norm(text), now = Date.now();
    const old = N.items.find((x) => x.key === key && now - x.at < 6 * 36e5);
    if (old) {
      old.count = (old.count || 1) + 1; old.at = now; old.text = text; old.logTime = time; old.read = false;
      N.items = [old, ...N.items.filter((x) => x !== old)];
    } else {
      N.items.unshift({ id: now.toString(36) + Math.random().toString(36).slice(2, 6), key, kind: k, text, at: now, logTime: time, count: 1, read: false, dest: destFor(text) });
    }
    prune(); saveNotes(); renderNotes();
  }
  function prune() {
    const now = Date.now();
    N.items = N.items.filter((x) => now - x.at < MAX_AGE).slice(0, LIMIT);
  }
  function when(ms) {
    const d = new Date(ms), now = new Date(), mins = Math.round((now - d) / 6e4);
    if (mins < 1) return "just now";
    if (mins < 60) return mins + " min ago";
    const sameDay = d.toDateString() === now.toDateString();
    return (sameDay ? "" : d.toLocaleDateString([], { month: "short", day: "numeric" }) + " ") + d.toLocaleTimeString([], { hour: "numeric", minute: "2-digit" });
  }
  const KLABEL = { info: "Info", warn: "Warning", error: "Error" };
  function renderNotes() {
    const list = $("nt-list"); if (!list) return;
    const f = N.filter || "all", shown = N.items.filter((x) => f === "all" || x.kind === f);
    document.querySelectorAll("#nt-filter button").forEach((b) => b.classList.toggle("on", b.dataset.f === f));
    list.innerHTML = shown.length ? shown.map((x) => `<div class="nt-row ${x.kind} ${x.read ? "" : "unread"}" data-id="${x.id}">
        <button class="nt-main" title="Open ${esc(x.dest.label)}"><span class="nt-ic" aria-hidden="true">${x.kind === "error" ? "✕" : x.kind === "warn" ? "!" : "i"}</span>
        <span class="nt-body"><span class="nt-text">${esc(x.text)}</span><span class="nt-meta"><b class="nt-k">${KLABEL[x.kind]}</b> · ${when(x.at)}${x.count > 1 ? ` · ${x.count} times` : ""} · ${esc(x.dest.label)}</span></span></button>
        <button class="ib nt-del" title="Delete"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>`).join("")
      : `<p class="nt-empty">${N.items.length ? "Nothing of this kind." : "No notifications yet. Warnings, errors and finished steps from the macro show up here."}</p>`;
    list.querySelectorAll(".nt-row").forEach((row) => {
      const x = N.items.find((y) => y.id === row.dataset.id);
      row.querySelector(".nt-main").onclick = () => openNote(x);
      row.querySelector(".nt-del").onclick = () => { N.items = N.items.filter((y) => y !== x); saveNotes(); renderNotes(); };
    });
    const unread = N.items.filter((x) => !x.read).length;
    const badge = $("nt-badge");
    badge.hidden = !unread; badge.textContent = unread > 99 ? "99+" : String(unread);
    $("nt-bell").title = unread ? `${unread} unread notification${unread > 1 ? "s" : ""}` : "Notifications";
    $("nt-clear").disabled = !N.items.length;
    $("nt-read").disabled = !unread;
  }
  function openNote(x) {
    x.read = true; saveNotes(); renderNotes();
    const d = x.dest || { tab: "overview", sub: "log" };
    window.LuneApp.showTab(d.tab, d.sub);
    if (d.tab === "overview" && d.sub === "log") { // show that line in the log
      const q = $("log-q");
      if (q) { q.value = x.text.slice(0, 60); q.dispatchEvent(new Event("input")); }
    }
  }
  function openBell() {
    window.LuneApp.showTab("overview", "dashboard");
    if (H.hidden.includes("notes")) { H.hidden = H.hidden.filter((x) => x !== "notes"); saveHome(); layout(); }
    const sec = secEl("notes");
    sec.scrollIntoView({ block: "start", behavior: "smooth" });
    sec.classList.add("flash"); setTimeout(() => sec.classList.remove("flash"), 900);
  }

  // ---------- welcome message ----------
  // Shown with light formatting: **bold**, *italic*, [text](https://…) and [text](lune:tab/sub).
  function md(text) {
    let h = esc(text);
    h = h.replace(/\[([^\]\n]{1,80})\]\((https?:\/\/[^\s)]+|lune:[a-z]+\/[a-z]+)\)/g, (m, t, u) =>
      u.startsWith("lune:") ? `<a href="#" data-go="${u.slice(5)}">${t}</a>` : `<a href="${u}" target="_blank" rel="noopener">${t}</a>`);
    h = h.replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>").replace(/(^|[^*])\*([^*\n]+)\*/g, "$1<i>$2</i>");
    return h.replace(/\n/g, "<br>");
  }
  function renderWelcome() {
    const box = $("wm-text");
    box.innerHTML = md(H.welcome.text ?? DEFAULT_WELCOME);
    box.querySelectorAll("[data-go]").forEach((a) => (a.onclick = (e) => { e.preventDefault(); const [t, s] = a.dataset.go.split("/"); window.LuneApp.showTab(t, s); }));
    $("wm-reset").disabled = H.welcome.text === null;
  }
  function editWelcome(on) {
    $("wm-editor").hidden = !on; $("wm-text").hidden = on; $("wm-edit").hidden = on;
    if (on) { const i = $("wm-input"); i.value = H.welcome.text ?? DEFAULT_WELCOME; i.focus(); }
  }

  // ---------- wiring ----------
  function wire() {
    buildHeaders();
    $("home-custom").onclick = (e) => customize(e.currentTarget);
    $("sbar-edit").onclick = statusDialog;
    $("nt-bell").onclick = openBell;
    $("nt-filter").querySelectorAll("button").forEach((b) => (b.onclick = () => { N.filter = b.dataset.f; saveNotes(); renderNotes(); }));
    $("nt-read").onclick = () => { N.items.forEach((x) => (x.read = true)); saveNotes(); renderNotes(); };
    $("nt-clear").onclick = async () => {
      if (!(await UI().ask({ title: "Clear all notifications?", text: `Deletes all ${N.items.length} from the history. The log isn't touched.`, ok: "Clear", danger: true }))) return;
      N.items = []; saveNotes(); renderNotes();
    };
    $("wm-edit").onclick = () => editWelcome(true);
    $("wm-cancel").onclick = () => editWelcome(false);
    $("wm-save").onclick = () => {
      const v = $("wm-input").value.replace(/\r/g, "").replace(/\s+$/g, "");
      H.welcome.text = v === DEFAULT_WELCOME ? null : v; saveHome(); renderWelcome(); editWelcome(false);
    };
    $("wm-reset").onclick = () => { H.welcome.text = null; saveHome(); renderWelcome(); editWelcome(false); UI().toast("Welcome message reset"); };
    document.addEventListener("lune-log", (e) => addNote(e.detail.kind, e.detail.text, e.detail.time));
    document.addEventListener("lune-state", () => renderStatus());
    document.addEventListener("lune-config", () => renderStatus());
    document.addEventListener("lune-field", (e) => { S.field = e.detail.field || ""; S.fieldWhy = e.detail.why || ""; renderStatus(); });
    setInterval(() => { if (S.ready && N.items.length) renderNotes(); }, 60000); // "3 min ago" stays true
  }
  async function init() {
    H = fixHome(await loadDoc("home"));
    const n = await loadDoc("notifications");
    N = { v: 1, items: Array.isArray(n.items) ? n.items.filter((x) => x && x.id && x.text && KLABEL[x.kind]) : [], filter: ["all", "info", "warn", "error"].includes(n.filter) ? n.filter : "all" };
    // anything logged before the saved history loaded
    const pending = S.pending || []; S.pending = null;
    prune();
    S.ready = true;
    for (const p of pending) addNote(p.kind, p.text, p.time);
    layout(); renderStatus(); renderNotes(); renderWelcome();
  }
  document.addEventListener("lune-log", (e) => { if (!S.ready) (S.pending ||= []).push(e.detail); }, true);
  window.LuneHome = { flush, init, get data() { return H; }, get notes() { return N; }, addNote, renderStatus };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
})();
