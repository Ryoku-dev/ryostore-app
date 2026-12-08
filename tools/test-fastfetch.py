#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[1]
content = Path(sys.argv[2]).resolve() if len(sys.argv) > 2 else repo / "content"
helper = Path(sys.argv[1]).resolve()
styles = json.loads((content / "fastfetch/registry.json").read_text())["fastfetch"]

with tempfile.TemporaryDirectory(prefix="ryostore-fastfetch-test-") as directory:
    root = Path(directory)
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("RYOKU_", "RYOSTORE_", "RYOSTORE_APP_", "DBUS_", "WAYLAND_"))}
    env.update(HOME=directory, PATH=str(root / "bin"),
               XDG_RUNTIME_DIR=str(root / "runtime"))
    (root / "runtime").mkdir(mode=0o700)
    for kind in ("STATE", "DATA", "CONFIG", "CACHE"):
        env[f"XDG_{kind}_HOME"] = str(root / kind.lower())
    active = root / "config/fastfetch/config.jsonc"
    active.parent.mkdir(parents=True)
    active.write_text('{"logo":"none"}\n')

    def install(entry, *extra, expect=True):
        args = [str(helper), "install-fastfetch", str(content), entry["id"],
                entry["version"], entry["manifestSha256"], *extra]
        result = subprocess.run(args, env=env, capture_output=True, text=True, timeout=30)
        if not expect:
            assert result.returncode != 0, "invalid install accepted"
            return
        assert result.returncode == 0, result.stderr[-1500:]
        record = json.loads((root / "state/ryoku/store/fastfetch" / (entry["id"]+".json")).read_text())
        assert record["version"] == entry["version"]
        assert record["category"] == "fastfetch"
        destination = root / "data/ryoku/fastfetch" / entry["id"]
        manifest = json.loads((content / entry["path"] / entry["manifest"]).read_text())
        for f in manifest["files"]:
            if f["install"]:
                assert hashlib.sha256((destination / f["destination"]).read_bytes()).hexdigest() == f["sha256"]
        assert active.read_text() == '{"logo":"none"}\n'

    for entry in styles:
        install(entry)
    first = styles[0]
    install(first)
    install(first, "desktop", expect=False)
    install(dict(first, manifestSha256="0"*64), expect=False)
    install(dict(first, id="vector"), expect=False)
    install(dict(first, id="terminal-84"), expect=False)
    modified = root / "data/ryoku/fastfetch" / first["id"] / "config.jsonc"
    modified.write_text("local changes")
    install(first, expect=False)
    assert modified.read_text() == "local changes"
    assert active.read_text() == '{"logo":"none"}\n'
    print(f"PASS {len(styles)} Fastfetch installations, reinstall, hash and part rejection, delisted item rejection, modified file preservation and unchanged active config")
