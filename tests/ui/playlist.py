"""Run with Playwright and Chromium. Uses synthetic metadata only."""
from pathlib import Path
from playwright.sync_api import sync_playwright
import os, json

ext = Path(__file__).resolve().parents[2] / "ui/extension"
first, second = "BV0000000001", "BV0000000002"
data = dict(bvid=first, pic="https://i0.hdslb.com/bfs/archive/demo.jpg",
    pages=[dict(page=i, cid=100+i, part=f"测试 {i}", duration=60*i,
       first_frame="https://i1.hdslb.com/bfs/storyff/a.jpg" if i==2 else "") for i in range(1,4)],
    ugc_season=dict(title="测试合集", sections=[
        dict(title="第一章", episodes=[dict(bvid=first, title="开篇")]),
        dict(title="第二章", episodes=[dict(bvid=second, title="结尾", arc=dict(pic="https://not-a-picture.invalid/bfs/archive/x.jpg"))])]))
fixture = """<meta charset="utf-8">
<div class="video-pod__list multip">
<div class="video-pod__item active" data-key="101"><div class="title">A</div></div>
<div class="video-pod__item" data-key="102"><div class="title">B</div></div>
</div>
<div class="video-pod__list section">
<div class="video-pod__item" data-key="BV0000000002"><div class="title">C</div></div>
</div>
"""
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM") or None)
    page=browser.new_page()
    page.route("**/*", lambda r:r.fulfill(content_type="text/html", body=fixture) if r.request.resource_type=="document" else r.abort())
    page.goto(f"https://www.bilibili.com/video/{first}/")
    page.evaluate("v=>{window.__INITIAL_STATE__={videoData:v}}", data)
    page.add_script_tag(path=ext/"metadata.js")
    cdp=page.context.new_cdp_session(page)
    fid=cdp.send("Page.getFrameTree")["frameTree"]["frame"]["id"]
    def isolated(name):
        ctx=cdp.send("Page.createIsolatedWorld",{"frameId":fid,"worldName":name})["executionContextId"]
        def run(expr):
            result=cdp.send("Runtime.evaluate",dict(expression=expr,contextId=ctx,awaitPromise=True,returnByValue=True))
            assert not result.get("exceptionDetails"),result
            return result["result"].get("value")
        run((ext/"playlist.js").read_text("utf-8"))
        return run
    run=isolated("yao")
    group=run("yaoPlaylist.list()")
    assert len(group["parts"])==3 and len(group["season"])==2
    assert "storyff" in group["parts"][1]["image"]
    assert "demo.jpg" in group["parts"][2]["image"]
    assert not group["season"][1]["image"]
    assert group["season"][1]["section"]=="第二章"
    assert run("(()=>{try{yaoPlaylist.pick('BV0000000042:1',yaoPlaylist.media(),true);return false}catch{return true}})()")
    page.evaluate("history.replaceState(null,'','?p=2')")
    assert run("(()=>{try{yaoPlaylist.pick('BV0000000001:3','BV0000000001:1',true);return false}catch{return true}})()")
    page.evaluate("delete window.__INITIAL_STATE__")
    backup=isolated("fallback")
    group=backup("yaoPlaylist.list()")
    assert len(group["parts"])==2 and group["season"][0]["title"]=="C"
    print("Cross-world read, mixed list, chapters, image fallback, stale and foreign entries, DOM fallback OK")
    browser.close()
