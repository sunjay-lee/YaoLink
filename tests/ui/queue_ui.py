"""Verify accessible remote layout, watch-only navigation and direct native control."""
from pathlib import Path
base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base,"refresh_ui_fixture","exec"))
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    for app in (True,False):
        p=page_for(app)
        p.click("#biliCard")
        p.wait_for_selector("#cover")
        p.evaluate('tab.Title="这是一段用于测试多行标题的视频名称，第一季第三集，特别加长的标题";tab.PartTitle="这是播放中的视频分集标题";poll()')
        p.wait_for_selector("#part")
        assert not p.locator("#tempFilters,#addTarget,#queueStatus,#dest,#laterBtn,#useLocal,#useAccount,#followPref,#browsePick").count()
        for w,h in [(568,320),(640,360),(844,390),(320,568),(360,640),(360,740),(390,844),(432,960),(390,804)]:
            p.set_viewport_size({"width":w,"height":h})
            p.evaluate("scrollTo(0,0)")
            measures=p.evaluate("""()=>{
                let rect=id=>document.getElementById(id).getBoundingClientRect(), full=rect('full');
                return [innerWidth,innerHeight,full.bottom,rect("speeds").bottom,rect("dock").top,
                  document.documentElement.scrollWidth,document.getElementById("full").contains(
                    document.elementFromPoint(full.x+full.width/2,full.y+full.height/2))];
            }""")
            print("App" if app else "Web",measures)
            assert max(measures[2:4])<=measures[4] and measures[5]<=w and measures[6]
        p.evaluate('tab.Title="山野漫游 · 雪中的森林";tab.PartTitle="冬季特辑 · 第 2 集";poll()')
        p.wait_for_selector("#title:has-text('山野漫游')")
        if app:capture(p,"compact")
        p.click("#full")
        p.wait_for_selector("#fullLabel:text-is('全屏')")
        p.click("#full")
        p.wait_for_selector("#fullLabel:text-is('退出全屏')")
        p.select_option("#target","system")
        p.wait_for_selector("#sysControls")
        p.select_option("#target","demo/1")
        p.wait_for_selector("#webControls")
        for btn in ["discoverBtn","mineBtn","queueBtn"]:
            p.click("#"+btn)
            assert not p.is_visible("#playerChoice") and not p.is_visible("#now")
        p.wait_for_selector("#manageQ")
        if app:capture(p,"account")
        p.fill("#watchQuery","bv0000000028")
        assert not p.is_visible("#playAll") and "B 站列表" in p.inner_text("#syncHint")
        assert p.locator("#rows .episode").count()==1
        p.locator("#rows .episode").first.click()
        p.wait_for_selector("#seek")
        assert p.evaluate("tab.Media==='BV0000000028:1' && tab.NativeWatch")
        p.click("#mode")
        assert not p.is_visible("#dock") and p.is_visible("#full")
        p.close()
    assert not errors,errors
    browser.close()
