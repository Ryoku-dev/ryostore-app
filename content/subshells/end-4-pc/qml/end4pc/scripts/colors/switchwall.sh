#!/usr/bin/env bash
# Ryoku stand-in for end-4-PC's scripts/colors/switchwall.sh, which every light/dark
# toggle, the launcher's colour actions and the settings pages call. Upstream
# regenerated colours with matugen and switched the wallpaper itself; in Ryoku
# the palette is Ryoku's and the wallpaper Ryogami's, so this only hands each
# request to Ryoku's own writers:
#   --mode dark|light  the applied theme preset of this item in that mode
#                      (`ryoku-shell shells apply`), or Ryoku's palette mode when
#                      no theme of this item is applied or it has no such mode
#   --type scheme-*    the variant Ryoku's wallpaper palette is generated with
#   --color [hex]      a seed colour, which Ryoku's palette takes in Settings > Style
#   --noswitch alone   regenerates with the settings' palette type, as --type
# An image is the wallpaper, Ryogami's, so it changes nothing.
set -u
item=end-4-pc
mode="" type="" color=0 regenerate=0
while (($#)); do
    case $1 in
    --noswitch) regenerate=1 ;;
    --mode) mode=${2:-}; shift ;;
    --type) type=${2:-}; shift ;;
    --color)
        color=1
        [[ ${2:-} == \#* || ${2:-} =~ ^[0-9a-fA-F]{6}$ ]] && shift ;;
    esac
    shift
done

if ((regenerate)) && [[ -z $mode && -z $type && $color == 0 ]]; then
    settings="${XDG_CONFIG_HOME:-$HOME/.config}/ryoku/subshells/$item/settings.json"
    type=$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["appearance"]["palette"]["type"])' "$settings" 2>/dev/null)
fi

if [[ $mode == dark || $mode == light ]]; then
    index="${XDG_STATE_HOME:-$HOME/.local/state}/ryoku/store/shells.json"
    preset=$(python3 - "$index" "$item" "$mode" <<'PY' 2>/dev/null
import json, sys

index, item, mode = sys.argv[1:]
data = json.load(open(index))
applied = data.get("lookApplied") or {}
if applied.get("item") != item:
    sys.exit()
record = next((r for r in data.get("items", []) if r.get("id") == item), {})
presets = (record.get("provides") or {}).get("preset") or []
current = next((p for p in presets if p.get("id") == applied.get("preset")), None)
system = ((current or {}).get("data") or {}).get("system") or {}
if not system.get("colorscheme"):
    sys.exit()
dark = mode == "dark"
if (system.get("mode") != "light") == dark:
    print("-")  # already in that mode
    sys.exit()
name = current.get("name", "")
base = name[:-len(" Light")] if name.endswith(" Light") else name
want = base if dark else base + " Light"
print(next((p["id"] for p in presets if p.get("name") == want), ""))
PY
)
    if [[ $preset == - ]]; then
        :
    elif [[ -n $preset ]]; then
        ryoku-shell shells apply "$item" "$preset"
    else
        ryoku-hub desktop matugen set "{\"mode\": \"$mode\"}"
    fi
fi

[[ $type == auto || $type == scheme-auto ]] && type=scheme-tonal-spot
if [[ $type == scheme-* ]]; then
    ryoku-hub desktop matugen set "{\"schemeType\": \"$type\"}"
fi

if ((color)); then
    ryoku-shell hub open style
fi
exit 0
