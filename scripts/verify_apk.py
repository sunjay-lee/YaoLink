"""Verify exactly the APK bytes to publish. Requires the Android SDK Build Tools."""
import argparse
import os
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory
from xml.etree import ElementTree


root = Path(__file__).resolve().parents[1]


def verify_apk(data, *, published_cert=None):
    android = root / "android"
    attrs = ElementTree.parse(android / "AndroidManifest.xml").getroot().attrib
    ns = "{http://schemas.android.com/apk/res/android}"
    expected = (attrs["package"], attrs[ns + "versionCode"], attrs[ns + "versionName"])
    pin_file = os.environ.get("YAOLINK_RELEASE_CERT_FILE")
    if not pin_file:
        raise ValueError("Set YAOLINK_RELEASE_CERT_FILE to the trusted local release-cert.sha256")
    digest = Path(pin_file).read_text(encoding="ascii").strip().lower()
    if not re.fullmatch(r"[0-9a-f]{64}", digest):
        raise ValueError("Invalid public release certificate fingerprint")
    if published_cert is not None and digest != published_cert:
        raise ValueError("Trusted local certificate differs from SECURITY.md")
    tools = os.getenv("BUILD_TOOLS")
    if not tools and os.getenv("ANDROID_HOME"):
        tools = Path(os.environ["ANDROID_HOME"]) / "build-tools/35.0.0"
    if not tools:
        raise ValueError("Set ANDROID_HOME or BUILD_TOOLS before packaging")

    with TemporaryDirectory() as tmp:
        apk = Path(tmp) / "candidate.apk"
        apk.write_bytes(data)

        def run(name, *args):
            try:
                return subprocess.check_output(
                    [Path(tools) / name, *args, apk], text=True, encoding="utf-8")
            except (OSError, subprocess.CalledProcessError) as exc:
                raise ValueError(f"APK validation failed: {name} ({exc})") from exc

        report = run("apksigner", "verify", "--verbose", "--print-certs")
        signers = re.findall(r"^Signer #\d+ certificate SHA-256 digest: ([\da-fA-F]+)$",
                             report, re.MULTILINE)
        if [s.lower() for s in signers] != [digest]:
            raise ValueError("APK must have exactly the pinned release signer")
        match = re.match(r"package: name='([^']+)' versionCode='(\d+)' versionName='([^']+)'",
                         run("aapt", "dump", "badging"))
        if not match or match.groups() != expected:
            raise ValueError("APK package, versionCode or versionName differs from manifest")
        run("zipalign", "-c", "4")
    return f"{expected[0]} {expected[2]} ({expected[1]}), certificate SHA-256 {digest}"


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("apk", type=Path)
    try:
        print(verify_apk(cli.parse_args().apk.read_bytes()))
    except (ValueError, OSError) as error:
        cli.error(str(error))
