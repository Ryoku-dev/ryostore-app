#!/usr/bin/env bash
# Ryoku stand-in for ii's scripts/presets.sh. Upstream saved, loaded and listed
# presets by copying config.json in ~/.config/illogical-impulse; in Ryoku the
# item's presets are its store presets, one per ii theme, which Ryoku applies
# whole (their colours and light or dark across the desktop, keeping the user's
# own look for "Restore my previous look"):
#   list         one JSON line per theme preset, from Ryoku's shells index
#   load <name>  `ryoku-shell shells apply ii-p3drovfx <preset>`
#   revert       Ryoku's "Restore my previous look"
#   scan <name>  a store preset carries nothing to run, so nothing to show
# Saving, updating, deleting, importing and exporting presets have no Ryoku
# apply path; they fail with a message.
set -u
item=ii-p3drovfx
action=${1:-}
name=${2:-}
index="${XDG_STATE_HOME:-$HOME/.local/state}/ryoku/store/shells.json"

# The item's theme presets as JSON lines; with a name, only that preset's id.
presets() {
    python3 - "$index" "$item" "$@" <<'PY' 2>/dev/null
import json, sys

index, item, *wanted = sys.argv[1:]
data = json.load(open(index))
record = next((r for r in data.get("items", []) if r.get("id") == item), {})
for preset in (record.get("provides") or {}).get("preset") or []:
    system = (preset.get("data") or {}).get("system") or {}
    if not system.get("colorscheme") or not isinstance(preset.get("name"), str):
        continue
    if wanted:
        if preset["name"] == wanted[0]:
            print(preset["id"])
        continue
    print(json.dumps({"name": preset["name"], "wallpaper": "", "video": False,
                      "screenWallpapers": 0, "configVersion": 0, "modified": 0}))
PY
}

case $action in
list)
    presets
    ;;
load)
    id=$(presets "$name")
    if [[ -z $id ]]; then
        printf '[presets.sh] There is no preset called "%s".\n' "$name" >&2
        exit 1
    fi
    exec ryoku-shell shells apply "$item" "$id"
    ;;
revert)
    exec ryostore internal look-restore
    ;;
scan)
    echo '{"ok": true}'
    ;;
*)
    printf '[presets.sh] Ryoku applies this item'"'"'s store presets only; "%s" is not available.\n' "$action" >&2
    exit 1
    ;;
esac
