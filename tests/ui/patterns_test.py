import asyncio
from playwright.async_api import async_playwright
async def main():
  async with async_playwright() as p:
    b=await p.chromium.launch(); ctx=await b.new_context(viewport={'width':1180,'height':720}); await ctx.add_init_script(open(__import__('os').path.join(__import__('os').path.dirname(__file__), 'mock.js')).read())
    pg=await ctx.new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1200)
    await pg.evaluate('LuneApp.showTab("macro","gather")'); await pg.wait_for_timeout(500)
    R=[]
    def ck(n,ok): R.append(ok); print(('PASS ' if ok else 'FAIL ')+n)
    ck('empty state', 'No patterns of your own' in await pg.inner_text('#pat-custom'))
    await pg.click('#pat-import'); await pg.wait_for_timeout(500)
    ck('imported listed', 'Kettle' in await pg.inner_text('#pat-custom'))
    ck('in slot dropdown group', await pg.evaluate('!!document.querySelector(\'[data-path="gather.slots.0.pattern"] optgroup[label="Your patterns"] option[value="Kettle"]\')'))
    await pg.select_option('[data-path="gather.slots.0.field"]','Pine Tree'); await pg.wait_for_timeout(300)
    await pg.select_option('[data-path="gather.slots.0.pattern"]','Kettle'); await pg.wait_for_timeout(500)
    ck('slot uses Kettle', 'Kettle' in await pg.inner_text('#slots'))
    await pg.click('[data-del="Kettle"]'); await pg.wait_for_timeout(300)
    ck('confirm mentions slot', 'slot uses it' in await pg.inner_text('body'))
    await pg.click('#dlg-ok'); await pg.wait_for_timeout(600)
    ck('removed + slot reset', 'Kettle' not in await pg.inner_text('#pat-custom') and await pg.eval_on_selector('[data-path="gather.slots.0.pattern"]','e=>e.value')=='default')
    await pg.click('#pat-import'); await pg.wait_for_timeout(500)
    el=await pg.query_selector('#pat-list'); await el.scroll_into_view_if_needed(); await pg.screenshot(path='/tmp/pat.png')
    ck('no errors', not errs); print(errs[:3]); print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
