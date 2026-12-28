import asyncio, os
from playwright.async_api import async_playwright
async def main():
  async with async_playwright() as p:
    b=await p.chromium.launch(); ctx=await b.new_context(viewport={'width':1180,'height':720}); await ctx.add_init_script(open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'mock.js')).read())
    pg=await ctx.new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1200)
    await pg.evaluate('LuneApp.showTab("macro","quests")'); await pg.wait_for_timeout(500)
    R=[]
    def ck(n,ok): R.append(ok); print(('PASS ' if ok else 'FAIL ')+n)
    txt=await pg.inner_text('#q-progress')
    ck('progress rendered', 'Pine Tree Forest' in txt and 'No quest in your log' in txt)
    ck('who does what', 'Lune · Pine Tree' in txt and 'You' in txt)
    ck('read time', 'read' in await pg.inner_text('#q-read'))
    await pg.evaluate('LuneApp.showTab("overview","tools")'); await pg.wait_for_timeout(300)
    ck('tool row', await pg.is_visible('[data-tool="tool_check_quests"]'))
    await pg.evaluate('LuneApp.showTab("macro","quests")'); await pg.wait_for_timeout(300)
    el=await pg.query_selector('#q-progress'); await el.scroll_into_view_if_needed(); await pg.screenshot(path='/tmp/q.png')
    ck('no errors', not errs); print(errs[:3]); print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
