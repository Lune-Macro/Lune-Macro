# The Home page honey card, driven by the engine's honey events (engine.HoneyInfo), through a whole
# macro session: start, gathering, pause, resume, stop, refresh, and reopening Lune.
import asyncio, os, json, time
from playwright.async_api import async_playwright
HERE = os.path.dirname(os.path.abspath(__file__))

async def main():
  async with async_playwright() as p:
    b = await p.chromium.launch(); ctx = await b.new_context(viewport={'width': 1180, 'height': 720})
    await ctx.add_init_script(open(os.path.join(HERE, 'mock.js')).read())
    pg = await ctx.new_page(); errs = []; pg.on('pageerror', lambda e: errs.append(str(e)))
    await pg.goto('http://localhost:8765/index.html'); await pg.wait_for_timeout(1000)
    R = []
    def ck(n, ok): R.append(bool(ok)); print(('PASS ' if ok else 'FAIL ') + n)
    txt = lambda sel: pg.inner_text(sel)
    now = int(time.time() * 1000)
    emit = lambda h: pg.evaluate('h => window.__emit("honey", h)', h)

    # 8. number formatting, thousands through trillions
    cases = {999: "999", 1000: "1K", 1500: "1.5K", 999999: "1M", 1000000: "1M", 1472534518: "1.47B", 472534518: "473M",
             12345678: "12.35M", 1000000000: "1B", 1000000000000: "1T", 2_500_000_000_000: "2.5T", -2500: "-2.5K", 0: "0"}
    got = await pg.evaluate('c => Object.fromEntries(Object.keys(c).map(k => [k, LuneFmt.short(Number(k))]))', {str(k): v for k, v in cases.items()})
    bad = {k: (got[str(k)], v) for k, v in cases.items() if got[str(k)] != v}
    ck('number formatting K/M/B/T ' + (str(bad) if bad else ''), not bad)

    ck('fresh install: nothing made up', await txt('#m-honey') == '—' and await txt('#m-rate') == '0/s' and 'Not read yet' in await txt('#m-hwhen'))

    # 1. macro starts: first reading shows
    await pg.evaluate('window.__emit("state","running")')
    await emit({'total': 1472534518, 'session': 0, 'per_sec': 0, 'at': now, 'state': 'running'})
    ck('start: honey shows 1.47B, running', await txt('#m-honey') == '1.47B' and (await txt('#m-hstate')).lower() == 'running' and await pg.get_attribute('#m-honey', 'title') == '1,472,534,518 honey')
    ck('refresh hidden while running', await pg.is_hidden('#m-hrefresh'))
    # 2. honey increases while gathering, 3. rate follows
    await emit({'total': 1472564518, 'session': 30000, 'per_sec': 1000, 'at': now + 30000, 'state': 'running'})
    await pg.wait_for_timeout(50)
    ck('gathering: amount, session, flash', await txt('#m-honey') == '1.47B' and await txt('#m-earned') == '+30K' and await pg.evaluate('document.getElementById("m-honey").classList.contains("hn-up")'))
    ck('rate 1K/s, per hour in tooltip', await txt('#m-rate') == '1K/s' and await pg.get_attribute('#m-rate', 'title') == '3.6M per hour')
    await emit({'total': 1530000000, 'session': 57465482, 'per_sec': 2500.4, 'at': now + 60000, 'state': 'running'})
    ck('rate changes with gains', await txt('#m-rate') == '2.5K/s' and await txt('#m-honey') == '1.53B' and await txt('#m-earned') == '+57.47M')
    await emit({'total': 1530000000, 'session': 57465482, 'per_sec': 0, 'at': now + 120000, 'state': 'running'})
    ck('no gain: 0/s', await txt('#m-rate') == '0/s')
    # 4. pause: frozen, 0/s
    await pg.evaluate('window.__emit("state","paused")')
    await emit({'total': 1530000000, 'session': 57465482, 'per_sec': 0, 'at': now + 120000, 'state': 'paused'})
    ck('pause: amount frozen, 0/s, paused', await txt('#m-honey') == '1.53B' and await txt('#m-rate') == '0/s' and (await txt('#m-hstate')).lower() == 'paused')
    # 5. resume
    await pg.evaluate('window.__emit("state","running")')
    await emit({'total': 1540000000, 'session': 67465482, 'per_sec': 1666, 'at': now + 150000, 'state': 'running'})
    ck('resume: live again', await txt('#m-honey') == '1.54B' and await txt('#m-rate') == '1.67K/s')
    # 6. stop: last amount stays
    await pg.evaluate('window.__emit("state","stopped")')
    await emit({'total': 1540000000, 'session': 67465482, 'per_sec': 0, 'at': now + 151000, 'state': 'stopped'})
    ck('stop: last amount stays, 0/s, last session, time shown', await txt('#m-honey') == '1.54B' and await txt('#m-rate') == '0/s' and await txt('#m-earned') == '+67.47M' and 'last session' in await txt('#m-earned-sub') and (await txt('#m-hwhen')).startswith('Read '))
    ck('refresh button back when stopped', await pg.is_visible('#m-hrefresh'))
    # a failed reading never shows zero (the engine sends its record; a 0 total keeps the number)
    await emit({'total': 0, 'session': 0, 'per_sec': 0, 'at': 0, 'state': 'stopped'})
    ck('zero never replaces the amount', await txt('#m-honey') == '1.54B')
    # manual refresh while stopped
    await pg.evaluate('h => { const S = JSON.parse(sessionStorage.mock); S.refreshHoney = h; sessionStorage.mock = JSON.stringify(S); }', {'total': 1541000000, 'session': 68465482, 'per_sec': 0, 'at': now + 200000, 'state': 'stopped'})
    await pg.reload(); await pg.wait_for_timeout(900)
    # 7. Lune restarted: the saved record comes back
    await pg.evaluate('h => { const S = JSON.parse(sessionStorage.mock); S.honey = h; sessionStorage.mock = JSON.stringify(S); }', {'total': 1540000000, 'session': 67465482, 'per_sec': 0, 'at': now + 151000, 'state': 'stopped'})
    await pg.reload(); await pg.wait_for_timeout(900)
    ck('reopen: saved amount restored exactly', await txt('#m-honey') == '1.54B' and await pg.get_attribute('#m-honey', 'title') == '1,540,000,000 honey' and await txt('#m-rate') == '0/s' and (await txt('#m-hstate')).lower() == 'stopped')
    await pg.click('#m-hrefresh'); await pg.wait_for_timeout(200)
    ck('manual refresh reads once', await pg.get_attribute('#m-honey', 'title') == '1,541,000,000 honey')
    await pg.locator('.status-panel').screenshot(path='/tmp/honey-card.png')
    await pg.set_viewport_size({'width': 880, 'height': 560}); await pg.wait_for_timeout(150)
    clipped = await pg.evaluate('''[...document.querySelectorAll(".sp-metrics b,.sp-metrics small,.sp-metrics span")].filter(e=>e.offsetWidth&&e.scrollWidth>e.clientWidth+1&&getComputedStyle(e).textOverflow!=="ellipsis").map(e=>e.id||e.textContent)''')
    await pg.locator('.status-panel').screenshot(path='/tmp/honey-card-880.png')
    ck('no clipping at 880x560 ' + str(clipped), not clipped)
    ck('no JS errors', not errs); print(errs[:3]); print(sum(R), '/', len(R)); await b.close()
asyncio.run(main())
