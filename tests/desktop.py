"""Desktop integration test with temporary config and a simulated loopback adapter."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

from playwright.sync_api import sync_playwright

BASE = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw:
    config = Path(tmp)
    source = config / "source"
    shutil.copytree(BASE, source, ignore=shutil.ignore_patterns(".git", "*.exe", "*.apk"))
    entry = source / "main.go"
    entry.write_text(entry.read_text().replace(
        "out := []network{}",
        '_,sn,_:=net.ParseCIDR("127.0.0.0/8");return []network{{"127.0.0.2","Test LAN",sn}};out:=[]network{}',
    ).replace("|| !ip.IsPrivate()", "|| !ip.IsLoopback()"))
    binary = config / "host"
    subprocess.run(["go", "build", "-buildvcs=false", "-o", binary, "."], cwd=source, check=True)
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    pc = browser.new_page(viewport={"width": 1260, "height": 800})
    pc.on("dialog", lambda dialog: dialog.accept())
    phone = browser.new_page(viewport={"width": 380, "height": 800}, is_mobile=True)
    for page in (pc, phone):
        page.set_default_timeout(14000)
    for i in range(2):
        host = subprocess.Popen([binary], env=dict(os.environ, XDG_CONFIG_HOME=tmp))
        try:
            time.sleep(.5)
            assert host.poll() is None
            pc.goto("http://127.0.0.1:39821/")
            if not i:
                pc.click("#start")
                pc.wait_for_selector("#invite:enabled")
                assert not pc.is_checked("#compat")
                pc.check("#compat")
                pc.wait_for_selector("#webMode:enabled")
                pc.click("[data-panel=media]")
                pc.click("#proSet")
                pc.wait_for_selector("#allowLater:checked",state="attached")
                pc.get_by_role("button",name="队列与播放器").click()
                pc.wait_for_selector("#allowLaterWrite:enabled")
                assert not pc.is_checked("#allowLaterWrite") and pc.is_checked("#allowSeries")
                pc.check("#allowLaterWrite")
                pc.wait_for_selector("#allowLaterWrite:enabled:checked")
                pc.uncheck("#allowLaterWrite")
                pc.wait_for_selector("#allowLaterWrite:enabled:not(:checked)")
                print("Read permissions, independent write opt-in and opt-out OK")
                pc.click("[data-panel=connect]")
                pc.click("#invite")
                pc.wait_for_selector("#appQR")
                assert pc.get_attribute("#appQR","src").startswith("data:image/png;base64,")
                pc.check("#autoLAN")
                pc.wait_for_timeout(350)
                pc.click("#webMode")
                pc.wait_for_selector("#qr")
                code = pc.inner_text("#code").replace(" ","")
                phone.goto("http://127.0.0.2:39821/#" + code)
                phone.wait_for_selector("#portal")
                pc.uncheck("#compat")
                pc.wait_for_selector("#appQR")
                print("App invite, web session and Web disable OK")
            else:
                pc.wait_for_selector("#appOffer")
                assert pc.is_checked("#autoLAN") and not pc.is_checked("#compat")
                assert pc.input_value("#nets") == "127.0.0.2"
                pc.click("#start")
                pc.wait_for_selector("#waiting")
                assert not pc.is_checked("#autoLAN")
                print("Auto-restore, Web opt-out persistence and explicit stop OK")
            pc.click("[data-panel=app]")
            pc.click("#quit")
            host.wait(timeout=5)
        finally:
            if host.poll() is None:
                host.terminate()
                host.wait(timeout=5)
