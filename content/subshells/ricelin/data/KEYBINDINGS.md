# Keybindings

Ryoku owns the global defaults. This package never installs an upstream compositor keymap.
Ported commands are available actions; custom chords must be added through Ryoku Settings > Windows > Keyboard shortcuts.
Unported definitions below are audit findings, not working shortcut claims.

| Chord | Command | Disposition | Reason |
| --- | --- | --- | --- |
| SUPER+W | ryogami wallpaper ui | platform | Owned by Ryoku; do not register or replace it in a subshell. |
| SUPER+V | ryoku-shell clipboard | platform | Owned by Ryoku; do not register or replace it in a subshell. |
| SUPER+ESCAPE | ryoku-shell quicksettings | platform | Owned by Ryoku; do not register or replace it in a subshell. |
| SUPER+COMMA | ryoku-shell hub open | platform | Owned by Ryoku; do not register or replace it in a subshell. |
| SUPER+PERIOD | ryoku-shell subshell-settings | platform | Owned by Ryoku; do not register or replace it in a subshell. |
| dynamic / unnamed | qs -c shell ipc call pill settings &lt;mon&gt; | ported | IPC target &#x27;pill&#x27; (mixer, calendar, launcher, power, link, battery, settings, keybinds, recorder, screenrec, record, sysmon, system, clipboard, wallpaper, media, peek, hide, page, gameMode, quickRecord, minimizeWindow, restoreWindow), live while the Ricelin bar is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |

## Upstream definitions

### qml/components/bar/ricelin/Main.qml

- L102 `IpcHandler {`; keys: dynamic (d1eacee5e3336d79)
