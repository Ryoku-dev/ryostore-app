# Sukunabikona

Sukunabikona is an adaptive bar style for Ryoku. It has two states that
share one visual language:

- an empty or floating-only workspace expands into a full left command rail;
- the first tiled window collapses that rail into a three-pill top bar.

The full rail carries workspaces, media controls, the playback spectrum, live
system telemetry, machine identity, Ryoku shortcuts, pinned app roles, and
session controls. The compact state keeps Ryoku/workspaces on the left,
window-or-media context plus the spectrum in the centre, and volume/time on the
right.

Colours and typography come from Ryoku's live `Theme`, so wallpaper-driven
Matugen changes repaint the surface without a second theme engine.

## Runtime contract

This style runs inside the Ryoku shell and uses only its public data plane:

- `Wm` for windows, workspaces, focus and fullscreen state;
- `Media` and `AudioBars` for MPRIS playback and the shared CAVA feed;
- `Audio` for output volume and mute;
- `Sysinfo` and `StatsFeed` for CPU, memory, GPU and disk telemetry;
- `Network`, `Session`, `ShellState` and `Theme` for the remaining shell state.

It does not import a compositor-specific QML module, open a compositor socket,
or invoke a compositor command-line interface.

## Local reads and commands

The style makes read-only local probes for labels:

- `/proc/cpuinfo`
- `/etc/os-release`
- `/proc/sys/kernel/osrelease`
- `lspci -mm` for the display-controller label

Commands are launched only after an explicit click and use Ryoku's own stable
entry points:

- `ryoku-shell hub open <section>`
- `ryoku-shell launcher`, `ryoku-shell quicksettings`, `ryoku-shell lock`
- `ryoku-app terminal|files|browser`
- `ryogami wallpaper ui`

The style itself performs no network requests and writes no configuration.

## Scaling

The approved rail layout is native at 1440p and scales down on shorter outputs.
The compact top bar remains full-resolution and reserves only its own top band.

## Licence and maintenance

Copyright (C) 2026 aethctl.

Licensed under GPL-3.0-only. This is a community Ryostore contribution maintained
by `aethctl`, not by the Ryoku team.

## Hyperion v2 components

`qml/components/bar/sukunabikona/Main.qml` owns both modes of the same adaptive bar. `qml/components/RyokuRail.qml` is its expanded view, driven by the bar controller. The rail and compact pills are mutually exclusive layouts, not separate launcher or dock products.

Selecting this bar changes only `barStyle`. Launcher buttons request Ryoku's
selected launcher through `ShellState`; this item never creates a sibling dock
or launcher as a side effect. Sukunabikona has no other desktop part, so its
`sukunabikona-default` preset (`data/presets/sukunabikona-default.json`),
applied when the whole subshell is chosen, selects this bar alone. There is no
extra Scene.

Colours follow the shared `shell.services.Theme` roles. Styled backgrounds use
`shell.barkit.StyleRect`, whose logical cuts follow Lithic, Material, Adwaita or
Fluent live. Geometric progress tracks, masks and spectrum data keep their
native shapes. Shared services own weather, telemetry and audio analysis where
used; optional hardware controls remain subject to device/service availability.

## Native checks and media

`tests/native.qml` exercises the real entry and `tests/native.json` names its
showcase states and direct capture regions. The common eight-bar harness is
`subshells/qsbar/tests/native_check.py`, reusing `tools/ryostore_tools/desktop.py`.
From the Store root:

```sh
export TMPDIR=/home/nero/.cache/ryoku-hyperion-catalogue/bars
python3 subshells/qsbar/tests/native_check.py --ryoku-root /path/to/ryoku \
  --item-root subshells/sukunabikona --wallpaper /path/to/wallpaper.png \
  --palette /path/to/matugen-dry-run.json --capture
```

Generate the palette with `matugen --dry-run -j hex --source-color-index 0 image
/path/to/wallpaper.png`. The harness uses a private niri/Xvfb desktop, private
HOME/XDG directories and buses; it never changes the running desktop. It changes
all four styles through actual preference files, verifies no implicit launcher,
switches the bar out and back, checks unrelated surfaces survive, then asserts
that final unload leaves no item surfaces or resource claims.

`preview.webp` is a real full-output capture. `screenshots/` contains direct
native crops and capture JSON with the wallpaper hash, palette command, state,
layer snapshots and artifact/log paths. No compositing or retouching is used;
WebP encoding is lossless. The private bus intentionally has no system services:
network/Bluetooth/audio can be unavailable, and those pictures do not certify
hardware integration. Downloads are open: the item was measured at its current
version in the Hyperion lab on 2026-12-01 (`measurements/sukunabikona.json`).

The packed-install check uses the real Store backend with a generated catalogue
only in scratch. It verifies inactive source stays
packed, selected components preserve other choices, payload hashes match, and
removal preserves unrelated settings:

```sh
python3 subshells/qsbar/tests/install_check.py --ryostore /path/to/ryostore \
  --ryoku-root /path/to/ryoku --item-root subshells/sukunabikona
```

The dated result and limitations are recorded in
`subshells/qsbar/tests/VALIDATION.md` in the Store checkout.

## Preserved credits

aethctl (GPL-3.0-only), including the adaptive rail and compact layout.

This item now shares the `subshells/` catalogue with full presets. Its
`sukunabikona-default` preset is the complete subshell: the bar, which stays
independently selectable. Capture ledgers retain the paths, hashes and timestamps from the
original native runs before the folder move; the images were not recaptured.
