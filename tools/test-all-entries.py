#!/usr/bin/env python3
import concurrent.futures
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile

repo = Path(__file__).resolve().parents[1]
helper = Path(sys.argv[1]).resolve()
content = Path(sys.argv[2]).resolve() if len(sys.argv) > 2 else repo / "content"
fixture = repo / "cmd/ryostore-content/testdata"
workers = max(1, min(4, int(os.environ.get("RYOSTORE_TEST_JOBS", "4"))))


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def jobs():
    for category in (("fastfetch", "lockscreens") if os.environ.get("RYOSTORE_TEST_STANDALONE") == "1" else ("subshells", "fastfetch", "lockscreens")):
        for entry in json.loads((content / category / "registry.json").read_text())[category]:
            if category != "subshells":
                yield category, entry, None
                continue
            keys = sorted(k for k in entry["parts"] if k not in ("core", "desktop"))
            full = keys if entry.get("metadata", {}).get("componentsOnly") else (
                ["desktop"] if "desktop" in entry["parts"] else [])
            yield category, entry, full
            for key in keys:
                yield category, entry, [key]


def run(job):
    category, entry, parts = job
    name = f"{category}/{entry['id']}" + (":" + ",".join(parts) if parts else "")
    with tempfile.TemporaryDirectory(prefix="ryostore-entry-test-") as directory:
        root = Path(directory)
        env = {k: v for k, v in os.environ.items()
               if not k.startswith(("RYOKU_", "RYOSTORE_", "RYOMARKET_", "DBUS_", "WAYLAND_"))
               and k not in ("DISPLAY", "XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP")}
        env.update(HOME=directory, PATH=str(root / "bin"),
                   XDG_RUNTIME_DIR=str(root / "runtime"),
                   RYOSTORE_SHIPPED_ROOT=str(fixture))
        (root / "runtime").mkdir(mode=0o700)
        for kind in ("STATE", "DATA", "CONFIG", "CACHE"):
            env[f"XDG_{kind}_HOME"] = str(root / kind.lower())
        kinds = root / "config/quickshell/shell/components.json"
        kinds.parent.mkdir(parents=True)
        shutil.copyfile(fixture / "components.json", kinds)
        active = root / "config/qylock/theme"
        active.parent.mkdir(parents=True)
        active.write_text("clockwork/orbital\n")

        def call(command, *args, expect=True):
            result = subprocess.run([str(helper), command, str(content), *args],
                                    env=env, capture_output=True, text=True, timeout=120)
            if (result.returncode == 0) != expect:
                raise RuntimeError(f"{name}: {command}: {result.stderr[-1600:]}")

        command = {"subshells": "install", "fastfetch": "install-fastfetch",
                   "lockscreens": "install-lockscreen"}[category]
        call(command, entry["id"], entry["version"], entry["manifestSha256"], *(parts or []))
        receipt_path = root / "state/ryoku/store" / category / (entry["id"] + ".json")
        record = json.loads(receipt_path.read_text())
        assert (record["category"], record["id"], record["version"]) == (
            category, entry["id"], entry["version"]), name
        target = (root / "data" / record["destination"]).resolve()
        assert target.is_relative_to(root / "data"), name
        manifest = json.loads((content / entry["path"] / entry["manifest"]).read_text())
        if category == "subshells":
            bundle = target / "bundle.tar.gz"
            selected = set(parts or [])
            whole = not selected or "desktop" in selected
            if whole:
                assert record.get("parts") is None, name
            else:
                assert set(record["parts"]) == selected, name
            expected_sources = {f["source"] for f in manifest["files"] if f["install"]}
            if not whole:
                needed = set()
                for key in selected | {"core"}:
                    needed.update(manifest["parts"][key]["files"])
                expected_sources &= needed
            expected = {f["destination"]: f for f in manifest["files"] if f["source"] in expected_sources}
            with tarfile.open(bundle, "r:gz") as archive:
                members = {m.name: m for m in archive.getmembers() if m.isfile()}
                assert members.keys() == expected.keys(), (name, sorted(expected.keys() - members.keys())[:5], sorted(members.keys() - expected.keys())[:5])
                for path, f in expected.items():
                    member = members[path]
                    assert member.size == f["size"], (name, path)
                    with archive.extractfile(member) as stream:
                        assert hashlib.file_digest(stream, "sha256").hexdigest() == f["sha256"], (name, path)
            index = json.loads((root / "state/ryoku/store/shells.json").read_text())
            item = next(i for i in index["items"] if i["id"] == entry["id"] and i["category"] == category)
            assert set(item.get("parts") or []) == set(record.get("parts") or []), name
        else:
            for f in manifest["files"]:
                if f["install"]:
                    assert digest(target / f["destination"]) == f["sha256"], (name, f["destination"])
            if category == "lockscreens":
                assert (target / "Main.qml").is_file(), name
                assert active.read_text() == "clockwork/orbital\n", name
                call(command, entry["id"], entry["version"], entry["manifestSha256"])
                active.write_text(entry["id"] + "\n")
                call("remove-lockscreen", entry["id"], expect=False)
                assert (target / "Main.qml").is_file(), name
                active.write_text("clockwork/orbital\n")
                call("remove-lockscreen", entry["id"])
                assert not receipt_path.exists() and not target.exists(), name
        return name


if __name__ == "__main__":
    work = list(jobs())
    errors = []
    counts = {}
    with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
        futures = {pool.submit(run, job): job for job in work}
        for i, future in enumerate(concurrent.futures.as_completed(futures), 1):
            category, entry, parts = futures[future]
            try:
                future.result()
                counts[category] = counts.get(category, 0) + 1
            except Exception as err:
                errors.append(str(err))
                print("FAIL", category, entry["id"], parts, repr(err), flush=True)
            if i % 25 == 0 or i == len(work):
                print(f"Checked {i}/{len(work)}; failures {len(errors)}", flush=True)
    print("PASS totals", counts, flush=True)
    if errors:
        sys.exit(1)
