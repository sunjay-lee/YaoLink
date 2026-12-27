"""Check the candidate Git index and embedded assets. Run after staging the release."""
import json
import re
import subprocess
from pathlib import Path

root = Path(__file__).resolve().parents[1]


def read(path):
    return (root / path).read_text(encoding="utf-8")


def cmd(*args):
    return subprocess.check_output(args, cwd=root, text=True)


def check(test, message):
    if not test:
        raise SystemExit(message)


# A clean extracted source archive has no .git directory.
if (root / ".git").exists():
    tracked = set(cmd("git", "ls-files", "-z").split("\0")) - {""}
else:
    tracked = {p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()
               and not p.relative_to(root).as_posix().startswith(
                   ("dist/", "unlock/out/", "unlock/provider/build/", "unlock/win/manager/assets/"))
               and p.name != "resources_windows_amd64.syso" and "__pycache__" not in p.parts}
check(tracked, "No tracked files")
private = re.compile(
    r"(?i)(^|/)(?:sdk30|secrets?|signing|private|profiles|Outgoing|node_modules|"
    r"password(?:\.txt)?|[^/]*keystore-password[^/]*|\.env[^/]*|cookies|login data|inbox\.txt|features\.json|"
    r"(?:key|local)\.properties|[^/]+\.(?:p12|jks|jceks|pfx|pkcs12|key|keystore|"
    r"pem|log|pcap(?:ng)?|har|part|dat|apk|exe|dll|aab|idsig|zip|jar|sqlite\w*|bak))(/|$)"
)
for name in sorted(tracked):
    p = root / name
    check(p.is_file() and not p.is_symlink() and not private.search(name),
          "Unexpected release path: " + name)
    data = p.read_bytes()
    check(not re.search(rb"-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----", data),
          "Review key material: " + name)
    if not name.startswith("vendor/") and p.suffix not in {".png", ".syso"}:
        check(not re.search(rb"(?i)\b(?:SESSDATA|bili_jct|DedeUserID)=[A-Za-z0-9_%.-]{8,}", data),
              "Review account value: " + name)

check(not any("/" not in p and p.endswith((".go", ".syso")) for p in tracked),
      "Keep Go source and platform resources in their package directories")
check({"cmd/yaolink/main.go", "cmd/yaolink/rsrc_windows_amd64.syso",
       "internal/desktop/app.go", "ui/embed.go", "scripts/build.cmd"} <= tracked,
      "Desktop entry point or package missing")
assets = {"ui/" + name for name in json.loads(
    cmd("go", "list", "-buildvcs=false", "-json", "./ui"))["EmbedFiles"]}
check(assets == {p for p in tracked if p.startswith(("ui/web/", "ui/extension/"))},
      "Tracked and embedded resources do not match")
version = json.loads(read("ui/extension/manifest.json"))["version"]
check(read("LICENSE") == read("ui/extension/LICENSE"), "Extension license differs")
check(read("ui/web/licenses.txt").startswith(read("LICENSE")), "Desktop license differs")
for name in ["internal/desktop/bridge.go", "ui/extension/worker.js", "ui/web/admin.html", "ui/web/phone.js"]:
    check(version in read(name), "Check extension version in " + name)
version = "3.2.0"
check(not any(Path(p).name.casefold() == "release-cert.sha256" for p in tracked),
      "Keep release-cert.sha256 outside the repository")
check({"docs/WAKE.md", "scripts/verify_apk.py"} <= tracked, "Incomplete release files")
manifest = read("android/AndroidManifest.xml")
check(f'android:versionName="{version}"' in manifest and 'android:versionCode="30216"' in manifest
      and 'package="cn.yaolink.lan"' in manifest and 'android:label="YaoLink"' in manifest, "Check the Android identity and version")
check(f"## {version} " in read("README.md"), "Check app version in README.md")
check("bootNow" not in read("android/native.js") and "loginBlock" not in read("android/native.js"),
      "Keep one wake action in the Android control grid")
for name in ["ui/web/admin.html", "ui/web/phone.html"]:
    check("YaoLink" in read(name) and not re.search(r"Beta +[0-9]|YaoLink +[0-9]", read(name), re.I),
          "Keep the display name version-independent in " + name)
check("3.2.0.4" in read("cmd/yaolink/winres/winres.json") and
      "3.2.0.4".encode("utf-16-le") in (root / "cmd/yaolink/rsrc_windows_amd64.syso").read_bytes(),
      "Check version in Windows resource object")
check({"go.work", "unlock/win/manager/bundled_windows.go", "unlock/mobile/src/Main.java",
       "android/src/ComputerControls.java", "scripts/build-full.sh"} <= tracked, "Incomplete checkout")
check(len(set(p.casefold() for p in tracked)) == len(tracked), "Case-insensitive path collision")
for name in [x for x in tracked if x.endswith(".md") and not x.startswith("vendor/")]:
    for href in re.findall(r"\]\(([^)]+)\)", read(name)):
        if not href.startswith(("#", "https://", "http://", "mailto:")):
            target = ((root/name).parent / href.split("#")[0]).resolve().relative_to(root)
            check(target.as_posix() in tracked or any(
                entry.startswith(target.as_posix() + "/") for entry in tracked),
                f"Missing local target in {name}: {target}")
print(f"YaoLink {version}: {len(tracked)} tracked files, {len(assets)} assets. Preflight passed.")
