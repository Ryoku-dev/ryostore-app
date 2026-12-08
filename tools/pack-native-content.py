#!/usr/bin/env python3
import hashlib
import json
from pathlib import Path
import sys

root = Path(sys.argv[1]).resolve()
if (root / ".ryostore-aliases.json").exists():
    raise SystemExit("Content already packed")
aliases = {}
seen = {}
saved = 0
for file in sorted(root.rglob("*")):
    if not file.is_file() or file.is_symlink() or file.stat().st_size < 1024:
        continue
    if file.name in ("registry.json", "manifest.json") or file.suffix.lower() in (".json", ".txt", ".md", ".conf", ".desktop"):
        continue
    if file.name == "LICENSE":
        continue
    with file.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    rel = file.relative_to(root).as_posix()
    if digest not in seen:
        seen[digest] = rel
        continue
    aliases[rel] = seen[digest]
    saved += file.stat().st_size
    file.unlink()
(root / ".ryostore-aliases.json").write_text(json.dumps(aliases, separators=(",", ":")) + "\n")
print(f"Deduplicated {len(aliases)} byte-identical files ({saved / 2**20:.1f} MiB)")
