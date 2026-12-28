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
    ck('more hidden', not await pg.is_visible('.slot-more'))
    await pg.click('[data-more="0"]'); await pg.wait_for_timeout(200)
    ck('more shown', await pg.is_visible('.slot-more') and await pg.inner_text('[data-more="0"]')=='Fewer options')
    await pg.select_option('[data-path="gather.slots.0.camera"]','left'); await pg.wait_for_timeout(500)
    ck('override saved', await pg.evaluate('LuneApp && true') and await pg.eval_on_selector('[data-path="gather.slots.0.camera"]','e=>e.value')=='left')
    await pg.click('[data-copy="0"]'); await pg.wait_for_timeout(300)
    ck('copy toast', 'copied' in await pg.inner_text('body'))
    await pg.click('[data-paste="0"]'); await pg.wait_for_timeout(300)
    ck('paste box prefilled', 'Snake' in await pg.input_value('#dlg-in'))
    await pg.click('#dlg-ok'); await pg.wait_for_timeout(600)
    ck('applied', await pg.eval_on_selector('[data-path="gather.slots.0.pattern"]','e=>e.value')=='Snake' and await pg.eval_on_selector('[data-path="gather.slots.0.sprinkler_dist"]','e=>e.value')=='7')
    ck('note in log/toast', 'Drift check' in await pg.inner_text('body'))
    el=await pg.query_selector('#slots'); await el.scroll_into_view_if_needed(); await pg.screenshot(path='/tmp/slot.png')
    ck('no errors', not errs); print(errs[:3]); print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
