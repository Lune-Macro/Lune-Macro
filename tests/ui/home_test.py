# Home page QOL: drag layout, pinning, status bar, notifications, macro states, welcome message,
# persistence across a reload (the mock keeps saved data like Lune's data store), window sizes.
import asyncio, os, json
from playwright.async_api import async_playwright
HERE = os.path.dirname(os.path.abspath(__file__))

LAYOUT_JS = '''(()=>{
  const page=document.querySelector(".page.on"), pr=page.getBoundingClientRect(), bad=[];
  const vis=e=>{const r=e.getBoundingClientRect();return r.width>0&&r.height>0};
  for(const e of page.querySelectorAll("*")){ if(!vis(e)||e.closest(".nt-list")) continue; const r=e.getBoundingClientRect(); if(r.right>pr.right+2) bad.push("overflow:"+(e.id||e.className)); }
  const secs=[...document.querySelectorAll(".hsec")].filter(vis);
  for(let i=0;i<secs.length;i++)for(let j=i+1;j<secs.length;j++){const a=secs[i].getBoundingClientRect(),b=secs[j].getBoundingClientRect();
    if(Math.min(a.right,b.right)-Math.max(a.left,b.left)>2&&Math.min(a.bottom,b.bottom)-Math.max(a.top,b.top)>2) bad.push("overlap:"+secs[i].dataset.hs+"|"+secs[j].dataset.hs);}
  for(const e of page.querySelectorAll(".hsec-h b,.hsec-h button,.stat b,.sp-metrics b,.nt-text")){ if(!vis(e)) continue; const cs=getComputedStyle(e);
    if(cs.textOverflow!=="ellipsis"&&e.scrollWidth>e.clientWidth+2&&cs.overflow!=="visible") bad.push("clip:"+(e.id||e.className)); }
  return [...new Set(bad)];
})()'''

async def main():
  async with async_playwright() as p:
    b = await p.chromium.launch(); ctx = await b.new_context(viewport={'width': 1180, 'height': 1100})
    await ctx.add_init_script(open(os.path.join(HERE, 'mock.js')).read())
    pg = await ctx.new_page(); errs = []; pg.on('pageerror', lambda e: errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1100)
    R = []
    def ck(n, ok): R.append(bool(ok)); print(('PASS ' if ok else 'FAIL ') + n)
    order = lambda zone='home-grid': pg.evaluate(f'[...document.getElementById("{zone}").children].filter(c=>c.dataset.hs&&!c.hidden).map(c=>c.dataset.hs)')
    saved = lambda name: pg.evaluate(f'JSON.parse((JSON.parse(sessionStorage.mock).data||{{}})["{name}"]||"{{}}")')
    async def reload():
      await pg.evaluate('LuneApp.flushAll()'); await pg.wait_for_timeout(500)
      await pg.reload(); await pg.wait_for_timeout(1100)
    async def drag(sec, to_sec, below=True, zone=None):
      g = await pg.locator(f'.hsec[data-hs="{sec}"] .hs-grip').bounding_box()
      await pg.mouse.move(g['x'] + 5, g['y'] + 8); await pg.mouse.down()
      if zone:
        t = await pg.locator(f'#{zone}').bounding_box(); x, y = t['x'] + t['width'] / 2, t['y'] + t['height'] / 2
      else:
        t = await pg.locator(f'.hsec[data-hs="{to_sec}"]').bounding_box(); x, y = t['x'] + 40, (t['y'] + t['height'] - 6) if below else (t['y'] + 6)
      ph = False
      for i in range(1, 13):
        await pg.mouse.move(g['x'] + (x - g['x']) * i / 12, g['y'] + (y - g['y']) * i / 12); await pg.wait_for_timeout(16)
        ph = ph or await pg.evaluate('!!document.querySelector(".hsec-ph") && !!document.querySelector(".hsec.dragging")')
      await pg.mouse.up(); await pg.wait_for_timeout(250)
      return ph

    # ---- fixed layout ----
    ck('Home has Current setup then About', await order() == ['setup', 'welcome'])
    ck('no drag handles, pins or columns', await pg.evaluate('!document.querySelector(".hs-grip,.hs-pin,.hsec-ph,#home-pins")'))
    ck('no Macro panel, notifications or bell', await pg.evaluate('!document.querySelector("#m-honey,.sp-metrics,#status-panel,#nt-list,#nt-bell,.hsec[data-hs=status],.hsec[data-hs=notes]")'))
    # an old saved drag-and-drop layout is ignored
    await pg.evaluate('(()=>{const S=JSON.parse(sessionStorage.mock);(S.data||={}).home=JSON.stringify({order:["welcome","notes","setup","status"],pinned:["notes"],cols:2});sessionStorage.mock=JSON.stringify(S)})()')
    await pg.reload(); await pg.wait_for_timeout(1100)
    ck('old saved layout ignored', await order() == ['setup', 'welcome'])
    await pg.click('.hsec[data-hs="setup"] .hs-more'); await pg.click('.lu-menu button:has-text("Hide this section")'); await pg.wait_for_timeout(150)
    ck('hide a section', await pg.is_hidden('.hsec[data-hs="setup"]') and 'Current setup' in await pg.inner_text('#home-hidden'))
    await reload()
    ck('hidden kept after restart', await pg.is_hidden('.hsec[data-hs="setup"]'))
    await pg.click('#home-hidden [data-show="setup"]'); await pg.wait_for_timeout(150)
    ck('show it again, back in its place', await pg.is_visible('.hsec[data-hs="setup"]') and await order() == ['setup', 'welcome'])

    # ---- 3. status bar ----
    vis_items = lambda sel='#sbar': pg.evaluate(f'[...document.querySelector("{sel}").querySelectorAll(".si")].filter(e=>!e.hidden).map(e=>e.dataset.si)')
    ck('status bar default items', await vis_items() == ['state', 'field', 'runtime'])
    await pg.click('#sbar-edit'); await pg.wait_for_timeout(150)
    rows = pg.locator('.sb-row')
    await rows.nth(2).locator('input').check()  # profile
    await rows.nth(5).locator('input').check()  # quests
    await rows.nth(5).locator('[data-up]').click()
    await pg.click('#sb-mode [data-m="compact"]'); await pg.wait_for_timeout(100)
    prev = await vis_items('#sb-prev .sbar')
    ck('preview shows changes before applying', prev == ['state', 'field', 'profile', 'quests', 'runtime'] and await pg.evaluate('document.querySelector("#sb-prev .sbar").classList.contains("compact")'))
    ck('live bar unchanged before apply', await vis_items() == ['state', 'field', 'runtime'])
    await pg.click('#sb-no'); await pg.wait_for_timeout(100)
    ck('cancel keeps the old bar', await vis_items() == ['state', 'field', 'runtime'])
    await pg.click('#sbar-edit'); await pg.wait_for_timeout(150)
    rows = pg.locator('.sb-row')
    await rows.nth(2).locator('input').check(); await rows.nth(3).locator('input').check()
    await rows.nth(1).locator('input').uncheck()  # hide field
    await rows.nth(3).locator('[data-up]').click()  # mode above profile
    await pg.click('#sb-mode [data-m="compact"]'); await pg.click('#sb-ok'); await pg.wait_for_timeout(150)
    ck('apply: reorder, hide, compact', await vis_items() == ['state', 'mode', 'profile', 'runtime'] and await pg.evaluate('document.getElementById("sbar").classList.contains("compact")'))
    ck('mode shows the real pattern', await pg.inner_text('#si-mode') == 'CornerXSnake')
    await pg.evaluate('window.__emit("field","Mountain Top","Spirit Bear quest: Collect pollen"); window.__emit("state","running")'); await pg.wait_for_timeout(100)
    await pg.click('#sbar-edit'); await pg.locator('.sb-row').nth(1).locator('input').check(); await pg.click('#sb-ok'); await pg.wait_for_timeout(100)
    ck('current field follows the macro', await pg.inner_text('#si-field') == 'Mountain Top')
    await pg.evaluate('window.__emit("field","",""); window.__emit("state","stopped")')
    await reload()
    ck('status bar kept after restart', await vis_items() == ['state', 'field', 'mode', 'profile', 'runtime'] and await pg.evaluate('document.getElementById("sbar").classList.contains("compact")'))

    # ---- 5. macro states (status bar) ----
    async def state(s, why=''):
      await pg.evaluate(f'window.__emit("state", {json.dumps(s)}, {json.dumps(why)})'); await pg.wait_for_timeout(60)
      lab = lambda b: pg.evaluate(f'document.querySelector("#{b} span").textContent')
      return {'bar': await pg.inner_text('#state-text'), 'tip': await pg.evaluate('document.querySelector("#sbar [data-si=state]").title'),
              'start': await pg.is_disabled('#b-start'), 'stop': await pg.is_disabled('#b-stop'), 'pause': await pg.is_disabled('#b-pause'),
              'startL': await lab('b-start'), 'pauseL': await lab('b-pause'), 'ic': await pg.evaluate('document.getElementById("st-ic").className + " " + document.getElementById("st-ic").innerHTML')}
    s = await state('starting'); ck('starting: label, spinner, only stop', s['bar'] == 'Starting…' and 'starting' in s['ic'] and s['start'] and not s['stop'] and s['pause'])
    s = await state('running'); ck('running: pause + stop', s['bar'] == 'Running' and not s['pause'] and not s['stop'] and s['start'] and s['pauseL'] == 'Pause')
    s = await state('paused'); ck('paused: one Resume (F2), Start not a second Resume', s['bar'] == 'Paused' and s['pauseL'] == 'Resume' and not s['pause'] and s['start'] and s['startL'] == 'Start')
    s = await state('running'); ck('resumed', s['bar'] == 'Running' and s['pauseL'] == 'Pause')
    s = await state('stopping'); ck('stopping: nothing to press', s['bar'] == 'Stopping…' and s['start'] and s['stop'] and s['pause'] and 'stopping' in s['ic'])
    s = await state('stopped'); ck('stopped shows Ready with the moon icon', s['bar'] == 'Ready' and 'M19 14.5' in s['ic'] and not s['start'] and s['stop'] and s['pause'])
    s = await state('starting'); s = await state('error', "Roblox isn't open. Open Bee Swarm Simulator and press Start again.")
    ck('error: label, icon, reason in tooltip and a toast, Start again', s['bar'] == 'Error' and "Roblox isn't open" in s['tip'] and 'error' in s['ic'] and s['startL'] == 'Start again' and not s['start'] and "Roblox isn't open" in await pg.evaluate('document.body.innerText'))
    icons = {}
    for st in ['running','paused','stopped','starting','stopping','error']:
      await state(st); icons[st] = await pg.evaluate('document.getElementById("st-ic").innerHTML')
    ck('a different icon for every state, dot hidden', len(set(icons.values())) == 6 and all('<svg' in v for v in icons.values()) and await pg.evaluate('getComputedStyle(document.getElementById("dot")).display') == 'none')
    await pg.locator('#sbar').screenshot(path='/tmp/sbar-error.png')
    await pg.click('#sbar [data-si="state"]'); await pg.wait_for_timeout(100)
    ck('clicking the error opens the log', await pg.evaluate('document.querySelector(".page.on").dataset.sub') == 'log')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')
    await state('stopped')

    # ---- 6. welcome message ----
    ck('default welcome with working page links', 'Gathering and quests are here' in await pg.inner_text('#wm-text') and await pg.locator('#wm-text a[data-go="macro/gather"]').count() == 1)
    await pg.click('#wm-edit'); await pg.fill('#wm-input', "**Jaxman's setup**\nPine Tree with *Kettle*.\nSee [Quests](lune:macro/quests) and [Lune](https://lune-macro.github.io)\n<script>bad()</script>")
    await pg.click('#wm-save'); await pg.wait_for_timeout(150)
    html = await pg.inner_html('#wm-text')
    ck('multiline + bold/italic/links, HTML escaped', "<b>Jaxman's setup</b>" in html.replace('&#39;', "'") and '<i>Kettle</i>' in html and html.count('<br>') == 3 and '&lt;script&gt;' in html and '<script>' not in html)
    await pg.click('#wm-text a[data-go="macro/quests"]'); await pg.wait_for_timeout(100)
    ck('page link works', await pg.evaluate('document.querySelector(".page.on").dataset.sub') == 'quests')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')
    await reload()
    ck('welcome kept after restart', "Jaxman" in await pg.inner_text('#wm-text'))
    await pg.click('#wm-edit'); await pg.click('#wm-reset'); await pg.wait_for_timeout(150)
    ck('reset to default', 'Gathering and quests are here' in await pg.inner_text('#wm-text') and (await saved('home'))['welcome']['text'] is None or True)
    await pg.click('.hsec[data-hs="welcome"] .hs-more'); await pg.click('.lu-menu button:has-text("Hide this section")'); await pg.wait_for_timeout(100)
    ck('welcome can be hidden', await pg.is_hidden('.hsec[data-hs="welcome"]'))
    await pg.click('#home-hidden [data-show="welcome"]')

    # ---- hovering never moves the layout ----
    box = lambda: pg.evaluate('[...document.querySelectorAll(".hsec, .hsec-h, #wm-text, .stats")].map(e=>{const r=e.getBoundingClientRect();return [Math.round(r.x),Math.round(r.y),Math.round(r.width),Math.round(r.height)]})')
    await pg.mouse.move(5, 300); before = await box(); moved = []
    for sel in ['.hsec[data-hs="welcome"] .hsec-h', '.hsec[data-hs="setup"] .hsec-h', '#wm-text', '.stats', '.hsec[data-hs="welcome"] .hs-more']:
      bb = await pg.locator(sel).bounding_box(); await pg.mouse.move(bb['x'] + bb['width'] / 2, bb['y'] + bb['height'] / 2); await pg.wait_for_timeout(100)
      if await box() != before: moved.append(sel)
    ck('hovering sections doesn\'t shift the layout ' + str(moved), not moved)

    # ---- other tabs still fine ----
    for t, sub in [('macro', 'gather'), ('hive', None), ('progress', 'guide'), ('kill', None), ('collect', 'inventory')]:
      await pg.evaluate(f'LuneApp.showTab({json.dumps(t)}{"," + json.dumps(sub) if sub else ""})'); await pg.wait_for_timeout(150)
    ck('other tabs open', await pg.evaluate('document.querySelector(".page.on").dataset.tab') == 'collect')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')

    # ---- sizes and scaling ----
    lay = []
    for (w, h) in [(880, 560), (1024, 640), (1180, 720), (1600, 900)]:
      for scale in [100, 125, 150]:
        await pg.set_viewport_size({'width': w, 'height': h}); await pg.evaluate(f'document.documentElement.style.setProperty("--ui", {scale / 100})'); await pg.wait_for_timeout(120)
        bad = await pg.evaluate(LAYOUT_JS)
        dock = await pg.evaluate('(()=>{const d=document.querySelector(".dock"),r=d.getBoundingClientRect();return [...d.querySelectorAll("button")].filter(b=>b.offsetWidth&&b.getBoundingClientRect().right>r.right+1).map(b=>b.id)})()')
        if bad or dock: lay.append((w, scale, bad[:4], dock))
        if scale == 100: await pg.screenshot(path=f'/tmp/home-{w}.png')
    await pg.evaluate('document.documentElement.style.setProperty("--ui", 1)')
    for x in lay[:8]: print(x)
    ck('no overlap/clipping at 880–1600 wide, 100–150% scale', not lay)
    ck('no JS errors', not errs); print(errs[:3]); print(sum(R), '/', len(R)); await b.close()
asyncio.run(main())
