import asyncio, os, json
from playwright.async_api import async_playwright
HERE=os.path.dirname(os.path.abspath(__file__))
SIZES=[(880,560),(1024,640),(1180,720),(1600,900),(1920,1040)]

# checks for clipped text and overlapping controls in the visible Progress page
LAYOUT_JS='''(()=>{
  const page=document.querySelector(".page.on"); const bad=[];
  const vis=(e)=>{const r=e.getBoundingClientRect();return r.width>0&&r.height>0&&getComputedStyle(e).visibility!=="hidden"};
  // nothing wider than the page (no sideways scroll), apart from the materials table's own scroller
  const pr=page.getBoundingClientRect();
  for(const e of page.querySelectorAll("*")){ if(!vis(e)||e.closest(".pg-mats-wrap")||e.closest(".pg-steps")) continue;
    const r=e.getBoundingClientRect(); if(r.right>pr.right+1) bad.push("overflow:"+(e.className||e.tagName)+":"+(e.textContent||"").slice(0,30)); }
  // text clipped: element scrolls inside itself without meaning to (ellipsis cells are allowed)
  for(const e of page.querySelectorAll("b,span,p,label,button,h2,td,th")){ if(!vis(e)) continue; const cs=getComputedStyle(e);
    if(cs.textOverflow==="ellipsis"||e.closest(".pg-mats-wrap")) continue;
    if(e.scrollWidth>e.clientWidth+2&&cs.overflow!=="visible"&&e.clientWidth>0) bad.push("clip:"+e.className+":"+e.textContent.slice(0,30)); }
  // controls overlapping each other inside the same row
  const ctl=[...page.querySelectorAll("input,select,button,.pg-honey,.pg-mat,.pg-src,.pg-req")].filter(vis);
  for(let i=0;i<ctl.length;i++)for(let j=i+1;j<ctl.length;j++){const a=ctl[i],b=ctl[j]; if(a.contains(b)||b.contains(a)) continue;
    const clip=(e)=>{let r=e.getBoundingClientRect();const sc=e.closest(".pg-steps");if(sc&&sc!==e){const c=sc.getBoundingClientRect();r={left:Math.max(r.left,c.left),right:Math.min(r.right,c.right),top:r.top,bottom:r.bottom}}return r};
    const r=clip(a),s=clip(b);
    const ox=Math.min(r.right,s.right)-Math.max(r.left,s.left), oy=Math.min(r.bottom,s.bottom)-Math.max(r.top,s.top);
    if(ox>2&&oy>2) bad.push("overlap:"+(a.className||a.tagName)+"|"+(b.className||b.tagName)+":"+(a.textContent||"").slice(0,20));}
  return [...new Set(bad)].slice(0,12);
})()'''

async def main():
  async with async_playwright() as p:
    b=await p.chromium.launch(); ctx=await b.new_context(viewport={'width':1180,'height':720}); await ctx.add_init_script(open(os.path.join(HERE,'mock.js')).read())
    pg=await ctx.new_page(); errs=[]; pg.on('pageerror',lambda e:errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1200)
    R=[]
    def ck(n,ok): R.append(bool(ok)); print(('PASS ' if ok else 'FAIL ')+n)
    G=json.loads(await pg.evaluate('JSON.stringify(LUNE_GUIDE)'))
    await pg.evaluate('LuneApp.showTab("collect","inventory")'); await pg.wait_for_timeout(400)
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(700)
    rail=await pg.inner_text('#pg-steps')
    nums=[s['num'] for s in G['stages']]
    ck('stage list in video order, no stage 7', nums==[1,2,3,4,5,6,8] and 'Your goals' in rail)
    ck('stage 1 is current and selected', await pg.evaluate('document.querySelector(".pg-step.cur").dataset.step')=='s1' and 'STAGE 1' in (await pg.inner_text('.pg-head')).upper())
    d=await pg.inner_text('#pg-detail')
    ck('stage 1 gear + costs', all(x in d for x in ['Backpack','5.5K','Pulsar','125K','Port-O-Hive','1.25M','Bubble Wand','3.5M']))
    ck('required/optional + sources shown', 'REQUIRED' in d.upper() and 'OPTIONAL' in d.upper() and 'Narration' in d and 'Slide' in d)
    ck('up next + save list', 'Backpack' in await pg.inner_text('#pg-next') and 'Blue Extract' in await pg.inner_text('#pg-save'))
    # objective check persists into stage count
    await pg.click('[data-obj="s1-25"]'); await pg.wait_for_timeout(200)
    ck('objective counts', '1 of' in await pg.inner_text('.pg-step[data-step="s1"]'))
    # owning all of stage 1 moves "current" to stage 2
    for it in G['stages'][0]['buy']:
      await pg.click(f'[data-item="{it["id"]}"] [data-a="own"]'); await pg.wait_for_timeout(60)
    ck('stage 1 complete -> stage 2 current', await pg.evaluate('document.querySelector(".pg-step.cur").dataset.step')=='s2' and await pg.evaluate('document.querySelector(".pg-step[data-step=s1]").classList.contains("done")'))
    # stage 2
    await pg.click('.pg-step[data-step="s2"]'); await pg.wait_for_timeout(200)
    d=await pg.inner_text('#pg-detail')
    ck('stage 2 gear + swaps + hive', all(x in d for x in ["Beekeeper's Boots",'15M','Mondo Belt Bag','12.4M','Porcelain Port-O-Hive','250M','Spark Staff','Shy Bee','Red Boost','Ninja Bee']))
    ck('partial mats labelled', 'a bit more' in d)
    # materials needed in this stage react to inventory
    await pg.evaluate('LuneCollect.setHave("oil", 2)'); await pg.wait_for_timeout(200)
    row=await pg.evaluate('''[...document.querySelectorAll(".pg-mrow")].find(r=>r.textContent.includes("Oil")).textContent''')
    ck('stage materials vs inventory', '2/5' in row and '3 to go' in row)
    # spend offer when marking owned
    await pg.evaluate('LuneCollect.setHave("blue-extract", 80); LuneCollect.setHave("oil", 40)'); await pg.wait_for_timeout(150)
    await pg.click('[data-item="beekeepers-boots"] [data-a="own"]'); await pg.wait_for_timeout(250)
    ck('spend offer shown', await pg.is_visible('#sp-ok'))
    await pg.click('#sp-ok'); await pg.wait_for_timeout(250)
    ck('materials spent', await pg.evaluate('LuneCollect.have("blue-extract")')==77 and await pg.evaluate('LuneCollect.have("oil")')==35)
    # skip + note through the ⋯ menu
    await pg.click('[data-item="mondo-belt-bag"] [data-a="more"]'); await pg.click('.lu-menu button:has-text("Skip")'); await pg.wait_for_timeout(200)
    ck('skip', await pg.evaluate('document.querySelector(\'[data-item="mondo-belt-bag"]\').classList.contains("skip")'))
    await pg.click('[data-item="porcelain-dipper"] [data-a="more"]'); await pg.click('.lu-menu button:has-text("Add note")'); await pg.fill('#dlg-in','after guards'); await pg.click('#dlg-ok'); await pg.wait_for_timeout(200)
    ck('note', 'after guards' in await pg.inner_text('[data-item="porcelain-dipper"]'))
    # collapse persists
    await pg.click('[data-sec="s2:tips"]'); await pg.wait_for_timeout(150)
    ck('collapse', await pg.evaluate('document.querySelector(\'[data-sec="s2:tips"]\').closest(".pg-sec").classList.contains("shut")'))
    # stage 3 has save list
    await pg.click('.pg-step[data-step="s3"]'); await pg.wait_for_timeout(200)
    d=await pg.inner_text('#pg-detail')
    ck('stage 3 save list + spirit', 'Save these instead' in d and 'Spirit Bear' in d and 'Crimson Guard' in d and '200M' in d)
    # materials page totals equal guide maths
    def need(m, owned, skip, path='both'):
      t=0
      for s in G['stages']:
        for it in s.get('buy',[]):
          if it['id'] in owned or it['id'] in skip: continue
          if s.get('choice') and path!='both' and path!=it['id']: continue
          t+=({**it.get('mats',{}),**it.get('prep',{})}).get(m,0)
      return t
    owned={i['id'] for i in G['stages'][0]['buy']}|{'beekeepers-boots'}
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(300)
    row=await pg.evaluate('''(()=>{const r=[...document.querySelectorAll("#pg-mats tr")].find(x=>x.textContent.includes("Blue Extract"));return [...r.querySelectorAll("td")].map(td=>td.querySelector("input")?td.querySelector("input").value:td.textContent.trim())})()''')
    exp=need('blue-extract',owned,{'mondo-belt-bag'}); print(row, exp)
    ck('materials total = guide', row[3]==f'{exp:,}' and row[4]=='77' and row[2]=='550')
    await pg.fill('#pg-mats input[data-m="glue"]','12'); await pg.press('#pg-mats input[data-m="glue"]','Enter'); await pg.wait_for_timeout(200)
    ck('materials edit writes collect', await pg.evaluate('LuneCollect.have("glue")')==12)
    # path choice removes off-path item
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.select_option('#pg-path','petal-belt'); await pg.wait_for_timeout(300)
    await pg.evaluate('LuneApp.showTab("progress","materials")'); await pg.wait_for_timeout(300)
    row=await pg.evaluate('''(()=>{const r=[...document.querySelectorAll("#pg-mats tr")].find(x=>x.textContent.includes("Blue Extract"));return [...r.querySelectorAll("td")].map(td=>td.querySelector("input")?td.querySelector("input").value:td.textContent.trim())})()''')
    ck('off-path not reserved', row[3]==f"{need('blue-extract',owned,{'mondo-belt-bag'},'petal-belt'):,}")
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.select_option('#pg-path','both')
    # stage 4 closer
    s4=[s for s in G['stages'] if s.get('choice')][0]
    dm=[i for i in s4['buy'] if i['id']=='diamond-mask'][0]
    for k,v in dm['mats'].items(): await pg.evaluate(f'LuneCollect.setHave("{k}",{v})')
    await pg.click('.pg-step[data-step="s4"]'); await pg.wait_for_timeout(300)
    ck('closer option highlighted', await pg.evaluate('document.querySelector(".pg-opt.best")&&document.querySelector(".pg-opt.best").dataset.item')=='diamond-mask')
    # honey
    await pg.fill('#pg-honey','6b'); await pg.press('#pg-honey','Tab'); await pg.wait_for_timeout(300)
    ck('honey parsed', await pg.input_value('#pg-honey')=='6,000,000,000')
    # stage 8 + no stage 7 note
    await pg.click('.pg-step[data-step="s8"]'); await pg.wait_for_timeout(200)
    d=await pg.inner_text('#pg-detail')
    ck('stage 8 + no stage 7 note', 'no Stage 7' in d and 'Tide Popper' in d and 'Buoyant' in d)
    # your goals
    await pg.click('.pg-step[data-step="mine"]'); await pg.wait_for_timeout(200)
    for n in ['Goal A','Goal B']:
      await pg.click('#pg-add-goal'); await pg.fill('#pe-name',n); await pg.fill('#pe-honey','2B'); await pg.click('#pe-ok'); await pg.wait_for_timeout(150)
    await pg.click('[data-mine]:nth-child(2) [data-a="up"]'); await pg.wait_for_timeout(150)
    names=await pg.evaluate('[...document.querySelectorAll("[data-mine] .pg-eq-name b")].map(x=>x.textContent)')
    ck('goals add + reorder', names==['Goal B','Goal A'])
    # gifted
    await pg.evaluate('LuneApp.showTab("progress","gifted")'); await pg.wait_for_timeout(300)
    await pg.click('[data-bee="Basic"]'); await pg.click('[data-bee="Shy"]'); await pg.wait_for_timeout(150)
    ck('gifted count', (await pg.inner_text('.pg-gbig .pg-big')).startswith('2'))
    await pg.click('#pg-gift-hives'); await pg.wait_for_timeout(300)
    ck('fill from hives', (await pg.inner_text('.pg-gbig .pg-big')).startswith('3'))
    # icons real
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.click('.pg-step[data-step="s2"]'); await pg.wait_for_timeout(300)
    ck('icons load', await pg.evaluate('''Promise.all([...document.querySelectorAll("#pg-view img")].map(i=>i.complete&&i.naturalWidth?1:new Promise(r=>{i.onload=()=>r(1);i.onerror=()=>r(0)}))).then(a=>a.every(Boolean)&&a.length>15)'''))
    # persistence
    await pg.evaluate('LuneProgress.flush()'); await pg.evaluate('LuneCollect.flush()'); await pg.wait_for_timeout(300)
    await pg.reload(); await pg.wait_for_timeout(1200)
    await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.wait_for_timeout(700)
    ck('persists after reload', await pg.evaluate('document.querySelector(".pg-step[data-step=s1]").classList.contains("done")') and await pg.evaluate('LuneProgress._data.profiles[0].notes["porcelain-dipper"]')=='after guards')
    # layout at several window sizes, every stage and subpage
    lay=[]
    for (w,h) in SIZES:
      await pg.set_viewport_size({'width':w,'height':h}); await pg.wait_for_timeout(150)
      for st in ['s1','s2','s3','s4','s5','s6','s8','mine']:
        await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.click(f'.pg-step[data-step="{st}"]'); await pg.wait_for_timeout(80)
        bad=await pg.evaluate(LAYOUT_JS)
        if bad: lay.append((w,st,bad))
        if st in ('s2','s4') : await pg.screenshot(path=f'/tmp/pg-{w}-{st}.png', full_page=False)
      for sub in ['materials','gifted']:
        await pg.evaluate(f'LuneApp.showTab("progress","{sub}")'); await pg.wait_for_timeout(120)
        bad=await pg.evaluate(LAYOUT_JS)
        if bad: lay.append((w,sub,bad))
        await pg.screenshot(path=f'/tmp/pg-{w}-{sub}.png')
    for x in lay[:10]: print(x)
    # narrow strip: wheel scrolls sideways, arrows appear
    await pg.set_viewport_size({'width':880,'height':560}); await pg.evaluate('LuneApp.showTab("progress","guide")'); await pg.click('.pg-step[data-step="s1"]'); await pg.wait_for_timeout(200)
    ck('strip has right arrow', await pg.evaluate('document.querySelector(".pg-strip").classList.contains("can-r")'))
    await pg.hover('#pg-steps'); await pg.mouse.wheel(0,400); await pg.wait_for_timeout(250)
    ck('wheel scrolls strip', await pg.evaluate('document.getElementById("pg-steps").scrollLeft')>100 and await pg.evaluate('document.querySelector(".pg-strip").classList.contains("can-l")'))
    await pg.screenshot(path='/tmp/pg-strip.png', clip={'x':72,'y':150,'width':808,'height':90})
    ck('no clipping/overlap at '+', '.join(f'{w}x{h}' for w,h in SIZES), not lay)
    ck('no errors', not errs); print(errs[:3]); print(sum(R),'/',len(R)); await b.close()
asyncio.run(main())
