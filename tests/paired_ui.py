"""Same-IP App/Web, Chrome pairing UI and ZXing. Only simulated loopback adapters."""
from pathlib import Path
from playwright.sync_api import sync_playwright
import json, os, shutil, subprocess, tempfile, time

BASE = Path(__file__).resolve().parents[1]
PC = "http://127.0.0.1:39821/"
WEB = "http://127.0.0.2:39821/"
zx = os.environ["ZXING"]
cs = os.environ["YAOLINK_CONSCRYPT_JAR"]


def run(*args):
    return subprocess.check_output(args, text=True).strip()


with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw:
    temp = Path(tmp)
    src = temp / "source"
    shutil.copytree(BASE, src, ignore=shutil.ignore_patterns(".git", "*.exe", "*.apk"))
    entry = src / "main.go"
    entry.write_text(entry.read_text().replace(
        "out := []network{}",
        '_,sn,_:=net.ParseCIDR("127.0.0.0/8");return []network{{"127.0.0.2","Test LAN",sn}};out:=[]network{}',
    ).replace("|| !ip.IsPrivate()", "|| !ip.IsLoopback()"))
    sec = src / "secure.go"
    sec.write_text(sec.read_text().replace("|| !ip.IsPrivate()", "|| !ip.IsLoopback()"))
    tls = src / "android/src/SecureLink.java"
    tls.write_text(tls.read_text().replace("isSiteLocalAddress()", "isLoopbackAddress()"))
    compile_files = [tls, src / "android/src/PairCode.java", src / "android/src/PreviewGeometry.java",
                     *[src / "tests" / i for i in ("ScanCheck.java", "Probe.java", "SigningProvider.java")]]
    run("java", "-m", "jdk.compiler/com.sun.tools.javac.Main", "-d", tmp, "-cp", zx, *compile_files)
    key = temp / "test.p12"
    run("keytool", "-genkeypair", "-keyalg", "EC", "-groupname", "secp256r1", "-alias",
        "test", "-keystore", key, "-storepass", "test-only", "-dname", "CN=Test")
    binary = temp / "host"
    subprocess.run(["go", "build", "-buildvcs=false", "-o", binary, "."], cwd=src, check=True)
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    pc = browser.new_page(viewport={"width": 1280, "height": 900})
    pc.on("dialog", lambda dialog: dialog.accept())
    web = browser.new_page(viewport={"width": 390, "height": 810}, is_mobile=True)
    for page in (pc, web):
        page.set_default_timeout(11000)
    host = subprocess.Popen([binary], env=dict(os.environ, XDG_CONFIG_HOME=tmp))

    def scan(p, selector):
        im = temp / "qr.png"
        p.locator(selector).screenshot(path=im)
        return run("java", "-cp", tmp + os.pathsep + zx, "cn.yaolink.lan.ScanCheck", im)

    def call(path, body=None, status=200):
        result = run("java", "-DuseConscrypt=true", "-DallowDigestNone=true",
                     "-cp", tmp + os.pathsep + cs, "cn.yaolink.lan.Probe",
                     key, ip, pin, path, json.dumps(body or {}))
        assert result.split()[0] == str(status), path
        if status==200:
            return json.loads(result.splitlines()[1])

    try:
        time.sleep(.45)
        pc.goto(PC)
        pc.click("#start")
        pc.wait_for_selector("#invite:enabled")
        assert not pc.is_checked("#compat")
        pc.check("#compat")
        pc.wait_for_selector("#webMode:enabled")
        pc.click("#invite")
        pc.wait_for_selector("#appQR")
        a = scan(pc, "#appQR")
        pc.click("#refreshAppCode")
        pc.wait_for_timeout(550)
        invitation = scan(pc, "#appQR")
        kind, ip, pin, code = invitation.split("|")
        assert kind == "yaolink3" and ip == "127.0.0.2" and a != invitation
        for dpi in [1.25, 1.5, 2]:
            p = browser.new_page(viewport={"width":1040,"height":810},device_scale_factor=dpi)
            p.goto(PC)
            assert scan(p, "#appQR") == invitation
            p.close()
        pc.click("#webMode")
        ref = scan(pc, "#qr")
        assert ref.startswith(WEB+"#")
        web.goto(ref)
        web.wait_for_selector("#portal")
        web_id = web.evaluate("myDevice.ID")
        print("App code at 100/125/150/200%, Web code, 80 aspect checks and TLS error mapping OK")
        call("enroll", {"Code":a.split("|")[-1], "Name":"Test phone"}, 403)
        call("enroll", {"Code":code, "Name":"Test phone"})
        call("state", status=425)
        # The Web pairing card remains usable. A separate alert can bring
        # the pending approval into view even from another settings section.
        pc.click("[data-panel=app]")
        pc.wait_for_selector("#pairAlert")
        pc.click("#pairAlert")
        pc.wait_for_selector("#approval")
        assert pc.is_visible("#approve") and not pc.is_visible("#pairAlert")
        pc.click("#approve")
        app = call("state")
        app_id = app["self"]["ID"]
        assert app_id != web_id and app["self"]["IP"] == web.evaluate("myDevice.IP")
        pc.wait_for_selector("#sharedIP")
        assert pc.locator("#devices .where").count() == 2
        pc.click("[data-panel=transfer]")
        pc.check("#allowFiles")
        pc.wait_for_selector("#peer")
        pc.select_option("#peer", value=app_id)
        pc.check("#gFiles")
        pc.wait_for_timeout(450)
        assert call("state")["self"]["Files"] and not web.evaluate("myDevice.Files")
        assert all(any(o.startswith(k) for o in pc.locator("#peer option").all_text_contents())
                   for k in ("Web", "App"))
        print("Same address, separate sessions, independent grants OK")
        pc.click("[data-panel=connect]")
        pc.uncheck("#compat")
        pc.locator("#devices .line").nth(1).wait_for(state="detached")
        assert call("state")["self"]["ID"] == app_id
        pc.check("#compat")
        pc.click("#webMode")
        web.goto("about:blank")
        web.goto(scan(pc, "#qr"))
        web.wait_for_selector("#portal")
        pc.wait_for_selector("#sharedIP")
        pc.click("[data-panel=transfer]")
        assert pc.input_value("#peer") == app_id
        call("leave")
        pc.locator("#devices .line").nth(1).wait_for(state="detached")
        assert pc.input_value("#peer") == "" and pc.is_disabled("#gFiles")
        assert web.evaluate("api('state',{},key).then(d=>d.self.ID===myDevice.ID)")
        print("Web off/on without breaking App, removing App without breaking Web or retargeting a transfer OK")
    finally:
        browser.close()
        host.terminate()
        host.wait(timeout=4)
