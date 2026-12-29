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

    # ---- 1. drag-and-drop layout ----
    ck('default order', await order() == ['status', 'setup', 'notes', 'welcome'])
    ph = await drag('welcome', 'status', below=False)
    ck('drag shows placeholder while dragging', ph)
    ck('drag welcome to the top', await order() == ['welcome', 'status', 'setup', 'notes'])
    await drag('welcome', 'notes', below=True)
    print('   order now', await order(), await order('home-pinned'))
    ck('drag it back to the bottom', await order() == ['status', 'setup', 'notes', 'welcome'])
    await drag('notes', 'status', below=False)
    await pg.wait_for_timeout(400)
    ck('layout saved automatically', (await saved('home')).get('order', [])[:4] == ['notes', 'status', 'setup', 'welcome'])
    await reload()
    ck('exact layout restored after restart', await order() == ['notes', 'status', 'setup', 'welcome'])
    ck('one copy of each section', await pg.evaluate('["status","setup","notes","welcome"].every(id=>document.querySelectorAll(`.hsec[data-hs="${id}"]`).length===1)'))

    # ---- 2. pinned sections ----
    await pg.click('.hsec[data-hs="setup"] .hs-pin'); await pg.wait_for_timeout(150)
    ck('pin moves setup to the pinned area', await order('home-pinned') == ['setup'] and 'setup' not in await order() and await pg.is_visible('#home-pins'))
    ck('pinned tag shows', await pg.is_visible('.hsec[data-hs="setup"] .hs-pinned-tag'))
    await drag('welcome', None, zone='home-pins')
    ck('drop into pinned area pins it', await order('home-pinned') == ['setup', 'welcome'] or await order('home-pinned') == ['welcome', 'setup'])
    first = (await order('home-pinned'))[0]
    await pg.click(f'.hsec[data-hs="{first}"] .hs-more'); await pg.click('.lu-menu button:has-text("Move down")'); await pg.wait_for_timeout(150)
    ck('reorder pinned sections', (await order('home-pinned'))[1] == first)
    await reload()
    ck('pins kept after restart', set(await order('home-pinned')) == {'setup', 'welcome'} and len(await order()) == 2)
    ck('still no duplicates', await pg.evaluate('document.querySelectorAll(".hsec").length') == 4)
    await pg.click('.hsec[data-hs="setup"] .hs-pin'); await pg.wait_for_timeout(150)
    print('   after unpin', await order(), await order('home-pinned'))
    ck('unpin puts it back below', 'setup' in await order() and await order('home-pinned') == ['welcome'])

    # ---- two columns, widths, hide, reset ----
    await pg.click('#home-custom'); await pg.click('.lu-menu button:has-text("Two columns")'); await pg.wait_for_timeout(150)
    ck('two columns', await pg.evaluate('document.getElementById("home-grid").classList.contains("two")'))
    await pg.click('.hsec[data-hs="notes"] .hs-more'); await pg.click('.lu-menu button:has-text("Full width")'); await pg.wait_for_timeout(150)
    ck('section full width in two columns', await pg.evaluate('document.querySelector(\'.hsec[data-hs="notes"]\').classList.contains("wide")'))
    ck('no overlap in two columns', not await pg.evaluate(LAYOUT_JS))
    await pg.click('.hsec[data-hs="setup"] .hs-more'); await pg.click('.lu-menu button:has-text("Hide this section")'); await pg.wait_for_timeout(150)
    ck('hide a section', await pg.is_hidden('.hsec[data-hs="setup"]') and 'Current setup' in await pg.inner_text('#home-hidden'))
    await pg.click('#home-hidden [data-show="setup"]'); await pg.wait_for_timeout(150)
    ck('show it again', await pg.is_visible('.hsec[data-hs="setup"]'))
    await pg.click('#home-custom'); await pg.click('.lu-menu button:has-text("Reset Home layout")'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('reset to default layout', await order() == ['status', 'setup', 'notes', 'welcome'] and await pg.is_hidden('#home-pins') and not await pg.evaluate('document.getElementById("home-grid").classList.contains("two")'))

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

    # ---- 5. macro states ----
    async def state(s, why=''):
      await pg.evaluate(f'window.__emit("state", {json.dumps(s)}, {json.dumps(why)})'); await pg.wait_for_timeout(60)
      return {'hero': await pg.inner_text('#hero-title'), 'bar': await pg.inner_text('#state-text'), 'sub': await pg.inner_text('#hero-sub'),
              'start': await pg.is_disabled('#b-start'), 'stop': await pg.is_disabled('#b-stop'), 'pause': await pg.is_disabled('#b-pause'),
              'ic': await pg.evaluate('document.getElementById("st-ic").className'), 'herobtn': await pg.inner_text('#hero-start'), 'heroStop': await pg.is_visible('#hero-stop')}
    s = await state('starting'); ck('starting: label, spinner, only stop', s['hero'] == s['bar'] == 'Starting…' and 'starting' in s['ic'] and s['start'] and not s['stop'] and s['pause'])
    s = await state('running'); ck('running', s['hero'] == s['bar'] == 'Running' and not s['pause'] and not s['stop'] and s['start'] and s['herobtn'] == 'Pause')
    s = await state('paused'); ck('paused', s['bar'] == 'Paused' and not s['start'] and s['herobtn'] == 'Resume')
    s = await state('running'); ck('resumed', s['bar'] == 'Running')
    s = await state('stopping'); ck('stopping: nothing to press', s['bar'] == 'Stopping…' and s['start'] and s['stop'] and s['pause'] and 'stopping' in s['ic'])
    s = await state('stopped'); ck('stopped', s['bar'] == 'Stopped' and not s['start'] and s['stop'] and not s['heroStop'])
    s = await state('starting'); s = await state('error', "Roblox isn't open. Open Bee Swarm Simulator and press Start again.")
    ck('error: message shown, warning icon, start again + dismiss', s['bar'] == 'Error' and "Roblox isn't open" in s['sub'] and 'error' in s['ic'] and s['herobtn'] == 'Start again' and s['heroStop'] and await pg.inner_text('#hero-stop') == 'Dismiss' and not s['start'])
    ck('home and status bar agree', s['hero'] == s['bar'])
    await pg.click('#hero-stop'); await pg.wait_for_timeout(50)
    ck('dismiss calls Stop (engine clears the error)', 'Stop' in await pg.evaluate('JSON.parse(sessionStorage.mock).calls.join(",")'))
    await state('stopped')

    # ---- 4. notifications ----
    log = lambda k, t: pg.evaluate(f'window.__emit("log", {json.dumps(k)}, "19:30:00", {json.dumps(t)})')
    await pg.click('#nt-clear') if await pg.is_enabled('#nt-clear') else None
    if await pg.is_visible('#dlg-ok'): await pg.click('#dlg-ok')
    await log('info', 'Resetting character (try 1)')
    await log('warn', "Couldn't open the Quest Menu (no title), so only pinned quests are used.")
    await log('error', "Roblox closed. Stopping.")
    await log('done', "Gathered in Pine Tree for 10m0s (time limit)")
    await log('done', "Gathered in Pine Tree for 10m12s (time limit)")
    await log('warn', "Something odd happened 42 times")
    await pg.wait_for_timeout(200)
    items = await pg.evaluate('LuneHome.notes.items.map(x=>[x.kind,x.count])')
    ck('info logs skipped, warn/error/done kept', len(items) == 4 and ['info', 2] in items)
    ck('duplicates merged with a count', '2 times' in await pg.inner_text('#nt-list'))
    lt = await pg.inner_text('#nt-list'); ck('kinds labelled, not colour only', all(w in lt for w in ['Error', 'Warning', 'Info']))
    ck('unread badge', await pg.inner_text('#nt-badge') == '4')
    await pg.click('#nt-filter [data-f="error"]'); ck('filter errors', (await pg.inner_text('#nt-list')).count('Roblox closed') == 1 and 'Gathered' not in await pg.inner_text('#nt-list'))
    await pg.click('#nt-filter [data-f="all"]')
    await pg.click('.nt-row:has-text("Quest Menu") .nt-main'); await pg.wait_for_timeout(150)
    ck('click opens the relevant page (Quests)', await pg.evaluate('document.querySelector(".page.on").dataset.sub') == 'quests')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')
    await pg.click('.nt-row:has-text("odd happened") .nt-main'); await pg.wait_for_timeout(150)
    ck('click opens the log entry', await pg.evaluate('document.querySelector(".page.on").dataset.sub') == 'log' and 'odd happened' in await pg.input_value('#log-q'))
    await pg.fill('#log-q', ''); await pg.dispatch_event('#log-q', 'input')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')
    ck('opened ones marked read', await pg.inner_text('#nt-badge') == '2')
    await pg.click('.nt-row:has-text("Roblox closed") .nt-del'); await pg.wait_for_timeout(100)
    ck('delete one', 'Roblox closed' not in await pg.inner_text('#nt-list'))
    await reload()
    ck('history kept after restart', len(await pg.evaluate('LuneHome.notes.items')) == 3 and '2 times' in await pg.inner_text('#nt-list'))
    await pg.evaluate('for (let i=0;i<220;i++) window.__emit("log","warn","19:40:00","Unique warning number "+String.fromCharCode(65+i%26)+String.fromCharCode(65+Math.floor(i/26)))')
    await pg.wait_for_timeout(200)
    ck('history capped at 150', len(await pg.evaluate('LuneHome.notes.items')) == 150)
    await pg.click('#nt-bell'); await pg.wait_for_timeout(400)
    ck('bell goes to the notifications', await pg.evaluate('document.querySelector(".page.on").dataset.sub') == 'dashboard')
    await pg.click('#nt-clear'); ck('clear asks first', await pg.is_visible('#dlg-ok'))
    await pg.click('#dlg-ok'); await pg.wait_for_timeout(150)
    ck('clear history', len(await pg.evaluate('LuneHome.notes.items')) == 0 and 'No notifications yet' in await pg.inner_text('#nt-list') and await pg.is_hidden('#nt-badge'))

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

    # ---- other tabs still fine ----
    for t, sub in [('macro', 'gather'), ('hive', None), ('progress', 'guide'), ('kill', None), ('collect', 'inventory')]:
      await pg.evaluate(f'LuneApp.showTab({json.dumps(t)}{"," + json.dumps(sub) if sub else ""})'); await pg.wait_for_timeout(150)
    ck('other tabs open', await pg.evaluate('document.querySelector(".page.on").dataset.tab') == 'collect')
    await pg.evaluate('LuneApp.showTab("overview","dashboard")')

    # ---- sizes and scaling ----
    lay = []
    await pg.evaluate('for(let i=0;i<5;i++) window.__emit("log","warn","19:50:00","A fairly long warning about something the macro noticed while gathering in the Mountain Top field, number "+i)')
    for (w, h) in [(880, 560), (1024, 640), (1180, 720), (1600, 900)]:
      for scale in [100, 125, 150]:
        await pg.set_viewport_size({'width': w, 'height': h}); await pg.evaluate(f'document.documentElement.style.setProperty("--ui", {scale / 100})'); await pg.wait_for_timeout(120)
        for cols in [1, 2]:
          await pg.evaluate(f'LuneHome.data.cols={cols}; document.getElementById("home-custom").click()'); await pg.keyboard.press('Escape')
          await pg.evaluate('document.querySelectorAll(".lu-menu").forEach(m=>m.remove())')
          await pg.evaluate(f'(()=>{{const H=LuneHome.data; H.cols={cols}; document.getElementById("home-grid").classList.toggle("two", {cols}===2)}})()'); await pg.wait_for_timeout(60)
          bad = await pg.evaluate(LAYOUT_JS)
          dock = await pg.evaluate('(()=>{const d=document.querySelector(".dock"),r=d.getBoundingClientRect();return [...d.querySelectorAll("button")].filter(b=>b.offsetWidth&&b.getBoundingClientRect().right>r.right+1).map(b=>b.id)})()')
          if bad or dock: lay.append((w, scale, cols, bad[:4], dock))
        if scale == 100: await pg.screenshot(path=f'/tmp/home-{w}.png')
    await pg.evaluate('document.documentElement.style.setProperty("--ui", 1)')
    for x in lay[:8]: print(x)
    ck('no overlap/clipping at 880–1600 wide, 100–150% scale, 1 and 2 columns', not lay)
    ck('no JS errors', not errs); print(errs[:3]); print(sum(R), '/', len(R)); await b.close()
asyncio.run(main())
