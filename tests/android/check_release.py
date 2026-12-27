"""Exercise the verifier with an isolated checkout and a temporary CI certificate."""
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory

root = Path(__file__).resolve().parents[2]
apk = Path(sys.argv[1]).resolve()
cert = sys.argv[2].lower()
if not re.fullmatch("[a-f0-9]{64}", cert):
    sys.exit("Expected test certificate SHA-256")


def run(script, pin, error=None):
    env = os.environ.copy()
    if pin is None:
        env.pop("YAOLINK_RELEASE_CERT_FILE", None)
    else:
        env["YAOLINK_RELEASE_CERT_FILE"] = str(pin)
    result = subprocess.run([sys.executable, script, apk], env=env, capture_output=True, text=True)
    if error is None:
        result.check_returncode()
    elif result.returncode != 2 or error not in result.stderr:
        sys.exit("Expected rejection: " + error + "\n" + result.stdout + result.stderr)


with TemporaryDirectory() as temp:
    candidate = Path(temp) / "checkout"
    candidate.mkdir()
    (candidate / "scripts").mkdir()
    (candidate / "android").mkdir()
    for rel in ["scripts/verify_apk.py", "android/AndroidManifest.xml"]:
        shutil.copyfile(root / rel, candidate / rel)
    script = candidate / "scripts/verify_apk.py"
    pin = Path(temp) / "release-cert.sha256"
    run(script, None, "Set YAOLINK_RELEASE_CERT_FILE")
    run(script, pin, "release-cert.sha256")
    pin.write_text("invalid", encoding="ascii")
    run(script, pin, "Invalid public release certificate fingerprint")
    pin.write_bytes((cert.upper() + "\r\n").encode("ascii"))
    run(script, pin)
    pin.write_text("0" * 64, encoding="ascii")
    run(script, pin, "pinned release signer")
    pin.write_text(cert, encoding="ascii")
    manifest = candidate / "android/AndroidManifest.xml"
    original = manifest.read_text()
    for attribute in ("package", "android:versionName", "android:versionCode"):
        manifest.write_text(original.replace(attribute + '="', attribute + '="1', 1))
        run(script, pin, "differs from manifest")
print("Verified CI signer and metadata. Rejected unset, missing, malformed or mismatched pin and wrong ID, name or code.")
