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


tracked = set(cmd("git", "ls-files", "-z").split("\0")) - {""}
check(tracked, "No tracked files")
private = re.compile(
    r"(?i)(^|/)(?:sdk30|secrets?|signing|private|profiles|Outgoing|node_modules|"
    r"password(?:\.txt)?|\.env[^/]*|cookies|login data|inbox\.txt|features\.json|"
    r"(?:key|local)\.properties|[^/]+\.(?:p12|jks|jceks|pfx|pkcs12|key|keystore|"
    r"pem|log|pcap(?:ng)?|har|part|dat|apk|exe|aab|idsig|zip|jar|sqlite\w*|bak))(/|$)"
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
for name in ["internal/desktop/bridge.go", "ui/extension/worker.js", "ui/web/phone.html", "ui/web/admin.html",
             "android/AndroidManifest.xml", "cmd/yaolink/winres/winres.json", "README.md"]:
    check(version in read(name), "Check version in " + name)
check((version + ".0").encode("utf-16-le") in (root / "cmd/yaolink/rsrc_windows_amd64.syso").read_bytes(),
      "Check version in Windows resource object")
check(len(set(p.casefold() for p in tracked)) == len(tracked), "Case-insensitive path collision")
for name in [x for x in tracked if x.endswith(".md") and not x.startswith("vendor/")]:
    for href in re.findall(r"\]\(([^)]+)\)", read(name)):
        if not href.startswith(("#", "https://", "http://", "mailto:")):
            target = ((root/name).parent / href.split("#")[0]).resolve().relative_to(root)
            check(target.as_posix() in tracked or any(
                entry.startswith(target.as_posix() + "/") for entry in tracked),
                f"Missing local target in {name}: {target}")
print(f"YaoLink {version}: {len(tracked)} tracked files, {len(assets)} assets. Preflight passed.")
