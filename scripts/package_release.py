"""Build only the publication attachments. Pass the signed APK, never a keystore."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import argparse
import hashlib
import json
import re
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
version = json.loads((root / "ui/extension/manifest.json").read_text(encoding="utf8"))["version"]
if not re.fullmatch(r"\d+\.\d+\.\d+", version):
    cli.error("Invalid version")
base = f"YaoLink-{version}"
ext = ["manifest.json", "LICENSE", "worker.js", "account.js", "metadata.js", "player.js", "playlist.js"]
extension = {"Extension/" + name: (root / "ui/extension" / name).read_bytes() for name in ext}
license_data = (root/"LICENSE").read_bytes()
if extension["Extension/LICENSE"] != license_data:
    cli.error("Stale extension license")
exe = args.exe.read_bytes()
if exe[:2] != b"MZ" or struct.unpack_from("<H", exe, struct.unpack_from("<I", exe, 60)[0]+4)[0] != 0x8664:
    cli.error("Expected Windows x64 PE")
if (version + ".0").encode("utf-16le") not in exe or any(v not in exe for v in extension.values()):
    cli.error("EXE metadata or embedded extension does not match checkout")
with ZipFile(args.apk) as apk:
    if apk.testzip() or apk.read("assets/LICENSE") != license_data or "classes.dex" not in apk.namelist():
        cli.error("Invalid Android package")
    for f in ["phone.js", "link.js", "icons.js", "ui.css", "logo.svg", "phone.html", "native.js", "ZXing-LICENSE.txt"]:
        p = root / ("android" if f in {"native.js", "ZXing-LICENSE.txt"} else "ui/web") / f
        actual = apk.read("assets/" + f)
        expected = p.read_bytes()
        if f == "phone.html":
            expected = expected.replace(b"</body>", b'<script src="/native.js"></script></body>')
        if actual != expected:
            cli.error("Stale APK resource " + f)

def archive(name, files):
    with ZipFile(out / name, "w") as z:
        for filename, data in sorted(files.items()):
            info = ZipInfo(filename)
            info.create_system = 3
            info.external_attr = (0o100755 if filename.endswith(".exe") else 0o100644) << 16
            z.writestr(info, data, compress_type=ZIP_DEFLATED, compresslevel=8)

(out / (base + ".exe")).write_bytes(exe)
(out / (base + ".apk")).write_bytes(args.apk.read_bytes())
(out / "LICENSE.txt").write_bytes(license_data)
archive(base + "-extension.zip", extension)
windows = {base + ".exe": exe, **extension}
for n in ["LICENSE", "PRIVACY.md", "SECURITY.md", "docs/USAGE.md", "ui/web/licenses.txt"]:
    windows[Path(n).name] = (root/n).read_bytes()
windows["START.txt"] = (
    f"YaoLink {version}\r\n\r\n"
    "请将整个目录解压到可写位置，运行 EXE。使用 B 站时在 Chrome 或 Edge 加载同级 Extension 目录。\r\n"
    "新安装默认使用加密的 Android App 入口。Web 兼容访问为明文，仅在可信网络中按需开启。\r\n"
    "详情参阅 USAGE.md、PRIVACY.md 和 SECURITY.md。\r\n"
    "https://github.com/sunjay-lee/YaoLink\r\n"
).encode("utf-8-sig")
archive(base + "-windows-x64.zip", {"YaoLink/"+k: v for k,v in windows.items()})
entries = [f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in sorted(out.iterdir())]
(out / "SHA256SUMS.txt").write_bytes("".join(entries).encode("ascii"))
print("".join(entries), end="")
