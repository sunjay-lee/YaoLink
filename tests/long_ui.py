"""Read the same test-only transport as refresh_ui.py, using a 593-row synthetic library."""
from pathlib import Path
import re
base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base, "refresh_ui_fixture", "exec"))
stub=stub.replace("tab.WatchCount=25;", "tab.WatchCount=593;")
stub,changed=re.subn(r'return \{rows:\[\.\.\.items,.*?revision:12,auto:true\};', 'return {rows:Array.from({length:593},(_,i)=>({...items[i%20],key:"BV"+String(i+1).padStart(10,"0")+":1",title:"稿件 "+(i+1),rank:0})),revision:12,auto:true};',stub)
assert changed==1
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    for app in (True,False):
        label="APK assets" if app else "Web"
        p=page_for(app)
        p.click("#biliCard")
        p.wait_for_selector("#queueStatus")
        p.click("#queueBtn")
        p.wait_for_selector("#playAll:enabled")
        p.click("#useAccount")
        p.wait_for_selector("#nextPage")
        p.wait_for_selector("#rows .episode")
        numbers=[]
        for i in range(1,31):
            assert p.locator("#pageNo").inner_text()==f"第 {i} / 30 页"
            rows=p.locator('#rows .episode')
            assert rows.count()==(20 if i<30 else 13)
            numbers += [int(re.search("稿件 (\\d+)",row).group(1)) for row in rows.all_inner_texts()]
            assert p.is_disabled('#prevPage')==(i==1)
            assert p.is_disabled('#nextPage')==(i==30)
            if i<30:p.click('#nextPage')
        assert numbers==list(range(1,594))
        print(label,"30 pages in order, 593/593, correct boundaries. watchQueue reads",p.evaluate("calls.filter(x=>x==='watchQueue').length"))
        p.locator('#rows .episode').last.click()
        p.wait_for_selector("#seek")
        assert p.evaluate("tab.Media")== "BV0000000593:1"
        p.click("#queueBtn")
        p.wait_for_selector("#nextPage")
        print(label,"after playing 593 and reopening",p.locator("#pageNo").inner_text())
        if p.locator("#pageNo").inner_text()=="第 1 / 30 页":
            for j in range(29):p.click("#nextPage")
        p.wait_for_selector("#pageNo:has-text('第 30 / 30 页')")
        count=p.evaluate("calls.filter(x=>x==='watchQueue').length")
        if app:
            p.evaluate("scrollTo(0,0)")
            p.wait_for_timeout(150)
            drag(p,170)
        else:
            p.click('#reloadLib')
        p.wait_for_function("c=>calls.filter(x=>x==='watchQueue').length>c",arg=count)
        p.wait_for_selector("#playAll:enabled")
        print(label, "after refresh from page 30",p.locator("#pageNo").inner_text(), "player",p.evaluate("tab.Media"),"errors",len(errors))
        assert p.evaluate('tab.Media')=="BV0000000593:1"
        p.close()
    assert not errors,errors
    browser.close()
