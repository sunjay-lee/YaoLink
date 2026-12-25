"""Rehearse multi-select, permission, cancellation and long-press flows with no account traffic."""
from pathlib import Path
base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base,"refresh_ui_fixture","exec"))
stub+="""
const prior=respond;
window.temp=items.slice(1,26).map((r,i)=>({...r,group:i<4?'demo':"",groupName:'山野漫游 · 旅行影像集',rank:0}));
window.writes=0;window.allowDelete=true;window.unavailable=false;
respond=(path,body)=>{
 if(path==="state"){
  let d=prior(path,body);d.features.LaterDelete=allowDelete;d.tabs[0].TempCount=temp.length;return d;
 }
 if(path==="cmd"){
  const cmd=JSON.parse(body);
  const a=cmd.Action;
  if(a==="queue")return {rows:temp,auto:true,revision:tab.QueueRevision}
  if(a==="removeMany"){
   temp=temp.filter(x=>!cmd.Keys.includes(x.key));
   tab.QueueRevision++;
   return {removed:cmd.Keys.length}
  }
  if(a==="previewBatch")return {ticket:"x".repeat(48),keys:cmd.Keys,total:cmd.Keys.length}
  if(a==="cancelBatch")return true;
  if(a==="batchStep"){writes++;return {verified:true}}
  if(a==="watchQueue"&&unavailable)throw Error("模拟网络中断")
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
        p.click("#pickRows");p.locator("#rows .episode").nth(1).click();p.locator("#rows .episode").nth(2).click()
        p.locator("#rows .episode").nth(3).click()
        assert p.locator(".episode.picked").count()==3
        p.click("#swapDest")
        if app:capture(p,"pick")
        p.click("#minusSel")
        p.wait_for_selector("#okBatch")
        assert p.locator("#checkNames li").count()==3 and p.evaluate("writes")==0
        if app:capture(p,"confirm")
        if app:p.evaluate("appBack()")
        else:p.keyboard.press("Escape")
        p.wait_for_selector("#checkBatch",state="hidden")
        assert p.evaluate("writes")==0 and p.is_visible("#minusSel")
        p.click("#selectGroup");p.click("#selectGroup")
        assert p.is_disabled("#minusSel")
        p.fill("#query","一面湖")
        p.wait_for_function("document.querySelectorAll('#rows .episode').length===2")
        p.click("#selectGroup")
        assert p.locator(".episode.picked").count()==2 and "已选 2 /" in p.inner_text("#seriesLabel")
        p.click("#plusSel");p.wait_for_selector("#okBatch")
        assert p.locator("#checkNames li").count()==2
        p.click("#abortBatch")
        p.evaluate("allowDelete=false;poll()")
        p.wait_for_selector("#sheet",state="hidden")
        p.click("#now");p.click("#pickRows");p.click("#selectGroup");p.click("#minusSel")
        p.wait_for_selector("#listStatus:has-text('允许')")
        assert not p.is_visible("#checkBatch") and p.evaluate("writes")==0
        p.click("#dismiss")
        p.click("#toTemp")
        p.click("#mineBtn");p.click("#updatesBtn")
        quick=p.locator(".quickAdd").first
        quick.click(delay=660)
        p.wait_for_selector("#listStatus:has-text('已同步')")
        assert p.evaluate("calls.filter(x=>x==='addLater').length===1 && !calls.includes('enqueue') && localStorage.yaoAddTo==='temp'")
        quick.click();p.wait_for_selector("#listStatus:has-text('已加入临时')")
        assert p.evaluate("calls.filter(x=>x==='enqueue').length===1")
        p.click("#followSwitch")
        assert p.get_attribute("#followSwitch","aria-pressed")=="false"
        p.click("#queueBtn");p.wait_for_selector(".queueGroup")
        p.wait_for_timeout(200)
        if app:capture(p,"group")
        p.click("#manageQ");p.locator("#rows .episode").nth(2).click()
        p.locator("#rows .episode").nth(4).click();p.click("#removeSel")
        p.click("#okBatch");p.wait_for_selector("#manageQ")
        assert p.evaluate("temp.length")==17
        p.click("#useAccount");p.wait_for_selector("#nextPage")
        p.click("#playAll");p.wait_for_selector("#seek")
        assert p.evaluate("tab.QueueMode==='account' && localStorage.yaoAddTo==='temp'")
        p.click("#queueBtn");p.wait_for_selector("#nextPage")
        p.evaluate("unavailable=true")
        p.click("#reloadLib")
        p.wait_for_selector("#listStatus:has-text('已保留')")
        assert p.is_disabled("#playAll") and p.locator("#rows .episode").count()==20
        p.evaluate("unavailable=false");p.click("#reloadLib");p.wait_for_selector("#playAll:enabled")
        p.close()
        print("APK assets" if app else "Web","selection + scoped search, confirmation, cancellation, grant revocation, alternate hold, fixed target, bulk removal and failed refresh recovery OK")
    assert not errors,errors
    browser.close()
