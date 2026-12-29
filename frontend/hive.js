// Lune Hive Builder: manual, editable hive (no scanning). Talks to Go via window.go.main.App.Hive*.
(() => {
  const NS = "http://www.w3.org/2000/svg";
  const COLORS = { red: "Red", blue: "Blue", white: "White" };
  const RAR = { common: "Common", rare: "Rare", epic: "Epic", legendary: "Legendary", mythic: "Mythic", event: "Event" };
  const S = {
    cat: null, hive: null, list: [], icons: {}, bundled: {},
    sel: null, multi: new Set(), last: null, picking: false, brush: null, q: "", rar: "all", undo: [], saveT: null, ready: false, loading: false,
  };
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const kind = (name) => S.cat.bees.find((b) => b.name === name);
  const initials = (n) => (n.length <= 4 ? n : n.slice(0, 2)).toUpperCase().slice(0, 2);
  const iconFor = (name) => S.icons[name] || S.bundled[name] || null;

  // ---------- backend (real Go app, or an in-browser store when previewing outside Lune) ----------
  function backend() {
    const a = window.go && window.go.main && window.go.main.App;
    if (a && a.HiveCatalog) return a;
    return (window.__lunePreviewHive ||= previewBackend());
  }
  function previewBackend() { // starts empty; nothing is pre-filled
    const BEES = [["Basic","white","common"],["Bomber","white","rare"],["Brave","white","rare"],["Bumble","blue","rare"],["Cool","blue","rare"],["Hasty","white","rare"],["Looker","white","rare"],["Rad","red","rare"],["Rascal","red","rare"],["Stubborn","white","rare"],["Bubble","blue","epic"],["Bucko","blue","epic"],["Commander","white","epic"],["Demo","blue","epic"],["Exhausted","white","epic"],["Fire","red","epic"],["Frosty","blue","epic"],["Honey","white","epic"],["Rage","red","epic"],["Riley","red","epic"],["Shocked","white","epic"],["Baby","white","legendary"],["Carpenter","white","legendary"],["Demon","red","legendary"],["Diamond","blue","legendary"],["Lion","red","legendary"],["Music","white","legendary"],["Ninja","blue","legendary"],["Shy","red","legendary"],["Buoyant","blue","mythic"],["Fuzzy","white","mythic"],["Precise","red","mythic"],["Spicy","red","mythic"],["Tadpole","blue","mythic"],["Vector","white","mythic"],["Bear","white","event"],["Cobalt","blue","event"],["Crimson","red","event"],["Digital","white","event"],["Festive","red","event"],["Gummy","white","event"],["Photon","white","event"],["Puppy","white","event"],["Tabby","white","event"],["Vicious","blue","event"],["Windy","white","event"]];
    let db = {}, last = "";
    try { db = JSON.parse(localStorage.getItem("lune.hives") || "{}"); last = localStorage.getItem("lune.last") || ""; } catch {}
    const persist = () => { try { localStorage.setItem("lune.hives", JSON.stringify(db)); localStorage.setItem("lune.last", last); } catch {} };
    const norm = (h) => { h.slots = (h.slots || []).slice(0, 50); while (h.slots.length < 50) h.slots.push({}); h.size = Math.min(50, Math.max(1, h.size || 50)); h.slots.forEach((s, i) => { if (i >= h.size) h.slots[i] = {}; }); h.name = (h.name || "").trim().slice(0, 40) || "My hive"; return h; };
    const meta = (h) => ({ id: h.id, name: h.name, updated: h.updated, bees: h.slots.filter((s) => s.bee).length, gifted: h.slots.filter((s) => s.bee && s.gifted).length });
    const save = (h) => { h = norm(structuredClone(h)); h.id ||= "h" + Date.now().toString(36) + Math.random().toString(36).slice(2, 6); h.updated = new Date().toISOString(); db[h.id] = h; persist(); return structuredClone(h); };
    const need = (id) => { if (!db[id]) throw new Error("hive not found"); return structuredClone(db[id]); };
    const ok = (f) => (...a) => new Promise((res, rej) => { try { res(f(...a)); } catch (e) { rej(e.message); } });
    return {
      HiveCatalog: ok(() => ({ bees: BEES.map(([name, color, rarity]) => ({ name, color, rarity })), rarities: Object.keys(RAR), mutations: ["Attack", "Energy", "Convert Amount", "Gather Amount", "Ability Rate"], beequips: ["Bandage","Bang Snap","Beesmas Top Hat","Bottle Cap","Camo Bandana","Candy Ring","Charm Bracelet","Demon Talisman","Elf Cap","Kazoo","Lei","Paper Angel","Paperclip","Peppermint Antennas","Pink Eraser","Pink Shades","Poinsettia","Reindeer Antlers","Single Mitten","Smiley Sticker","Snow Tiara","Sweatband","Thick Smoothie","Thimble","Toy Drum","Toy Horn","Warm Scarf","Whistle"], slots: 50, cols: 5, icons_dir: "%APPDATA%\\Lune\\bee-icons" })),
      HiveList: ok(() => Object.values(db).map(meta).sort((a, b) => (a.updated < b.updated ? 1 : -1))),
      HiveOpen: ok((id) => { const h = need(id); last = id; persist(); return h; }),
      HiveStart: ok(() => { if (db[last]) return need(last); const l = Object.values(db).sort((a, b) => (a.updated < b.updated ? 1 : -1)); if (l[0]) { last = l[0].id; persist(); return need(last); } const h = save({ name: "My hive" }); last = h.id; persist(); return h; }),
      HiveSave: ok(save),
      HiveNew: ok((name) => { const h = save({ name }); last = h.id; persist(); return h; }),
      HiveRename: ok((id, name) => { const h = need(id); h.name = name; return save(h); }),
      HiveDuplicate: ok((id) => { const h = need(id); delete h.id; h.name += " (copy)"; const n = save(h); last = n.id; persist(); return n; }),
      HiveDelete: ok((id) => { delete db[id]; persist(); }),
      HiveIcons: ok(() => ({})),
      HiveOpenIconsFolder: ok(() => {}),
    };
  }

  // ---------- loading ----------
  async function open() {
    if (S.ready || S.loading) return;
    S.loading = true;
    status("loading");
    try {
      const B = backend();
      S.cat = await B.HiveCatalog();
      try { S.bundled = await (await fetch("bees/icons.json")).json(); for (const k in S.bundled) if (S.bundled[k]) S.bundled[k] = "bees/" + S.bundled[k]; else delete S.bundled[k]; } catch { S.bundled = {}; }
      S.icons = (await B.HiveIcons()) || {};
      S.hive = await B.HiveStart();
      S.list = await B.HiveList();
      S.ready = true;
      $("hv-loading").hidden = true;
      $("hv-body").hidden = false;
      buildChips();
      renderAll();
      status("saved", S.hive.updated);
    } catch (e) {
      $("hv-loading").innerHTML = `<div class="hv-err"><b>Couldn't open your hives</b><span>${esc(e)}</span><button class="btn" id="hv-retry">Try again</button></div>`;
      $("hv-retry").onclick = () => { $("hv-loading").innerHTML = '<div class="spin"></div><span>Loading hive…</span>'; open(); };
    } finally { S.loading = false; }
  }

  function status(kind, when, msg) {
    const el = $("hv-save");
    if (!el) return;
    el.className = "hv-save " + kind;
    if (kind === "loading") el.textContent = "Loading…";
    else if (kind === "saving") el.textContent = "Saving…";
    else if (kind === "error") { el.innerHTML = `Not saved: ${esc(msg)} <button id="hv-save-retry">Retry</button>`; $("hv-save-retry").onclick = saveNow; }
    else el.textContent = "Saved" + (when ? " · " + new Date(when).toLocaleTimeString([], { hour: "numeric", minute: "2-digit" }) : "");
  }

  // ---------- editing ----------
  function snapshot() { S.undo.push(JSON.stringify({ slots: S.hive.slots, size: size() })); if (S.undo.length > 60) S.undo.shift(); }
  const size = () => Math.min(50, Math.max(1, (S.hive && S.hive.size) || 50)); // unlocked slots
  function changed(pop) { renderAll(pop); scheduleSave(); }
  function scheduleSave() { status("saving"); clearTimeout(S.saveT); S.saveT = setTimeout(saveNow, 350); }
  async function saveNow() {
    clearTimeout(S.saveT);
    S.saveT = null;
    const id = S.hive.id;
    try {
      const saved = await backend().HiveSave(S.hive);
      if (S.hive.id === id) S.hive.updated = saved.updated;
      S.list = await backend().HiveList();
      renderHiveSelect();
      status("saved", saved.updated);
    } catch (e) { status("error", null, e); }
  }
  async function flush() { if (S.saveT) await saveNow(); }

  function place(slot, bee) {
    snapshot();
    const old = S.hive.slots[slot];
    S.hive.slots[slot] = { bee, level: old.bee ? old.level : 1, gifted: false };
    S.sel = slot;
    changed(slot);
  }
  function remove(slot) {
    if (!S.hive.slots[slot].bee) return;
    snapshot();
    S.hive.slots[slot] = {};
    changed();
  }
  function move(from, to) {
    if (from === to) return;
    snapshot();
    const s = S.hive.slots;
    [s[from], s[to]] = [s[to], s[from]];
    S.sel = to;
    changed(to);
  }
  function edit(slot, patch) {
    snapshot();
    Object.assign(S.hive.slots[slot], patch);
    if (!S.hive.slots[slot].mutation) delete S.hive.slots[slot].mutation;
    if (!S.hive.slots[slot].beequip) delete S.hive.slots[slot].beequip;
    changed();
  }
  function undo() {
    if (!S.undo.length) return;
    const u = JSON.parse(S.undo.pop());
    if (Array.isArray(u)) S.hive.slots = u; else { S.hive.slots = u.slots; S.hive.size = u.size; }
    if (S.sel != null && (S.sel >= size() || !S.hive.slots[S.sel].bee)) S.sel = null;
    renderAll();
    scheduleSave();
  }

  // ---------- hive size (unlocked slots, 1-50) ----------
  async function setSize(n) {
    n = Math.min(50, Math.max(1, Math.round(n)));
    if (n === size()) return;
    const lost = S.hive.slots.slice(n, size()).filter((s) => s.bee);
    if (lost.length) {
      const names = lost.map((s) => s.bee + " Bee");
      const ok = await ask({ title: `Remove ${size() - n === 1 ? "slot " + size() : "slots " + (n + 1) + "–" + size()}?`, text: `${names.slice(0, 3).join(", ")}${names.length > 3 ? ` and ${names.length - 3} more` : ""} will be taken out. Ctrl+Z undoes it.`, ok: "Remove", danger: true });
      if (!ok) return;
    }
    snapshot();
    for (let i = n; i < 50; i++) S.hive.slots[i] = {};
    S.hive.size = n;
    S.multi = new Set([...S.multi].filter((i) => i < n));
    if (S.sel != null && S.sel >= n) S.sel = null;
    changed();
    layoutHive();
  }

  // ---------- render ----------
  function counts() {
    const by = {}; let total = 0, gifted = 0, lv = 0;
    for (const s of S.hive.slots) if (s.bee) { total++; by[s.bee] = (by[s.bee] || 0) + 1; if (s.gifted) gifted++; lv += s.level || 1; }
    return { by, total, gifted, avg: total ? lv / total : 0 };
  }
  function renderAll(pop) {
    const c = counts();
    renderList(c);
    renderHive(pop);
    renderSide(c);
    renderHiveSelect();
    layoutHive();
    $("hv-pickbar").hidden = !S.picking;
    $("hv-total").textContent = `${c.total}/${size()}`;
    $("hv-size").textContent = size() + (size() === 1 ? " slot" : " slots");
    $("hv-size-minus").disabled = size() <= 1;
    $("hv-size-plus").disabled = size() >= 50;
    $("hv-count").textContent = c.total;
    $("hv-gifted").textContent = c.gifted;
    renderArt();
    $("hv-undo").disabled = !S.undo.length;
    const b = $("hv-brush");
    b.hidden = !S.brush;
    if (S.brush) b.querySelector("b").textContent = S.brush + " Bee";
  }

  function tile(name, cls = "") {
    const k = kind(name), ic = iconFor(name);
    return ic ? `<span class="btile ${cls}"><img src="${esc(ic)}" alt=""></span>`
      : `<span class="btile na ${cls}" title="No art for ${esc(name)} Bee yet">${initials(name)}</span>`;
  }

  function buildChips() {
    const sel = $("hv-rar");
    sel.innerHTML = ["all", ...S.cat.rarities].map((r) => `<option value="${r}">${r === "all" ? "All" : RAR[r]}</option>`).join("");
    sel.value = S.rar;
    sel.onchange = () => { S.rar = sel.value; renderList(counts()); };
  }

  function renderList(c) {
    const q = S.q.trim().toLowerCase();
    let html = "";
    for (const r of S.cat.rarities) {
      if (S.rar !== "all" && S.rar !== r) continue;
      const bees = S.cat.bees.filter((b) => b.rarity === r && (!q || b.name.toLowerCase().includes(q)));
      if (!bees.length) continue;
      const n = bees.reduce((t, b) => t + (c.by[b.name] || 0), 0);
      html += `<div class="hv-grp"><div class="hv-gh r-${r}"><span>${RAR[r]}</span><em>${n}</em></div>` +
        bees.map((b) => `<div class="hv-bee ${S.brush === b.name ? "on" : ""} ${c.by[b.name] ? "" : "zero"}" data-bee="${b.name}" title="Click to place ${b.name} Bee on empty slots, or drag onto the hive">
          ${tile(b.name)}<span class="nm">${b.name}</span><span class="qty">${c.by[b.name] ? "×" + c.by[b.name] : "0"}</span></div>`).join("") + "</div>";
    }
    $("hv-list").innerHTML = html || `<div class="hv-none">No bees match “${esc(S.q)}”.</div>`;
    $("hv-list").querySelectorAll(".hv-bee").forEach((el) => el.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      const name = el.dataset.bee, empties = S.hive.slots.map((x, k) => (x.bee || k >= size() ? -1 : k)).filter((k) => k >= 0), mine = S.hive.slots.map((x, k) => (x.bee === name ? k : -1)).filter((k) => k >= 0);
      menu(e.clientX, e.clientY, [
        { label: S.brush === name ? "Stop placing" : `Place ${name} Bee on clicks`, act: () => { S.brush = S.brush === name ? null : name; renderAll(); } },
        { label: `Fill all ${empties.length} empty slots`, act: () => bulk(empties, (s, i) => (S.hive.slots[i] = { bee: name, level: 1, gifted: false })), off: !empties.length },
        { sep: true },
        { label: `Select all ${name} Bees (${mine.length})`, act: () => selectWhere((x) => x.bee === name), off: !mine.length },
        { label: `Remove all ${name} Bees`, danger: true, act: () => { bulk(mine, (s, i) => (S.hive.slots[i] = {})); S.multi.clear(); renderAll(); }, off: !mine.length },
      ]);
    }));
    $("hv-list").querySelectorAll(".hv-bee").forEach((el) => dragSource(el, () => ({ bee: el.dataset.bee }), () => { S.brush = S.brush === el.dataset.bee ? null : el.dataset.bee; renderAll(); }));
  }

  // honeycomb geometry. Vertical (as in game): flat-top hexes, 5 columns, slot 1 bottom-left.
  // Horizontal: the same comb mirrored across its diagonal (pointy-top hexes, 5-high columns filling left to right,
  // slot 1 still bottom-left) so it fills wide windows. Cell contents are never rotated, so icons stay upright.
  const R = 50, HW = 2 * R, HH = Math.sqrt(3) * R;
  const hexPts = (r, rot = 0) => [0, 60, 120, 180, 240, 300].map((a) => `${(r * Math.cos(((a + rot) * Math.PI) / 180)).toFixed(2)},${(r * Math.sin(((a + rot) * Math.PI) / 180)).toFixed(2)}`).join(" ");
  const shown = () => Math.min(50, size() + (size() < 50 ? 1 : 0)); // unlocked slots + the "add slot" cell
  const dims = () => { const cols = S.cat.cols, rows = Math.max(1, Math.ceil(shown() / cols)); return [HW + (cols - 1) * 0.75 * HW, HH * (rows + 0.5)]; };
  function cellPos(i) {
    const cols = S.cat.cols, c = i % cols, r = Math.floor(i / cols), [W, H] = dims();
    const x = R + c * 0.75 * HW, y = H - HH / 2 - r * HH - (c % 2 ? HH / 2 : 0);
    return S.orient === "horizontal" ? [H - y, W - x] : [x, y];
  }
  // pick orientation + pixel size from the space available; zoom multiplies on top
  S.zoom = 1;
  function layoutHive() {
    const box = document.querySelector(".hv-comb"), svg = $("hv-svg");
    if (!box || !svg || !S.cat || !box.clientWidth) return;
    const cw = box.clientWidth - 28, ch = box.clientHeight - 28, [W, H] = dims();
    const fitV = Math.min(cw / (W + 12), ch / (H + 12)), fitH = Math.min(cw / (H + 12), ch / (W + 12));
    const pref = (typeof cfg !== "undefined" && cfg && cfg.settings.hive_orient) === "horizontal" ? "horizontal" : "vertical"; // upright like the game unless you pick sideways
    const orient = pref;
    const fit = orient === "horizontal" ? fitH : fitV;
    if (orient !== S.orient) { S.orient = orient; renderHive(); }
    const [vw, vh] = orient === "horizontal" ? [H + 12, W + 12] : [W + 12, H + 12];
    svg.style.width = Math.floor(vw * fit * S.zoom) + "px";
    svg.style.height = Math.floor(vh * fit * S.zoom) + "px";
    $("hv-zoom-v").textContent = Math.round(S.zoom * 100) + "%";
    $("hv-zoom-o").title = "Layout: " + (orient === "vertical" ? "upright" : "sideways") + " — click to change";
    $("hv-zoom-o").dataset.o = orient;
  }
  function setZoom(z, anchor) {
    const box = document.querySelector(".hv-comb"), old = S.zoom;
    S.zoom = Math.min(3, Math.max(0.6, Math.round(z * 100) / 100));
    const ax = anchor ? anchor[0] : box.clientWidth / 2, ay = anchor ? anchor[1] : box.clientHeight / 2;
    const fx = (box.scrollLeft + ax) / Math.max(1, box.scrollWidth), fy = (box.scrollTop + ay) / Math.max(1, box.scrollHeight);
    layoutHive();
    if (old !== S.zoom) { box.scrollLeft = fx * box.scrollWidth - ax; box.scrollTop = fy * box.scrollHeight - ay; }
  }
  // Each icon is drawn a bit smaller in the middle of its cell, and the rest of the cell continues
  // the icon's own edges outwards (every edge pixel is stretched to the cell's border), so split or
  // shaded backgrounds like Precise's carry on correctly. Built once per icon on a canvas.
  const PAD = 208, ICPX = 96; // padded canvas size, and the icon's size inside it
  const padded = new Map();
  // bees whose cell background should be one of the icon's own colours rather than its edge colour
  const SOFT = new Set(); // two-colour icons that keep the blended, faded-edge cell
  const SPLIT = new Set(["Precise"]); // icons split into two colours down the middle: so is the cell, with a hard line
  const ICON_SCALE = { Vector: 0.8 }; // icons drawn smaller in their cell
  const BG_PICK = {
    Vector: (r, g, b) => Math.min(r, g, b) > 200 && Math.max(r, g, b) - Math.min(r, g, b) < 30, // white
    Photon: (r, g, b) => r > 180 && g > 170 && b < 120 && Math.abs(r - g) < 60,                 // yellow
    Tabby: (r, g, b) => r > 180 && g > 90 && g < 190 && b < 110 && r - g > 40,                  // orange
    Crimson: (r, g, b) => r > 150 && g < 90 && b < 100,                                         // red
    Cobalt: (r, g, b) => b > 150 && r < 90 && g < 120,                                          // blue
  };
  let padRedraw = 0;
  function paddedFor(url) {
    if (padded.has(url)) return padded.get(url);
    padded.set(url, "");
    const img = new Image();
    img.onload = () => {
      try {
        // 1. the icon at its final size, to read its colours from
        const ic = document.createElement("canvas");
        ic.width = ic.height = ICPX;
        const ig = ic.getContext("2d", { willReadFrequently: true });
        ig.imageSmoothingQuality = "high";
        ig.drawImage(img, 0, 0, ICPX, ICPX);
        const src = ig.getImageData(0, 0, ICPX, ICPX).data;
        const px = (x, y) => { const i = (y * ICPX + x) * 4; return [src[i], src[i + 1], src[i + 2]]; };
        const name = (url.split("/").pop() || "").replace(/\.png$/i, "");
        let c;
        if (SOFT.has(name)) {
        // 2. the background colour at each corner: the most common colour in a band just inside the
        //    icon's edge around that corner. Counting (not stretching edge pixels outward) means
        //    stripes, hair and other details at the edge can't smear into streaks.
        const IN = 3, BAND = 8, half = ICPX >> 1;
        const corner = (cx, cy) => { // cx, cy: 0 = left/top half, 1 = right/bottom half
          const buckets = new Map();
          const add = (x, y) => {
            const [r, gg, b] = px(x, y), key = (r >> 4) << 8 | (gg >> 4) << 4 | (b >> 4);
            const e = buckets.get(key) || [0, 0, 0, 0];
            e[0]++; e[1] += r; e[2] += gg; e[3] += b; buckets.set(key, e);
          };
          const xs = cx ? [half, ICPX] : [0, half], ys = cy ? [half, ICPX] : [0, half];
          for (let x = xs[0]; x < xs[1]; x++) for (let k = IN; k < IN + BAND; k++) add(x, cy ? ICPX - 1 - k : k);
          for (let y = ys[0]; y < ys[1]; y++) for (let k = IN; k < IN + BAND; k++) add(cx ? ICPX - 1 - k : k, y);
          let best = null;
          for (const e of buckets.values()) if (!best || e[0] > best[0]) best = e;
          return [best[1] / best[0], best[2] / best[0], best[3] / best[0]];
        };
        const TL = corner(0, 0), TR = corner(1, 0), BL = corner(0, 1), BR = corner(1, 1);
        // 3. fill the cell with the four corner colours blended smoothly (flat in the middle of each side)
        c = document.createElement("canvas");
        c.width = c.height = PAD;
        const g = c.getContext("2d", { willReadFrequently: true });
        const o = (PAD - ICPX) / 2;
        const id = g.createImageData(PAD, PAD), d = id.data;
        const ease = (t) => { t = Math.min(1, Math.max(0, (t - 0.3) / 0.4)); return t * t * (3 - 2 * t); };
        for (let y = 0; y < PAD; y++) {
          const v = ease(y / (PAD - 1));
          for (let x = 0; x < PAD; x++) {
            const u = ease(x / (PAD - 1)), i = (y * PAD + x) * 4;
            for (let k = 0; k < 3; k++) {
              const top = TL[k] + (TR[k] - TL[k]) * u, bot = BL[k] + (BR[k] - BL[k]) * u;
              d[i + k] = top + (bot - top) * v;
            }
            d[i + 3] = 255;
          }
        }
        g.putImageData(id, 0, 0);
        // 4. the icon on top, its outer few pixels faded so no square edge shows
        const fade = ig.getImageData(0, 0, ICPX, ICPX), fd = fade.data, F = 9;
        for (let y = 0; y < ICPX; y++) for (let x = 0; x < ICPX; x++) {
          const e = Math.min(x, y, ICPX - 1 - x, ICPX - 1 - y);
          if (e < F) fd[(y * ICPX + x) * 4 + 3] = Math.round(255 * Math.max(0, e - 1) / (F - 1));
        }
        ig.putImageData(fade, 0, 0);
        g.drawImage(ic, o, o);
        } else {
        // 2. one solid background colour for the whole cell: the most common colour in a band just
        //    inside the icon's edge. A few bees whose edge colour isn't their real background name it
        //    instead, and the most common pixel of that colour anywhere in the icon is used.
        const IN = 3, BAND = 8;
        const buckets = new Map(), only = BG_PICK[name];
        const add = (x, y) => {
          const [r, gg, b] = px(x, y);
          if (only && !only(r, gg, b)) return;
          const key = (r >> 4) << 8 | (gg >> 4) << 4 | (b >> 4), e = buckets.get(key) || [0, 0, 0, 0];
          e[0]++; e[1] += r; e[2] += gg; e[3] += b; buckets.set(key, e);
        };
        if (only) { for (let y = 0; y < ICPX; y++) for (let x = 0; x < ICPX; x++) add(x, y); }
        else for (let t = 0; t < ICPX; t++) for (let k = IN; k < IN + BAND; k++) { add(t, k); add(t, ICPX - 1 - k); add(k, t); add(ICPX - 1 - k, t); }
        let best = null;
        for (const e of buckets.values()) if (!best || e[0] > best[0]) best = e;
        if (!best) throw new Error("no background colour");
        const bg = `rgb(${Math.round(best[1] / best[0])},${Math.round(best[2] / best[0])},${Math.round(best[3] / best[0])})`;
        // 3. fill the cell with it, then the icon on top as-is (no fading), minus its outer few
        //    pixels, which are often a darker rim that would show as a square outline
        c = document.createElement("canvas");
        c.width = c.height = PAD;
        const g = c.getContext("2d");
        const o = (PAD - ICPX) / 2;
        g.fillStyle = bg; g.fillRect(0, 0, PAD, PAD);
        if (SPLIT.has(name)) {
          const sideColour = (xAt) => { // most common colour in a band along one side
            const m = new Map(); let top = null;
            for (let y = 0; y < ICPX; y++) for (let k = IN; k < IN + BAND; k++) {
              const [r, gg, b] = px(xAt(k), y), key = (r >> 4) << 8 | (gg >> 4) << 4 | (b >> 4), e = m.get(key) || [0, 0, 0, 0];
              e[0]++; e[1] += r; e[2] += gg; e[3] += b; m.set(key, e);
              if (!top || e[0] > top[0]) top = e;
            }
            return `rgb(${Math.round(top[1] / top[0])},${Math.round(top[2] / top[0])},${Math.round(top[3] / top[0])})`;
          };
          g.fillStyle = sideColour((k) => k); g.fillRect(0, 0, PAD / 2, PAD);
          g.fillStyle = sideColour((k) => ICPX - 1 - k); g.fillRect(PAD / 2, 0, PAD / 2, PAD);
        }
        const sz = (ICPX - 2 * IN) * (ICON_SCALE[name] || 1), at = (PAD - sz) / 2;
        g.drawImage(ic, IN, IN, ICPX - 2 * IN, ICPX - 2 * IN, at, at, sz, sz);
        }
        padded.set(url, c.toDataURL("image/png"));
      } catch (e) { /* draw the plain icon instead */ }
      clearTimeout(padRedraw);
      padRedraw = setTimeout(() => renderHive(), 30);
    };
    img.src = url;
    return "";
  }
  window.LuneHivePad = (url) => paddedFor(url); // for tests: the cell image for an icon ("" until ready)

  function renderHive(pop) {
    if (!S.orient) S.orient = "vertical";
    const [W0, H0] = dims(), [W, H] = S.orient === "horizontal" ? [H0, W0] : [W0, H0], rot = S.orient === "horizontal" ? 30 : 0;
    const svg = $("hv-svg");
    svg.setAttribute("viewBox", `-6 -6 ${W + 12} ${H + 12}`);
    const outer = hexPts(R * 0.95, rot), inner = hexPts(R * 0.8, rot);
    const IC = 60, ICY = -34; // icon size and top, in cell units (R = 50)
    let html = `<defs><clipPath id="hv-clip"><rect x="${-IC / 2}" y="${ICY}" width="${IC}" height="${IC}"/></clipPath><clipPath id="hv-hex"><polygon points="${outer}"/></clipPath></defs>`;
    S.hive.slots.forEach((s, i) => {
      if (i >= size()) return;
      const [x, y] = cellPos(i);
      const k = s.bee && kind(s.bee), ic = s.bee && iconFor(s.bee);
      const cls = ["cell", s.bee ? "full" : "empty", s.gifted ? "gifted" : "", S.sel === i ? "sel" : "", S.multi.has(i) ? "multi" : "", pop === i ? "pop" : "",
        S.brush && s.bee && s.bee !== S.brush ? "dim" : "", S.brush && s.bee === S.brush ? "match" : ""].join(" ");
      html += `<g class="${cls}" data-slot="${i}" transform="translate(${x.toFixed(2)},${y.toFixed(2)})"><g class="in">`;
      html += `<polygon class="hx" points="${outer}"/>`;
      if (!s.bee) html += `<text class="num">${i + 1}</text><text class="plus">+</text>`;
      else {
        const pad = ic ? paddedFor(ic) : "", PW = IC * PAD / ICPX;
        html += ic ? (pad ? `<image href="${pad}" x="${-PW / 2}" y="${ICY + IC / 2 - PW / 2}" width="${PW}" height="${PW}" clip-path="url(#hv-hex)"/>`
          : `<polygon class="bg" points="${outer}"/><image href="${esc(ic)}" x="${-IC / 2}" y="${ICY}" width="${IC}" height="${IC}" clip-path="url(#hv-clip)"/>`)
          : `<polygon class="na" points="${inner}"/><text class="ini">${initials(s.bee)}</text>`;
        html += `<g class="lv"><rect x="-15" y="21" width="30" height="16" rx="8"/><text y="32.5">${s.level || 1}</text></g>`;
        if (s.mutation) html += `<circle class="mut" cx="27" cy="-24" r="6"><title>${esc(s.mutation)}</title></circle>`;
        if (s.beequip) html += `<rect class="eq" x="-33" y="-30" width="12" height="12" rx="3"><title>${esc(s.beequip)}</title></rect>`;
      }
      html += `<title>Slot ${i + 1}${s.bee ? " · " + s.bee + " Bee · Lv " + (s.level || 1) + (s.gifted ? " · Gifted" : "") : " · empty"}</title></g></g>`;
    });
    if (size() < 50) { // ghost cell to unlock the next slot
      const [x, y] = cellPos(size());
      html += `<g class="cell addslot" id="hv-addslot" transform="translate(${x.toFixed(2)},${y.toFixed(2)})"><g class="in"><polygon class="hx" points="${outer}"/><text class="plus">+</text><title>Add slot ${size() + 1}</title></g></g>`;
    }
    svg.innerHTML = html;
    const add = $("hv-addslot");
    if (add) add.onclick = () => setSize(size() + 1);
    svg.querySelectorAll(".cell:not(.addslot)").forEach((g) => {
      const i = +g.dataset.slot;
      dragSource(g, () => (S.hive.slots[i].bee ? { from: i } : null), (e) => clickCell(i, e));
      g.addEventListener("contextmenu", (e) => { e.preventDefault(); cellMenu(i, e); });
    });
  }
  function clickCell(i, e) {
    const s = S.hive.slots[i];
    if (e && (e.ctrlKey || e.metaKey || e.shiftKey || S.picking)) { // multi-select bees
      if (!s.bee) return;
      if (S.sel != null && !S.multi.size) S.multi.add(S.sel);
      if (e.shiftKey && S.last != null) { const [a, b] = [Math.min(S.last, i), Math.max(S.last, i)]; for (let k = a; k <= b; k++) if (S.hive.slots[k].bee) S.multi.add(k); }
      else if (S.multi.has(i)) S.multi.delete(i); else S.multi.add(i);
      S.last = i; S.sel = null;
      if (S.multi.size === 1) { S.sel = [...S.multi][0]; S.multi.clear(); }
      return renderAll();
    }
    S.multi.clear(); S.last = i;
    if (!s.bee && S.brush) return place(i, S.brush);
    if (!s.bee) return picker(i);
    S.sel = S.sel === i ? null : i;
    renderAll();
  }

  function renderSide(c) {
    const box = $("hv-side");
    if (S.multi.size > 1) return renderBulk(box);
    const i = S.sel, s = i != null ? S.hive.slots[i] : null;
    if (!s || !s.bee) {
      S.sel = null;
      const col = { red: 0, blue: 0, white: 0 }, rar = {};
      for (const sl of S.hive.slots) if (sl.bee) { const k = kind(sl.bee); col[k.color]++; rar[k.rarity] = (rar[k.rarity] || 0) + 1; }
      const bar = c.total ? Object.entries(col).filter(([, n]) => n).map(([k, n]) => `<i class="c-${k}" style="flex:${n}" title="${COLORS[k]}: ${n}"></i>`).join("") : '<i class="c-none" style="flex:1"></i>';
      box.innerHTML = `<div class="hv-sum">
        <div class="hv-k"><span>Bees</span><b>${c.total}<small>/${size()}</small></b></div>
        <div class="hv-k gold"><span>Gifted</span><b>${c.gifted}</b></div>
        <div class="hv-k"><span>Avg level</span><b>${c.total ? c.avg.toFixed(1) : "—"}</b></div>
        <div class="hv-k"><span>Empty</span><b>${size() - c.total}</b></div></div>
        <div class="label">Colors</div><div class="hv-bar">${bar}</div>
        <div class="hv-legend">${Object.entries(col).map(([k, n]) => `<span><i class="c-${k}"></i>${COLORS[k]} ${n}</span>`).join("")}</div>
        <div class="label">Rarity</div><div class="hv-rows">${S.cat.rarities.map((r) => `<div><span class="r-${r}">${RAR[r]}</span><b>${rar[r] || 0}</b></div>`).join("")}</div>
        <div class="hv-tip">${c.total ? "Click a bee to edit it. Drag bees to rearrange." : "Click an empty slot to add a bee, or pick one on the left and click slots to fill them fast."}</div>`;
      return;
    }
    const k = kind(s.bee), ic = iconFor(s.bee);
    const opt = (list, v) => `<option value="">None</option>` + list.map((m) => `<option ${m === v ? "selected" : ""}>${esc(m)}</option>`).join("");
    box.innerHTML = `<div class="hv-insp">
      <div class="hv-ih"><div class="hv-big ${s.gifted ? "gifted" : ""}">${tile(s.bee, "big")}</div>
        <div class="grow"><b>${s.bee} Bee</b><span class="tags"><em class="r-${k.rarity}">${RAR[k.rarity]}</em><em><i class="cdot c-${k.color}"></i>${COLORS[k.color]}</em><em>Slot ${i + 1}</em></span></div>
        <button class="winbtn" id="hv-x" title="Close (Esc)"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>
      ${ic ? "" : `<div class="hv-noart">No icon for ${s.bee} Bee. Add ${s.bee}.png to the custom icons folder.</div>`}
      <div class="hv-f"><span>Level</span><div class="hv-lv"><button id="hv-lvm">−</button><input type="number" id="hv-lvn" min="1" max="25" value="${s.level || 1}"><button id="hv-lvp">+</button></div></div>
      <input type="range" id="hv-lvr" min="1" max="25" value="${s.level || 1}">
      <div class="hv-f"><span>Gifted</span><label class="tg"><input type="checkbox" id="hv-gift" ${s.gifted ? "checked" : ""}><span></span></label></div>
      <div class="hv-f col"><span>Mutation</span><select id="hv-mut">${opt(S.cat.mutations, s.mutation)}</select></div>
      <div class="hv-f col"><span>Beequip</span><select id="hv-eq">${opt(S.cat.beequips, s.beequip)}</select></div>
      <div class="hv-acts"><button class="btn" id="hv-rep">Replace</button><button class="btn danger" id="hv-rm">Remove</button></div></div>`;
    const setLv = (v) => { v = Math.max(1, Math.min(25, parseInt(v, 10) || 1)); if (v !== (s.level || 1)) edit(i, { level: v }); else renderSide(counts()); };
    $("hv-x").onclick = () => { S.sel = null; renderAll(); };
    $("hv-lvm").onclick = () => setLv((s.level || 1) - 1);
    $("hv-lvp").onclick = () => setLv((s.level || 1) + 1);
    $("hv-lvn").onchange = (e) => setLv(e.target.value);
    $("hv-lvr").oninput = (e) => { $("hv-lvn").value = e.target.value; };
    $("hv-lvr").onchange = (e) => setLv(e.target.value);
    $("hv-gift").onchange = (e) => edit(i, { gifted: e.target.checked });
    $("hv-mut").onchange = (e) => edit(i, { mutation: e.target.value });
    $("hv-eq").onchange = (e) => edit(i, { beequip: e.target.value });
    $("hv-rep").onclick = () => picker(i);
    $("hv-rm").onclick = () => remove(i);
  }

  // ---------- bulk editing (multi-select + right-click) ----------
  const targets = () => [...S.multi].filter((i) => S.hive.slots[i].bee).sort((a, b) => a - b);
  function bulk(slots, fn) {
    if (!slots.length) return;
    snapshot();
    for (const i of slots) fn(S.hive.slots[i], i);
    for (const i of slots) { const s = S.hive.slots[i]; if (s.bee) { if (!s.mutation) delete s.mutation; if (!s.beequip) delete s.beequip; } }
    S.multi = new Set([...S.multi].filter((i) => S.hive.slots[i].bee));
    if (S.sel != null && !S.hive.slots[S.sel].bee) S.sel = null;
    changed();
  }
  async function askLevel(slots) {
    const v = await ask({ title: `Set level for ${slots.length} bee${slots.length > 1 ? "s" : ""}`, value: String(S.hive.slots[slots[0]].level || 1), ok: "Set level" });
    const n = parseInt(v, 10);
    if (n >= 1 && n <= 25) bulk(slots, (s) => (s.level = n)); else if (v) toast("Level must be 1–25", true);
  }
  function pickFrom(title, list, slots, key) {
    const m = modal(`<b class="hv-dt">${esc(title)}</b><div class="hv-opts">${["None", ...list].map((o) => `<button data-v="${o === "None" ? "" : esc(o)}">${esc(o)}</button>`).join("")}</div>`);
    m.querySelectorAll("[data-v]").forEach((b) => (b.onclick = () => { m.close(); bulk(slots, (s) => (s[key] = b.dataset.v)); }));
  }
  function bulkActions(slots) {
    const n = slots.length, ss = slots.map((i) => S.hive.slots[i]), lbl = n > 1 ? ` (${n})` : "";
    return [
      { label: "Make gifted" + lbl, act: () => bulk(slots, (s) => (s.gifted = true)), off: ss.every((s) => s.gifted) },
      { label: "Make not gifted" + lbl, act: () => bulk(slots, (s) => (s.gifted = false)), off: ss.every((s) => !s.gifted) },
      { label: "Set level…", act: () => askLevel(slots) },
      { label: "Level +1", act: () => bulk(slots, (s) => (s.level = Math.min(25, (s.level || 1) + 1))), off: ss.every((s) => (s.level || 1) >= 25) },
      { label: "Level −1", act: () => bulk(slots, (s) => (s.level = Math.max(1, (s.level || 1) - 1))), off: ss.every((s) => (s.level || 1) <= 1) },
      { label: "Set mutation…", act: () => pickFrom(`Mutation for ${n} bee${n > 1 ? "s" : ""}`, S.cat.mutations, slots, "mutation") },
      { label: "Set beequip…", act: () => pickFrom(`Beequip for ${n} bee${n > 1 ? "s" : ""}`, S.cat.beequips, slots, "beequip") },
      { label: "Clear mutation & beequip", act: () => bulk(slots, (s) => { s.mutation = ""; s.beequip = ""; }), off: ss.every((s) => !s.mutation && !s.beequip) },
      { sep: true },
      { label: "Remove" + lbl, danger: true, act: () => { bulk(slots, (s, i) => (S.hive.slots[i] = {})); S.multi.clear(); renderAll(); } },
    ];
  }
  function setPicking(on, start) {
    S.picking = on;
    if (on && start != null && S.hive.slots[start].bee) { if (S.sel != null && S.sel !== start) S.multi.add(S.sel); S.multi.add(start); S.sel = null; if (S.multi.size === 1) { S.sel = start; S.multi.clear(); } }
    renderAll();
  }
  function selectWhere(f) { S.multi = new Set(S.hive.slots.map((s, i) => (s.bee && f(s) ? i : -1)).filter((i) => i >= 0)); S.sel = null; if (S.multi.size === 1) { S.sel = [...S.multi][0]; S.multi.clear(); } renderAll(); }
  function cellMenu(i, e) {
    const s = S.hive.slots[i];
    if (!s.bee) {
      const empties = S.hive.slots.map((x, k) => (x.bee || k >= size() ? -1 : k)).filter((k) => k >= 0);
      return menu(e.clientX, e.clientY, [
        { label: "Add bee…", act: () => picker(i) },
        S.brush && { label: `Place ${S.brush} Bee`, act: () => place(i, S.brush) },
        { label: `Fill all ${empties.length} empty slots…`, act: () => fillPicker(empties) },
        { label: S.picking ? "Stop selecting" : "Select multiple…", act: () => setPicking(!S.picking) },
      ]);
    }
    if (!S.multi.has(i)) { S.multi.clear(); S.sel = i; renderAll(); }
    const slots = S.multi.size > 1 ? targets() : [i];
    menu(e.clientX, e.clientY, [
      ...(slots.length === 1 ? [{ label: "Edit", act: () => { S.sel = i; renderAll(); } }, { label: "Replace…", act: () => picker(i) }, { sep: true }] : [{ head: `${slots.length} bees selected` }]),
      ...bulkActions(slots),
      { sep: true },
      { label: `Select all ${s.bee} Bees`, act: () => selectWhere((x) => x.bee === s.bee) },
      { label: "Select all gifted", act: () => selectWhere((x) => x.gifted) },
      { label: S.picking ? "Stop selecting" : "Select multiple…", act: () => setPicking(!S.picking, i) },
      { label: "Select all bees", act: () => selectWhere(() => true) },
      S.multi.size > 1 && { label: "Clear selection", act: () => { S.multi.clear(); renderAll(); } },
    ]);
  }
  function fillPicker(slots) {
    const m = modal(`<div class="hv-pk"><div class="hv-pkh"><b>Fill ${slots.length} empty slots with…</b><input type="text" id="pk-q" placeholder="Search bees…"></div><div class="hv-pkb"><div class="hv-pkg">${S.cat.bees.map((b) => `<button data-bee="${b.name}">${tile(b.name)}<span>${b.name}</span></button>`).join("")}</div></div></div>`, "wide");
    m.querySelector("#pk-q").oninput = (e) => m.querySelectorAll("[data-bee]").forEach((b) => (b.hidden = !b.dataset.bee.toLowerCase().includes(e.target.value.toLowerCase())));
    m.querySelectorAll("[data-bee]").forEach((b) => (b.onclick = () => { m.close(); bulk(slots, (s, i) => (S.hive.slots[i] = { bee: b.dataset.bee, level: 1, gifted: false })); }));
    setTimeout(() => m.querySelector("#pk-q").focus(), 30);
  }
  function renderBulk(box) {
    const slots = targets(), ss = slots.map((i) => S.hive.slots[i]);
    const names = {}; ss.forEach((s) => (names[s.bee] = (names[s.bee] || 0) + 1));
    box.innerHTML = `<div class="hv-ih"><div class="grow"><b>${slots.length} bees selected</b><span class="tags"><em>${Object.entries(names).map(([k, v]) => `${v}× ${esc(k)}`).join(", ")}</em></span></div>
      <button class="winbtn" id="hv-x" title="Clear (Esc)"><svg viewBox="0 0 24 24"><path d="M7 7l10 10M17 7L7 17"/></svg></button></div>
      <div class="hv-bulk">${bulkActions(slots).filter((a) => !a.sep).map((a, k) => `<button class="btn ${a.danger ? "danger" : ""}" data-k="${k}" ${a.off ? "disabled" : ""}>${esc(a.label.replace(/ \(\d+\)$/, ""))}</button>`).join("")}</div>
      <div class="hv-tip">Ctrl+click adds or removes a bee. Shift+click selects a range. Right-click → “Select multiple” lets you pick with plain clicks.</div>`;
    const acts = bulkActions(slots).filter((a) => !a.sep);
    box.querySelectorAll("[data-k]").forEach((b) => (b.onclick = () => acts[+b.dataset.k].act()));
    $("hv-x").onclick = () => { S.multi.clear(); renderAll(); };
  }

  function renderHiveSelect() {
    const sel = $("hv-pick");
    if (!S.list.some((m) => m.id === S.hive.id)) S.list.unshift({ id: S.hive.id, name: S.hive.name, bees: 0, gifted: 0 });
    const live = S.hive.slots.filter((x) => x.bee).length; // the open hive shows its live count, not the last saved one
    sel.innerHTML = S.list.map((m) => `<option value="${m.id}" ${m.id === S.hive.id ? "selected" : ""}>${esc(m.id === S.hive.id ? S.hive.name : m.name)}  ·  ${m.id === S.hive.id ? live : m.bees} bees</option>`).join("");
    $("hv-del").disabled = false;
  }

  // ---------- pointer drag (list → hive, hive → hive) ----------
  let drag = null, eatClick = false;
  function dragSource(el, payload, onClick) {
    el.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      const p = payload();
      drag = { p, x: e.clientX, y: e.clientY, on: false, el };
    });
    el.addEventListener("click", (e) => { if (eatClick) { eatClick = false; return; } onClick(e); });
  }
  window.addEventListener("pointermove", (e) => {
    if (!drag || !drag.p) return;
    if (!drag.on && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return;
    if (!drag.on) {
      drag.on = true;
      const name = drag.p.bee || S.hive.slots[drag.p.from].bee;
      drag.ghost = document.createElement("div");
      drag.ghost.className = "hv-ghost";
      drag.ghost.innerHTML = tile(name, "big");
      document.body.appendChild(drag.ghost);
      document.body.classList.add("hv-dragging");
    }
    const z = window.uiZoom ? window.uiZoom() : 1;
    drag.ghost.style.transform = `translate(${e.clientX / z - 28}px,${e.clientY / z - 28}px)`;
    document.querySelectorAll("#hv-svg .cell.over").forEach((c) => c.classList.remove("over"));
    const t = document.elementFromPoint(e.clientX, e.clientY)?.closest?.("#hv-svg .cell");
    if (t) t.classList.add("over");
  });
  window.addEventListener("pointerup", (e) => {
    if (!drag) return;
    const d = drag; drag = null;
    if (!d.on) return;
    eatClick = true; setTimeout(() => (eatClick = false), 0);
    d.ghost.remove();
    document.body.classList.remove("hv-dragging");
    const t = document.elementFromPoint(e.clientX, e.clientY)?.closest?.("#hv-svg .cell");
    document.querySelectorAll("#hv-svg .cell.over").forEach((c) => c.classList.remove("over"));
    if (!t) return;
    const to = +t.dataset.slot;
    if (d.p.bee) place(to, d.p.bee); else move(d.p.from, to);
  });

  // ---------- bee picker ----------
  function picker(slot) {
    const c = counts(), cur = S.hive.slots[slot].bee;
    const m = modal(`<div class="hv-pk"><div class="hv-pkh"><b>${cur ? "Replace " + cur + " Bee" : "Add a bee"} · slot ${slot + 1}</b>
      <input type="text" id="pk-q" placeholder="Search bees…" autocomplete="off"></div><div class="hv-pkb" id="pk-b"></div></div>`, "wide");
    const draw = () => {
      const q = m.querySelector("#pk-q").value.trim().toLowerCase();
      m.querySelector("#pk-b").innerHTML = S.cat.rarities.map((r) => {
        const bees = S.cat.bees.filter((b) => b.rarity === r && (!q || b.name.toLowerCase().includes(q)));
        return bees.length ? `<div class="hv-gh r-${r}"><span>${RAR[r]}</span></div><div class="hv-pkg">` + bees.map((b) =>
          `<button data-bee="${b.name}" class="${b.name === cur ? "cur" : ""}">${tile(b.name)}<span>${b.name}</span>${c.by[b.name] ? `<em>×${c.by[b.name]}</em>` : ""}</button>`).join("") + "</div>" : "";
      }).join("") || `<div class="hv-none">No bees match.</div>`;
      m.querySelectorAll("[data-bee]").forEach((b) => (b.onclick = () => { m.close(); place(slot, b.dataset.bee); }));
    };
    m.querySelector("#pk-q").oninput = draw;
    m.querySelector("#pk-q").onkeydown = (e) => { if (e.key === "Enter") { const f = m.querySelector("[data-bee]"); if (f) f.click(); } };
    draw();
    setTimeout(() => m.querySelector("#pk-q").focus(), 30);
  }

  // ---------- dialogs ----------
  function modal(html, cls = "") {
    const wrap = document.createElement("div");
    wrap.className = "hv-modal";
    wrap.innerHTML = `<div class="hv-dlg ${cls}">${html}</div>`;
    document.body.appendChild(wrap);
    requestAnimationFrame(() => wrap.classList.add("show"));
    wrap.close = () => { wrap.classList.remove("show"); wrap.classList.add("closing"); if (wrap.contains(document.activeElement)) document.activeElement.blur(); setTimeout(() => wrap.remove(), 160); document.removeEventListener("keydown", key, true); };
    const key = (e) => { if (e.key === "Escape") { e.stopPropagation(); wrap.close(); } };
    document.addEventListener("keydown", key, true);
    wrap.addEventListener("pointerdown", (e) => { if (e.target === wrap) wrap.close(); });
    return wrap;
  }
  function ask({ title, text = "", value = null, ok = "OK", danger = false }) {
    return new Promise((res) => {
      const m = modal(`<b class="hv-dt">${esc(title)}</b>${text ? `<p>${esc(text)}</p>` : ""}${value !== null ? `<input type="text" id="dlg-in" maxlength="40" value="${esc(value)}">` : ""}
        <div class="hv-acts"><button class="btn" id="dlg-no">Cancel</button><button class="btn ${danger ? "danger solid" : "primary"}" id="dlg-ok">${esc(ok)}</button></div>`);
      const inp = m.querySelector("#dlg-in");
      const done = (v) => { m.close(); res(v); };
      m.querySelector("#dlg-no").onclick = () => done(null);
      m.querySelector("#dlg-ok").onclick = () => done(inp ? inp.value.trim() || null : true);
      if (inp) { setTimeout(() => { inp.focus(); inp.select(); }, 30); inp.onkeydown = (e) => e.key === "Enter" && m.querySelector("#dlg-ok").click(); }
      const obs = new MutationObserver(() => { if (!m.isConnected) { obs.disconnect(); res(null); } });
      obs.observe(document.body, { childList: true });
    });
  }
  // right-click menu: items = [{label, act, danger, off}, {sep:true}, {head:"..."}]; falsy entries are skipped
  function menu(x, y, items) {
    document.querySelectorAll(".lu-menu").forEach((m) => m.remove());
    const m = document.createElement("div");
    m.className = "lu-menu";
    const list = items.filter(Boolean);
    m.innerHTML = list.map((it, k) => it.sep ? "<hr>" : it.head ? `<div class="mh">${esc(it.head)}</div>` : `<button data-k="${k}" class="${it.danger ? "danger" : ""}" ${it.off ? "disabled" : ""}>${esc(it.label)}</button>`).join("");
    document.body.appendChild(m);
    const z = window.uiZoom ? window.uiZoom() : 1, r = m.getBoundingClientRect(); // rect is in screen px; style is in zoomed CSS px
    m.style.left = Math.max(4, Math.min(x, innerWidth - r.width - 6)) / z + "px";
    m.style.top = Math.max(4, Math.min(y, innerHeight - r.height - 6)) / z + "px";
    const close = () => { m.remove(); document.removeEventListener("pointerdown", out, true); document.removeEventListener("keydown", key, true); window.removeEventListener("blur", close); };
    const out = (e) => { if (!m.contains(e.target)) close(); };
    const key = (e) => { if (e.key === "Escape") { e.stopPropagation(); close(); } };
    setTimeout(() => { document.addEventListener("pointerdown", out, true); document.addEventListener("keydown", key, true); window.addEventListener("blur", close); }, 0);
    m.querySelectorAll("[data-k]").forEach((b) => (b.onclick = () => { close(); list[+b.dataset.k].act(); }));
    return m;
  }

  function toast(t, bad) {
    const el = document.createElement("div");
    el.className = "hv-toast" + (bad ? " bad" : "");
    el.textContent = t;
    document.body.appendChild(el);
    setTimeout(() => el.classList.add("show"), 10);
    setTimeout(() => { el.classList.remove("show"); setTimeout(() => el.remove(), 250); }, 2600);
  }

  // ---------- hive management ----------
  async function switchTo(fn) { // fn runs only after any pending edits are saved
    try {
      await flush();
      S.hive = await fn();
      S.sel = null; S.undo = [];
      S.list = await backend().HiveList();
      renderAll();
      status("saved", S.hive.updated);
    } catch (e) { toast("Couldn't do that: " + e, true); }
  }
  async function openFolder() { try { await backend().HiveOpenIconsFolder(); } catch (e) { toast(String(e), true); } }
  async function reloadIcons(quiet) {
    try { S.icons = (await backend().HiveIcons()) || {}; renderAll(); if (!quiet) toast(`${Object.keys(S.icons).length} custom icon${Object.keys(S.icons).length === 1 ? "" : "s"} loaded`); }
    catch (e) { toast("Couldn't read icons: " + e, true); }
  }
  const artCount = () => S.cat.bees.filter((b) => iconFor(b.name)).length;

  function renderArt() {
    const box = $("hv-art"), n = artCount(), all = S.cat.bees.length;
    const missing = S.cat.bees.filter((b) => !iconFor(b.name)).map((b) => b.name);
    box.innerHTML = `<div class="art-row"><span>Icons <b>${n}/${all}</b>${Object.keys(S.icons).length ? ` · ${Object.keys(S.icons).length} custom` : ""}</span>
      <button id="art-dir" title="Put PNGs named like Tabby.png here to override the built-in icons">Custom folder</button><button id="art-re" title="Reload custom icons">Reload</button></div>` +
      (missing.length ? `<div class="miss">Missing: ${missing.map(esc).join(", ")}</div>` : "");
    $("art-dir").onclick = openFolder;
    $("art-re").onclick = () => reloadIcons(false);
  }

  function wire() {
    $("hv-q").oninput = (e) => { S.q = e.target.value; renderList(counts()); };
    $("hv-pick").onchange = (e) => switchTo(() => backend().HiveOpen(e.target.value));
    $("hv-new").onclick = async () => { const n = await ask({ title: "New hive", value: "New hive", ok: "Create" }); if (n) switchTo(() => backend().HiveNew(n)); };
    $("hv-ren").onclick = async () => { const n = await ask({ title: "Rename hive", value: S.hive.name, ok: "Rename" }); if (n) switchTo(() => backend().HiveRename(S.hive.id, n)); };
    $("hv-dup").onclick = async () => { await switchTo(() => backend().HiveDuplicate(S.hive.id)); toast("Hive duplicated"); };
    $("hv-del").onclick = async () => {
      const ok = await ask({ title: `Delete “${S.hive.name}”?`, text: "This removes the saved hive from Lune. It can't be undone.", ok: "Delete", danger: true });
      if (!ok) return;
      clearTimeout(S.saveT); S.saveT = null;
      try { await backend().HiveDelete(S.hive.id); } catch (e) { return toast("Couldn't delete: " + e, true); }
      const l = await backend().HiveList();
      switchTo(() => (l.length ? backend().HiveOpen(l[0].id) : backend().HiveNew("My hive")));
    };
    $("hv-undo").onclick = undo;
    $("hv-size-minus").onclick = () => setSize(size() - 1);
    $("hv-size-plus").onclick = () => setSize(size() + 1);
    $("hv-size").onclick = async () => {
      const v = await ask({ title: "Unlocked hive slots", text: "How many slots your hive has (1–50).", value: String(size()), ok: "Set" });
      if (v != null && /^\d+$/.test(v.trim())) setSize(+v.trim());
      else if (v != null) toast("Enter a number from 1 to 50", true);
    };
    $("hv-clear").onclick = async () => {
      const n = S.hive.slots.filter((x) => x.bee).length;
      if (!n) return toast("This hive is already empty");
      const ok = await ask({ title: `Clear “${S.hive.name}”?`, text: `Removes all ${n} bees from this hive. You can undo with Ctrl+Z.`, ok: "Clear hive", danger: true });
      if (ok) { bulk(S.hive.slots.map((_, i) => i), (sl, i) => (S.hive.slots[i] = {})); S.multi.clear(); S.sel = null; renderAll(); toast("Hive cleared — Ctrl+Z to undo"); }
    };
    $("hv-brush-x").onclick = () => { S.brush = null; renderAll(); };
    $("hv-pick-done").onclick = () => { S.picking = false; renderAll(); };
    $("hv-zoom-in").onclick = () => setZoom(S.zoom * 1.2);
    $("hv-zoom-out").onclick = () => setZoom(S.zoom / 1.2);
    $("hv-zoom-v").onclick = () => setZoom(1);
    $("hv-zoom-o").onclick = () => {
      if (typeof cfg === "undefined" || !cfg) return;
      cfg.settings.hive_orient = cfg.settings.hive_orient === "horizontal" ? "vertical" : "horizontal";
      save(); layoutHive(); toast("Hive layout: " + (cfg.settings.hive_orient === "vertical" ? "upright" : "sideways"));
    };
    // bee list: shown by default; on small windows / big interface sizes it starts hidden to give the hive room
    $("hv-list-t").onclick = () => { $("hv-body").classList.toggle(document.body.classList.contains("w-tiny") ? "showlist" : "nolist"); layoutHive(); };
    document.querySelector(".hv-comb").addEventListener("wheel", (e) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      const r = e.currentTarget.getBoundingClientRect(), z = window.uiZoom ? window.uiZoom() : 1;
      setZoom(S.zoom * (e.deltaY < 0 ? 1.12 : 1 / 1.12), [(e.clientX - r.left) / z, (e.clientY - r.top) / z]);
    }, { passive: false });
    window.addEventListener("lune-resize", () => S.ready && layoutHive());
    if (window.ResizeObserver) new ResizeObserver(() => S.ready && layoutHive()).observe(document.querySelector(".hv-comb"));
    document.addEventListener("keydown", (e) => {
      if (!document.querySelector('.page.on[data-tab="hive"]') || document.querySelector(".hv-modal:not(.closing)") || !S.ready) return;
      const typing = /INPUT|SELECT|TEXTAREA/.test(document.activeElement?.tagName);
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "z" && !typing) { e.preventDefault(); undo(); }
      else if (e.key === "Escape") { if (S.brush || S.sel != null || S.multi.size || S.picking) { S.brush = null; S.sel = null; S.picking = false; S.multi.clear(); renderAll(); } }
      else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "a" && !typing) { e.preventDefault(); selectWhere(() => true); }
      else if ((e.key === "Delete" || e.key === "Backspace") && !typing && S.multi.size > 1) { const t = targets(); bulk(t, (s, i) => (S.hive.slots[i] = {})); S.multi.clear(); renderAll(); }
      else if ((e.key === "Delete" || e.key === "Backspace") && !typing && S.sel != null) { const i = S.sel; S.sel = null; remove(i); }
      else if (e.key.toLowerCase() === "g" && !typing && S.sel != null) edit(S.sel, { gifted: !S.hive.slots[S.sel].gifted });
    });
    window.addEventListener("beforeunload", () => { if (S.saveT) saveNow(); });
  }

  // let other pages (Gear) share the hive safely
  async function refresh(id) {
    if (!S.ready || S.hive.id !== id) return;
    try { S.hive = await backend().HiveOpen(id); S.undo = []; if (S.sel != null && !S.hive.slots[S.sel].bee) S.sel = null; renderAll(); status("saved", S.hive.updated); } catch {}
  }
  window.LuneHive = { open, flush, refresh, backend, _state: S, bees: () => (S.cat ? S.cat.bees : []), findBee: (name) => { S.q = name; const q = $("hv-q"); if (q) q.value = name; if (S.ready) renderAll(); } };
  window.LuneUI = { modal, ask, toast, esc, menu };
  document.addEventListener("DOMContentLoaded", wire);
  if (document.readyState !== "loading") wire();
})();
