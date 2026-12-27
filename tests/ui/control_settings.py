"""Drive the shipped desktop page with simulated local responses; never touches power settings."""
import mimetypes
import os
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright, expect

root = Path(__file__).resolve().parents[2] / "ui/web"
app = dict(Name="我的手机", App=True, Power=True, ID="aa38be57c1", IP="192.168.1.43")
web = dict(App=False, ID="35739e3278", IP="192.168.1.44")
host = dict(ip="192.168.1.42", auto=True, port="39821", canAuto=True, web=False,
            nets=[dict(IP="192.168.1.42", Name="以太网")], features={}, ready=True,
            devices=[app, web], count=1)
nic = "192.168.1.42    Realtek Gaming GbE Family Controller"
addon = dict(State="absent", Pairing="unpaired", Enabled=False, NeedsUpdate=False, Networks=[nic])
launches, edits = [], []
cancel = False

def mock(route):
    path = urlparse(route.request.url).path.lstrip("/")
    if path in ["admin.html", "admin.js", "link.js", "icons.js", "logo.svg", "ui.css"]:
        return route.fulfill(path=root / path, content_type=mimetypes.guess_type(path)[0])
    value = []
    if path == "unlockAction":
        assert route.request.method == "POST"
        args = route.request.post_data_json
        launches.append(args)
        if cancel:
            return route.fulfill(status=409, body="已取消操作", content_type="text/plain;charset=utf-8")
        op = args["Action"]
        if op == "install":
            addon.update(State="running")
        elif op == "pair":
            addon.update(Pairing="pending" if addon["Pairing"]=="unpaired" else "paired")
        elif op == "renew":
            addon.update(Pairing="unpaired", Enabled=False)
        elif op in ("enable", "disable"):
            addon.update(Enabled=op=="enable")
        elif op == "uninstall":
            addon.update(State="absent", Enabled=False, Pairing="unpaired")
        elif op == "update":
            addon.update(State="running", NeedsUpdate=False)
        else:
            raise AssertionError(op)
        value = True
    if path == "unlockStatus":
        value = addon
    if path in ("allowSession", "allowShutdown"):
        req = route.request.post_data_json
        assert req["ID"] == app["ID"]
        app["Session" if path == "allowSession" else "Power"] = req["Enabled"]
        edits.append((path, req["Enabled"]))
    if path == "cancelShutdown":
        assert route.request.post_data_json == {"ID":"job"}
        host.pop("shutdown")
    if path in ("status", "allowSession", "allowShutdown", "cancelShutdown"):
        value = host
    if path == "startup":
        value = False
    route.fulfill(json=value)

with sync_playwright() as pw:
    b = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    p = b.new_page(viewport={"width": 1200, "height": 800})
    p.set_default_timeout(4000)
    errors = []
    p.on("pageerror", lambda e: errors.append(str(e)))
    p.on("dialog", lambda d: d.accept())
    p.route("**/*", mock)
    p.goto("http://127.0.0.1:39821/admin.html")
    L = p.locator
    def refresh():
        p.evaluate("() => refreshAddon(true)")
    def shot(name):
        if os.getenv("UI_SHOTS"):
            p.screenshot(path=Path(os.environ["UI_SHOTS"])/(name+".png"),full_page=True)
    expect(L("#devices .line")).to_have_count(2)
    expect(L("#devices input, #pane-connect [data-goto=control], #pane-app [data-goto=control]")).to_have_count(0)
    expect(L("[data-grant]")).to_have_count(2)
    assert not launches
    shot("pc-connect")
    p.click("[data-panel=control]")
    expect(L("#addonStatus")).to_have_text("未安装")
    expect(L("#controlDevices .controlDevice")).to_have_count(1)
    grant, power = L("[data-grant=Session]"), L("[data-grant=Power]")
    expect(grant).not_to_be_checked()
    expect(power).to_be_checked()
    for box in (grant, power, power, grant, grant):
        box.click()
        expect(box).to_be_enabled()
    assert edits == [("allowSession",True), ("allowShutdown",False), ("allowShutdown",True),
                     ("allowSession",False), ("allowSession",True)], edits
    expect(L("#loginPanel details, #manageLogin, #loginManagement")).to_have_count(0)
    pair, renew, toggle = L("[data-task=pair]"), L("[data-task=renew]"), L("#allowLogin")
    expect(pair).to_be_disabled()
    expect(toggle).to_be_disabled()
    expect(L("#wireChoice")).to_be_hidden()
    shot("pc-install")
    addon.update(Networks=[])
    refresh()
    expect(L("[data-task=install]")).to_be_disabled()
    addon.update(Networks=["192.168.3.1    Adapter 2",nic])
    refresh()
    expect(L("#wireChoice")).to_be_visible()
    expect(L("#loginNic")).to_have_value(host["ip"])
    p.click("[data-task=install]")
    expect(L("#addonStatus")).to_have_text("已安装")
    assert launches == [dict(Action="install",IP=host["ip"])]
    expect(pair).to_be_enabled()
    expect(toggle).to_be_disabled()
    expect(L("[data-task=uninstall]")).to_be_visible()
    pair.click()
    expect(pair).to_have_text("继续配对")
    expect(renew).to_be_visible()
    expect(toggle).to_be_disabled()
    pair.click()
    expect(L("#pairState")).to_have_text("已配对")
    expect(toggle).to_be_enabled()
    expect(toggle).not_to_be_checked()
    cancel = True
    toggle.click()
    expect(L("#toast")).to_be_hidden()
    expect(L("#loginError")).to_be_hidden()
    expect(toggle).to_be_enabled()
    expect(toggle).not_to_be_checked()
    cancel = False
    toggle.click()
    expect(toggle).to_be_checked()
    expect(L("#loginError")).to_be_hidden()
    expect(pair).to_be_hidden()
    expect(renew).to_be_visible()
    addon.update(Networks=[nic])
    refresh()
    shot("pc-ready")
    for ww in [900,740,390,320,1240]:
        p.set_viewport_size(dict(width=ww,height=812))
        assert p.evaluate("document.documentElement.scrollWidth <= innerWidth"),ww
    toggle.click()
    expect(toggle).not_to_be_checked()
    expect(renew).to_be_visible()
    assert addon["Pairing"]=="paired"
    addon.update(Pairing="unknown")
    refresh()
    expect(pair).to_have_text("确认配对")
    expect(toggle).to_be_disabled()
    pair.click()
    expect(toggle).to_be_enabled()
    addon.update(NeedsUpdate=True,Enabled=True)
    refresh()
    expect(L("[data-task=update]")).to_have_text("更新组件")
    expect(renew).to_be_disabled()
    shot("pc-update")
    p.click("[data-task=update]")
    expect(renew).to_be_enabled()
    expect(toggle).to_be_checked()
    addon.update(State="stopped")
    refresh()
    expect(L("[data-task=update]")).to_have_text("启动组件")
    p.click("[data-task=update]")
    expect(renew).to_be_enabled()
    renew.click()
    expect(pair).to_be_enabled()
    expect(toggle).not_to_be_checked()
    expect(toggle).to_be_disabled()
    p.click("[data-task=uninstall]")
    expect(L("[data-task=install]")).to_be_enabled()
    addon.update(State="unknown")
    refresh()
    expect(L("#retryEngine")).to_be_visible()
    expect(L("[data-task=install]")).to_be_hidden()
    for state in ["changing", "unavailable"]:
        addon.update(State=state)
        refresh()
        expect(L("#loginPanel button:enabled:visible")).to_have_count(0)
        expect(toggle).to_be_disabled()
    host.update(devices=[web], offline=[app], shutdown=dict(phase="waiting",device="手机",left=23,id="job"))
    p.evaluate("() => update()")
    expect(L("#controlDevices small")).to_contain_text("未连接")
    expect(L("#ctrlCountdown")).to_be_visible()
    L("#ctrlCancel").click()
    expect(L("#ctrlCountdown")).to_be_hidden()
    host.update(offline=[])
    p.evaluate("() => update()")
    expect(L("#noPhones")).to_be_visible()
    expect(L("[data-grant]")).to_have_count(0)
    assert [l["Action"] for l in launches] == ["install","pair","pair","enable","enable","disable","pair","update","update","renew","uninstall"],launches
    assert all(l["IP"]==(host["ip"] if l["Action"] in ("install","renew") else "") for l in launches)
    assert not errors,errors
    b.close()
    print("PASS  Per-app grants, no duplicates, Web exclusion, offline, shutdown cancel, initial install, NIC choice, pairing, enable/cancel, pause, legacy, update, start, renew, removal, unknown, widths 320–1240")
