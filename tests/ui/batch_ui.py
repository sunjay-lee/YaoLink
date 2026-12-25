"""App and Web batch flows, with isolated account responses and no external traffic."""
from pathlib import Path
base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base,"refresh_ui_fixture","exec"))
stub+="""
const prior=respond;
window.reads=[]; window.allowDelete=true; window.unavailable=false; window.writes=[];window.preview=null;
const saved=prior("cmd",JSON.stringify({Action:"watchQueue"})).rows;
respond=(path,body)=>{
 if(path==="state"){
   let d=prior(path,body); d.features.ManageLater=allowDelete;
   d.tabs[0].WatchCount=saved.length;return d
 }
 if(path==="cmd"){
   const cmd=JSON.parse(body), a=cmd.Action;
   if(a==="previewBatch"){
     window.preview=cmd;
     return {ticket:"x".repeat(48),keys:cmd.Keys,total:cmd.Keys.length}
   }
   if(a==="cancelBatch")return true;
   if(a==="batchStep"){
     if(!preview.Keys.includes(cmd.Item)||!allowDelete)throw Error("未授权");
     writes.push(cmd.Item);
     let i=saved.findIndex(r=>r.key===cmd.Item);
     if(i>=0)saved.splice(i,1);
     tab.QueueRevision++;
     const result={verified:true,waitMs:80};
     if(cmd.Item === preview.Keys.at(-1))
       result.watch={rows:saved,revision:tab.QueueRevision,synced:Math.floor(Date.now()/1000)};
     return result;
   }
   if(a==="watchQueue"||a==="watchView"){
     reads.push(a);
     if(unavailable) throw Error("模拟网络中断");
     return {rows:saved,revision:tab.QueueRevision};
   }
 }
 return prior(path,body);
};"""
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    for app in (True,False):
        p=page_for(app)
        p.click("#biliCard");p.wait_for_selector("#now")
        p.click("#now");p.wait_for_selector("#groupPlus")
        for w,h in [(320,660),(390,804),(440,850),(800,390),(390,804)]:
            p.set_viewport_size({"width":w,"height":h})
            assert p.evaluate("document.querySelector('#sheet').scrollWidth<=innerWidth"),(w,h)
        p.click("#pickRows")
        for i in (1,2,3):p.locator("#rows .episode").nth(i).click()
        assert p.locator(".episode.picked").count()==3
        if app:capture(p,"pick")
        p.click("#minusSel")
        p.wait_for_selector("#okBatch")
        assert p.locator("#checkNames li").count()==3 and not p.evaluate("writes")
        if app:p.evaluate("appBack()")
        else:p.keyboard.press("Escape")
        p.wait_for_selector("#checkBatch",state="hidden")
        assert not p.evaluate("writes") and p.is_visible("#minusSel")
        p.click("#selectGroup");p.click("#selectGroup")
        assert p.is_disabled("#minusSel")
        p.fill("#query","一面湖")
        p.wait_for_function("document.querySelectorAll('#rows .episode').length===2")
        p.click("#selectGroup")
        assert p.locator(".episode.picked").count()==2 and "已选 2 " in p.inner_text("#seriesLabel")
        p.click("#plusSel");p.wait_for_selector("#okBatch")
        assert p.locator("#checkNames li").count()==2
        p.click("#abortBatch")
        if app:
            p.evaluate("appBack()")
            assert p.is_visible("#pickRows") and not p.is_visible("#minusSel")
        p.click("#dismiss")
        p.click("#queueBtn");p.click("#manageQ")
        if app:
            p.evaluate("appBack()")
            assert p.is_visible("#manageQ") and not p.is_visible("#selectPage")
            p.click("#manageQ")
        p.click("#selectPage")
        assert p.locator(".picked").count()==20
        p.click("#selectPage")
        assert p.is_disabled("#removeSel")
        p.locator("#rows .episode").first.click()
        p.locator("#rows .episode").nth(2).click()
        if app:capture(p,"manage")
        p.click("#nextPage")
        p.locator("#rows .episode").last.click()
        p.fill("#watchQuery","城市漫游")
        assert p.locator("#rows .episode").count()==4
        assert "3" in p.inner_text("#removeSel")
        p.click("#reloadLib")
        assert "3" in p.inner_text("#removeSel")
        p.fill("#watchQuery","")
        p.evaluate("scrollTo(0,document.documentElement.scrollHeight)")
        p.wait_for_timeout(140)
        assert p.evaluate("""()=>{const b=document.getElementById('removeSel'),r=b.getBoundingClientRect();
          return r.top>=60 && r.bottom<=innerHeight && b.contains(document.elementFromPoint(r.left+10,r.top+12))}""")
        p.click("#removeSel");p.wait_for_selector("#okBatch")
        keys=["BV0000000002:1","BV0000000004:1","BV0000000028:1"]
        assert p.evaluate("preview.Origin")== "watchQueue" and p.evaluate("preview.Keys")==keys
        if app:capture(p,"confirm")
        p.click("#abortBatch")
        assert not p.evaluate("writes") and "3" in p.inner_text("#removeSel")
        before = p.evaluate("reads.slice()")
        p.click("#removeSel");p.click("#okBatch")
        p.wait_for_selector("#checkBatch",state="hidden",timeout=6500)
        p.wait_for_selector("#libInfo:has-text('22 条')")
        assert p.evaluate("writes")==keys
        # Accept the verified list even when the next status poll advertises a new revision.
        p.wait_for_function("!working")
        p.evaluate("poll()")
        assert p.evaluate("reads")==before, "successful deletion requested another list"
        p.fill("#watchQuery","BV0000000028")
        assert p.locator("#rows .episode").count()==0
        p.fill("#watchQuery","")
        p.evaluate("unavailable=true")
        p.click("#reloadLib");p.wait_for_selector("#listStatus:has-text('已保留')")
        assert p.is_disabled("#playAll") and not p.is_visible("#manageQ")
        p.evaluate("unavailable=false;allowDelete=false;poll()")
        p.wait_for_selector("#now")
        p.click("#queueBtn")
        p.wait_for_selector("#rows .episode")
        assert not p.is_visible("#manageQ")
        p.locator(".options").first.click()
        assert "移除" not in p.inner_text("#choices")
        p.click("#cancelChoice");p.click("#homeBtn")
        p.click("#now");p.click("#pickRows");p.click("#selectGroup")
        assert not p.is_visible("#minusSel")
        print("App" if app else "Web","selection across pages and search, long scroll, cancel, verified list without refresh, stale data and permissions OK")
        p.close()
    assert not errors,errors
    browser.close()
