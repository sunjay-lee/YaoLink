"""Offline product screenshots from the release APK assets and desktop page.
Set YAOLINK_PREVIEW to an empty local working directory. No remote resources.
"""
from pathlib import Path
base=Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8").split("with sync_playwright() as pw:")[0]
exec(compile(base,"refresh_ui_fixture","exec"))
if not output: raise SystemExit("Set YAOLINK_PREVIEW to the screenshot staging directory")
Path(output).mkdir(parents=True,exist_ok=True)
stub+="""
const respondBase=respond;
respond=(path,body)=>{
    if(path.startsWith("link/list"))return [
        {Kind:"file",FromPC:true,Created:1798114680,ID:"demo-file-1",Size:463257112,Mode:"direct",Name:"山野漫游 · 冬日篇.mp4",Count:0,Expected:0},
        {Kind:"file",FromPC:true,Created:1798114480,ID:"demo-file-2",Size:27478558,Mode:"direct",Name:"旅行相册.zip",Count:0,Expected:0},
        {Kind:"file",FromPC:false,Created:1798114300,ID:"demo-file-3",Size:6240301,Mode:"saved",Name:"雪中的森林.jpg",Count:0,Expected:0}
    ];
    if(path==="storage/dir")return "D:/YaoLink";
    const data=respondBase(path,body);
    if(path==="status"||path==="state"){
        data.features.ManageLater=false;
        data.features.LaterWrite=false;
    }
    if(path==="state")data.shutdown=window.shotJob||{phase:"",host:"客厅电脑",canShutdown:true,canSession:true,canSchedule:true,action:""};
    return data;
};
"""
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    def shot(p,name):
        p.wait_for_timeout(320)
        p.evaluate("document.fonts.ready")
        assert p.evaluate("document.body.scrollWidth<=innerWidth")
        capture(p,name)
    p=page_for(True)
    p.wait_for_selector("#biliCard")
    shot(p,"home")
    p.evaluate("YaoNative.unlockState=()=>2;YaoNative.unlockTarget=()=>'客厅电脑 · 192.168.50.10'")
    p.click("#controlsCard")
    p.wait_for_selector("#shutdownPC:enabled")
    shot(p,"controls")
    p.evaluate("""()=>{
      const job={...desktopPower,id:'a'.repeat(48),phase:'waiting',action:'shutdown',delay:30,left:24,scheduled:true};
      window.shotJob=job;
      syncPower(job);
    }""")
    p.wait_for_selector("#timerPane")
    shot(p,"shutdown")
    p.reload();p.evaluate('startApp()');p.wait_for_selector("#biliCard")
    p.click("#menuBtn");p.click("#biliMenu summary")
    shot(p,"menu")
    p.click("#xTab")
    p.wait_for_selector("#fileBlock")
    p.get_by_text("旅行相册.zip",exact=True).wait_for()
    shot(p,"files")
    p.close()
    p=page_for(False)
    p.click("#biliCard");p.wait_for_selector("#seek")
    shot(p,"web-control")
    p.close()
    p=page_for(desktop=True)
    p.set_viewport_size({"width":1272,"height":832})
    p.click("[data-panel=media]")
    p.get_by_role("button",name="播放与稍后再看").click()
    p.wait_for_selector("#allowManageLater")
    assert not p.is_checked("#allowManageLater")
    assert not p.is_visible("#qr")
    p.evaluate("scrollTo(0,0)")
    p.wait_for_timeout(250)
    p.screenshot(path=Path(output)/"desktop.png",full_page=True)
    print("Desktop settings height",p.evaluate("document.documentElement.scrollHeight"))
    p.close()
    assert not errors,errors
    print("Screenshots generated from the APK, mobile Web and desktop settings without real device data.")
    browser.close()
