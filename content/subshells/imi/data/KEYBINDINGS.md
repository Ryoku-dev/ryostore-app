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
| dynamic / unnamed | not ported | excluded | Receives the colour the picker returns and shows it; the picker itself starts from imi&#x27;s own UI, so this callback gets no chord. |
| dynamic / unnamed | qs -c shell ipc call launchVideoEditor handle &lt;path&gt; | ported | IPC target &#x27;launchVideoEditor&#x27; (handle), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call videoEditorRender open | ported | IPC target &#x27;videoEditorRender&#x27; (mock, open, openFile, toggle, toggleFile, close, back), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call videoEditor toggle | ported | IPC target &#x27;videoEditor&#x27; (toggle, toggleFile, open, openFile, close), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call videoEditor toggle | ported | Upstream shortcut videoEditorToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is videoEditor toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call recordingToolbar toggle | ported | IPC target &#x27;recordingToolbar&#x27; (toggle, open, close, toggleOptions, openOptions, toggleSection, openSection, recordRegion), live while the imi subshell is loaded. Imi ships no recording toolbar: opening it opens Ryoku&#x27;s capture card (Super+S, &#x27;ryoku-shell screenshot&#x27;), and recordRegion starts a region capture through Ryoku&#x27;s Recorder. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call recordingToolbar toggle | ported | Upstream shortcut recordingToolbarToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is recordingToolbar toggle over IPC, which opens Ryoku&#x27;s capture card (Super+S, &#x27;ryoku-shell screenshot&#x27;). Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call settings toggle | ported | IPC target &#x27;settings&#x27; (toggle, open, openPage, openSection, openSubPage), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call welcome toggle | ported | IPC target &#x27;welcome&#x27; (toggle, open, close), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call imi-osd toggle | ported | IPC target &#x27;imi-osd&#x27; (trigger, toggle, hide, open, pill), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call settings toggle | ported | Upstream shortcut settingsToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is settings toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call imi-phone keyboard | ported | IPC target &#x27;imi-phone&#x27; (keyboard, mirror, closeMirror, mirrorWindow, stopMirroring, toggleRecording), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call searchPanel open &lt;panelId&gt; | ported | IPC target &#x27;searchPanel&#x27; (open), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarRight toggle | ported | IPC target &#x27;sidebarRight&#x27; (toggle, close, open), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call appDrawer toggle | ported | Upstream shortcut appDrawerToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is appDrawer toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call recents toggle | ported | Upstream shortcut recentsToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is recents toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call appDrawer toggle | ported | IPC target &#x27;appDrawer&#x27; (toggle, close, open), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call tabletApp open &lt;appId&gt; | ported | IPC target &#x27;tabletApp&#x27; (open, close), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call recents toggle | ported | IPC target &#x27;recents&#x27; (toggle, close, open), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarLeft toggle | ported | IPC target &#x27;sidebarLeft&#x27; (toggle, close, open), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarRight toggle | ported | Upstream shortcut sidebarRightToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarRight toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarRight open | ported | Upstream shortcut sidebarRightOpen. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarRight open over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarRight close | ported | Upstream shortcut sidebarRightClose. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarRight close over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarLeft toggle | ported | Upstream shortcut sidebarLeftToggle. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarLeft toggle over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarLeft open | ported | Upstream shortcut sidebarLeftOpen. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarLeft open over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call sidebarLeft close | ported | Upstream shortcut sidebarLeftClose. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. The same action is sidebarLeft close over IPC. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | not ported | excluded | Upstream shortcut workspaceNumber. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it. Hold-Super workspace numbers need key press and release events from the compositor and have no IPC equivalent. |
| dynamic / unnamed | qs -c shell ipc call editMode toggle | ported | IPC target &#x27;editMode&#x27; (toggle, open, close), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call editMode toggle | ported | Upstream shortcut editModeToggle, which upstream binds to Super+Shift+E. Quickshell&#x27;s global shortcut registers on Hyprland only and Ryoku installs no bind for it (Super+Shift+E is unused by Ryoku; Super+Shift+D stays Ryoku&#x27;s Stage Editor). The same action is editMode toggle over IPC; the imi desktop mounts Edit Mode&#x27;s chrome while the mode is on. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call mediaMode toggle | ported | IPC target &#x27;mediaMode&#x27; (toggle, open, close, chooseFiles, chooseFolder, setImmersiveLayout, setPanelsVisible, setImmersiveOptionsOpen, setMusicVideo, musicVideoStatus), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call imi open | ported | IPC target &#x27;imi&#x27; (open, openSettings, toggle), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| dynamic / unnamed | qs -c shell ipc call imi-desktopIcons refresh | ported | IPC target &#x27;imi-desktopIcons&#x27; (toggleHidden, refresh, newFolder, newFile, openFolder, sort, align, undo, biggerIcons, smallerIcons), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |
| SUPER+SHIFT+R | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| dynamic / unnamed | not ported | excluded | In-window shortcut or script line; it registers no global chord and ships with its file. |
| dynamic / unnamed | qs -c shell ipc call launcherSearch setQuery &lt;q&gt; | ported | IPC target &#x27;launcherSearch&#x27; (setQuery), live while the imi subshell is loaded. Add a chord for it in Ryoku Settings &gt; Windows &gt; Keyboard shortcuts. |

## Upstream definitions

### qml/GlobalStates.qml

- L1665 `IpcHandler {`; keys: dynamic (7923a3dc7e26c33d)
- L1697 `IpcHandler {`; keys: dynamic (1db27704cadaf2be)
- L1717 `IpcHandler {`; keys: dynamic (e794a142b458681a)
- L1761 `IpcHandler {`; keys: dynamic (ecca019ba13942b9)
- L1788 `GlobalShortcut {`; keys: dynamic (0456140836f5e310)
- L1848 `IpcHandler {`; keys: dynamic (717acbf4d39586c4)
- L1885 `GlobalShortcut {`; keys: dynamic (3436c3e49ffb0eae)
- L2032 `IpcHandler {`; keys: dynamic (31bc45941f3bcd5f)
- L2056 `IpcHandler {`; keys: dynamic (4f8683ae2aad0449)
- L2073 `IpcHandler {`; keys: dynamic (afa67f9976c3ccfd)
- L2108 `GlobalShortcut {`; keys: dynamic (f2fa7007b0127654)
- L2659 `IpcHandler {`; keys: dynamic (93d23af65ff0b9fb)
- L3131 `IpcHandler {`; keys: dynamic (e522320e1d2f9fe1)
- L3262 `IpcHandler {`; keys: dynamic (e9a566fd75e0bcdf)
- L3281 `GlobalShortcut {`; keys: dynamic (721f759ea85b171d)
- L3287 `GlobalShortcut {`; keys: dynamic (49a8f57a223f1e2e)
- L3294 `IpcHandler {`; keys: dynamic (94c253dd536b518a)
- L3312 `IpcHandler {`; keys: dynamic (62ba6a06e6421471)
- L3325 `IpcHandler {`; keys: dynamic (1eef4be4c33f2853)
- L3342 `IpcHandler {`; keys: dynamic (a4fea2a0b504662e)
- L3356 `GlobalShortcut {`; keys: dynamic (b3c20b7e9a1746cf)
- L3363 `GlobalShortcut {`; keys: dynamic (882331028618ff96)
- L3370 `GlobalShortcut {`; keys: dynamic (1435f7a9ed413b75)
- L3379 `GlobalShortcut {`; keys: dynamic (9281a59032246182)
- L3386 `GlobalShortcut {`; keys: dynamic (7d90b7d20a9e1d0a)
- L3393 `GlobalShortcut {`; keys: dynamic (4171a591f1eb25ad)
- L3401 `GlobalShortcut {`; keys: dynamic (74014a9180fb7e9f)
- L3420 `IpcHandler {`; keys: dynamic (240bfec6e7d3dbf0)
- L3436 `GlobalShortcut {`; keys: dynamic (c7741e770d642e93)
- L3443 `IpcHandler {`; keys: dynamic (bde675e1099dae7e)

### qml/extras/modes/forms/TriggerShortcut.qml

- L109 `text: &#x27;hl.bind(&quot;SUPER + SHIFT + R&quot;, hl.dsp.global(&quot;${form.globalName}&quot;))\n&#x27;`; keys: SUPER+SHIFT+R (2cf33a39b2bfa491)
- L110 `+ &#x27;bind = SUPER SHIFT, R, global, ${form.globalName}&#x27;`; keys: dynamic (05a0003b22b9927f)

### qml/shared/Runtime.qml

- L88 `IpcHandler {`; keys: dynamic (f63fd3507f14b96e)

### qml/shared/services/LauncherSearch.qml

- L3801 `IpcHandler {`; keys: dynamic (0c3de579664a078f)

### qml/shared/shortcuts/DesktopShortcuts.qml

- L1655 `IpcHandler {`; keys: dynamic (56f5ccb9b1d3b4b6)
