"""Build a local-only browser test host with a temporary Go source overlay."""
import json
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[2]


def build_host(binary, *, alternate_ports=False):
    """Share fixtures across the pairing, desktop and video browser tests."""
    service = ROOT / "internal/desktop"
    overrides = {}

    def overlay(name, *changes):
        src = service / name
        content = src.read_text(encoding="utf-8")
        for before, after in changes:
            if content.count(before) != 1:
                raise RuntimeError(f"Update the loopback fixture for {name} before running")
            content = content.replace(before, after)
        dest = binary.parent / name
        dest.write_text(content, encoding="utf-8")
        overrides[str(src)] = str(dest)

    overlay("network.go", (
        "out := []network{}\n\tlist, _ := net.Interfaces()",
        '_, sn, _ := net.ParseCIDR("127.0.0.0/8")\n'
        'out := []network{{"127.0.0.2", "Test LAN", sn}}\n'
        'var list []net.Interface',
    ), ("h.announce(n)", ""))
    local_only = ("|| !ip.IsPrivate()", "|| !ip.IsLoopback()")
    overlay("http.go", local_only)
    if alternate_ports:
        overlay("hub.go", ('const port = "39821"', 'const port = "39825"'))
        overlay("secure.go", local_only, ('const securePort = "39822"', 'const securePort = "39826"'))
    else:
        overlay("secure.go", local_only)
    config = binary.parent / "overlay.json"
    config.write_text(json.dumps({"Replace": overrides}), encoding="utf-8")
    subprocess.run(["go", "build", "-buildvcs=false", "-mod=vendor", "-overlay", config,
                    "-o", binary, "./cmd/yaolink"], cwd=ROOT, check=True)
