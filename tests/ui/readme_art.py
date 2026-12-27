"""Assemble a project cover from real UI captures. See docs/BUILD.md for inputs."""
import base64
import os
import shutil
from pathlib import Path
from playwright.sync_api import sync_playwright

base=Path(__file__).resolve().parents[2]
staging=Path(os.environ["YAOLINK_PREVIEW"])
out=base/"docs"/"images"
out.mkdir(parents=True,exist_ok=True)
shots="home compact series manage account pick confirm files desktop updates web-control".split()
for name in shots:
    shutil.copyfile(staging/(name+".png"),out/(name+".png"))
for source, target in [("phone-controls", "control"), ("phone-timing", "timing"), ("phone-countdown", "shutdown")]:
    shutil.copyfile(staging/(source+".png"),out/(target+".png"))
def inline(path):
    mime="svg+xml" if path.suffix==".svg" else "png"
    return "data:image/"+mime+";base64,"+base64.b64encode(path.read_bytes()).decode()
html="""<!doctype html><html lang="zh-CN"><meta charset="utf-8">
<style>
*{box-sizing:border-box}
body{margin:0;width:1440px;height:620px;overflow:hidden;background:#101914;font-family:system-ui,'Noto Sans CJK SC',sans-serif;color:#f2f8f1}
section{isolation:isolate;height:100%;position:relative;overflow:hidden;background:radial-gradient(ellipse 860px 620px at 86% 19%,#42653c 0%,#2c4933 39%,transparent 92%),radial-gradient(ellipse 750px 660px at 15% 110%,#253c2b,transparent 92%),#101914}
section:before{content:"";position:absolute;inset:0;background:radial-gradient(#d6ffa922 1px,transparent 1.25px) 0 0/19px 19px;mask-image:linear-gradient(70deg,transparent 28%,black 100%)}
section:after{content:"";width:940px;height:940px;position:absolute;right:-117px;top:-88px;border-radius:50%;z-index:-1;box-shadow:0 0 0 1px #c9fb862e,0 0 0 95px #c9fb8605,0 0 0 96px #c9fb8624,0 0 0 194px #c9fb8602,0 0 0 195px #c9fb861a}
main{position:absolute;top:115px;left:72px}
header{display:flex;align-items:center;gap:17px;font-size:22px;color:#c6f893;font-weight:540}
header img{width:57px}
h1{font-family:Arial,sans-serif;font-size:106px;color:white;letter-spacing:-6px;margin:36px 0 11px;line-height:1.1}
h2{font-size:38px;line-height:1.4;margin:0;letter-spacing:1px;font-weight:650}
p{margin:17px 0 0;font-size:23px;color:#bdd0c1}
footer{display:flex;gap:24px;margin-top:58px;font:500 18px system-ui;color:#deebde;align-items:center}
footer b{font-weight:500}
footer i{height:4px;width:4px;border-radius:2px;background:#c0f188}
figure{position:absolute;overflow:hidden;margin:0;box-shadow:0 22px 54px #020c078c,0 1px 6px #020c072b;background:#141e19;border:1.5px solid #5c7763;padding:6px;border-radius:21px}
figure img{width:100%;display:block;border-radius:15px}
.pc{width:635px;left:558px;top:53px}
.phone{width:250px;right:57px;bottom:32px;padding:7px;background:#0c120f;border:2px solid #8caa8f;border-radius:35px}
.phone img{border-radius:27px}
</style><section>
<main><header><img src="LOGO">个人局域网助手</header><h1>YaoLink</h1>
<h2>手机选片，电脑播放</h2><p>文件互传　·　剪贴板　·　电脑控制</p>
<footer><b>Windows</b><i></i><b>Android</b><i></i><b>Web</b></footer>
</main>
<figure class="pc"><img src="DESKTOP"></figure><figure class="phone"><img src="MOBILE"></figure>
</section></html>"""
html=html.replace("LOGO",inline(base/"ui/web"/"logo.svg")).replace("DESKTOP",inline(out/"desktop.png")).replace("MOBILE",inline(out/"home.png"))
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    p=browser.new_page(viewport={"width":1440,"height":620},device_scale_factor=1.4)
    p.set_content(html)
    p.evaluate("document.fonts.ready")
    assert p.evaluate("Array.from(document.images).every(i=>i.complete&&i.naturalWidth>0)")
    p.screenshot(path=out/"cover.png")
    browser.close()
