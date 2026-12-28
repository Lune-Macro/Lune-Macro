import asyncio
from playwright.async_api import async_playwright
async def main():
  async with async_playwright() as p:
    b=await p.chromium.launch(); ctx=await b.new_context(viewport={'width':1180,'height':720}); await ctx.add_init_script(open(__import__('os').path.join(__import__('os').path.dirname(__file__), 'mock.js')).read())
    pg=await ctx.new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1200)
    await pg.evaluate('LuneApp.showTab("hive","builder")'); await pg.wait_for_timeout(800)
    R=[]
    def ck(n,ok): R.append(ok); print(('PASS ' if ok else 'FAIL ')+n)
    cells=lambda: pg.evaluate('document.querySelectorAll("#hv-svg .cell:not(.addslot)").length')
    ck('starts at 50 slots, no add cell', await cells()==50 and await pg.evaluate('!document.getElementById("hv-addslot")') and await pg.is_disabled('#hv-size-plus'))
    for _ in range(3): await pg.click('#hv-size-minus'); await pg.wait_for_timeout(80)
    ck('minus removes slots', await cells()==47 and await pg.inner_text('#hv-size')=='47 slots')
    ck('add-slot ghost shown', await pg.evaluate('!!document.getElementById("hv-addslot")'))
    await pg.click('#hv-addslot'); await pg.wait_for_timeout(150)
    ck('ghost adds a slot', await cells()==48)
    # put a bee in slot 48 then remove it
    await pg.evaluate('LuneHive._state.hive.slots[47]={bee:"Basic",level:3,gifted:false}'); 
    await pg.click('#hv-size-minus'); await pg.wait_for_timeout(200)
    ck('confirm when a bee would be removed', await pg.is_visible('#dlg-ok'))
    await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('bee removed with slot', await cells()==47 and await pg.evaluate('!LuneHive._state.hive.slots[47].bee'))
    await pg.keyboard.press('Control+z'); await pg.wait_for_timeout(200)
    ck('undo brings slot and bee back', await cells()==48 and await pg.evaluate('LuneHive._state.hive.slots[47].bee')=='Basic')
    await pg.click('#hv-size'); await pg.fill('#dlg-in','1'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    if await pg.is_visible('#dlg-ok'): await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('type 1', await cells()==1 and await pg.is_disabled('#hv-size-minus'))
    await pg.click('#hv-size'); await pg.fill('#dlg-in','80'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('capped at 50', await cells()==50)
    await pg.click('#hv-size'); await pg.fill('#dlg-in','25'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(900)
    ck('stats use slot count', '/25' in await pg.inner_text('#hv-side') and await pg.inner_text('#hv-total')=='0/25')
    await pg.reload(); await pg.wait_for_timeout(1200); await pg.evaluate('LuneApp.showTab("hive","builder")'); await pg.wait_for_timeout(800)
    ck('saved after reload', await cells()==25)
    await pg.screenshot(path='/tmp/hsize.png')
    ck('no errors', not errs); print(errs[:3])
    print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
