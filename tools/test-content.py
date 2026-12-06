#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[1]
content = repo / "content"
entries = json.loads((content / "subshells/registry.json").read_text())["subshells"]
fixture = repo / "cmd/ryostore-content/testdata/components.json"


def run_matrix(helper):
    with tempfile.TemporaryDirectory(prefix="ryostore-content-test-") as directory:
        root = Path(directory)
        env = {k: v for k, v in os.environ.items()
               if not k.startswith(("RYOKU_", "RYOSTORE_", "RYOMARKET_"))}
        env.update(HOME=directory, PATH=str(root / "bin"))
        for kind in ("STATE", "DATA", "CONFIG", "CACHE"):
            env[f"XDG_{kind}_HOME"] = str(root / kind.lower())
        kinds = root / "config/quickshell/shell/components.json"
        kinds.parent.mkdir(parents=True)
        shutil.copyfile(fixture, kinds)

        def install(entry, parts, expected=True):
            args = [str(helper), "install", str(content), entry["id"],
                    entry["version"], entry["manifestSha256"], *parts]
            result = subprocess.run(args, env=env, capture_output=True,
                                    text=True, timeout=90)
            if not expected:
                assert result.returncode != 0, "unsafe install succeeded"
                return result.stderr
            if result.returncode != 0:
                raise RuntimeError(f"{entry['id']}: {result.stderr[-1500:]}")
            receipt = root / "state/ryoku/store/subshells" / (entry["id"] + ".json")
            record = json.loads(receipt.read_text())
            assert record["version"] == entry["version"]
            return record

        for entry in entries:
            parts = sorted(k for k in entry["parts"] if k not in ("desktop", "core"))
            if not entry.get("metadata", {}).get("componentsOnly"):
                parts = ["desktop"] if "desktop" in entry["parts"] else []
            install(entry, parts)
            print("PASS", entry["id"], entry["version"], flush=True)

        glasspane = next(e for e in entries if e["id"] == "glasspane")
        receipt = install(glasspane, ["bar"])
        destination = root / "data" / receipt["destination"]
        extra = destination / "local-changes.txt"
        extra.write_text("local changes must survive")
        before = hashlib.sha256(extra.read_bytes()).hexdigest()
        install(glasspane, ["bar"], expected=False)
        assert hashlib.sha256(extra.read_bytes()).hexdigest() == before
        print("PASS modified installation preserved", flush=True)

    with tempfile.TemporaryDirectory(prefix="ryostore-parts-test-") as directory:
        root = Path(directory)
        env.update(HOME=directory, PATH=str(root / "bin"))
        for kind in ("STATE", "DATA", "CONFIG", "CACHE"):
            env[f"XDG_{kind}_HOME"] = str(root / kind.lower())
        kinds = root / "config/quickshell/shell/components.json"
        kinds.parent.mkdir(parents=True)
        shutil.copyfile(fixture, kinds)
        tested = set()
        for entry in entries:
            for part in sorted(entry["parts"]):
                kind = part.split("/")[0]
                if kind in tested or kind in ("core", "desktop"):
                    continue
                receipt = install(entry, [part])
                assert part in receipt.get("parts", []), (entry["id"], part)
                tested.add(kind)
        print("PASS independent installs for", len(tested), "component categories", flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="ryostore-content-helper-") as temp:
        helper = Path(temp) / "ryostore-content"
        if len(sys.argv) > 1:
            helper = Path(sys.argv[1]).resolve()
        else:
            subprocess.run(["go", "build", "-o", str(helper), "./cmd/ryostore-content"],
                           cwd=repo, check=True)
        subprocess.run([str(helper), "verify", str(content)], check=True)
        run_matrix(helper)
