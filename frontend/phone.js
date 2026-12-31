(() => {
  const $ = (id) => document.getElementById(id);
  const A = () => (window.go && window.go.main && window.go.main.App) || null;
  let link = "", open = false, timer = 0;

  function show(i) {
    $("ph-pair").hidden = !i.on;
    $("ph-state").textContent = !i.on ? "Connects while Lune is open."
      : !i.online ? "Connecting…"
      : i.phones ? (i.phones === 1 ? "Connected. Your phone has the app open." : `Connected. ${i.phones} phones have the app open.`)
      : i.notified ? "Ready. Your phone gets notifications." : "Ready. Waiting for your phone.";
    if (!i.on || i.link === link) return;
    link = i.link;
    const q = window.qrcode(0, "M");
    q.addData(i.link); q.make();
    $("ph-qr").innerHTML = q.createSvgTag({ cellSize: 6, margin: 0, scalable: true });
    $("ph-code").textContent = i.code;
  }
  async function tick() {
    clearTimeout(timer);
    if (!open || !A()) return;
    try { show(await A().GetPhone()); } catch {  }
    timer = setTimeout(tick, 1500);
  }
  window.addEventListener("lune-page", (e) => { open = e.detail.tab === "settings" && e.detail.sub === "phone"; tick(); });
  $("ph-copy").onclick = async () => {
    try { await navigator.clipboard.writeText($("ph-code").textContent); window.LuneUI.toast("Code copied"); }
    catch { window.LuneUI.toast("Couldn't copy. Select the code and press Ctrl+C.", true); }
  };
  $("ph-new").onclick = async () => {
    if (!(await window.LuneUI.ask({ title: "Make a new code?", text: "Every phone you paired before stops working until you pair it again.", ok: "New code", danger: true }))) return;
    try { show(await A().PhoneNewCode()); window.LuneUI.toast("New code made"); } catch (e) { window.LuneUI.toast(String(e), true); }
  };
})();
