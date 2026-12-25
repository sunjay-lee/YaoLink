"""Verify both packaged App and Web, with synthetic playback state and no real account."""
from pathlib import Path

base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base, "refresh_ui_fixture", "exec"))
stub=stub.replace('if(a==="updates"){','''
    if(a==="queue"){
      const rows=Array.from({length:43},(_,i)=>({
        ...items[i%20],rank:0,views:0,key:"BV"+String(i+2).padStart(10,"0")+":1",
        group:i<4?"group1":"",groupName:"山野漫游",played:i===1?7:i===0?9:i===3?11:0
      }));
      return {rows,revision:tab.QueueRevision,auto:true,active:true,current:rows[3].key,next:rows[4].key};
    }
    if(a==="later"){
      if(window.offline)throw Error("网络中断");
      return {rows:items.slice(0,5),total:5};
    }
    if(a==="updates"){''')
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    for app in (True,False):
        p=page_for(app)
        p.click("#biliCard")
        p.wait_for_selector("#queueStatus")
        p.evaluate('Object.assign(tab,{Media:"BV0000000005:1",Count:43,TempCount:43})')
        p.click("#queueBtn")
        p.wait_for_selector("#playedTemp:has-text('本次已播 3')")
        assert p.locator("#rows .episode").count()==20
        assert p.locator("#rows .episode[aria-current=true]").count()==1
        assert "下一条" in p.locator("#rows .episode").nth(4).inner_text()
        assert "已播" not in p.locator("#rows .episode").nth(2).inner_text()
        if app:capture(p,"retained")
        p.click(".queueGroup button:first-child")
        p.click("#playedTemp")
        assert p.locator("#rows .episode").count()==3
        assert p.is_hidden("#clearQ") and p.is_hidden("#manageQ") and p.is_hidden("#playAll")
        assert "第 4 条" in p.locator("#rows .episode").first.inner_text()
        assert "第 1 条" in p.locator("#rows .episode").nth(1).inner_text()
        assert "第 2 条" in p.locator("#rows .episode").last.inner_text()
        if app:capture(p,"played")
        for width in (320,390,430):
            p.set_viewport_size({"width":width,"height":795})
            assert p.evaluate("document.body.scrollWidth<=innerWidth")
        p.locator("#rows .episode").nth(1).click()
        p.wait_for_selector("#seek")
        assert p.evaluate("calls.at(-1)==='playQueued' && tab.Media==='BV0000000002:1'")
        p.click("#mineBtn")
        p.click("#laterBtn")
        p.wait_for_selector("#rows .episode")
        p.evaluate("window.offline=true")
        p.click("#reloadLib")
        p.wait_for_selector("#listStatus:has-text('已保留')")
        p.locator("#rows .episode").nth(2).click()
        assert p.evaluate("calls.at(-1)==='later'")
        p.evaluate("window.offline=false")
        p.click("#reloadLib")
        p.wait_for_selector("#rows .episode")
        p.locator("#rows .episode").nth(2).click()
        p.wait_for_selector("#seek")
        assert p.evaluate("calls.at(-1)==='playWatch' && tab.Media==='BV0000000004:1' && localStorage.yaoAddTo==='account'")
        p.click("#queueBtn")
        p.wait_for_selector("#useAccount[aria-pressed=true]")
        assert p.is_hidden("#tempFilters") and p.is_visible("#playAll")
        print("APK" if app else "Web","history, replay, cached error, retry and queue sources OK")
        p.close()
    assert not errors, errors
    browser.close()
