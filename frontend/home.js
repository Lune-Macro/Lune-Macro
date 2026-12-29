// Lune Home page: Current setup and an editable welcome message (each can be hidden), plus the
// customizable status bar at the bottom. Saved with Lune's data store ("home" in
// %APPDATA%\Lune\tracker), so it comes back after a restart.
(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const A = () => (window.go && window.go.main && window.go.main.App) || null;
  const UI = () => window.LuneUI;
  const SECTIONS = ["setup", "welcome"];
  const SI = ["state", "field", "profile", "mode", "runtime", "quests"];
  const SI_NAMES = { state: "Macro status", field: "Current field", profile: "Active profile", mode: "Macro mode", runtime: "Session runtime", quests: "Quest selection" };
  const DEFAULT_WELCOME = "**Gathering and quests are here.** Lune resets to your hive, follows your quests, gathers in your fields with Natro Macro's paths and patterns, and makes honey, sending Discord updates as it goes. AI token chasing comes next.\nNew to it? Check your setup under [Tools](lune:overview/tools) and the [Gather](lune:macro/gather) page first.";
  const defaults = () => ({
    v: 1, hidden: [],
    status: { items: SI.map((id) => ({ id, on: ["state", "field", "runtime"].includes(id) })), mode: "expanded" },
    welcome: { text: null },
  });
  let H = defaults();
  const S = { ready: false, saveH: null, field: "", fieldWhy: "" };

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
  async function flush() {
    const j = [];
    if (S.saveH) { clearTimeout(S.saveH); S.saveH = null; j.push(saveDoc("home", H)); }
    await Promise.all(j);
  }
  // keep only known ids, each once, and add any new sections at the end
  function fixHome(h) {
    const d = defaults(), out = { ...d, ...h };
    delete out.order; delete out.pinned; delete out.cols; delete out.wide; // from the drag-and-drop layout
    out.hidden = (Array.isArray(h.hidden) ? h.hidden : []).filter((id) => SECTIONS.includes(id));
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
      h.innerHTML = `<b class="hs-title">${esc(sec.dataset.title)}</b><span class="grow"></span>`;
      const tools = sec.querySelector(":scope > .hsec-tools");
      if (tools) h.appendChild(tools);
      h.insertAdjacentHTML("beforeend", `<button class="ib hs-more" type="button" title="More"><svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/></svg></button>`);
      sec.prepend(h);
      h.querySelector(".hs-more").onclick = (e) => secMenu(sec.dataset.hs, e.currentTarget);
    });
  }
  // Sections stay in one fixed order (Macro, Current setup, Notifications, About this build); any of
  // them can be hidden and shown again.
  function layout() {
    const grid = $("home-grid");
    for (const id of SECTIONS) { const el = secEl(id); if (el) grid.appendChild(el); }
    document.querySelectorAll(".hsec").forEach((sec) => (sec.hidden = H.hidden.includes(sec.dataset.hs)));
    const hid = H.hidden.map((id) => secEl(id)).filter(Boolean);
    $("home-hidden").innerHTML = hid.length ? `Hidden: ${hid.map((s) => `<button class="link-btn" data-show="${s.dataset.hs}" title="Show it again">${esc(s.dataset.title)}</button>`).join(", ")}` : "";
    $("home-hidden").querySelectorAll("[data-show]").forEach((b) => (b.onclick = () => { H.hidden = H.hidden.filter((x) => x !== b.dataset.show); saveHome(); layout(); }));
  }
  function secMenu(id, btn) {
    const r = btn.getBoundingClientRect();
    UI().menu(r.right - 180, r.bottom + 4, [
      { label: "Hide this section", act: () => { H.hidden.push(id); saveHome(); layout(); UI().toast(`Hidden. Show it again from the top of Home.`); } },
    ]);
  }

  // ---------- customize menu ----------
  function customize(btn) {
    const r = btn.getBoundingClientRect();
    UI().menu(r.right - 220, r.bottom + 4, [
      { label: "Status bar…", act: statusDialog },
      ...(H.hidden.length ? [{ sep: true }] : []),
      ...H.hidden.map((id) => ({ label: "Show " + secEl(id).dataset.title, act: () => { H.hidden = H.hidden.filter((x) => x !== id); saveHome(); layout(); } })),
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
      <p class="sb-hint">Pick what the bar at the bottom shows and use the arrows to reorder. The preview updates as you go; nothing changes until you apply.</p>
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
      list.innerHTML = draft.items.map((it, i) => `<div class="sb-row" data-i="${i}">
        <label><input type="checkbox" ${it.on ? "checked" : ""} ${it.id === "state" ? 'title="Recommended"' : ""}> ${SI_NAMES[it.id]}</label>
        <span class="grow"></span>
        <button class="ib" data-up title="Move up" ${i ? "" : "disabled"}>↑</button><button class="ib" data-down title="Move down" ${i < draft.items.length - 1 ? "" : "disabled"}>↓</button></div>`).join("");
      list.querySelectorAll(".sb-row").forEach((row) => {
        const i = +row.dataset.i;
        row.querySelector("input").onchange = (e) => { draft.items[i].on = e.target.checked; draw(); };
        row.querySelector("[data-up]").onclick = () => { [draft.items[i - 1], draft.items[i]] = [draft.items[i], draft.items[i - 1]]; draw(); };
        row.querySelector("[data-down]").onclick = () => { [draft.items[i + 1], draft.items[i]] = [draft.items[i], draft.items[i + 1]]; draw(); };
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
    // an error in the status bar opens the log, where the whole message is
    document.querySelector('#sbar [data-si="state"]').onclick = () => { if (window.arc && window.arc.state === "error") window.LuneApp.showTab("overview", "log"); };
    $("wm-edit").onclick = () => editWelcome(true);
    $("wm-cancel").onclick = () => editWelcome(false);
    $("wm-save").onclick = () => {
      const v = $("wm-input").value.replace(/\r/g, "").replace(/\s+$/g, "");
      H.welcome.text = v === DEFAULT_WELCOME ? null : v; saveHome(); renderWelcome(); editWelcome(false);
    };
    $("wm-reset").onclick = () => { H.welcome.text = null; saveHome(); renderWelcome(); editWelcome(false); UI().toast("Welcome message reset"); };
    document.addEventListener("lune-state", () => renderStatus());
    document.addEventListener("lune-config", () => renderStatus());
    document.addEventListener("lune-field", (e) => { S.field = e.detail.field || ""; S.fieldWhy = e.detail.why || ""; renderStatus(); });
  }
  async function init() {
    H = fixHome(await loadDoc("home"));
    S.ready = true;
    layout(); renderStatus(); renderWelcome();
  }
  window.LuneHome = { flush, init, get data() { return H; }, renderStatus };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", wire); else wire();
})();
