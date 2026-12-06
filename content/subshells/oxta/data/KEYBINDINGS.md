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
| SUPER | ryoku-shell launcher | excluded | Ambxst opens the launcher on a Super tap; Ryoku&#x27;s launcher route is Super+Space, which opens 0xta&#x27;s launcher when it is selected. No tap bind is installed. |
| SUPER+SPACE | ryoku-shell launcher | platform | Ryoku&#x27;s launcher route; reaches 0xta&#x27;s launcher when it is selected. |
| SUPER+D | ryoku-shell quicksettings | ported | Dashboard maps to the sidebar (control menu) route, which opens 0xta&#x27;s widgets when selected. Add the chord in Settings &gt; Windows &gt; Keyboard shortcuts. |
| SUPER+A | ryoku-shell ask | ported | Ryoku Ask replaces Ambxst&#x27;s AI assistant. |
| SUPER+V | ryoku-shell clipboard | platform | Ambxst&#x27;s clipboard chord is Ryoku&#x27;s clipboard route; it opens 0xta&#x27;s clipboard when selected. |
| SUPER+PERIOD | ryoku-shell subshell-settings | platform | Ambxst&#x27;s emoji chord is Ryoku&#x27;s subshell settings route, which opens 0xta&#x27;s settings while 0xta is in use; emoji is a launcher mode Ryoku&#x27;s launcher route does not take yet. |
| SUPER+N | not ported | excluded | The notes mode writes files from QML and is not ported. |
| SUPER+T | not ported | excluded | The tmux mode runs tmux from QML and is not ported. |
| SUPER+W | ryogami wallpaper ui | platform | Ambxst bound wallpapers to Super+comma, which always opens Hub; remapped onto Ryoku&#x27;s wallpaper route, which opens 0xta&#x27;s picker when selected. |
| SUPER+SHIFT+C | ryoku-shell subshell-settings | ported | Ambxst&#x27;s settings window, through Ryoku&#x27;s subshell settings route (the same window Super+. and the dashboard&#x27;s gear open). |
| SUPER+L | ryoku-shell lock | platform | Ryoku&#x27;s lock route; 0xta&#x27;s lock screen loads inside Ryoku&#x27;s lock process when selected. |
| SUPER+TAB | ryoku-shell overview | platform | Ryoku&#x27;s overview route; opens 0xta&#x27;s overview when selected. |
| dynamic / unnamed | ryoku-shell power | ported | Ambxst bound the power menu to Super+Escape, Ryoku&#x27;s control menu; it is reached with ryoku-shell power instead. Add a chord in Settings if wanted. |
| SUPER+S | ryoku-shell screenshot | ported | The tools menu hands off to Ryoku&#x27;s capture. |
| SUPER+SHIFT+S | ryoku-shell screenshot | ported | Screenshots are Ryoku Capture&#x27;s. |
| SUPER+SHIFT+R | ryoku-cmd-record | ported | Recording is Ryoku Recorder&#x27;s. |
| SUPER+SHIFT+A | ryoku-cmd-google-lens | ported | Visual search is Ryoku&#x27;s own capture command. |
| SUPER+ALT+B | not ported | excluded | Ryoku supervises and reloads the shell. |
| SUPER+CTRL+ALT+B | not ported | excluded | Ryoku supervises the shell; quitting it is not an item action. |
| SUPER+SHIFT+B | not ported | excluded | Bar pinning is the bar&#x27;s own pin button; no route toggles an item&#x27;s bar. |
| dynamic / unnamed | not ported | excluded | media-* verbs: Ryoku&#x27;s media keys drive MPRIS. |
| dynamic / unnamed | not ported | excluded | brightness-* verbs: Ryoku&#x27;s brightness keys and OSD own brightness. |
| dynamic / unnamed | not ported | excluded | Ambxst&#x27;s custom binds (close, float, fullscreen, ...) are Hyprland dispatchers; window management stays in Ryoku&#x27;s provider catalogue. |
| dynamic / unnamed | qs -c shell ipc call pomodoro check | ported | PomodoroIpc&#x27;s IpcHandler target pomodoro (check, stop), live while the 0xta bar is loaded. |
| dynamic / unnamed | qs -c shell ipc call pomodoro check | ported | PomodoroIpc&#x27;s IpcHandler target pomodoro (check, stop), live while the 0xta bar is loaded. |
| dynamic / unnamed | not ported | excluded | GlobalShortcuts&#x27; IPC target (the &#x27;ambxst run &lt;verb&gt;&#x27; entry point) is not ported; each verb&#x27;s decision is its own row above and Ryoku&#x27;s routes reach the selected parts. |
| dynamic / unnamed | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| ESCAPE | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| dynamic / unnamed | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| CTRL+TAB | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| dynamic / unnamed | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| CTRL+SHIFT+TAB | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| dynamic / unnamed | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| CTRL+L | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |

## Upstream definitions

### config/Config.qml


### config/KeybindActions.js


### modules/services/GlobalShortcuts.qml

- L102 `property IpcHandler ipcHandler: IpcHandler {`; keys: dynamic (83019a75064bc243)

### modules/services/PomodoroIpc.qml

- L21 `property IpcHandler ipcHandler: IpcHandler {`; keys: dynamic (c10ee271155a3504)

### qml/components/wallpaperPicker/oxta-wallpapers/Main.qml

- L113 `Shortcut {`; keys: dynamic (8dd5cc945cb421c8)
- L114 `sequence: &quot;Escape&quot;`; keys: ESCAPE (e977c81e55cd339e)

### qml/modules/services/PomodoroIpc.qml

- L21 `property IpcHandler ipcHandler: IpcHandler {`; keys: dynamic (dca8c68c9318b085)

### qml/modules/widgets/dashboard/Dashboard.qml

- L525 `Shortcut {`; keys: dynamic (d46becebc8bfd8ea)
- L527 `sequence: &quot;Ctrl+Tab&quot;`; keys: CTRL+TAB (fe4b00182356d528)
- L536 `Shortcut {`; keys: dynamic (b4d5d78e614e7611)
- L538 `sequence: &quot;Ctrl+Shift+Tab&quot;`; keys: CTRL+SHIFT+TAB (c4d87e80ac2cd61c)

### qml/modules/widgets/dashboard/widgets/NotificationHistory.qml

- L17 `Shortcut {`; keys: dynamic (7348db72deab8d34)
- L18 `sequence: &quot;Ctrl+L&quot;`; keys: CTRL+L (0366b8480c65578f)
