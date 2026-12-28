import asyncio, os
from playwright.async_api import async_playwright
async def main():
  async with async_playwright() as p:
    b=await p.chromium.launch(); ctx=await b.new_context(viewport={'width':1180,'height':760}); await ctx.add_init_script(open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'mock.js')).read())
    pg=await ctx.new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1200)
    R=[]
    def ck(n,ok): R.append(bool(ok)); print(('PASS ' if ok else 'FAIL ')+n)
    # inventory via Collect API
    await pg.evaluate('LuneApp.showTab("collect","inventory")'); await pg.wait_for_timeout(500)
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(700)
    t=await pg.inner_text('#pg-stages')
    ck('6 stages', all(f'Stage {i}' in t for i in range(1,7)))
    ck('stage 2 items + costs', "Beekeeper's Boots" in t and '15M' in t and 'Mondo Belt Bag' in t and '12.4M' in t)
    ck('stage 2 swaps', 'Porcelain Dipper' in t and 'Pro Shop guards' in t and 'Tabby, Cobalt, Festive Bee' in t)
    ck('stage 3 bees', 'Shy Bee' in t and 'Red Boost' in t and 'Ninja Bee' in t and 'Haste' in t)
    ck('stage 3 items', 'Bubble Mask' in t and '100M' in t and 'Cobalt Guard' in t and '200M' in t and 'Vicious Bee' in t)
    ck('stage 5', 'Coconut Canister' in t and '25B' in t and 'Coconut Clogs' in t and '10B' in t)
    ck('stage 1 not invented', 'Not in the guide yet' in t and await pg.evaluate('document.querySelectorAll(\'[data-stage="s1"] .pg-item\').length')==0)
    ck('icons are real files', await pg.evaluate('''Promise.all([...document.querySelectorAll("#pg-stages img")].map(i=>i.complete&&i.naturalWidth?1:new Promise(r=>{i.onload=()=>r(1);i.onerror=()=>r(0)}))).then(a=>a.every(Boolean)&&a.length>20)'''))
    # inventory: blue extracts 80 -> materials remaining
    await pg.evaluate('LuneCollect.setHave("blue-extract", 80)'); await pg.wait_for_timeout(200)
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(400)
    row=await pg.evaluate('''(()=>{const r=[...document.querySelectorAll("#pg-mats tr")].find(x=>x.textContent.includes("Blue Extract"));return [...r.querySelectorAll("td")].map(td=>td.querySelector("input")?td.querySelector("input").value:td.textContent.trim())})()''')
    print(row)
    # blue extract total: boots 3 + bubble 50 + cobalt 100 + diamond 250 + canister 150 = 553
    ck('blue extract total/owned/remaining', row[2]=='553' and row[3]=='80' and row[5]=='473' and row[4].startswith('80'))
    # edit in materials updates collect
    await pg.fill('#pg-mats input[data-m="oil"]','40'); await pg.press('#pg-mats input[data-m="oil"]','Enter'); await pg.wait_for_timeout(200)
    ck('materials edit writes collect', await pg.evaluate('LuneCollect.have("oil")')==40)
    # mark boots done -> totals drop by 3, spend dialog
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(300)
    await pg.click('[data-item="beekeepers-boots"] [data-a="done"]'); await pg.wait_for_timeout(300)
    ck('spend offer shown', await pg.is_visible('#sp-ok'))
    await pg.click('#sp-ok'); await pg.wait_for_timeout(300)
    ck('materials spent', await pg.evaluate('LuneCollect.have("blue-extract")')==77 and await pg.evaluate('LuneCollect.have("oil")')==35)
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(300)
    row=await pg.evaluate('''(()=>{const r=[...document.querySelectorAll("#pg-mats tr")].find(x=>x.textContent.includes("Blue Extract"));return [...r.querySelectorAll("td")].map(td=>td.querySelector("input")?td.querySelector("input").value:td.textContent.trim())})()''')
    ck('done item stops reserving', row[2]=='550')
    # path choice: petal belt -> diamond mask off path
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(200)
    await pg.select_option('#pg-path','petal-belt'); await pg.wait_for_timeout(300)
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(300)
    row=await pg.evaluate('''(()=>{const r=[...document.querySelectorAll("#pg-mats tr")].find(x=>x.textContent.includes("Blue Extract"));return [...r.querySelectorAll("td")].map(td=>td.querySelector("input")?td.querySelector("input").value:td.textContent.trim())})()''')
    ck('off-path item not reserved', row[2]=='300')
    # stage 4 closer: give diamond mask stuff
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.select_option('#pg-path','both')
    for k,v in {"diamond-egg":5,"oil":150,"glitter":100,"comforting-vial":1,"blue-extract":250}.items(): await pg.evaluate(f'LuneCollect.setHave("{k}",{v})')
    await pg.wait_for_timeout(300)
    best=await pg.evaluate('document.querySelector(".pg-opt.best [data-item]") && document.querySelector(".pg-opt.best [data-item]").dataset.item')
    ck('closer option highlighted', best=='diamond-mask')
    # honey
    await pg.fill('#pg-honey','6b'); await pg.press('#pg-honey','Tab'); await pg.wait_for_timeout(300)
    ck('honey parsed', await pg.input_value('#pg-honey')=='6,000,000,000')
    # skip + note
    await pg.click('[data-item="mondo-belt-bag"] [data-a="skip"]'); await pg.wait_for_timeout(200)
    ck('skip', await pg.evaluate('document.querySelector(\'[data-item="mondo-belt-bag"]\').classList.contains("skipped")'))
    await pg.click('[data-item="bubble-mask"] [data-a="note"]'); await pg.fill('#dlg-in','after cobalt'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('note', 'after cobalt' in await pg.inner_text('[data-item="bubble-mask"]'))
    # stage 1 add
    await pg.click('[data-add="s1"]'); await pg.fill('#pe-name','Gummy Mask'); await pg.fill('#pe-honey','5B'); await pg.click('#pe-ok'); await pg.wait_for_timeout(200)
    ck('stage 1 item added + marked yours', 'Gummy Mask' in await pg.inner_text('[data-stage="s1"]') and 'Added by you' in await pg.inner_text('[data-stage="s1"]'))
    # custom goals + reorder
    for n in ['Goal A','Goal B']:
      await pg.click('#pg-add-goal'); await pg.fill('#pe-name',n); await pg.click('#pe-ok'); await pg.wait_for_timeout(150)
    await pg.click('#pg-custom .pg-item:nth-child(2) [data-a="up"]'); await pg.wait_for_timeout(150)
    names=await pg.evaluate('[...document.querySelectorAll("#pg-custom .pg-item b")].map(x=>x.textContent)')
    ck('custom goals reorder', names[:2]==['Goal B','Goal A'] and 'Your goal' in await pg.inner_text('#pg-custom'))
    # collapse
    await pg.click('[data-toggle="s2"]'); await pg.wait_for_timeout(150)
    ck('collapse', await pg.evaluate('document.querySelector(\'[data-stage="s2"].pg-stage\').classList.contains("collapsed")'))
    # gifted
    await pg.evaluate('LuneApp.showTab("progress","gifted")'); await pg.wait_for_timeout(300)
    await pg.click('[data-bee="Basic"]'); await pg.click('[data-bee="Shy"]'); await pg.wait_for_timeout(150)
    ck('gifted count', '2' in await pg.inner_text('.pg-gbig b') and 'of 40' in await pg.inner_text('.pg-gbig'))
    await pg.click('#pg-gift-hives'); await pg.wait_for_timeout(300)
    ck('fill from hives', await pg.inner_text('.pg-gbig b')=='3')
    ck('missing list', 'Not gifted yet (43)' in await pg.inner_text('#pg-gift-missing'))
    # profiles
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(200)
    await pg.click('#pg-prof-more'); await pg.click('.lu-menu button:has-text("New profile")'); await pg.fill('#dlg-in','Alt'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(300)
    ck('new profile clean', await pg.evaluate('document.querySelectorAll(".pg-item.done").length')==0 and 'Gummy Mask' not in await pg.inner_text('#pg-stages'))
    # persistence
    await pg.evaluate('LuneProgress.flush()'); await pg.evaluate('LuneCollect.flush()'); await pg.wait_for_timeout(300)
    await pg.reload(); await pg.wait_for_timeout(1200)
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(700)
    await pg.select_option('#pg-prof', index=0); await pg.wait_for_timeout(300)
    ck('persists after reload', 'Gummy Mask' in await pg.inner_text('#pg-stages') and await pg.evaluate('document.querySelector(\'[data-item="beekeepers-boots"]\').classList.contains("done")') and await pg.evaluate('LuneCollect.have("diamond-egg")')==5)
    await pg.screenshot(path='/tmp/pg1.png')
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(300); await pg.screenshot(path='/tmp/pg2.png')
    await pg.evaluate('LuneApp.showTab("progress","gifted")'); await pg.wait_for_timeout(300); await pg.screenshot(path='/tmp/pg3.png')
    ck('no errors', not errs); print(errs[:3]); print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
