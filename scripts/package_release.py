"""Build only the publication attachments. Pass the signed APK, never a keystore."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import argparse
import hashlib
import struct

root = Path(__file__).resolve().parents[1]
cli = argparse.ArgumentParser()
cli.add_argument("exe", type=Path)
cli.add_argument("apk", type=Path)
cli.add_argument("output", type=Path)
args = cli.parse_args()
out = args.output
out.mkdir(parents=True, exist_ok=True)
if any(out.iterdir()):
    cli.error("Choose a new, empty release directory")
version = "3.2.0"
if f'android:versionName="{version}"' not in (root / "android/AndroidManifest.xml").read_text(encoding="utf8"):
    cli.error("Check version")
base = f"YaoLink-{version}"
ext = ["manifest.json", "LICENSE", "worker.js", "account.js", "metadata.js", "player.js", "playlist.js"]
extension = {"Extension/" + name: (root / "ui/extension" / name).read_bytes() for name in ext}
license_data = (root/"LICENSE").read_bytes()
if extension["Extension/LICENSE"] != license_data:
    cli.error("Stale extension license")
exe = args.exe.read_bytes()
if exe[:2] != b"MZ" or struct.unpack_from("<H", exe, struct.unpack_from("<I", exe, 60)[0]+4)[0] != 0x8664:
    cli.error("Expected Windows x64 PE")
if "3.2.0.4".encode("utf-16le") not in exe or any(v not in exe for v in extension.values()):
    cli.error("EXE metadata or embedded extension does not match checkout")
for n in ["YaoLinkService.exe", "YaoLinkProvider.dll", "ProviderSmoke.exe"]:
    if exe.count((root / "unlock/win/manager/assets" / n).read_bytes()) != 1:
        cli.error("Missing or stale optional payload " + n)
with ZipFile(args.apk) as apk:
    manifest = apk.read("AndroidManifest.xml")
    if any((s + "\0").encode("utf-16-le") not in manifest for s in (version, "cn.yaolink.lan")):
        cli.error("Stale APK manifest")
    if apk.testzip() or apk.read("assets/LICENSE") != license_data or "classes.dex" not in apk.namelist():
        cli.error("Invalid Android package")
    for f in ["phone.js", "link.js", "icons.js", "ui.css", "logo.svg", "phone.html", "native.js", "controls.css", "ZXing-LICENSE.txt"]:
        p = root / ("android" if f in {"native.js", "controls.css", "ZXing-LICENSE.txt"} else "ui/web") / f
        actual = apk.read("assets/" + f)
        expected = p.read_bytes()
        if f == "phone.html":
            expected = expected.replace(b"</head>", b'<link rel="stylesheet" href="/controls.css"></head>').replace(b"</body>", b'<script src="/native.js"></script></body>')
        if actual != expected:
            cli.error("Stale APK resource " + f)

def archive(name, files):
    with ZipFile(out / name, "w") as z:
        for filename, data in sorted(files.items()):
            info = ZipInfo(filename)
            info.create_system = 3
            info.external_attr = (0o100755 if filename.endswith(".exe") else 0o100644) << 16
            z.writestr(info, data, compress_type=ZIP_DEFLATED, compresslevel=8)

(out / (base + ".apk")).write_bytes(args.apk.read_bytes())
windows = {"YaoLink.exe": exe, base + ".apk": args.apk.read_bytes(), **extension}
for n in ["LICENSE", "PRIVACY.md", "SECURITY.md", "THIRD_PARTY.md",
          "docs/USAGE.md", "docs/TEST-3.2.0.md", "ui/web/licenses.txt",
          "unlock/RECOVER.cmd", "START.txt"]:
    windows[Path(n).name] = (root/n).read_bytes()
for f in (root / "unlock/NOTICES").glob("*.txt"):
    windows["NOTICES/" + f.name] = f.read_bytes()
windows["NOTICES/Unlock-LICENSE.txt"] = (root/"unlock/LICENSE").read_bytes()
windows["SHA256SUMS.txt"] = "".join(
    f"{hashlib.sha256(b).hexdigest()}  {k}\n" for k,b in sorted(windows.items())
).encode("ascii")
archive(base + ".zip", {"YaoLink/"+k: v for k,v in windows.items()})
for f in sorted(out.iterdir()):
    print(hashlib.sha256(f.read_bytes()).hexdigest(), f.name)
