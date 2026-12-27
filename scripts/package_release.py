"""Build only the publication attachments. Pass the signed APK, never a keystore."""
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED
import argparse
import hashlib
from io import BytesIO
import re
import struct
from verify_apk import verify_apk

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
security = (root / "SECURITY.md").read_bytes()
pins = re.findall(
    r"^\*\*签名证书 SHA-256\*\*\s+```text\n([a-f0-9]{64})\n```$",
    security.decode("utf-8").replace("\r\n", "\n"), re.MULTILINE,
)
if len(pins) != 1:
    cli.error("Expected one published certificate fingerprint in SECURITY.md")
apk_data = args.apk.read_bytes()
try:
    print(verify_apk(apk_data, published_cert=pins[0]))
except (OSError, ValueError) as error:
    cli.error(str(error))
with ZipFile(BytesIO(apk_data)) as apk:
    if len(apk.namelist()) != len(set(apk.namelist())):
        cli.error("Duplicate APK entries")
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

(out / "YaoLink.apk").write_bytes(apk_data)
windows = {"YaoLink.exe": exe, "YaoLink.apk": apk_data, **extension}
for n in ["LICENSE", "PRIVACY.md", "SECURITY.md", "THIRD_PARTY.md",
          "docs/USAGE.md", "docs/WAKE.md", "docs/TEST-3.2.0.md", "ui/web/licenses.txt",
          "unlock/RECOVER.cmd", "START.txt"]:
    data = security if n == "SECURITY.md" else (root/n).read_bytes()
    if n.startswith("docs/"):
        data = data.replace(b"](../SECURITY.md)", b"](SECURITY.md)")
    windows[Path(n).name] = data
for f in (root / "unlock/NOTICES").glob("*.txt"):
    windows["NOTICES/" + f.name] = f.read_bytes()
windows["NOTICES/Unlock-LICENSE.txt"] = (root/"unlock/LICENSE").read_bytes()
windows["SHA256SUMS.txt"] = "".join(
    f"{hashlib.sha256(b).hexdigest()}  {k}\n" for k,b in sorted(windows.items())
).encode("ascii")
archive(base + ".zip", {"YaoLink/"+k: v for k,v in windows.items()})
checksums = "".join(
    f"{hashlib.sha256(f.read_bytes()).hexdigest()}  {f.name}\n"
    for f in (out / (base + ".zip"), out / "YaoLink.apk")
)
(out / "SHA256SUMS.txt").write_bytes(checksums.encode("ascii"))
print(checksums, end="")
