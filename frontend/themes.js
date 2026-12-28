// Lune themes: one place that turns a theme object into CSS variables for the whole app.
// A theme = { name, colors:{bg,panel,rail,line,text,muted,accent,accent2,hl,btn}, radius, font, fontSize,
//             density, anim, bgImage, bgDim }. Shades (hover, borders, contrast text) are derived here.
(() => {
  const C = (bg, panel, rail, line, text, muted, accent, accent2, hl, btn) => ({ bg, panel, rail, line, text, muted, accent, accent2, hl, btn });
  const BUILTIN = {
    lune: { name: "Default Lune", colors: C("#131010", "#1a1614", "#0e0c0b", "#2a2420", "#ede6de", "#a39a90", "#f7a52f", "#ffd08a", "#f7a52f", "#211c19") },
    midnight: { name: "Midnight", colors: C("#0b0f1a", "#111827", "#080b14", "#1f2a3d", "#e5e9f2", "#95a3b8", "#6d8cff", "#a5b4fc", "#6d8cff", "#172035") },
    graphite: { name: "Graphite", colors: C("#161616", "#1d1d1d", "#101010", "#2c2c2c", "#e9e9e9", "#a2a2a2", "#c2cad4", "#e2e6eb", "#9fb3c8", "#242424") },
    arctic: { name: "Arctic", colors: C("#e9eff4", "#ffffff", "#dde6ed", "#d2dbe3", "#17222d", "#566676", "#1f84cc", "#58aee6", "#1f84cc", "#eef3f7") },
    crimson: { name: "Crimson", colors: C("#140c0d", "#1d1113", "#0e0809", "#35191d", "#f3e5e6", "#b8999c", "#e0424f", "#ff8f95", "#e0424f", "#27171a") },
    lavender: { name: "Lavender", colors: C("#14111c", "#1c1727", "#0f0c15", "#2d2641", "#ede7f8", "#aa9dc4", "#b48cff", "#dac4ff", "#b48cff", "#251e35") },
    emerald: { name: "Emerald", colors: C("#0d1512", "#121e19", "#09100d", "#1f352a", "#e3f2ea", "#90b4a2", "#34c785", "#8fe7bc", "#34c785", "#18291f") },
    mono: { name: "Monochrome", colors: C("#0f0f0f", "#171717", "#0a0a0a", "#2b2b2b", "#f2f2f2", "#a3a3a3", "#f2f2f2", "#cfcfcf", "#ffffff", "#1f1f1f") },
  };
  const DEFAULTS = { radius: 8, font: "Nunito", fontSize: 100, density: "default", anim: "full", bgImage: "", bgDim: 85 };
  const FONTS = { Nunito: '"Nunito","Segoe UI",sans-serif', "Segoe UI": '"Segoe UI Variable Text","Segoe UI",sans-serif', Bahnschrift: '"Bahnschrift","Segoe UI",sans-serif', Calibri: '"Calibri","Segoe UI",sans-serif', Verdana: '"Verdana","Segoe UI",sans-serif', Consolas: '"Consolas","Cascadia Mono",monospace' };
  const DENS = { compact: 0.85, default: 1, roomy: 1.2 };
  const LOGOS = ["lune", "midnight", "graphite", "arctic", "crimson", "lavender", "emerald", "mono"]; // frontend/logos/<id>.png
  const COLOR_KEYS = ["bg", "panel", "rail", "line", "text", "muted", "accent", "accent2", "hl", "btn"];

  // ---------- color helpers ----------
  const hex = (h) => { h = String(h || "").trim().replace(/^#/, ""); if (h.length === 3) h = h.split("").map((c) => c + c).join(""); return /^[0-9a-f]{6}$/i.test(h) ? "#" + h.toLowerCase() : null; };
  const rgb = (h) => { h = hex(h) || "#000000"; return [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)); };
  const toHex = (a) => "#" + a.map((v) => Math.round(Math.max(0, Math.min(255, v))).toString(16).padStart(2, "0")).join("");
  const mix = (a, b, t) => { const x = rgb(a), y = rgb(b); return toHex(x.map((v, i) => v + (y[i] - v) * t)); };
  const lum = (h) => { const [r, g, b] = rgb(h).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
  const contrast = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  const rgba = (h, a) => { const [r, g, b] = rgb(h); return `rgba(${r},${g},${b},${a})`; };

  function normalize(t) {
    t = t && typeof t === "object" ? t : {};
    const base = BUILTIN[t.base] || BUILTIN.lune;
    const colors = {};
    for (const k of COLOR_KEYS) colors[k] = hex(t.colors && t.colors[k]) || base.colors[k];
    const out = { ...DEFAULTS, ...t, colors };
    out.radius = Math.max(0, Math.min(16, Number(out.radius) || 0));
    out.fontSize = Math.max(85, Math.min(130, Number(out.fontSize) || 100));
    out.bgDim = Math.max(40, Math.min(100, Number(out.bgDim) || 85));
    if (!FONTS[out.font]) out.font = DEFAULTS.font;
    if (!DENS[out.density]) out.density = "default";
    if (!["full", "reduced", "off"].includes(out.anim)) out.anim = "full";
    if (typeof out.bgImage !== "string" || !out.bgImage.startsWith("data:image/")) out.bgImage = "";
    if (!LOGOS.includes(out.logo)) out.logo = BUILTIN[out.base] ? out.base : "lune"; // each built-in theme has its own logo
    out.name = String(out.name || base.name).slice(0, 40);
    return out;
  }

  // Writes the theme into CSS variables. Everything in Lune reads these.
  function apply(theme) {
    const t = normalize(theme), c = t.colors, s = document.documentElement.style;
    const dark = lum(c.bg) < 0.25;
    const ink = contrast(c.accent, "#111111") >= contrast(c.accent, "#ffffff") ? mix(c.accent, "#000000", 0.85) : "#ffffff";
    const vars = {
      "--bg": c.bg, "--panel": c.panel, "--rail": c.rail, "--line": c.line, "--text": c.text, "--muted": c.muted,
      "--panel2": mix(c.panel, c.text, 0.04), "--hover": mix(c.panel, c.text, 0.07),
      "--line2": mix(c.line, c.text, 0.09), "--line3": mix(c.line, c.text, 0.18), "--dim": mix(c.muted, c.bg, 0.38),
      "--accent": c.accent, "--accent-hover": mix(c.accent, dark ? "#ffffff" : "#000000", 0.14), "--accent-ink": ink, "--accent-soft": rgba(c.accent, dark ? 0.12 : 0.14),
      "--accent2": c.accent2, "--hl": c.hl, "--hl-soft": rgba(c.hl, dark ? 0.13 : 0.15), "--btn": c.btn,
      "--btn-text": contrast(c.btn, c.text) >= 3 ? c.text : (lum(c.btn) > 0.4 ? "#111111" : "#ffffff"),
      "--shadow": dark ? "rgba(0,0,0,.45)" : "rgba(30,40,55,.18)",
      "--r": t.radius + "px", "--r-sm": Math.round(t.radius * 0.75) + "px", "--r-xs": Math.round(t.radius * 0.5) + "px",
      "--font": FONTS[t.font], "--fs": t.fontSize / 100, "--dens": DENS[t.density],
      "--bg-img": t.bgImage ? `url("${t.bgImage}")` : "none", "--bg-dim": t.bgImage ? t.bgDim + "%" : "100%",
    };
    for (const k in vars) s.setProperty(k, vars[k]);
    document.body.classList.toggle("anim-reduced", t.anim === "reduced");
    document.body.classList.toggle("anim-off", t.anim === "off");
    document.body.classList.toggle("theme-light", !dark);
    setLogo(t.logo);
    return t;
  }

  let shownLogo = "";
  function setLogo(id) {
    if (id === shownLogo) return;
    shownLogo = id;
    document.querySelectorAll("img[data-logo]").forEach((img) => (img.src = `logos/${id}.png`));
    const fav = document.querySelector('link[rel="icon"]');
    if (fav) fav.href = `logos/${id}.png`;
    const a = window.go && window.go.main && window.go.main.App;
    if (a && a.SetAppIcon) a.SetAppIcon(id).catch(() => {}); // taskbar / window icon
  }

  function fromBuiltin(id) { const b = BUILTIN[id] || BUILTIN.lune; return normalize({ base: id, name: b.name, colors: { ...b.colors } }); }

  window.LuneTheme = { BUILTIN, DEFAULTS, FONTS, DENS, COLOR_KEYS, LOGOS, normalize, apply, fromBuiltin, hex, contrast, mix };
})();
